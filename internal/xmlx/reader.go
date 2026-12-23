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

// maxDepth is the deepest nesting of elements a Reader reads.
const maxDepth = 1000

// Reader reads an XML document token by token with encoding/xml: element
// names come in their namespace, and elements are checked to match. The
// nesting of elements is bounded by maxDepth.
type Reader struct {
	d     *xml.Decoder
	depth int
	start int64   // where the token read last starts
	src   *source // what Raw gives back, nil for none
}

// NewReader returns a Reader of the document in r.
func NewReader(r io.Reader) *Reader {
	d := xml.NewDecoder(r)
	d.CharsetReader = charsetReader
	return &Reader{d: d}
}

// A charset is an encoding of XML documents the Reader reads.
type charset int

const (
	charsetUTF8   charset = iota
	charsetASCII          // US-ASCII, which is UTF-8 too
	charsetLatin1         // ISO-8859-1, which some producers declare
)

// charsetOf returns the charset the encoding label names, whatever its
// case and the spaces around it; an error for one the Reader does not
// read. The Reader and UTF8 both go by it, so that UTF8 takes what the
// Reader reads.
func charsetOf(label string) (charset, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8":
		return charsetUTF8, nil
	case "us-ascii", "ascii":
		return charsetASCII, nil
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
		return charsetLatin1, nil
	}
	return 0, fmt.Errorf("%w: XML in the encoding %q", errs.ErrUnsupported, label)
}

// charsetReader returns a reader of input, in the encoding label names,
// as UTF-8: UTF-8 and ASCII as they are, ISO-8859-1 byte by byte.
func charsetReader(label string, input io.Reader) (io.Reader, error) {
	cs, err := charsetOf(label)
	if err != nil {
		return nil, err
	}
	if cs == charsetLatin1 {
		return &latin1{r: bufio.NewReader(input)}, nil
	}
	return input, nil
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
	for {
		r.start = r.d.InputOffset()
		if r.src != nil {
			r.src.keep(r.start)
		}
		tok, err := r.d.Token()
		if err != nil {
			var syntax *xml.SyntaxError
			if errors.As(err, &syntax) {
				return nil, fmt.Errorf("%w: %w", errs.ErrCorrupt, err)
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			r.depth++
			if r.depth > maxDepth {
				return nil, fmt.Errorf("%w: elements nested over %d deep", errs.ErrTooLarge, maxDepth)
			}
			return t, nil
		case xml.EndElement:
			r.depth--
			return t, nil
		case xml.CharData:
			return t, nil
		}
	}
}

// Root returns the start of the root element.
func (r *Reader) Root() (xml.StartElement, error) {
	for {
		tok, err := r.Next()
		if errors.Is(err, io.EOF) {
			return xml.StartElement{}, fmt.Errorf("%w: no root element", errs.ErrCorrupt)
		}
		if err != nil {
			return xml.StartElement{}, err
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se, nil
		}
	}
}

// Children calls fn with the start of each child element of the element
// whose start was read last, up to the end of that element. What fn leaves
// unread of a child is skipped.
func (r *Reader) Children(fn func(xml.StartElement) error) error {
	base := r.depth
	for r.depth >= base {
		tok, err := r.Next()
		if err != nil {
			return unexpectedEOF(err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if err := fn(se); err != nil {
			return err
		}
		for r.depth > base {
			if _, err := r.Next(); err != nil {
				return unexpectedEOF(err)
			}
		}
	}
	return nil
}

// Mixed reads the mixed content of the element whose start was read last,
// up to its end, in order: text gets the character data directly inside
// it, elem the start of each child element. What elem leaves unread of a
// child is skipped.
func (r *Reader) Mixed(elem func(xml.StartElement) error, text func(string)) error {
	base := r.depth
	for r.depth >= base {
		tok, err := r.Next()
		if err != nil {
			return unexpectedEOF(err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			if r.depth == base {
				text(string(t))
			}
		case xml.StartElement:
			if err := elem(t); err != nil {
				return err
			}
			for r.depth > base {
				if _, err := r.Next(); err != nil {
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
	base := r.depth
	var b strings.Builder
	for r.depth >= base {
		tok, err := r.Next()
		if err != nil {
			return "", unexpectedEOF(err)
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
		}
	}
	return b.String(), nil
}

// Skip skips to the end of the element whose start was read last.
func (r *Reader) Skip() error {
	base := r.depth
	for r.depth >= base {
		if _, err := r.Next(); err != nil {
			return unexpectedEOF(err)
		}
	}
	return nil
}

// unexpectedEOF turns the end of the document met inside an element into
// an error: encoding/xml gives a syntax error first, but a document cut
// short by its reader may not.
func unexpectedEOF(err error) error {
	if errors.Is(err, io.EOF) {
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
