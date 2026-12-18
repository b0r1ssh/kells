package docx

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// formatName names docx in the parts a document keeps of its file.
const formatName = "docx"

// The relationships of the main part to the parts a document read keeps,
// which kells does not model and nothing in the text points to, and which
// the writer copies: the theme, the fonts and the web settings Word
// writes, the custom XML of data bindings, and the building blocks.
const (
	relFontTable   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/fontTable"
	relWebSettings = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/webSettings"
	relCustomXML   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml"
	relGlossary    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/glossaryDocument"
)

func kept(relType string) bool {
	switch relType {
	case relTheme, relFontTable, relWebSettings, relCustomXML, relGlossary:
		return true
	}
	return false
}

// keep returns the parts of zr, whose main part is main of relationships
// rels, that the writer copies.
func keep(zr *zipx.Reader, main string, rels []opc.Rel) *model.Original {
	return opc.Keep(zr, formatName, main, rels, kept, nil)
}
