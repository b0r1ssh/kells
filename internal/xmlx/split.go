package xmlx

import (
	"bytes"
	"encoding/xml"
	"maps"
	"regexp"
	"slices"
)

// Piece is an element as a document writes it, with the prefixes it uses.
type Piece struct {
	Name string // its local name
	Data []byte
}

// Split returns the start tag of the first element of data and its child
// elements, as data writes them, without the text between them, and what comes
// before that element; false for data that is damaged, or in another encoding
// than UTF-8. The element may use prefixes that data does not declare. Join is
// its opposite.
func Split(data []byte) (before, tag []byte, children []Piece, ok bool) {
	x := NewRawReader(bytes.NewReader(data))
	if _, err := x.Root(); err != nil || x.src.lost {
		return nil, nil, nil, false
	}
	from, to := x.start, x.d.InputOffset()
	err := x.Children(func(se xml.StartElement) error {
		start := x.start
		if err := x.Skip(); err != nil {
			return err
		}
		children = append(children, Piece{Name: se.Name.Local, Data: data[start:x.d.InputOffset()]})
		return nil
	})
	return data[:from], data[from:to], children, err == nil
}

// Join returns the element of the start tag tag and of children.
func Join(tag []byte, children []Piece) []byte {
	name := tag[1:]
	if i := bytes.IndexAny(name, " \t\r\n/>"); i >= 0 {
		name = name[:i]
	}
	tag = bytes.TrimSuffix(bytes.TrimSuffix(tag, []byte(">")), []byte("/"))
	if len(children) == 0 {
		return append(bytes.Clone(tag), "/>"...)
	}
	b := append(bytes.Clone(tag), '>')
	for _, c := range children {
		b = append(b, c.Data...)
	}
	b = append(b, "</"...)
	return append(append(b, name...), '>')
}

// Declare returns data, a document, whose root declares namespaces too, by prefix;
// false when it gives one of these prefixes to another one, or is damaged.
func Declare(data []byte, namespaces map[string]string) ([]byte, bool) {
	x := NewRawReader(bytes.NewReader(data))
	if _, err := x.Root(); err != nil {
		return nil, false
	}
	from, to := x.start, x.d.InputOffset()
	tag := data[from:to]
	declared := attrsOf(tag)
	for _, prefix := range slices.Sorted(maps.Keys(namespaces)) {
		switch own := valueOf(declared, "xmlns:"+prefix); {
		case own == "":
			tag = SetAttr(tag, "xmlns:"+prefix, namespaces[prefix])
		case own[1:len(own)-1] != namespaces[prefix]:
			return nil, false
		}
	}
	return slices.Concat(data[:from], tag, data[to:]), true
}

// attrRE finds the attributes of a start tag, the names and the values of which
// are its groups.
var attrRE = regexp.MustCompile(`\s+([\w:.-]+)\s*=\s*("[^"]*"|'[^']*')`)

// SetAttr returns the start tag tag with value for its attribute name, in place of
// that it has: without it for an empty one.
func SetAttr(tag []byte, name, value string) []byte {
	if value != "" {
		value = `"` + Escape(value) + `"`
	}
	return setAttr(tag, name, value)
}

// setAttr is SetAttr for a value as a document writes it, quotes included.
func setAttr(tag []byte, name, quoted string) []byte {
	with := ""
	if quoted != "" {
		with = " " + name + "=" + quoted
	}
	for _, m := range attrRE.FindAllSubmatchIndex(tag, -1) {
		if string(tag[m[2]:m[3]]) == name {
			return append(append(bytes.Clone(tag[:m[0]]), with...), tag[m[1]:]...)
		}
	}
	end := len(tag) - 1
	if bytes.HasSuffix(tag, []byte("/>")) {
		end--
	}
	return append(append(bytes.Clone(tag[:end]), with...), tag[end:]...)
}
