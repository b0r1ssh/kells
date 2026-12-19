// Package xmlx writes XML documents as they go, and reads them, as
// encoding/xml does, without building a tree.
package xmlx

import (
	"errors"
	"io"
	"strconv"
	"unicode/utf8"
)

// Declaration is the XML declaration the writers start their parts with.
const Declaration = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Writer writes an XML document to a buffer, flushed as it fills. A start
// tag stays open for its attributes until the content or the end of its
// element; an element with no content is written as an empty-element tag.
//
// Misuse, such as an attribute after content, and write errors are kept:
// the writer then writes nothing more, and Flush returns the first error.
type Writer struct {
	w     io.Writer
	buf   []byte
	stack []string // names of the open elements
	open  bool     // the start tag of the last element is not ended yet
	err   error
}

// The buffer of a Writer is written once it holds flushSize bytes; the rest
// of its room is for what is added before that is checked.
const (
	flushSize  = 32 << 10
	bufferSize = flushSize + 4<<10
)

// NewWriter returns a Writer to w.
func NewWriter(w io.Writer) *Writer { return &Writer{w: w} }

// Declaration writes the XML declaration.
func (x *Writer) Declaration() { x.Raw(Declaration) }

// Start starts the element called name, a qualified name such as "w:p".
func (x *Writer) Start(name string) {
	if x.err != nil {
		return
	}
	x.closeTag()
	if len(x.buf) >= flushSize {
		x.spill()
	}
	x.buf = append(append(x.buf, '<'), name...)
	x.stack = append(x.stack, name)
	x.open = true
}

// attr starts the attribute called name of the element just started, up to
// its value, and reports whether there is one to add it to.
func (x *Writer) attr(name string) bool {
	if x.err != nil {
		return false
	}
	if !x.open {
		x.err = errors.New("xmlx: attribute " + name + " outside a start tag")
		return false
	}
	x.buf = append(append(append(x.buf, ' '), name...), '=', '"')
	return true
}

// Attr adds an attribute to the element just started.
func (x *Writer) Attr(name, value string) {
	if x.attr(name) {
		x.buf = append(appendEscaped(x.buf, value, true), '"')
	}
}

// AttrInt adds an integer attribute to the element just started.
func (x *Writer) AttrInt(name string, v int64) {
	if x.attr(name) {
		x.buf = append(strconv.AppendInt(x.buf, v, 10), '"')
	}
}

// RawAttrs writes s, attributes already escaped, each after a space, on the
// element just started.
func (x *Writer) RawAttrs(s string) {
	switch {
	case x.err != nil || s == "":
	case !x.open:
		x.err = errors.New("xmlx: attributes outside a start tag")
	default:
		x.buf = append(x.buf, s...)
	}
}

// Text writes character data in the open element.
func (x *Writer) Text(s string) {
	if x.err != nil || s == "" {
		return
	}
	x.closeTag()
	x.buf = appendEscaped(x.buf, s, false)
}

// Int writes an integer as character data in the open element.
func (x *Writer) Int(v int64) {
	if x.err != nil {
		return
	}
	x.closeTag()
	x.buf = strconv.AppendInt(x.buf, v, 10)
}

// Float writes a number as character data in the open element, with the
// fewest digits that give it back.
func (x *Writer) Float(v float64) {
	if x.err != nil {
		return
	}
	x.closeTag()
	x.buf = strconv.AppendFloat(x.buf, v, 'g', -1, 64)
}

// End ends the last element started.
func (x *Writer) End() {
	if x.err != nil {
		return
	}
	n := len(x.stack)
	if n == 0 {
		x.err = errors.New("xmlx: end without an open element")
		return
	}
	if x.open {
		x.buf = append(x.buf, '/', '>')
		x.open = false
	} else {
		x.buf = append(append(append(x.buf, '<', '/'), x.stack[n-1]...), '>')
	}
	x.stack = x.stack[:n-1]
}

// Leaf writes the element called name holding the text s.
func (x *Writer) Leaf(name, s string) {
	x.Start(name)
	x.Text(s)
	x.End()
}

// Raw writes s as it is, markup included.
func (x *Writer) Raw(s string) {
	if x.err != nil {
		return
	}
	x.closeTag()
	x.buf = append(x.buf, s...)
	if len(x.buf) >= flushSize {
		x.spill()
	}
}

// Flush writes what is buffered. It fails when an element is still open,
// or on the first error met.
func (x *Writer) Flush() error {
	if x.err == nil && len(x.stack) > 0 {
		x.err = errors.New("xmlx: element " + x.stack[len(x.stack)-1] + " not ended")
	}
	if x.err != nil {
		return x.err
	}
	x.spill()
	return x.err
}

// spill writes the buffer, and keeps the error it meets.
func (x *Writer) spill() {
	if len(x.buf) > 0 {
		n, err := x.w.Write(x.buf)
		if err == nil && n < len(x.buf) {
			err = io.ErrShortWrite
		}
		x.err = err
	}
	if cap(x.buf) < bufferSize {
		x.buf = make([]byte, 0, bufferSize) // for a long document
	}
	x.buf = x.buf[:0]
}

// closeTag ends the start tag left open for attributes.
func (x *Writer) closeTag() {
	if x.open {
		x.buf = append(x.buf, '>')
		x.open = false
	}
}

// escaped tells the bytes appendEscaped looks at: the others stay as they
// are.
var escaped = func() (t [256]bool) {
	for c := range t {
		t[c] = c < 0x20 || c == '&' || c == '<' || c == '>' || c == '"' || c >= utf8.RuneSelf
	}
	return t
}()

// appendEscaped appends s to b as character data or, when attr is true, as
// the value of an attribute in double quotes. Characters XML cannot hold are left
// out, and invalid UTF-8 becomes U+FFFD. Carriage returns, and in values
// tabs and newlines, are written as references so that reading gives them
// back as they are.
func appendEscaped(b []byte, s string, attr bool) []byte {
	last := 0
	for i := 0; i < len(s); {
		c := s[i]
		if !escaped[c] {
			i++
			continue
		}
		size := 1
		var esc string
		switch {
		case c >= utf8.RuneSelf:
			r, n := utf8.DecodeRuneInString(s[i:])
			switch {
			case r == utf8.RuneError && n == 1: // invalid UTF-8
				esc = "�"
			case r == 0xFFFE || r == 0xFFFF:
				esc = ""
			default:
				i += n
				continue
			}
			size = n
		case c == '&':
			esc = "&amp;"
		case c == '<':
			esc = "&lt;"
		case c == '>':
			esc = "&gt;"
		case c == '"' && attr:
			esc = "&quot;"
		case c == '\r':
			esc = "&#xD;"
		case c == '\n' && attr:
			esc = "&#xA;"
		case c == '\t' && attr:
			esc = "&#x9;"
		case c < 0x20 && c != '\n' && c != '\t': // a control character
			esc = ""
		default:
			i++
			continue
		}
		b = append(append(b, s[last:i]...), esc...)
		i += size
		last = i
	}
	return append(b, s[last:]...)
}

// Escape returns s escaped for character data and attribute values in
// double quotes, as the Writer escapes them.
func Escape(s string) string { return string(appendEscaped(nil, s, true)) }
