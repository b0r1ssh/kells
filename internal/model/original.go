package model

// Original holds the parts of the file a document was read from that
// kells does not model and nothing it models points to, such as the theme
// of a docx file or the settings of an odt file: the writer of the format
// of that file copies them when it writes the document again, those of
// other formats leave them.
type Original struct {
	Format string // the format of the file, as the package that read it names it: "docx", "odt"
	Main   string // in OOXML, the name of the main part, which parts kept may point to
	Parts  []OriginalPart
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
}

// OriginalRel is a relationship of a part kept.
type OriginalRel struct {
	ID, Type string
	// Target is the name of the part it points to in the package, or, for
	// an external one, its URL.
	Target   string
	External bool
}
