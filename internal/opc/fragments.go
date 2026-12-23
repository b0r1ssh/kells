package opc

import (
	"bytes"
	"encoding/xml"
	"regexp"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// NamespacesKey is the key of the fragment that is no element: the
// declarations of the namespaces of the root of the part, which the
// elements kept use, for the writer to write on its root again.
const NamespacesKey = "xmlns"

// Fragments gathers the elements of a part its writer writes again that a
// document read keeps as they are, by key, those of a key one after the
// other, with the declarations of their namespaces under NamespacesKey.
type Fragments struct {
	M  map[string][]byte
	OK bool // false for a part whose namespaces the writer cannot declare
}

// NewFragments returns the fragments of the part of root, whose writer
// declares itself the namespaces of own, by prefix, "" for the default one.
func NewFragments(root xml.StartElement, own map[string]string) *Fragments {
	f := &Fragments{M: map[string][]byte{}}
	decl, ok := xmlx.Declarations(root, own)
	if f.OK = ok; ok {
		f.M[NamespacesKey] = []byte(decl)
	}
	return f
}

// Raw keeps the element whose start x read last under key. x is of
// ReadRaw: see xmlx.Reader.Raw.
func (f *Fragments) Raw(x *xmlx.Reader, key string) error {
	b, ok, err := x.Raw()
	if ok && f.OK {
		f.M[key] = append(f.M[key], b...)
	}
	return err
}

// Attrs keeps the attributes of se, of no namespace, that names has, all
// when it is nil, under key.
func (f *Fragments) Attrs(se xml.StartElement, key string, names map[string]bool) {
	for _, a := range se.Attr {
		if a.Name.Space == "" && a.Name.Local != "xmlns" && (names == nil || names[a.Name.Local]) && f.OK {
			f.M[key] = append(f.M[key], " "+a.Name.Local+`="`+xmlx.Escape(a.Value)+`"`...)
		}
	}
}

// relRE finds the references of an element kept to relationships, of any
// prefix of their namespace: r:id, r:embed.
var relRE = regexp.MustCompile(`\s[\w.-]+:(?:id|embed|link|pict)\s*=\s*["']([^"'{}]*)["']`)

// Settle leaves out the elements that refer to a relationship not among
// rels, which Office repairs a file for; from those of the keys of strip,
// it takes the reference alone out.
func (f *Fragments) Settle(rels []model.OriginalLink, strip map[string]bool) {
	ids := map[string]bool{}
	for _, r := range rels {
		ids[r.ID] = true
	}
	for key, data := range f.M {
		if !bytes.HasPrefix(data, []byte("<")) {
			continue // attributes and declarations
		}
		for _, m := range relRE.FindAllSubmatch(data, -1) {
			if ids[string(m[1])] {
				continue
			}
			if !strip[key] {
				delete(f.M, key)
				break
			}
			f.M[key] = bytes.Replace(f.M[key], m[0], nil, 1)
		}
	}
}
