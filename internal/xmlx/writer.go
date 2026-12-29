// Package xmlx writes XML documents as they go, and helps read them with
// encoding/xml without building a tree.
package xmlx

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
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
	w     *bufio.Writer
	stack []string // names of the open elements
	open  bool     // the start tag of the last element is not ended yet
	err   error
}

// NewWriter returns a Writer to w.
func NewWriter(w io.Writer) *Writer {
	return &Writer{w: bufio.NewWriterSize(w, 32<<10)}
}

// Declaration writes the XML declaration.
func (x *Writer) Declaration() { x.Raw(Declaration) }

// Start starts the element called name, a qualified name such as "w:p".
func (x *Writer) Start(name string) {
	if x.err != nil {
		return
	}
	x.closeTag()
	x.byte('<')
	x.str(name)
	x.stack = append(x.stack, name)
	x.open = true
}

// Attr adds an attribute to the element just started.
func (x *Writer) Attr(name, value string) {
	if x.err != nil {
		return
	}
	if !x.open {
		x.err = errors.New("xmlx: attribute " + name + " outside a start tag")
		return
	}
	x.byte(' ')
	x.str(name)
	x.str(`="`)
	x.escape(value, true)
	x.byte('"')
}

// RawAttrs writes s, attributes already escaped, each after a space, on the
// element just started.
func (x *Writer) RawAttrs(s string) {
	switch {
	case x.err != nil || s == "":
	case !x.open:
		x.err = errors.New("xmlx: attributes outside a start tag")
	default:
		x.str(s)
	}
}

// AttrInt adds an integer attribute to the element just started.
func (x *Writer) AttrInt(name string, v int64) {
	var b [20]byte
	x.Attr(name, string(strconv.AppendInt(b[:0], v, 10)))
}

// Text writes character data in the open element.
func (x *Writer) Text(s string) {
	if x.err != nil || s == "" {
		return
	}
	x.closeTag()
	x.escape(s, false)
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
		x.str("/>")
		x.open = false
	} else {
		x.str("</")
		x.str(x.stack[n-1])
		x.byte('>')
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
	if x.err != nil || s == "" {
		return
	}
	x.closeTag()
	x.str(s)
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
	x.err = x.w.Flush()
	return x.err
}

// str and byte write to the buffer: bufio keeps the first error it meets,
// and writes nothing more, which Flush then returns.
func (x *Writer) str(s string) { _, _ = x.w.WriteString(s) }

func (x *Writer) byte(c byte) { _ = x.w.WriteByte(c) }

// closeTag ends the start tag left open for attributes.
func (x *Writer) closeTag() {
	if x.open {
		x.byte('>')
		x.open = false
	}
}

// escape writes s as character data or, when attr is true, as the value
// of an attribute in double quotes. Characters XML cannot hold are left
// out, and invalid UTF-8 becomes U+FFFD. Carriage returns, and in values
// tabs and newlines, are written as references so that reading gives them
// back as they are.
func (x *Writer) escape(s string, attr bool) {
	last := 0
	for i := 0; i < len(s); {
		c := s[i]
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
		x.str(s[last:i])
		x.str(esc)
		i += size
		last = i
	}
	x.str(s[last:])
}

// Escape returns s escaped for character data and attribute values in
// double quotes, as the Writer escapes them.
func Escape(s string) string {
	var b strings.Builder
	x := NewWriter(&b)
	x.escape(s, true)
	_ = x.w.Flush() // a strings.Builder fails no write
	return b.String()
}
