package model

import "strings"

// Original holds the parts of the file a document was read from that
// kells does not model and nothing it models points to, such as the theme
// of a docx file or the settings of an odt file: the writer of the format
// of that file copies them when it writes the document again, those of
// other formats leave them.
type Original struct {
	Format string // the format of the file, as the package that read it names it: "docx", "odt"
	Main   string // in OOXML, the name of the main part, which parts kept may point to
	Parts  []OriginalPart
	// Fragments are elements of the main part kept as they are, by name,
	// such as the default text style of a presentation, written with the
	// prefixes of the writer.
	Fragments map[string][]byte
	// NumFmts are the custom number formats of an xlsx file by their ids,
	// which the parts and fragments kept refer to.
	NumFmts map[int]string
}

// OriginalPart is a part of the package of a file, or, in ODF, a folder,
// whose name ends with a slash.
type OriginalPart struct {
	Name string // its name in the package, without a leading slash
	// Type is its content type, in OOXML, or its media type, in ODF.
	Type string
	Data []byte
	// RelType, in OOXML, is the type of the relationship of the main part
	// to it, "" for a part only other parts kept point to.
	RelType string
	// Rels are its relationships, in OOXML, their targets in the package
	// given by name.
	Rels []OriginalRel
	// Kind and ID are what the writer needs to know of the part: the type
	// of a layout of slides, and the ID the main part gives a master, or
	// that of its relationship to the part.
	Kind, ID string
}

// OriginalRel is a relationship of a part kept.
type OriginalRel struct {
	ID, Type string
	// Target is the name of the part it points to in the package, or, for
	// an external one, its URL, or a place in the document, after "#".
	Target   string
	External bool
}

// ToPart reports whether r points to a part of the package.
func (r OriginalRel) ToPart() bool { return !r.External && !strings.HasPrefix(r.Target, "#") }
