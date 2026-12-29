package xlsx

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const typeTable = "application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"

// tablePart is a table of a sheet, for its part.
type tablePart struct {
	*formula.SheetTable
	name  string // of the part
	id    int
	style string         // the name the file gives its style
	known *formula.Known // what its formulas may refer to
	// date1904 is that of the workbook.
	date1904 bool
}

func tableName(n int) string { return "xl/tables/table" + strconv.Itoa(n) + ".xml" }

// tablePartsOf returns the tables of sheets, sheet by sheet, whose styles are
// those of styles and whose formulas may refer to what known has. Those read keep
// their IDs, which the slicers of the file give.
func tablePartsOf(sheets []*model.Sheet, styles *styleTable, known *formula.Known, date1904 bool) [][]*tablePart {
	tables := make([][]*tablePart, len(sheets))
	var all []*tablePart
	var olds []string
	for i, sh := range sheets {
		for _, t := range sh.Tables {
			p := &tablePart{SheetTable: formula.TableOf(sh, t), name: tableName(len(all) + 1),
				style: styles.nameOf(t.Style), known: known, date1904: date1904}
			all, olds = append(all, p), append(olds, fragment(t.Original, idKey))
			tables[i] = append(tables[i], p)
		}
	}
	for i, id := range idsOf(olds) {
		all[i].id = id
	}
	return tables
}

// idsOf returns an ID for each of olds, those of a file, "" for none: itself, or
// for the second of two alike the first number from 1 that none has.
func idsOf(olds []string) []int {
	ids, taken := make([]int, len(olds)), make(map[int]bool, len(olds))
	for i, old := range olds {
		if id, ok := parseInt(old); ok && id > 0 && !taken[id] {
			ids[i], taken[id] = id, true
		}
	}
	next := 1
	for i := range ids {
		if ids[i] > 0 {
			continue
		}
		for taken[next] {
			next++
		}
		ids[i], taken[next] = next, true
	}
	return ids
}

// parts returns the part of the table, and that of its relationships, which
// names gives the parts they are to the names of.
func (t *tablePart) parts(names map[string]string) []opc.Part {
	parts := []opc.Part{{Name: t.name, ContentType: typeTable, Write: opc.XML(t.write)}}
	if o := t.Original.Of(formatName); o != nil && len(o.Links) > 0 {
		parts = append(parts, opc.RelsPart(t.name, relsOf(o.Links, t.name, names)))
	}
	return parts
}

// refRE finds the cells of an autoFilter.
var refRE = regexp.MustCompile(`\sref="([^"]*)"`)

// filtersTable reports whether filter, the autoFilter of sh, filters cells of one
// of its tables, which have their own: Excel repairs a file that has both.
func filtersTable(sh *model.Sheet, filter string) bool {
	m := refRE.FindStringSubmatch(filter)
	if m == nil {
		return false
	}
	at, ok := parseRange(m[1])
	return ok && slices.ContainsFunc(sh.Tables, func(t *model.SheetTable) bool { return t.Range.Overlaps(at) })
}

// write writes the table, with what it keeps of its part.
func (t *tablePart) write(x *xmlx.Writer) {
	kept := func(key string) string { return fragment(t.Original, key) }
	x.Start("table")
	x.Attr("xmlns", nsMain)
	x.RawAttrs(kept(opc.NamespacesKey))
	x.AttrInt("id", int64(t.id))
	x.Attr("name", escape(cmp.Or(kept(nameKey), t.Name), true))
	x.Attr("displayName", escape(t.Name, true))
	ref := rangeRef(t.Range)
	x.Attr("ref", ref)
	x.RawAttrs(kept(tableAttrs))
	if insert := kept(insertAttrs); insert != "" && !t.hasData() {
		x.RawAttrs(insert)
	}
	if !t.Look.HeaderRow {
		x.Attr("headerRowCount", "0")
	}
	switch {
	case t.Look.TotalRow:
		x.Attr("totalsRowCount", "1")
	case t.Original.Of(formatName) == nil:
		x.Attr("totalsRowShown", "0")
	default:
		x.RawAttrs(kept(shownAttr))
	}
	if t.Look.HeaderRow {
		t.writeFilter(x, kept("autoFilter"))
	}
	if ref == kept(refKey) {
		x.Raw(kept("sortState"))
	}
	x.Start("tableColumns")
	x.AttrInt("count", int64(len(t.Columns)))
	olds := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		olds[i] = fragment(c.Original, idKey)
	}
	for i, id := range idsOf(olds) {
		t.writeColumn(x, i, id)
	}
	x.End()
	x.Start("tableStyleInfo")
	if t.style != "" {
		x.Attr("name", escape(t.style, true))
	}
	for _, a := range []struct {
		name string
		on   bool
	}{{"showFirstColumn", t.Look.FirstColumn}, {"showLastColumn", t.Look.LastColumn},
		{"showRowStripes", t.Look.BandedRows}, {"showColumnStripes", t.Look.BandedColumns}} {
		x.Attr(a.name, strconv.Itoa(count(a.on)))
	}
	x.End()
	x.Raw(kept("extLst"))
	x.End()
}

func count(on bool) int {
	if on {
		return 1
	}
	return 0
}

// hasData reports whether a cell of the rows of data of the table has a value.
func (t *tablePart) hasData() bool {
	has := false
	t.Sheet.EachCell(t.Data(), func(_ int, c *model.Cell) { has = has || c.Type != model.NoValue })
	return has
}

// writeFilter writes the autoFilter of the table, of all its cells but those of
// its total row: old, that of its file, as long as it is of the same columns, or
// buttons alone.
func (t *tablePart) writeFilter(x *xmlx.Writer, old string) {
	at := t.Range
	if t.Look.TotalRow {
		at.Bottom--
	}
	if m := refRE.FindStringSubmatch(old); m != nil && t.Filter == showsButtons(old, len(t.Columns)) {
		if was, ok := parseRange(m[1]); ok && was.Top == at.Top && was.Left == at.Left && was.Right == at.Right {
			x.Raw(strings.Replace(old, m[0], ` ref="`+rangeRef(at)+`"`, 1))
			return
		}
	}
	if t.Filter {
		x.Start("autoFilter")
		x.Attr("ref", rangeRef(at))
		x.End()
	}
}

// totalFunctions are the functions Excel offers for the cells of a total row, by
// the number SUBTOTAL has them compute by, over the rows that show.
var totalFunctions = map[int]string{
	101: "average", 102: "countNums", 103: "count", 104: "max", 105: "min", 107: "stdDev", 109: "sum", 110: "var",
}

// customTotal is the function of a total that is none of these.
const customTotal = "custom"

// total returns what the cell of column i in the total row of the table computes,
// "" twice for a text or none: one of the functions Excel offers, or customTotal,
// and its formula. Excel repairs a table, which loses this row, when a cell of it
// is not what its column says, or a value but a text: these functions are over the
// name of the column, and a number, a date or a boolean is a formula, which
// formula.SettleTables makes a value again.
func (t *tablePart) total(i int) (function, f string) {
	row, col := t.Range.Bottom, t.Range.Left+i
	c := t.Sheet.Cell(row, col)
	switch {
	case c == nil || c.Type == model.NoValue || c.Type == model.TextCell:
		return "", ""
	case c.Type != model.FormulaCell:
		return customTotal, constant(c, t.date1904)
	}
	if n := t.Subtotal(c.Text, i); totalFunctions[n] != "" {
		if _, array := t.Sheet.ArrayAt(row, col); !array {
			name := t.Names[i]
			return totalFunctions[n], "SUBTOTAL(" + strconv.Itoa(n) + "," + formula.TableRef{Table: t.Name, First: name, Last: name}.String() + ")"
		}
	}
	return customTotal, c.Text
}

// totalsOf returns the formulas of the total rows of tables, by row and column.
func totalsOf(tables []*tablePart) map[int]map[int]string {
	totals := map[int]map[int]string{}
	for _, t := range tables {
		if !t.Look.TotalRow {
			continue
		}
		row := t.Range.Bottom
		for i := range t.Columns {
			if _, f := t.total(i); f != "" {
				if totals[row] == nil {
					totals[row] = map[int]string{}
				}
				totals[row][t.Range.Left+i] = f
			}
		}
	}
	return totals
}

// writeColumn writes the column i of the table, of ID id: its name, its formula,
// and what the total row shows, or showed when it did.
func (t *tablePart) writeColumn(x *xmlx.Writer, i, id int) {
	c := &t.Columns[i]
	kept := func(key string) string { return fragment(c.Original, key) }
	x.Start("tableColumn")
	x.AttrInt("id", int64(id))
	x.Attr("name", escape(t.Names[i], true))
	x.RawAttrs(kept(columnAttrs))
	total := ""
	if t.Look.TotalRow {
		var function string
		function, total = t.total(i)
		switch cell := t.Sheet.Cell(t.Range.Bottom, t.Range.Left+i); {
		case function != "":
			x.Attr("totalsRowFunction", function)
		case cell != nil && cell.Text != "":
			x.Attr("totalsRowLabel", escape(cell.Text, true))
		}
		if function != customTotal {
			total = ""
		}
	} else if total = kept(totalFormula); total == "" || t.known.States(total) {
		x.RawAttrs(kept(totalAttrs))
	} else {
		total = ""
	}
	if f := t.known.Tables.Written(c.Formula, t.SheetTable.SheetTable); f != "" && t.known.States(f) {
		x.Start("calculatedColumnFormula")
		x.RawAttrs(kept(formulaAttrs))
		x.Text(formula.Prefix(f))
		x.End()
	}
	if total != "" {
		x.Start("totalsRowFormula")
		if _, array := t.Sheet.ArrayAt(t.Range.Bottom, t.Range.Left+i); array && t.Look.TotalRow {
			x.Attr("array", "1")
		}
		x.Text(formula.Prefix(total))
		x.End()
	}
	x.Raw(kept("xmlColumnPr"))
	x.Raw(kept("extLst"))
	x.End()
}
