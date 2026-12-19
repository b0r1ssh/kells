package xmlx

import (
	"encoding/xml"
	"io"
)

// NewRawReader returns a Reader of the document in r that can also give
// elements back as they are written: see Raw.
func NewRawReader(r io.Reader) *Reader {
	x := NewReader(r)
	x.raw, x.s.from = true, 0
	return x
}

// Raw reads the element whose start was read last, up to its end, and
// returns it as the document writes it, with the prefixes it uses. False
// when the Reader is not of NewRawReader, or the document is in an encoding
// other than UTF-8; the element is read all the same.
func (r *Reader) Raw() ([]byte, bool, error) {
	start := r.start
	r.pinned = true
	err := r.Skip()
	r.pinned = false
	if err != nil || !r.raw {
		return nil, false, err
	}
	b, ok := r.s.slice(start)
	return b, ok, nil
}

// source keeps what encoding/xml reads of a document, from an offset on.
type source struct {
	r    io.Reader
	buf  []byte
	base int64 // the offset of buf in the document
	from int64 // the offset of what is to keep
	lost bool  // what is read is no longer the document, but a translation
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if s.lost {
		s.buf = nil
		return n, err
	}
	if d := s.from - s.base; d > 0 && d <= int64(len(s.buf)) {
		s.buf = append(s.buf[:0], s.buf[d:]...)
		s.base = s.from
	}
	s.buf = append(s.buf, p[:n]...)
	return n, err
}

// slice returns a copy of the document from start to end.
func (s *source) slice(start, end int64) ([]byte, bool) {
	if start < s.base || end < start || end-s.base > int64(len(s.buf)) {
		return nil, false
	}
	return append([]byte(nil), s.buf[start-s.base:end-s.base]...), true
}

// Namespaces are the namespaces a root element declares, by prefix.
type Namespaces struct {
	prefixes []string // in order
	urls     map[string]string
	// Ignorable are the prefixes of the namespaces that a reader which does
	// not know them leaves out, as mc:Ignorable lists them.
	Ignorable string
}

// NSCompatibility is the namespace of markup compatibility, prefix mc.
const NSCompatibility = "http://schemas.openxmlformats.org/markup-compatibility/2006"

// NamespacesOf returns the namespaces root declares.
func NamespacesOf(root xml.StartElement) Namespaces {
	ns := Namespaces{urls: map[string]string{}}
	for _, a := range root.Attr {
		switch {
		case a.Name.Space == "xmlns":
			if _, ok := ns.urls[a.Name.Local]; !ok {
				ns.prefixes = append(ns.prefixes, a.Name.Local)
			}
			ns.urls[a.Name.Local] = a.Value
		case a.Name.Space == "" && a.Name.Local == "xmlns":
			ns.urls[""] = a.Value
		case a.Name == xml.Name{Space: NSCompatibility, Local: "Ignorable"}:
			ns.Ignorable = a.Value
		}
	}
	return ns
}

// URL returns the namespace of prefix, "" for the default one.
func (ns Namespaces) URL(prefix string) string { return ns.urls[prefix] }

// Write writes the declarations of ns, but for the default namespace and
// the prefixes of written, on the element just started, so that elements
// given back by Raw keep their meaning inside it.
func (ns Namespaces) Write(x *Writer, written ...string) {
	compatibility := ""
	for _, p := range ns.prefixes {
		if ns.urls[p] == NSCompatibility {
			compatibility = p
		}
		own := false
		for _, w := range written {
			own = own || w == p
		}
		if !own {
			x.Attr("xmlns:"+p, ns.urls[p])
		}
	}
	if ns.Ignorable != "" && compatibility != "" {
		x.Attr(compatibility+":Ignorable", ns.Ignorable)
	}
}
