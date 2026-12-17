package kells

import (
	"path/filepath"
	"strconv"
	"strings"
)

// Format is a file format of LibreOffice or Microsoft Office.
type Format int

// The formats: for each kind of file, that of LibreOffice, that of
// Microsoft Office, then the legacy binary format, which kells reads but
// does not write.
const (
	Odt  Format = iota + 1 // LibreOffice Writer document
	Docx                   // Word document
	Doc                    // Word 97-2003 document, read only
	Odp                    // LibreOffice Impress presentation
	Pptx                   // PowerPoint presentation
	Ppt                    // PowerPoint 97-2003 presentation, read only
	Ods                    // LibreOffice Calc spreadsheet
	Xlsx                   // Excel workbook
	Xls                    // Excel 97-2003 workbook, read only
)

// kind is the kind of file a format holds.
type kind int

const (
	document kind = iota + 1
	presentation
	workbook
)

func (k kind) String() string {
	switch k {
	case document:
		return "document"
	case presentation:
		return "presentation"
	}
	return "workbook"
}

var formats = [...]struct {
	name     string
	kind     kind
	readOnly bool
	mime     string
}{
	Odt:  {"odt", document, false, "application/vnd.oasis.opendocument.text"},
	Docx: {"docx", document, false, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	Doc:  {"doc", document, true, "application/msword"},
	Odp:  {"odp", presentation, false, "application/vnd.oasis.opendocument.presentation"},
	Pptx: {"pptx", presentation, false, "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	Ppt:  {"ppt", presentation, true, "application/vnd.ms-powerpoint"},
	Ods:  {"ods", workbook, false, "application/vnd.oasis.opendocument.spreadsheet"},
	Xlsx: {"xlsx", workbook, false, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	Xls:  {"xls", workbook, true, "application/vnd.ms-excel"},
}

// FormatOf returns the format that the extension of path stands for,
// whatever its case, and 0 when there is none.
func FormatOf(path string) Format {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	for f := Odt; f <= Xls; f++ {
		if formats[f].name == ext {
			return f
		}
	}
	return 0
}

func (f Format) valid() bool { return f >= Odt && f <= Xls }

func (f Format) kind() kind {
	if !f.valid() {
		return 0
	}
	return formats[f].kind
}

// String returns the name of the format, its extension without the dot:
// "docx".
func (f Format) String() string {
	if !f.valid() {
		return "Format(" + strconv.Itoa(int(f)) + ")"
	}
	return formats[f].name
}

// Extension returns the extension of the format, with its dot: ".docx".
func (f Format) Extension() string {
	if !f.valid() {
		return ""
	}
	return "." + formats[f].name
}

// MediaType returns the MIME type of the format.
func (f Format) MediaType() string {
	if !f.valid() {
		return ""
	}
	return formats[f].mime
}

// IsDocument reports whether the format holds a text document: Odt, Docx
// or Doc.
func (f Format) IsDocument() bool { return f.kind() == document }

// IsPresentation reports whether the format holds a presentation: Odp,
// Pptx or Ppt.
func (f Format) IsPresentation() bool { return f.kind() == presentation }

// IsWorkbook reports whether the format holds a spreadsheet: Ods, Xlsx or
// Xls.
func (f Format) IsWorkbook() bool { return f.kind() == workbook }

// IsWritable reports whether kells writes the format. The legacy binary
// formats, Doc, Ppt and Xls, are read only.
func (f Format) IsWritable() bool { return f.valid() && !formats[f].readOnly }

// isODF reports whether f is a format of LibreOffice.
func isODF(f Format) bool { return f == Odt || f == Odp || f == Ods }
