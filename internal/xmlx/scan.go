package xmlx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// scanner reads the raw tokens of an XML document as encoding/xml does,
// several times faster.
//
// It reads straight from the bytes the forms OOXML and ODF write: text, its
// five entities and its character references, elements and attributes of
// ASCII names, comments, CDATA sections, processing instructions, the XML
// declaration of UTF-8. At anything else, a DOCTYPE, another charset, an
// entity a document defines, a name that is not ASCII, a character XML
// forbids, a syntax error, it hands the rest of the document over to
// encoding/xml: what it gives, errors included, is what encoding/xml gives.
// It comes from kells-bk.
type scanner struct {
	r io.Reader
	// buf[i:] is what was read of the document and not scanned yet, and eof
	// tells that it ends the document, or that err ended the reading.
	buf []byte
	i   int
	eof bool
	err error
	// base is the offset of buf[0] in the document, and lines the line
	// breaks before it. from is the offset of the bytes to keep, which Raw
	// gives back, -1 for none.
	base, from int64
	lines      int
	reads      int

	names map[string]xml.Name // the names met, so that each is made once
	text  []byte              // what unescape makes
	// end is that of the empty element whose start came last, to give next.
	end   xml.Name
	ended bool

	slow      *xml.Decoder // reads the rest once set
	slowBase  int64        // the offset it starts at
	slowLines int
	slowSrc   *source // keeps what it reads, for Raw
	charset   func(label string, input io.Reader) (io.Reader, error)
}

// kind is the kind of a token.
type kind uint8

const (
	startToken kind = iota + 1
	endToken
	textToken
	otherToken // a comment, a processing instruction or a directive
)

// attr is an attribute, whose value is valid until the next token.
type attr struct {
	name  xml.Name
	value []byte
}

// token is a token with the names as they are written, prefixes in
// Name.Space. Its bytes are valid until the next one.
type token struct {
	kind  kind
	name  xml.Name
	attrs []attr
	text  []byte
}

// The sizes of the window on the document: the first one, for the many
// parts that are small, and that of those that are not.
const (
	smallWindow = 8 << 10
	largeWindow = 64 << 10
)

// next reads the next token into t; its error is io.EOF at the end.
func (s *scanner) next(t *token) error {
	if s.slow != nil {
		return s.nextSlow(t)
	}
	if s.ended {
		s.ended = false
		t.kind, t.name = endToken, s.end
		return nil
	}
	s.text = s.text[:0]
	ok, err := s.scan(t)
	if !ok {
		s.handOver()
		return s.nextSlow(t)
	}
	return err
}

// nextSlow reads the next token with encoding/xml.
func (s *scanner) nextSlow(t *token) error {
	tok, err := s.slow.RawToken()
	if err != nil {
		var syntax *xml.SyntaxError
		if errors.As(err, &syntax) {
			return &xml.SyntaxError{Msg: syntax.Msg, Line: syntax.Line + s.slowLines}
		}
		return err
	}
	switch tok := tok.(type) {
	case xml.StartElement:
		t.kind, t.name, t.attrs = startToken, tok.Name, t.attrs[:0]
		for _, a := range tok.Attr {
			t.attrs = append(t.attrs, attr{a.Name, []byte(a.Value)})
		}
	case xml.EndElement:
		t.kind, t.name = endToken, tok.Name
	case xml.CharData:
		t.kind, t.text = textToken, tok
	default:
		t.kind = otherToken
	}
	return nil
}

// handOver makes encoding/xml read the rest of the document, from the token
// scan could not read.
func (s *scanner) handOver() {
	rest := bytes.NewReader(append([]byte(nil), s.buf[s.i:]...))
	var in io.Reader = rest
	switch {
	case s.err != nil:
		in = io.MultiReader(rest, failing{s.err})
	case !s.eof:
		in = io.MultiReader(rest, s.r)
	}
	s.slowBase, s.slowLines = s.offset(), s.line()-1
	if s.from >= 0 {
		kept := max(0, s.from-s.base)
		s.slowSrc = &source{r: in, base: s.base + kept, from: s.base + kept, buf: append([]byte(nil), s.buf[kept:s.i]...)}
		in = s.slowSrc
	}
	s.slow = xml.NewDecoder(in)
	s.slow.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		out, err := s.charset(label, input)
		if err == nil && out != input && s.slowSrc != nil {
			s.slowSrc.lost = true // the decoder no longer counts the bytes read
		}
		return out, err
	}
	s.buf, s.names, s.text = nil, nil, nil
}

// failing is a reader of nothing but an error.
type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// offset returns the offset in the document of the end of the last token,
// as InputOffset of encoding/xml does.
func (s *scanner) offset() int64 {
	if s.slow != nil {
		return s.slowBase + s.slow.InputOffset()
	}
	return s.base + int64(s.i)
}

// line returns the line the last token ends on, from 1.
func (s *scanner) line() int {
	if s.slow != nil {
		n, _ := s.slow.InputPos()
		return s.slowLines + n
	}
	return 1 + s.lines + bytes.Count(s.buf[:s.i], []byte{'\n'})
}

// keep keeps what is read from now on, for slice.
func (s *scanner) keep() {
	s.from = s.offset()
	if s.slowSrc != nil {
		s.slowSrc.from = s.from
	}
}

// slice returns a copy of the document from the offset start to the end of
// the last token, and whether it still has it.
func (s *scanner) slice(start int64) ([]byte, bool) {
	if s.slow != nil {
		if s.slowSrc == nil || s.slowSrc.lost {
			return nil, false
		}
		return s.slowSrc.slice(start, s.offset())
	}
	if start < s.base {
		return nil, false
	}
	return append([]byte(nil), s.buf[start-s.base:s.i]...), true
}

// more reads more of the document into the window, which keeps buf[i:], and
// what Raw needs before it; false at the end of the document.
func (s *scanner) more() bool {
	if s.eof {
		return false
	}
	drop := s.i
	if s.from >= 0 {
		drop = min(drop, int(max(0, s.from-s.base)))
	}
	size := cap(s.buf)
	if s.reads++; s.reads > 4 {
		size = max(size, largeWindow)
	}
	size = max(size, smallWindow)
	rest := s.buf[drop:]
	if len(rest) > size/2 {
		size *= 2
	}
	if drop > 0 {
		s.lines += bytes.Count(s.buf[:drop], []byte{'\n'})
	}
	switch {
	case size > cap(s.buf):
		s.buf = append(make([]byte, 0, size), rest...)
	case drop > 0:
		s.buf = s.buf[:copy(s.buf, rest)]
	}
	s.base += int64(drop)
	s.i -= drop
	n, err := s.r.Read(s.buf[len(s.buf):cap(s.buf)])
	for tries := 0; n == 0 && err == nil; tries++ {
		if tries == 100 {
			err = io.ErrNoProgress
			break
		}
		n, err = s.r.Read(s.buf[len(s.buf):cap(s.buf)])
	}
	s.buf = s.buf[:len(s.buf)+n]
	if err != nil {
		s.eof = true
		if err != io.EOF {
			s.err = err
		}
	}
	return true
}

// find returns the offset from buf[i] of the first sep at or after from,
// reading more of the document as needed; -1 when it ends first.
func (s *scanner) find(sep string, from int) int {
	for {
		var k int
		if len(sep) == 1 {
			k = bytes.IndexByte(s.buf[s.i+from:], sep[0])
		} else {
			k = bytes.Index(s.buf[s.i+from:], []byte(sep))
		}
		if k >= 0 {
			return from + k
		}
		// The separator may lie across what was read and what was not.
		from = max(from, len(s.buf)-s.i-len(sep)+1)
		if !s.more() {
			return -1
		}
	}
}

// ensure reports whether the window holds n bytes from buf[i].
func (s *scanner) ensure(n int) bool {
	for len(s.buf)-s.i < n {
		if !s.more() {
			return false
		}
	}
	return true
}

// scan reads the next token into t; false for what it leaves to
// encoding/xml, without having read it.
func (s *scanner) scan(t *token) (bool, error) {
	if !s.ensure(1) {
		if s.err != nil {
			return true, s.err
		}
		return true, io.EOF
	}
	if s.buf[s.i] != '<' {
		k := s.find("<", 0)
		if k < 0 {
			k = len(s.buf) - s.i // text up to the end
		}
		data, ok := s.unescape(s.buf[s.i:s.i+k], -1, false)
		if !ok {
			return false, nil
		}
		s.i += k
		t.kind, t.text = textToken, data
		return true, nil
	}
	if !s.ensure(2) {
		return false, nil
	}
	switch s.buf[s.i+1] {
	case '/':
		k := s.find(">", 2)
		if k < 0 {
			return false, nil
		}
		tag := s.buf[s.i : s.i+k+1]
		p := 2
		name, ok := s.name(tag, &p)
		if !ok || space(tag, p) != k {
			return false, nil
		}
		s.i += k + 1
		t.kind, t.name = endToken, name
		return true, nil
	case '?':
		return s.instruction(t), nil
	case '!':
		return s.bang(t), nil
	}
	return s.start(t), nil
}

// start reads a start tag into t.
func (s *scanner) start(t *token) bool {
	k := s.find(">", 1)
	if k < 0 {
		return false
	}
	ok, cut := s.tag(t, s.buf[s.i:s.i+k+1])
	if cut { // the ">" is in a value
		if k = s.tagEnd(); k < 0 {
			return false
		}
		s.text = s.text[:0]
		ok, _ = s.tag(t, s.buf[s.i:s.i+k+1])
	}
	if ok {
		s.i += k + 1
	}
	return ok
}

// tagEnd returns the offset from buf[i], where a start tag starts, of the
// first ">" out of quotes; -1 when the document ends first.
func (s *scanner) tagEnd() int {
	quote := byte(0)
	for p := 1; ; p++ {
		for p >= len(s.buf)-s.i {
			if !s.more() {
				return -1
			}
		}
		switch c := s.buf[s.i+p]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return p
		}
	}
}

// tag reads the start tag b into t; cut tells that a value has no end in
// it.
func (s *scanner) tag(t *token, b []byte) (ok, cut bool) {
	p := 1
	name, ok := s.name(b, &p)
	if !ok {
		return false, false
	}
	t.kind, t.name, t.attrs = startToken, name, t.attrs[:0]
	for {
		p = space(b, p)
		switch b[p] {
		case '/':
			if p+1 != len(b)-1 {
				return false, false
			}
			s.end, s.ended = name, true
			return true, false
		case '>':
			return true, false
		}
		an, ok := s.name(b, &p)
		if !ok {
			return false, false
		}
		if p = space(b, p); b[p] != '=' {
			return false, false
		}
		p = space(b, p+1)
		q := b[p]
		if q != '"' && q != '\'' {
			return false, false
		}
		n := bytes.IndexByte(b[p+1:], q)
		if n < 0 {
			return false, true
		}
		v, ok := s.unescape(b[p+1:p+1+n], int(q), false)
		if !ok {
			return false, false
		}
		p += n + 2
		t.attrs = append(t.attrs, attr{an, v})
	}
}

// instruction reads a processing instruction.
func (s *scanner) instruction(t *token) bool {
	k := s.find("?>", 2)
	if k < 0 {
		return false
	}
	b := s.buf[s.i : s.i+k+2]
	p := 2
	target, ok := nameBytes(b, &p)
	if !ok {
		return false
	}
	if p = space(b, p); p > k {
		return false // the target runs into the "?>"
	}
	if string(target) == "xml" {
		content := string(b[p:k])
		if v := param("version", content); v != "" && v != "1.0" {
			return false
		}
		if e := param("encoding", content); e != "" && !strings.EqualFold(e, "utf-8") {
			return false
		}
	}
	s.i += k + 2
	t.kind = otherToken
	return true
}

// param returns the value of the pseudo-attribute name of the XML
// declaration content, "" for none: the first name= before a quote, up to
// the same quote, as encoding/xml reads it.
func param(name, content string) string {
	key := name + "="
	for i := 0; i < len(content); {
		k := strings.Index(content[i:], key)
		if k < 0 || i+k+len(key) >= len(content) {
			return ""
		}
		q := content[i+k+len(key)]
		i += k + len(key) + 1
		if q == '"' || q == '\'' {
			if j := strings.IndexByte(content[i:], q); j >= 0 {
				return content[i : i+j]
			}
			return ""
		}
	}
	return ""
}

// bang reads a comment or a CDATA section, and leaves directives.
func (s *scanner) bang(t *token) bool {
	if !s.ensure(4) {
		return false
	}
	switch {
	case s.buf[s.i+2] == '-' && s.buf[s.i+3] == '-':
		k := s.find("-->", 4)
		if k < 0 {
			return false
		}
		data := s.buf[s.i+4 : s.i+k]
		// "--" may only end a comment.
		if bytes.Contains(data, []byte("--")) || len(data) > 0 && data[len(data)-1] == '-' {
			return false
		}
		s.i += k + 3
		t.kind = otherToken
		return true
	case s.ensure(9) && string(s.buf[s.i:s.i+9]) == "<![CDATA[":
		k := s.find("]]>", 9)
		if k < 0 {
			return false
		}
		data, ok := s.unescape(s.buf[s.i+9:s.i+k], -1, true)
		if !ok {
			return false
		}
		s.i += k + 3
		t.kind, t.text = textToken, data
		return true
	}
	return false
}

// space returns the offset of the first byte from p of b that is not a
// space as XML counts them.
func space(b []byte, p int) int {
	for p < len(b) && (b[p] == ' ' || b[p] == '\n' || b[p] == '\r' || b[p] == '\t') {
		p++
	}
	return p
}

// nameByte tells the bytes a name may hold, as encoding/xml reads names.
var nameByte = func() (t [256]bool) {
	for c := range t {
		t[c] = 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '_' || c == ':' || c == '.' || c == '-'
	}
	return t
}()

// nameBytes returns the ASCII name at b[*p], and moves *p past it; false for
// none, or for one encoding/xml would refuse or read otherwise.
func nameBytes(b []byte, p *int) ([]byte, bool) {
	start := *p
	if start >= len(b) || !nameByte[b[start]] {
		return nil, false
	}
	if c := b[start]; '0' <= c && c <= '9' || c == '.' || c == '-' {
		return nil, false
	}
	e := start + 1
	for e < len(b) && nameByte[b[e]] {
		e++
	}
	if e < len(b) && b[e] >= utf8.RuneSelf {
		return nil, false
	}
	*p = e
	return b[start:e], true
}

// maxNames is the most names kept: documents have few.
const maxNames = 1 << 12

// name reads the qualified name at b[*p]: a prefix and a local name around a
// colon, or the name as it is when the colon is first or last.
func (s *scanner) name(b []byte, p *int) (xml.Name, bool) {
	raw, ok := nameBytes(b, p)
	if !ok {
		return xml.Name{}, false
	}
	if n, ok := s.names[string(raw)]; ok {
		return n, true
	}
	if bytes.Count(raw, []byte{':'}) > 1 {
		return xml.Name{}, false
	}
	n := xml.Name{Local: string(raw)}
	if prefix, local, ok := strings.Cut(n.Local, ":"); ok && prefix != "" && local != "" {
		n = xml.Name{Space: prefix, Local: local}
	}
	if s.names == nil {
		s.names = map[string]xml.Name{}
	}
	if len(s.names) < maxNames {
		s.names[string(raw)] = n
	}
	return n, true
}

// special tells the bytes unescape looks at: the others stay as they are.
var special = func() (t [256]bool) {
	for c := range t {
		t[c] = c < 0x20 && c != '\t' && c != '\n' || c == '&' || c == ']' || c == '<' || c >= utf8.RuneSelf
	}
	return t
}()

// unescape returns the text raw as encoding/xml reads it: its entities and
// character references replaced, its "\r\n" and "\r" made "\n", but for
// those of references. quote is that of the value of an attribute, -1 for
// text; cdata is set for a CDATA section, which has no reference. False for
// what encoding/xml would refuse or read otherwise.
func (s *scanner) unescape(raw []byte, quote int, cdata bool) ([]byte, bool) {
	plain := true
	for _, c := range raw {
		if special[c] {
			plain = false
			break
		}
	}
	if plain {
		return raw, true
	}
	// After what it made for the attributes before, still in use.
	from := len(s.text)
	out := s.text
	var b0, b1 byte // the last two bytes
	for i := 0; i < len(raw); {
		c := raw[i]
		if quote < 0 && b0 == ']' && b1 == ']' && c == '>' {
			return nil, false // "]]>" may not be in text; CDATA ends before it
		}
		if c == '<' && !cdata {
			return nil, false
		}
		if c == '&' && !cdata {
			r, n, ok := reference(raw[i:])
			if !ok {
				return nil, false
			}
			out = utf8.AppendRune(out, r)
			i += n
			b0, b1 = 0, 0
			continue
		}
		if c >= utf8.RuneSelf {
			r, n := utf8.DecodeRune(raw[i:])
			if r == utf8.RuneError && n == 1 || !inRange(r) {
				return nil, false
			}
			out = append(out, raw[i:i+n]...)
			i += n
			b0, b1 = b1, raw[i-1]
			continue
		}
		switch {
		case c == '\r':
			out = append(out, '\n')
		case b1 == '\r' && c == '\n': // that of "\r\n", made already
		case c < 0x20 && c != '\t' && c != '\n':
			return nil, false
		default:
			out = append(out, c)
		}
		b0, b1 = b1, c
		i++
	}
	s.text = out
	return out[from:len(out):len(out)], true
}

// reference reads the entity or the character reference b starts with, and
// returns its character and its length; false for one encoding/xml would
// refuse, or read otherwise.
func reference(b []byte) (rune, int, bool) {
	end := bytes.IndexByte(b[:min(len(b), 12)], ';')
	if end < 0 {
		return 0, 0, false
	}
	switch string(b[1:end]) {
	case "lt":
		return '<', end + 1, true
	case "gt":
		return '>', end + 1, true
	case "amp":
		return '&', end + 1, true
	case "apos":
		return '\'', end + 1, true
	case "quot":
		return '"', end + 1, true
	}
	if end < 3 || b[1] != '#' {
		return 0, 0, false
	}
	digits, base := b[2:end], 10
	if digits[0] == 'x' {
		digits, base = digits[1:], 16
	}
	for _, c := range digits {
		decimal := '0' <= c && c <= '9'
		hex := base == 16 && ('a' <= c && c <= 'f' || 'A' <= c && c <= 'F')
		if !decimal && !hex {
			return 0, 0, false
		}
	}
	n, err := strconv.ParseUint(string(digits), base, 32)
	if err != nil || n > utf8.MaxRune || !inRange(rune(n)) {
		return 0, 0, false
	}
	return rune(n), end + 1, true
}

// inRange reports whether XML allows the character r.
func inRange(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}
