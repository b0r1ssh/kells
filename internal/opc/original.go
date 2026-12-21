package opc

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Original is what a file of an OOXML format read keeps of itself, as a
// model.Original: parts of its package that the model does not hold, and
// elements of its main part.
type Original struct {
	Format string // the format of the file, as the package that read it names it: "docx"
	Main   string // the name of the main part, which parts kept may point to
	Parts  []KeptPart
	// Fragments are elements of the main part kept as they are, by name,
	// such as the default text style of a presentation, written with the
	// prefixes of the writer.
	Fragments map[string][]byte
}

// OriginalFormat names the format of the file o was kept from.
func (o *Original) OriginalFormat() string {
	if o == nil {
		return ""
	}
	return o.Format
}

// OriginalOf returns what o holds when a file of format kept it, nil when
// it is nil or of another format.
func OriginalOf(o model.Original, format string) *Original {
	if k, ok := o.(*Original); ok && k != nil && k.Format == format {
		return k
	}
	return nil
}

// KeptPart is a part of the package of a file kept.
type KeptPart struct {
	Name string // its name in the package, without a leading slash
	Type string // its content type
	Data []byte
	// RelType is the type of the relationship of the main part to it, ""
	// for a part only other parts kept point to.
	RelType string
	// Rels are its relationships, their targets in the package given by
	// name.
	Rels []Rel
	// Kind and ID are what the writer needs to know of the part: the type
	// of a layout of slides, and the ID the main part gives a master, or
	// that of its relationship to the part.
	Kind, ID string
}

// ToPart reports whether r points to a part of the package, not to a URL
// nor to a place in the document, after "#".
func (r Rel) ToPart() bool { return !r.External && !strings.HasPrefix(r.Target, "#") }
