package xlsx

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names xlsx in the parts a workbook keeps of its file.
const formatName = "xlsx"

const (
	relTable      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/table"
	relPivotTable = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable"
)

// The elements of the parts kells writes that a workbook read keeps as
// they are, in the order of the schema ([ECMA-376] Part 1, 18.2.27,
// 18.3.1.99 and 18.8.39), in which the writer puts them between its own.
// They hold no place that editing moves: kells moves no row nor column.
//
// Left out are those that hold what kells writes again or what depends on
// it: the views of each user, the fonts of phonetic readings, and the
// pages published on the web.
var (
	afterData = []string{"sheetCalcPr", "sheetProtection", "protectedRanges", "scenarios", "autoFilter", "sortState", "dataConsolidate"}
	// The merged cells, then:
	afterMerges = []string{"conditionalFormatting", "dataValidations"}
	// The hyperlinks, then:
	afterLinks = []string{"printOptions", "pageMargins", "pageSetup", "headerFooter", "rowBreaks", "colBreaks", "customProperties",
		"cellWatches", "ignoredErrors", "drawing", "legacyDrawing", "legacyDrawingHF", "picture", "oleObjects", "controls"}
	// The tables, then:
	afterTables = []string{"extLst"}

	keptOfBook = map[string]bool{"fileSharing": true, "workbookProtection": true, "functionGroups": true, "externalReferences": true,
		"pivotCaches": true, "extLst": true}

	keptOfSheet = func() map[string]bool {
		m := map[string]bool{"sheetFormatPr": true}
		for _, names := range [][]string{afterData, afterMerges, afterLinks, afterTables} {
			for _, n := range names {
				m[n] = true
			}
		}
		return m
	}()
)

// The keys of the fragments that are no element: the attributes of some.
const (
	sheetPrKey   = "sheetPr"    // its children but the color of the tab
	sheetPrAttrs = "sheetPr@"   // its attributes
	sheetViewKey = "sheetView@" // the attributes of the first view
	calcPrKey    = "calcPr@"
	stylesPrefix = "styles/"                // before those of styles.xml
	numFmtsKey   = stylesPrefix + "numFmts" // the custom number formats, see numFmtsFragment
)

// viewAttrs are the attributes of a view of a sheet kept: how it looks, not
// what it shows first.
var viewAttrs = map[string]bool{
	"windowProtection": true, "showFormulas": true, "showGridLines": true, "showRowColHeaders": true, "showZeros": true,
	"rightToLeft": true, "showRuler": true, "showOutlineSymbols": true, "defaultGridColor": true, "showWhiteSpace": true,
	"view": true, "colorId": true, "zoomScale": true, "zoomScaleNormal": true, "zoomScaleSheetLayoutView": true, "zoomScalePageLayoutView": true,
}

// calcAttrs are the attributes of calcPr kept: how formulas are computed.
var calcAttrs = map[string]bool{
	"calcMode": true, "refMode": true, "iterate": true, "iterateCount": true, "iterateDelta": true, "fullPrecision": true,
}

// rewrittenRel reports whether what a relationship of the workbook points
// to is written again, or goes with what is: the sheets, the styles, the
// shared strings, the order formulas are computed in, the metadata and the
// rich values of cells, the history of a workbook shared.
func rewrittenRel(relType string) bool {
	switch n := relType[strings.LastIndexByte(relType, '/')+1:]; n {
	case "worksheet", "chartsheet", "dialogsheet", "xlMacrosheet", "xlIntlMacrosheet", "styles", "sharedStrings", "calcChain", "sheetMetadata",
		"usernames", "revisionHeaders", "volatileDependencies", "richStyles", "FeaturePropertyBag", "vbaProject", "attachedToolbars", "wsSortMap":
		return true
	default:
		return strings.HasPrefix(n, "rd") || strings.HasPrefix(n, "richValue")
	}
}

// rewrittenType reports whether parts of contentType are written again, as
// the relationships of rewrittenRel tell.
func rewrittenType(contentType string) bool {
	if contentType == ContentType || contentType == typeStyles || contentType == typeSharedStrings || contentType == typeTable {
		return true
	}
	for _, s := range []string{"worksheet+xml", "chartsheet+xml", "dialogsheet+xml", "macrosheet+xml", "calcChain+xml", "sheetMetadata+xml"} {
		if strings.HasSuffix(contentType, s) {
			return true
		}
	}
	return false
}

// ownNamespaces are those the writer declares on the root of the parts
// it writes, by prefix.
var ownNamespaces = map[string]string{"": nsMain, "r": opc.NSRelationship}

// objectsRE finds what an mc:AlternateContent of a sheet holds.
var objectsRE = regexp.MustCompile(`<(?:[\w.-]+:)?(oleObjects|controls)\b`)

// keepAlternate keeps in f an mc:AlternateContent of a sheet, in the place
// of what it holds: objects or controls.
func keepAlternate(f *opc.Fragments, x *xmlx.Reader) error {
	b, ok, err := x.Raw()
	if m := objectsRE.FindSubmatch(b); ok && f.OK && m != nil {
		f.M[string(m[1])] = append(f.M[string(m[1])], b...)
	}
	return err
}

// printerSetup are the fragments whose references to relationships not
// kept go alone: the setup of pages does without the settings of the
// printer.
var printerSetup = map[string]bool{"pageSetup": true}

// keepSheet gives sh what it keeps of its part: the elements of f and the
// relationships of rels to the parts k keeps, but the hyperlinks and the
// tables.
func (r *reader) keepSheet(sh *model.Sheet, part string, rels []opc.Rel, f *opc.Fragments) {
	if r.keeper == nil || f == nil || !f.OK {
		return
	}
	kept := r.keeper.Add(part, rels, func(t string) bool {
		return t != opc.RelHyperlink && t != relTable && (t != relPivotTable || r.pivots)
	})
	f.Settle(kept, printerSetup)
	if len(f.M) <= 1 && len(kept) == 0 {
		return
	}
	sh.Original = &model.Original{Format: formatName, Main: part, Links: kept, Fragments: f.M}
}

// readNames reads a definedNames: each name, with the sheet it is local to
// among sheets, nil for one kells does not read, whose names go with it.
func (r *reader) readNames(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("definedName") {
			return nil
		}
		n := bookName{Name: model.Name{Name: attr(se, "name"), Comment: attr(se, "comment"), Hidden: on(attr(se, "hidden"))}, sheet: -1}
		if v := attr(se, "localSheetId"); v != "" {
			i, ok := parseInt(v)
			if !ok {
				return nil
			}
			n.sheet, n.local = i, true
		}
		t, err := x.Text()
		if n.Formula = formula.Unprefix(strings.TrimSpace(t)); err == nil && n.Name.Name != "" && n.Formula != "" {
			r.names = append(r.names, n)
		}
		return err
	})
}

// bookName is a name of the workbook, and the index of the sheet it is
// local to.
type bookName struct {
	model.Name
	sheet int
	local bool
}

// kept is what the writer copies of what a workbook read from an xlsx file
// keeps.
type kept struct {
	book    map[string][]byte // the elements of workbook.xml and styles.xml
	numFmts map[int]string
	parts   []opc.Part
	rels    []opc.Rel // of the workbook
	names   map[string]string
}

// keptOf returns what the writer copies of the workbook wb, whose sheets
// are sheets, besides parts, the parts it writes; nil for a workbook not
// read from an xlsx file. Parts that only sheets or tables removed pointed to
// are left out.
func keptOf(wb *model.Workbook, sheets []*model.Sheet, parts []opc.Part) *kept {
	o := wb.Original.Of(formatName)
	if o == nil {
		return nil
	}
	k := &kept{book: o.Fragments, numFmts: numFmtsOf(o.Fragments[numFmtsKey])}
	byName := make(map[string]*model.OriginalPart, len(o.Parts))
	for i := range o.Parts {
		byName[o.Parts[i].Name] = &o.Parts[i]
	}
	used := map[string]bool{}
	var queue []string
	use := func(name string) {
		if !used[name] {
			used[name] = true
			queue = append(queue, name)
		}
	}
	for _, l := range o.Links {
		use(l.Target)
	}
	useLinks := func(o *model.Original) {
		for _, l := range linksOf(o) {
			if l.ToPart() {
				use(l.Target)
			}
		}
	}
	for _, sh := range sheets {
		useLinks(sh.Original)
		for _, t := range sh.Tables {
			useLinks(t.Original)
		}
	}
	for len(queue) > 0 {
		p := byName[queue[0]]
		queue = queue[1:]
		if p == nil {
			continue
		}
		for _, r := range p.Links {
			if r.ToPart() && r.Target != o.Main {
				use(r.Target)
			}
		}
	}
	some := &model.Original{Format: o.Format, Main: o.Main, Links: o.Links}
	for _, p := range o.Parts {
		if used[p.Name] {
			some.Parts = append(some.Parts, p)
		}
	}
	k.parts, k.rels, k.names = opc.Kept(some, formatName, workbookName, parts)
	// The elements of the workbook name its relationships by their IDs.
	i := 0
	for _, p := range some.Parts {
		if l, ok := some.Link(p.Name); ok {
			k.rels[i].ID = l.ID
			i++
		}
	}
	return k
}

// linksOf returns the links that o, of a sheet or of a table, keeps, none when
// it was not read from an xlsx file.
func linksOf(o *model.Original) []model.OriginalLink {
	if o = o.Of(formatName); o == nil {
		return nil
	}
	return o.Links
}

// relsOf returns the relationships of the part called from for links, to parts
// that names gives the names of.
func relsOf(links []model.OriginalLink, from string, names map[string]string) []opc.Rel {
	rels := make([]opc.Rel, 0, len(links))
	for _, l := range links {
		rel := opc.Rel{ID: l.ID, Type: l.Kind, Target: l.Target, External: l.External}
		if l.ToPart() {
			rel.Target = opc.RelTarget(from, names[l.Target])
		}
		rels = append(rels, rel)
	}
	return rels
}

// fragment returns what o, of a sheet, of a table or of a column, keeps under
// key, "" for nothing.
func fragment(o *model.Original, key string) string {
	if o = o.Of(formatName); o == nil {
		return ""
	}
	return string(o.Fragments[key])
}

// numFmtsFragment returns the custom number formats of a file, by their
// ids, as the element numFmts of styles.xml writes them, the fragment that
// numFmtsOf reads back.
func numFmtsFragment(codes map[int]string) []byte {
	ids := make([]int, 0, len(codes))
	for id := range codes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	b := []byte("<numFmts>")
	for _, id := range ids {
		b = append(b, `<numFmt numFmtId="`+strconv.Itoa(id)+`" formatCode="`+xmlx.Escape(codes[id])+`"/>`...)
	}
	return append(b, "</numFmts>"...)
}

// numFmtsOf returns the number formats of fragment, by their ids, nil for
// none.
func numFmtsOf(fragment []byte) map[int]string {
	var v struct {
		NumFmts []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmt"`
	}
	if len(fragment) == 0 || xml.Unmarshal(fragment, &v) != nil {
		return nil
	}
	codes := make(map[int]string, len(v.NumFmts))
	for _, f := range v.NumFmts {
		codes[f.ID] = f.Code
	}
	return codes
}

// idPrefix returns the prefix of the IDs the writer gives its own
// relationships, which the IDs taken by those kept do not start with:
// "rId", or a longer one.
func idPrefix(taken func(yield func(string) bool)) string {
	prefix, free := "rId", false
	for !free {
		free = true
		for id := range taken {
			if strings.HasPrefix(id, prefix) {
				prefix, free = prefix+"K", false
				break
			}
		}
	}
	return prefix
}

// formulasRE finds the formulas of the elements and parts kept: those of
// conditional formats, data validations, sparklines and charts.
var formulasRE = regexp.MustCompile(`(<(?:[\w.-]+:)?(?:formula|formula1|formula2|f)(?:\s[^>]*)?>)([^<]*)(</)`)

// sourceRE finds the name of the source of a pivot table, a table or a name.
var sourceRE = regexp.MustCompile(`(<(?:[\w.-]+:)?worksheetSource\s(?:[^>]*\s)?name=")([^"]*)(")`)

// RenameTable gives the table called old its new name in what wb keeps of its
// file: as the source of pivot tables.
func RenameTable(wb *model.Workbook, old, name string) {
	o := wb.Original.Of(formatName)
	if o == nil {
		return
	}
	was := []byte(xmlx.Escape(escape(old, true)))
	for i := range o.Parts {
		p := &o.Parts[i]
		if !strings.HasSuffix(p.MediaType, "pivotCacheDefinition+xml") {
			continue
		}
		p.Data = sourceRE.ReplaceAllFunc(p.Data, func(m []byte) []byte {
			g := sourceRE.FindSubmatch(m)
			if !bytes.EqualFold(g[2], was) {
				return m
			}
			return []byte(string(g[1]) + xmlx.Escape(escape(name, true)) + string(g[3]))
		})
	}
}

// slicerRE finds what a slicer filters: the column of a table, by their IDs.
var slicerRE = regexp.MustCompile(`<(?:[\w.-]+:)?tableSlicerCache\s[^>]*>`)

// Sliced returns the places of the columns of t, a table of wb, that the slicers
// of its file filter, which the file needs.
func Sliced(wb *model.Workbook, t *model.SheetTable) []int {
	o, id := wb.Original.Of(formatName), fragment(t.Original, idKey)
	if o == nil || id == "" {
		return nil
	}
	var columns []int
	for _, p := range o.Parts {
		if !strings.HasSuffix(p.MediaType, "slicerCache+xml") {
			continue
		}
		for _, m := range slicerRE.FindAllString(string(p.Data), -1) {
			if !strings.Contains(m, ` tableId="`+id+`"`) {
				continue
			}
			for i, c := range t.Columns {
				if strings.Contains(m, ` column="`+fragment(c.Original, idKey)+`"`) {
					columns = append(columns, i)
				}
			}
		}
	}
	return columns
}

// RemoveSheet takes the sheet sh out of the formulas of what wb keeps of
// its file, which Excel checks as those of cells.
func RemoveSheet(wb *model.Workbook, sh *model.Sheet) {
	if wb.Original.Of(formatName) == nil {
		return
	}
	edit := func(data []byte) []byte {
		if !bytes.Contains(data, []byte("!")) {
			return data
		}
		return formulasRE.ReplaceAllFunc(data, func(m []byte) []byte {
			g := formulasRE.FindSubmatch(m)
			var text string
			if xml.Unmarshal(append(append([]byte("<t>"), g[2]...), "</t>"...), &text) != nil {
				return m
			}
			removed := formula.RemoveSheet(text, sh.Name)
			if removed == text {
				return m
			}
			return []byte(string(g[1]) + xmlx.Escape(removed) + string(g[3]))
		})
	}
	for _, s := range wb.Sheets {
		if s.Original != nil {
			for key, data := range s.Original.Fragments {
				s.Original.Fragments[key] = edit(data)
			}
		}
	}
	for i := range wb.Original.Parts {
		p := &wb.Original.Parts[i]
		if strings.HasSuffix(p.MediaType, "+xml") {
			p.Data = edit(p.Data)
		}
	}
}
