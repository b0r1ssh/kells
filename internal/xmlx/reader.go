package xmlx

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/errs"
)

// MaxDepth is the deepest nesting of elements a Reader reads.
const MaxDepth = 1000

// Reader reads an XML document token by token, as encoding/xml does:
// element names come in their namespace, and elements are checked to match.
// The nesting of elements is bounded by MaxDepth.
type Reader struct {
	s     scanner
	t     token // the token read last, its names in their namespaces
	depth int
	start int64 // where the token read last starts
	raw   bool  // Raw may give elements back
	// pinned is set while Raw reads an element.
	pinned bool
	err    error // that which ended the reading

	open []opened
	// bound are the namespaces by their prefix, "" for the default one, and
	// ns what the declarations of the elements open replaced in it, to put
	// back at their ends.
	bound map[string]string
	ns    []binding
	// The namespace found last, by its prefix.
	prefix, url string
	found       bool

	attrs  []xml.Attr  // where element makes attributes, many at once
	values [256]string // short values met, which repeat
	buf    []byte      // what TextBytes makes
	el     Element
}

// opened is an element open: its name as written, and the length of ns
// before it.
type opened struct {
	name xml.Name
	ns   int
}

// binding is the namespace a prefix had, if it had one.
type binding struct {
	prefix, url string
	ok          bool
}

// NewReader returns a Reader of the document in r.
func NewReader(r io.Reader) *Reader {
	return &Reader{s: scanner{r: r, from: -1, charset: charsetReader}}
}

// charsetReader returns a reader of input, in the encoding label names,
// as UTF-8: ASCII as it is, ISO-8859-1 byte by byte, which some producers
// declare.
func charsetReader(label string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "us-ascii", "ascii", "utf8":
		return input, nil
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
		return &latin1{r: bufio.NewReader(input)}, nil
	}
	return nil, fmt.Errorf("%w: XML in the encoding %q", errs.ErrUnsupported, label)
}

// latin1 reads ISO-8859-1 text as UTF-8.
type latin1 struct {
	r       *bufio.Reader
	pending []byte // the end of a character p had no room for
}

func (l *latin1) Read(p []byte) (int, error) {
	n := copy(p, l.pending)
	l.pending = l.pending[n:]
	for n < len(p) {
		c, err := l.r.ReadByte()
		if err != nil {
			return n, err
		}
		var b [2]byte
		k := utf8.EncodeRune(b[:], rune(c))
		m := copy(p[n:], b[:k])
		n += m
		l.pending = append(l.pending, b[m:k]...)
	}
	return n, nil
}

// Depth returns the number of elements open: 1 inside the root element.
func (r *Reader) Depth() int { return r.depth }

// Next returns the next element start, element end or character data,
// leaving out comments, processing instructions and directives. Character
// data is valid until the next call. At the end of the document, the error
// is io.EOF.
func (r *Reader) Next() (xml.Token, error) {
	if err := r.advance(); err != nil {
		return nil, err
	}
	switch r.t.kind {
	case startToken:
		return r.element(), nil
	case endToken:
		return xml.EndElement{Name: r.t.name}, nil
	default:
		return xml.CharData(r.t.text), nil
	}
}

// advance reads the next token into r.t, as Next gives them.
func (r *Reader) advance() error {
	if r.err != nil {
		return r.err
	}
	for {
		if r.start = r.s.offset(); r.raw && !r.pinned {
			r.s.keep()
		}
		if err := r.s.next(&r.t); err != nil {
			if err == io.EOF && len(r.open) > 0 {
				err = r.syntaxError("unexpected EOF")
			}
			return r.fail(err)
		}
		switch r.t.kind {
		case startToken:
			r.openElement()
			if r.depth++; r.depth > MaxDepth {
				return r.fail(fmt.Errorf("%w: elements nested over %d deep", errs.ErrTooLarge, MaxDepth))
			}
			return nil
		case endToken:
			if err := r.closeElement(); err != nil {
				return r.fail(err)
			}
			r.depth--
			return nil
		case textToken:
			return nil
		}
	}
}

// fail ends the reading with err.
func (r *Reader) fail(err error) error {
	var syntax *xml.SyntaxError
	if errors.As(err, &syntax) {
		err = fmt.Errorf("%w: %w", errs.ErrCorrupt, err)
	}
	r.err = err
	return err
}

func (r *Reader) syntaxError(msg string) error {
	return &xml.SyntaxError{Msg: msg, Line: r.s.line()}
}

// openElement puts the names of the start tag read in their namespaces,
// those it declares included.
func (r *Reader) openElement() {
	r.open = append(r.open, opened{r.t.name, len(r.ns)})
	for _, a := range r.t.attrs {
		switch {
		case a.name.Space == "xmlns":
			r.bind(a.name.Local, string(a.value))
		case a.name.Space == "" && a.name.Local == "xmlns":
			r.bind("", string(a.value))
		}
	}
	r.t.name = r.translate(r.t.name, true)
	for i := range r.t.attrs {
		if n := &r.t.attrs[i].name; n.Space != "" {
			*n = r.translate(*n, false)
		}
	}
}

// bind binds prefix to the namespace url, until the end of the last element
// open.
func (r *Reader) bind(prefix, url string) {
	old, ok := r.bound[prefix]
	r.ns = append(r.ns, binding{prefix, old, ok})
	if r.bound == nil {
		r.bound = map[string]string{}
	}
	r.bound[prefix], r.found = url, false
}

// closeElement checks that the end tag read ends the last element open, and
// puts its name in its namespace.
func (r *Reader) closeElement() error {
	name := r.t.name
	if len(r.open) == 0 {
		return r.syntaxError("unexpected end element </" + name.Local + ">")
	}
	o := r.open[len(r.open)-1]
	switch {
	case o.name.Local != name.Local:
		return r.syntaxError("element <" + o.name.Local + "> closed by </" + name.Local + ">")
	case o.name.Space != name.Space:
		space := name.Space
		if space == "" {
			space = `""`
		}
		return r.syntaxError("element <" + o.name.Local + "> in space " + o.name.Space + " closed by </" + name.Local + "> in space " + space)
	}
	r.t.name = r.translate(name, true)
	r.open = r.open[:len(r.open)-1]
	for len(r.ns) > o.ns {
		b := r.ns[len(r.ns)-1]
		if b.ok {
			r.bound[b.prefix] = b.url
		} else {
			delete(r.bound, b.prefix)
		}
		r.ns, r.found = r.ns[:len(r.ns)-1], false
	}
	return nil
}

// translate returns the name n, that of an element or of an attribute, with
// its namespace in the place of its prefix; a prefix bound to none stays.
func (r *Reader) translate(n xml.Name, element bool) xml.Name {
	switch {
	case n.Space == "xmlns", n.Space == "" && (!element || n.Local == "xmlns"):
		return n
	case n.Space == "xml":
		n.Space = "http://www.w3.org/XML/1998/namespace"
	}
	if r.found && r.prefix == n.Space {
		n.Space = r.url
		return n
	}
	if url, ok := r.bound[n.Space]; ok {
		r.prefix, r.url, r.found = n.Space, url, true
		n.Space = url
	}
	return n
}

// element returns the start tag read last, with attributes of its own,
// which stay valid.
func (r *Reader) element() xml.StartElement {
	n := len(r.t.attrs)
	if n == 0 {
		return xml.StartElement{Name: r.t.name}
	}
	if cap(r.attrs)-len(r.attrs) < n {
		r.attrs = make([]xml.Attr, 0, max(64, n))
	}
	from := len(r.attrs)
	for _, a := range r.t.attrs {
		r.attrs = append(r.attrs, xml.Attr{Name: a.name, Value: r.value(a.value)})
	}
	return xml.StartElement{Name: r.t.name, Attr: r.attrs[from:len(r.attrs):len(r.attrs)]}
}

// value returns b as a string, the one made before for a short value met
// again.
func (r *Reader) value(b []byte) string {
	n := len(b)
	if n == 0 {
		return ""
	}
	if n > 32 {
		return string(b)
	}
	v := &r.values[(n*61+int(b[0])*31+int(b[n/2])*7+int(b[n-1]))&0xFF]
	if *v != string(b) {
		*v = string(b)
	}
	return *v
}

// Root returns the start of the root element.
func (r *Reader) Root() (xml.StartElement, error) {
	for {
		err := r.advance()
		if err == io.EOF {
			return xml.StartElement{}, fmt.Errorf("%w: no root element", errs.ErrCorrupt)
		}
		if err != nil {
			return xml.StartElement{}, err
		}
		if r.t.kind == startToken {
			return r.element(), nil
		}
	}
}

// Children calls fn with the start of each child element of the element
// whose start was read last, up to the end of that element. What fn leaves
// unread of a child is skipped.
func (r *Reader) Children(fn func(xml.StartElement) error) error {
	return r.children(func() error { return fn(r.element()) }, nil)
}

// Element is the start of an element as Elements gives it, valid until the
// Reader reads on.
type Element struct {
	Name  xml.Name
	attrs []attr
}

// Attr returns the value of the attribute local of no namespace, nil when e
// has none.
func (e *Element) Attr(local string) []byte {
	for i := range e.attrs {
		if a := &e.attrs[i]; a.name.Space == "" && a.name.Local == local {
			if a.value == nil {
				return []byte{}
			}
			return a.value
		}
	}
	return nil
}

// Elements is Children without making strings, for elements met in great
// numbers: what fn gets is valid until it reads on.
func (r *Reader) Elements(fn func(e *Element) error) error {
	return r.children(func() error {
		r.el = Element{Name: r.t.name, attrs: r.t.attrs}
		return fn(&r.el)
	}, nil)
}

// Mixed reads the mixed content of the element whose start was read last,
// up to its end, in order: text gets the character data directly inside
// it, elem the start of each child element. What elem leaves unread of a
// child is skipped.
func (r *Reader) Mixed(elem func(xml.StartElement) error, text func(string)) error {
	return r.children(func() error { return elem(r.element()) }, func() { text(string(r.t.text)) })
}

// children reads the content of the element whose start was read last, up
// to its end: it calls elem at the start of each child, and text, unless it
// is nil, for the character data right inside it.
func (r *Reader) children(elem func() error, text func()) error {
	base := r.depth
	for r.depth >= base {
		if err := r.advance(); err != nil {
			return unexpectedEOF(err)
		}
		switch r.t.kind {
		case textToken:
			if text != nil {
				text()
			}
		case startToken:
			if err := elem(); err != nil {
				return err
			}
			for r.depth > base {
				if err := r.advance(); err != nil {
					return unexpectedEOF(err)
				}
			}
		}
	}
	return nil
}

// Text returns the character data of the element whose start was read
// last, up to its end, that of its child elements included.
func (r *Reader) Text() (string, error) {
	b, err := r.TextBytes()
	return string(b), err
}

// TextBytes is Text, its bytes valid until the Reader reads on.
func (r *Reader) TextBytes() ([]byte, error) {
	base := r.depth
	r.buf = r.buf[:0]
	for r.depth >= base {
		if err := r.advance(); err != nil {
			return nil, unexpectedEOF(err)
		}
		if r.t.kind == textToken {
			r.buf = append(r.buf, r.t.text...)
		}
	}
	return r.buf, nil
}

// Skip skips to the end of the element whose start was read last.
func (r *Reader) Skip() error {
	base := r.depth
	for r.depth >= base {
		if err := r.advance(); err != nil {
			return unexpectedEOF(err)
		}
	}
	return nil
}

// unexpectedEOF turns the end of the document met inside an element into
// an error: encoding/xml gives a syntax error first, but a document cut
// short by its reader may not.
func unexpectedEOF(err error) error {
	if err == io.EOF {
		return fmt.Errorf("%w: unexpected end of document", errs.ErrCorrupt)
	}
	return err
}

// Attr returns the value of the attribute local of namespace space of se,
// an empty space standing for no namespace, and whether se has it.
func Attr(se xml.StartElement, space, local string) (string, bool) {
	for _, a := range se.Attr {
		if a.Name.Local == local && a.Name.Space == space {
			return a.Value, true
		}
	}
	return "", false
}

// Capture returns the element whose start se was read last, up to its
// end, as XML, its names written with the prefixes of their namespaces in
// prefixes: an element or an attribute of another namespace is left out,
// with what it holds, as is the element when its own namespace is
// another. It declares no namespace: the element is to be written where
// its prefixes are declared.
func (r *Reader) Capture(se xml.StartElement, prefixes map[string]string) ([]byte, error) {
	var b bytes.Buffer
	name := func(n xml.Name) (string, bool) {
		if n.Space == "" {
			return n.Local, true
		}
		p, ok := prefixes[n.Space]
		return p + ":" + n.Local, ok
	}
	start := func(se xml.StartElement) bool {
		n, ok := name(se.Name)
		if !ok {
			return false
		}
		b.WriteString("<" + n)
		for _, a := range se.Attr {
			if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" && a.Name.Space == "" {
				continue
			}
			an, ok := name(a.Name)
			if !ok {
				continue
			}
			b.WriteString(" " + an + `="`)
			_ = xml.EscapeText(&b, []byte(a.Value))
			b.WriteByte('"')
		}
		b.WriteByte('>')
		return true
	}
	if !start(se) {
		return nil, r.Skip()
	}
	base, skipping := r.depth, 0
	open := []string{}
	for r.depth >= base {
		tok, err := r.Next()
		if err != nil {
			return nil, unexpectedEOF(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if skipping > 0 || !start(t) {
				skipping++
				continue
			}
			n, _ := name(t.Name)
			open = append(open, n)
		case xml.EndElement:
			switch {
			case skipping > 0:
				skipping--
			case len(open) > 0:
				b.WriteString("</" + open[len(open)-1] + ">")
				open = open[:len(open)-1]
			default:
				n, _ := name(se.Name)
				b.WriteString("</" + n + ">")
			}
		case xml.CharData:
			if skipping == 0 {
				_ = xml.EscapeText(&b, t)
			}
		}
	}
	return b.Bytes(), nil
}
