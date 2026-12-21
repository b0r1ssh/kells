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
	keptOfStyles = []string{"dxfs", "tableStyles", "colors", "extLst"}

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

// The keys of the fragments that are no element: the attributes of some,
// and the namespaces of the roots.
const (
	namespacesKey = "xmlns"
	sheetPrKey    = "sheetPr"    // its children but the color of the tab
	sheetPrAttrs  = "sheetPr@"   // its attributes
	sheetViewKey  = "sheetView@" // the attributes of the first view
	calcPrKey     = "calcPr@"
	stylesPrefix  = "styles/"                // before those of styles.xml
	numFmtsKey    = stylesPrefix + "numFmts" // the custom number formats, see numFmtsFragment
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
	if contentType == ContentType || contentType == typeStyles || contentType == typeSharedStrings {
		return true
	}
	for _, s := range []string{"worksheet+xml", "chartsheet+xml", "dialogsheet+xml", "macrosheet+xml", "calcChain+xml", "sheetMetadata+xml"} {
		if strings.HasSuffix(contentType, s) {
			return true
		}
	}
	return false
}

// fragments gathers the elements of a part kept as they are, by name,
// those of a name one after the other.
type fragments struct {
	m  map[string][]byte
	ns xmlx.Namespaces
	ok bool // false for a part whose namespaces the writer cannot declare
}

func newFragments(root xml.StartElement) *fragments {
	f := &fragments{m: map[string][]byte{}, ns: xmlx.NamespacesOf(root)}
	u := f.ns.URL("r")
	f.ok = (u == "" || u == opc.NSRelationship) && (f.ns.URL("") == "" || f.ns.URL("") == nsMain)
	if f.ok {
		var b bytes.Buffer
		x := xmlx.NewWriter(&b)
		x.Start("n")
		f.ns.Write(x, "r")
		x.End()
		if x.Flush() == nil {
			f.m[namespacesKey] = bytes.TrimSuffix(bytes.TrimPrefix(b.Bytes(), []byte("<n")), []byte("/>"))
		}
	}
	return f
}

// raw keeps the element whose start x read last under key.
func (f *fragments) raw(x *xmlx.Reader, key string) error {
	b, ok, err := x.Raw()
	if ok && f.ok {
		f.m[key] = append(f.m[key], b...)
	}
	return err
}

// attrs keeps the attributes of se, of no namespace, that names has, all
// when it is nil, under key.
func (f *fragments) attrs(se xml.StartElement, key string, names map[string]bool) {
	for _, a := range se.Attr {
		if a.Name.Space == "" && a.Name.Local != "xmlns" && (names == nil || names[a.Name.Local]) && f.ok {
			f.m[key] = append(f.m[key], " "+a.Name.Local+`="`+xmlx.Escape(a.Value)+`"`...)
		}
	}
}

// objectsRE finds what an mc:AlternateContent of a sheet holds.
var objectsRE = regexp.MustCompile(`<(?:[\w.-]+:)?(oleObjects|controls)\b`)

// alternate keeps an mc:AlternateContent of a sheet, in the place of what
// it holds: objects or controls.
func (f *fragments) alternate(x *xmlx.Reader) error {
	b, ok, err := x.Raw()
	if m := objectsRE.FindSubmatch(b); ok && f.ok && m != nil {
		f.m[string(m[1])] = append(f.m[string(m[1])], b...)
	}
	return err
}

// relRE finds the references of an element kept to relationships, of any
// prefix of their namespace: r:id, r:embed.
var relRE = regexp.MustCompile(`\s[\w.-]+:(?:id|embed|link|pict)\s*=\s*["']([^"'{}]*)["']`)

// settle leaves out the elements that refer to a relationship not among
// rels: Excel repairs a file with one. The setup of pages does without the
// settings of the printer.
func (f *fragments) settle(rels []model.OriginalLink) {
	ids := map[string]bool{}
	for _, r := range rels {
		ids[r.ID] = true
	}
	for key, data := range f.m {
		if strings.HasSuffix(key, "@") || key == namespacesKey {
			continue
		}
		f.m[key] = data
		for _, m := range relRE.FindAllSubmatch(data, -1) {
			if ids[string(m[1])] {
				continue
			}
			if key != "pageSetup" {
				delete(f.m, key)
				break
			}
			f.m[key] = bytes.Replace(f.m[key], m[0], nil, 1)
		}
	}
}

// keepSheet gives sh what it keeps of its part: the elements of f and the
// relationships of rels to the parts k keeps, but the hyperlinks.
func (r *reader) keepSheet(sh *model.Sheet, part string, rels []opc.Rel, f *fragments) {
	if r.keeper == nil || f == nil || !f.ok {
		return
	}
	kept := r.keeper.Add(part, rels, func(t string) bool { return t != opc.RelHyperlink && (t != relPivotTable || r.pivots) })
	f.settle(kept)
	if len(f.m) <= 1 && len(kept) == 0 {
		return
	}
	sh.Original = &model.Original{Format: formatName, Main: part, Links: kept, Fragments: f.m}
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
	tables  map[string]bool // the tables written, by the name of their part
	// lost is set when a table is left out, whose formulas then go.
	lost bool
}

// keptOf returns what the writer copies of the workbook wb, whose sheets
// are sheets, besides parts, the parts it writes; nil for a workbook not
// read from an xlsx file. Parts that only sheets removed pointed to are
// left out, and tables whose header the cells no longer match.
func keptOf(wb *model.Workbook, sheets []*model.Sheet, parts []opc.Part) *kept {
	o := wb.Original.Of(formatName)
	if o == nil {
		return nil
	}
	k := &kept{book: o.Fragments, numFmts: numFmtsOf(o.Fragments[numFmtsKey]), tables: map[string]bool{}}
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
	for _, sh := range sheets {
		for _, rel := range sheetRels(sh) {
			if rel.Kind == relTable && rel.ToPart() {
				if p := byName[rel.Target]; p == nil || !tableMatches(sh, p.Data) {
					k.lost = true
					continue
				}
				k.tables[rel.Target] = true
			}
			if rel.ToPart() {
				use(rel.Target)
			}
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
		if !used[p.Name] {
			continue
		}
		if k.tables[p.Name] {
			p.Data = cellStylesRE.ReplaceAll(p.Data, nil)
		}
		some.Parts = append(some.Parts, p)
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

// cellStylesRE finds the named cell styles a table gives its new cells,
// which kells does not write.
var cellStylesRE = regexp.MustCompile(`\s(?:headerRowCellStyle|dataCellStyle|totalsRowCellStyle)="[^"]*"`)

// sheetRels returns the relationships sh keeps, none when it was not read
// from an xlsx file.
func sheetRels(sh *model.Sheet) []model.OriginalLink {
	if o := sh.Original.Of(formatName); o != nil {
		return o.Links
	}
	return nil
}

// fragment returns the element name that sh keeps, nil for none.
func fragment(sh *model.Sheet, name string) string {
	if o := sh.Original.Of(formatName); o != nil {
		return string(o.Fragments[name])
	}
	return ""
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

// tableMatches reports whether the header of the table data describes, a
// table part, shows the names of its columns in sh: Excel repairs a file
// where it does not.
func tableMatches(sh *model.Sheet, data []byte) bool {
	x := xmlx.NewReader(bytes.NewReader(data))
	root, err := x.Root()
	if err != nil {
		return false
	}
	at, ok := parseRange(attr(root, "ref"))
	if !ok {
		return false
	}
	if attr(root, "headerRowCount") == "0" {
		return true
	}
	col, same := at.Left, true
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != name("tableColumns") {
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != name("tableColumn") {
				return nil
			}
			v, _ := xmlx.Attr(se, "", "name")
			c := sh.Cell(at.Top, col)
			same = same && c != nil && c.Type == model.TextCell && headerText(c.Text) == headerText(unescapeName(v))
			col++
			return nil
		})
	})
	return err == nil && same && col == at.Right+1
}

func headerText(s string) string { return strings.Join(strings.Fields(s), " ") }

// escapeRE finds the characters that names of columns hold as _x000a_.
var escapeRE = regexp.MustCompile(`_x([0-9A-Fa-f]{4})_`)

func unescapeName(s string) string {
	return escapeRE.ReplaceAllStringFunc(s, func(m string) string {
		n, _ := strconv.ParseUint(m[2:6], 16, 32) // four hexadecimal digits
		return string(rune(n))
	})
}

// formulasRE finds the formulas of the elements and parts kept: those of
// conditional formats, data validations, sparklines, tables and charts.
var formulasRE = regexp.MustCompile(`(<(?:[\w.-]+:)?(?:formula|formula1|formula2|calculatedColumnFormula|totalsRowFormula|f)(?:\s[^>]*)?>)([^<]*)(</)`)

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
