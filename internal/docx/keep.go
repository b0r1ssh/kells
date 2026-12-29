package docx

import (
	"encoding/xml"
	"slices"

	"github.com/b0r1ssh/kells/internal/dml"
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
	relGlossary    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/glossaryDocument"
)

func kept(relType string) bool {
	switch relType {
	case opc.RelTheme, relFontTable, relWebSettings, opc.RelCustomXML, relGlossary:
		return true
	}
	return false
}

// keep returns the parts of zr, whose main part is main of relationships
// rels, that the writer copies, with fragments, the elements kept of the
// parts it writes again; and with the theme colorMap, the map of its colors.
func keep(zr *zipx.Reader, main string, rels []opc.Rel, fragments map[string][]byte, colorMap dml.ColorMap) *model.Original {
	o := opc.Keep(zr, formatName, main, rels, kept, nil)
	if o != nil {
		for i, part := range o.Parts {
			if link, ok := o.Link(part.Name); ok && link.Kind == opc.RelTheme {
				o.Parts[i].Props = colorMap
			}
		}
	}
	if len(fragments) > 0 {
		if o == nil {
			o = &model.Original{Format: formatName, Main: main}
		}
		o.Fragments = fragments
	}
	return o
}

// The keys of the fragments of the parts the writer writes again start
// with the name of their part. Those of the elements of other namespaces
// than the schema of their part, which come after its own, are othersKey.
const (
	settingsPrefix = "settings/"
	stylesPrefix   = "styles/"
	othersKey      = "others"
)

// ownNamespaces are those the writer declares on the root of the parts
// it writes, by prefix.
var ownNamespaces = map[string]string{"w": nsW}

const (
	nsMath          = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	nsSchemaLibrary = "http://schemas.openxmlformats.org/schemaLibrary/2006/main"
)

// settingsOrder is the order of the children of w:settings ([ECMA-376]
// Part 1, 17.15.1.78), in which the writer puts the settings kept between
// its own; with w:uiCompat97To2003, of its first edition, after m:mathPr,
// where Word 2007 writes it.
var settingsOrder = []string{"writeProtection", "view", "zoom", "removePersonalInformation", "removeDateAndTime",
	"doNotDisplayPageBoundaries", "displayBackgroundShape", "printPostScriptOverText", "printFractionalCharacterWidth",
	"printFormsData", "embedTrueTypeFonts", "embedSystemFonts", "saveSubsetFonts", "saveFormsData", "mirrorMargins",
	"alignBordersAndEdges", "bordersDoNotSurroundHeader", "bordersDoNotSurroundFooter", "gutterAtTop", "hideSpellingErrors",
	"hideGrammaticalErrors", "activeWritingStyle", "proofState", "formsDesign", "attachedTemplate", "linkStyles",
	"stylePaneFormatFilter", "stylePaneSortMethod", "documentType", "mailMerge", "revisionView", "trackRevisions",
	"doNotTrackMoves", "doNotTrackFormatting", "documentProtection", "autoFormatOverride", "styleLockTheme",
	"styleLockQFSet", "defaultTabStop", "autoHyphenation", "consecutiveHyphenLimit", "hyphenationZone",
	"doNotHyphenateCaps", "showEnvelope", "summaryLength", "clickAndTypeStyle", "defaultTableStyle", "evenAndOddHeaders",
	"bookFoldRevPrinting", "bookFoldPrinting", "bookFoldPrintingSheets", "drawingGridHorizontalSpacing",
	"drawingGridVerticalSpacing", "displayHorizontalDrawingGridEvery", "displayVerticalDrawingGridEvery",
	"doNotUseMarginsForDrawingGridOrigin", "drawingGridHorizontalOrigin", "drawingGridVerticalOrigin",
	"doNotShadeFormData", "noPunctuationKerning", "characterSpacingControl", "printTwoOnOne", "strictFirstAndLastChars",
	"noLineBreaksAfter", "noLineBreaksBefore", "savePreviewPicture", "doNotValidateAgainstSchema", "saveInvalidXml",
	"ignoreMixedContent", "alwaysShowPlaceholderText", "doNotDemarcateInvalidXml", "saveXmlDataOnly",
	"useXSLTWhenSaving", "saveThroughXslt", "showXMLTags", "alwaysMergeEmptyNamespace", "updateFields",
	"hdrShapeDefaults", "footnotePr", "endnotePr", "compat", "docVars", "rsids", "mathPr", "uiCompat97To2003", "attachedSchema",
	"themeFontLang", "clrSchemeMapping", "doNotIncludeSubdocsInStats", "doNotAutoCompressPictures", "forceUpgrade",
	"captions", "readModeInkLockDown", "smartTagType", "schemaLibrary", "shapeDefaults", "doNotEmbedSmartTags",
	"decimalSymbol", "listSeparator"}

// The settings that name a style, that of the text typed where one clicks twice
// and that of new tables, whose fragment is the name of the style: the writer
// gives styles other IDs.
const (
	newTextStyle  = "clickAndTypeStyle"
	newTableStyle = "defaultTableStyle"
)

// settingsLeftOut are the settings a document read leaves out, but for
// those it holds: the properties of the notes, which point to notes the
// writer does not write, and the state of the proofing of the text, which
// it writes again.
var settingsLeftOut = map[string]bool{"footnotePr": true, "endnotePr": true, "proofState": true}

// settingKey returns the key a document keeps the setting of name under,
// "" for one it leaves out: a setting of the schema it leaves out or does
// not know the place of, or an element of no namespace.
func settingKey(name xml.Name) string {
	switch {
	case name.Space == nsW:
		if slices.Contains(settingsOrder, name.Local) && !settingsLeftOut[name.Local] {
			return name.Local
		}
		return ""
	case name == xml.Name{Space: nsMath, Local: "mathPr"}, name == xml.Name{Space: nsSchemaLibrary, Local: "schemaLibrary"}:
		return name.Local
	case name.Space != "":
		return othersKey
	}
	return ""
}

// addFragments adds to m the fragments of f, the elements kept of a part,
// their keys after prefix, when it keeps one.
func addFragments(m map[string][]byte, f *opc.Fragments, prefix string) {
	if f == nil || len(f.M) <= 1 { // the declarations alone
		return
	}
	for key, data := range f.M {
		m[prefix+key] = data
	}
}

// fragmentsOf returns the fragments d keeps of the parts the writer writes
// again, nil for none.
func fragmentsOf(d *model.Document) map[string][]byte {
	if o := d.Original.Of(formatName); o != nil {
		return o.Fragments
	}
	return nil
}
