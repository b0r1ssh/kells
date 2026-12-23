package xmlx

import (
	"encoding/xml"
	"io"
	"strings"
)

// NewRawReader returns a Reader of the document in r that can also give
// elements back as they are written: see Raw.
func NewRawReader(r io.Reader) *Reader {
	src := &source{r: r}
	x := NewReader(src)
	x.src = src
	charset := x.d.CharsetReader
	x.d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		in, err := charset(label, input)
		if err == nil && in != input {
			src.lost = true // the decoder no longer counts the bytes of r
		}
		return in, err
	}
	return x
}

// Raw reads the element whose start was read last, up to its end, and
// returns it as the document writes it, with the prefixes it uses. False
// when the Reader is not of NewRawReader, or the document is in an encoding
// other than UTF-8; the element is read all the same.
func (r *Reader) Raw() ([]byte, bool, error) {
	start := r.start
	if r.src != nil {
		r.src.pinned = true
		defer func() { r.src.pinned = false }()
	}
	if err := r.Skip(); err != nil {
		return nil, false, err
	}
	if r.src == nil || r.src.lost {
		return nil, false, nil
	}
	b, ok := r.src.slice(start, r.d.InputOffset())
	return b, ok, nil
}

// source reads a document, keeping what it read from the token read last.
type source struct {
	r      io.Reader
	buf    []byte
	base   int64 // the offset of buf in the document
	from   int64 // the offset of what is to keep
	pinned bool  // from stays, as an element is being read
	lost   bool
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

// keep keeps what was read from the offset at on.
func (s *source) keep(at int64) {
	if !s.pinned {
		s.from = at
	}
}

// slice returns a copy of the document from start to end.
func (s *source) slice(start, end int64) ([]byte, bool) {
	if start < s.base || end < start || end-s.base > int64(len(s.buf)) {
		return nil, false
	}
	return append([]byte(nil), s.buf[start-s.base:end-s.base]...), true
}

// NSCompatibility is the namespace of markup compatibility, prefix mc.
const NSCompatibility = "http://schemas.openxmlformats.org/markup-compatibility/2006"

// Declarations returns the namespace declarations of root, its
// mc:Ignorable included, as attributes to write on the root of the part
// written again, so that the elements Raw keeps of it mean the same there.
// It leaves out those of the prefixes of own, by prefix, "" for the default
// namespace, which the writer declares itself; false when root gives one of
// them another namespace than own does, the elements kept then changing
// meaning.
func Declarations(root xml.StartElement, own map[string]string) (string, bool) {
	var b strings.Builder
	compatibility, ignorable := "", ""
	seen := map[string]bool{}
	for _, a := range root.Attr {
		var prefix string
		switch {
		case a.Name.Space == "xmlns":
			prefix = a.Name.Local
		case a.Name.Space == "" && a.Name.Local == "xmlns":
		case a.Name == xml.Name{Space: NSCompatibility, Local: "Ignorable"}:
			ignorable = a.Value
			continue
		default:
			continue
		}
		if seen[prefix] {
			continue
		}
		seen[prefix] = true
		if a.Value == NSCompatibility && prefix != "" {
			compatibility = prefix
		}
		if u, ok := own[prefix]; ok || prefix == "" {
			if a.Value != u {
				return "", false
			}
			continue
		}
		b.WriteString(" xmlns:" + prefix + `="` + Escape(a.Value) + `"`)
	}
	if ignorable != "" && compatibility != "" {
		b.WriteString(" " + compatibility + `:Ignorable="` + Escape(ignorable) + `"`)
	}
	return b.String(), true
}
