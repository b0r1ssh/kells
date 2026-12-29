package xlsx

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// partsOf returns the parts of the file wb is written in, by name.
func partsOf(t *testing.T, wb *model.Workbook) map[string]string {
	t.Helper()

	var b bytes.Buffer
	if err := (Codec{}).Write(&b, wb, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.Files() {
		data, err := zr.ReadFile(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(data)
	}
	return parts
}

// bookOf returns the workbook of the file of parts.
func bookOf(t *testing.T, parts map[string]string) *model.Workbook {
	t.Helper()

	var b bytes.Buffer
	w := zipx.NewWriter(&b)
	for name, data := range parts {
		if err := w.Stored(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

// change replaces, in the part called name, each old by the new after it.
func change(t *testing.T, parts map[string]string, name string, oldnew ...string) {
	t.Helper()
	for i := 0; i < len(oldnew); i += 2 {
		if strings.Count(parts[name], oldnew[i]) != 1 {
			t.Fatalf("%s does not hold %q once:\n%s", name, oldnew[i], parts[name])
		}
		parts[name] = strings.Replace(parts[name], oldnew[i], oldnew[i+1], 1)
	}
}

// holds checks that the part called name holds each of wants, in order.
func holds(t *testing.T, parts map[string]string, name string, wants ...string) {
	t.Helper()
	rest := parts[name]
	for _, w := range wants {
		var ok bool
		if _, rest, ok = strings.Cut(rest, w); !ok {
			t.Errorf("%s lacks, or has out of order,\n%s\nin\n%s", name, w, parts[name])
			return
		}
	}
}

const tablePartName = "xl/tables/table1.xml"

// A table keeps what its part says that the model has not, as long as it holds.
func TestKeptOfTable(t *testing.T) {
	t.Parallel()

	const (
		order  = `<sortState ref="B22:C24"><sortCondition ref="B22:B24"/></sortState>`
		column = `<xmlColumnPr mapId="1" xpath="/a/b" xmlDataType="string"/><extLst><ext uri="{0}"/></extLst>`
		ext    = `<extLst><ext uri="{1}"/></extLst>`
	)
	parts := partsOf(t, seedWorkbook())
	change(t, parts, tablePartName,
		` name="Sales"`, ` name="Sales_1"`,
		` ref="B21:C25" totalsRowCount="1">`, ` ref="B21:C25" insertRow="1" insertRowShift="1" totalsRowShown="1">`,
		`<autoFilter ref="B21:C24"/>`, `<autoFilter ref="B21:C25"/>`+order,
		`<tableColumn id="1" name="Item"/>`, `<tableColumn id="1" name="Item" totalsRowLabel="Total">`+column+`</tableColumn><other/>`,
		` totalsRowFunction="sum">`, ` totalsRowFunction="custom"><totalsRowFormula>SUM(Sales[Item])/2</totalsRowFormula>`,
		`</table>`, ext+`</table>`)
	wb := bookOf(t, parts)
	sh := wb.Sheets[0]
	table := sh.Tables[0]
	if table.Name != "Sales" || table.Look.TotalRow || len(table.Columns) != 2 {
		t.Fatalf("the table read is %+v", table)
	}

	// It has no data but its total row, which is a row of data now: gone, the
	// table is as Excel makes it for the first of its rows to be typed.
	sh.SetCell(24, model.Cell{Col: 2})
	got := partsOf(t, wb)
	const total = ` totalsRowFunction="custom"><calculatedColumnFormula>Sales[[#This Row],[Item]]*2</calculatedColumnFormula><totalsRowFormula>SUM(Sales[Item])/2</totalsRowFormula>`
	holds(t, got, tablePartName, ` name="Sales_1" displayName="Sales" ref="B21:C25" insertRow="1" insertRowShift="1" totalsRowShown="1"><autoFilter ref="B21:C25"/>`+order,
		`<tableColumn id="1" name="Item" totalsRowLabel="Total">`+column+`</tableColumn>`, total, ext+`</table>`)

	// With a value, it has no such row; the order is that of the cells it had, and
	// a total of a table the workbook has no more is none.
	sh.SetCell(22, model.Cell{Col: 1, Type: model.NumberCell, Number: 1})
	table.Range.Bottom++
	table.Columns[1].Original.Fragments[totalFormula] = []byte("SUM(Lost[Item])")
	got = partsOf(t, wb)
	holds(t, got, tablePartName, ` ref="B21:C26" totalsRowShown="1"><autoFilter ref="B21:C26"/><tableColumns count="2">`, `<tableColumn id="2" name="Column1"><calculatedColumnFormula>`)

	// Without header row, no filter.
	table.Look.HeaderRow = false
	holds(t, partsOf(t, wb), tablePartName, ` ref="B21:C26" headerRowCount="0" totalsRowShown="1"><tableColumns count="2">`)
}

// The tables whose part is missing or no table are none, and so are the other
// relationships of the same IDs.
func TestTablesOfNoPart(t *testing.T) {
	t.Parallel()

	for name, edit := range map[string]func(parts map[string]string){
		"no part":       func(parts map[string]string) { delete(parts, tablePartName) },
		"damaged":       func(parts map[string]string) { parts[tablePartName] = "<table" },
		"no cells":      func(parts map[string]string) { change(t, parts, tablePartName, ` ref="B21:C25"`, ` ref="B21:"`) },
		"damaged links": func(parts map[string]string) { parts["xl/tables/_rels/table1.xml.rels"] = "<Relationships" },
		"another link": func(parts map[string]string) {
			change(t, parts, "xl/worksheets/_rels/sheet1.xml.rels", "relationships/table", "relationships/other")
		},
		"of another ID": func(parts map[string]string) {
			change(t, parts, "xl/worksheets/sheet1.xml", `<tablePart r:id="rId2"/>`, `<tablePart r:id="rId9"/>`)
		},
		"no ID at all": func(parts map[string]string) {
			change(t, parts, "xl/worksheets/sheet1.xml", `<tablePart r:id="rId2"/>`, `<tablePart/>`)
		},
		"over the cells": func(parts map[string]string) {
			change(t, parts, "xl/worksheets/sheet1.xml", `ref="B6:C8"`, `ref="B22:C23"`)
		},
	} {
		parts := partsOf(t, seedWorkbook())
		edit(parts)
		if sh := bookOf(t, parts).Sheets[0]; len(sh.Tables) != 0 || sh.Cell(20, 1).Text != "Item" {
			t.Errorf("%s: the tables %+v", name, sh.Tables)
		}
	}
}

// The colors a workbook states in place of those of Excel are those of its
// table styles too; what kells does not take for one of these stays in the file.
func TestKeptOfTableStyles(t *testing.T) {
	t.Parallel()

	const (
		pivot  = `<tableStyle name="Mine 2" table="0" count="1"><tableStyleElement type="wholeTable" dxfId="0"/></tableStyle>`
		colors = `<colors><indexedColors><rgbColor rgb="00000000"/><rgbColor rgb="00ABCDEF"/></indexedColors></colors>`
		ext    = `<extLst><ext uri="{2}"/></extLst>`
		mine   = `<tableStyle name="Mine" pivot="0" count="2"><tableStyleElement type="wholeTable" dxfId="0"/><tableStyleElement type="firstRowStripe" size="2" dxfId="1"/>`
	)
	parts := partsOf(t, seedWorkbook())
	change(t, parts, stylesName,
		`<dxf><border><top style="thin"><color rgb="FFFF0000"/></top></border></dxf>`,
		`<dxf><font><b/></font><alignment horizontal="right"/><border><top style="thin"><color indexed="1"/></top></border></dxf><other/>`,
		`<tableStyle name="Mine"`, pivot+`<other/><tableStyle count="0"/><tableStyle name="Mine"`,
		`</tableStyle></tableStyles>`, `<tableStyleElement type="pageFieldLabels" dxfId="0"/></tableStyle><tableStyle name="MINE" count="0"/></tableStyles>`+colors+ext)
	wb := bookOf(t, parts)
	if len(wb.TableStyles) != 1 {
		t.Fatalf("the table styles %+v", wb.TableStyles)
	}
	odd := wb.TableStyles[0].Parts[model.OddRows]
	if line := odd.Lines[model.TopLine]; line.Value.Color != 0xABCDEF || odd.Paragraph.Align != model.Some(model.AlignRight) || odd.Band != 2 {
		t.Errorf("the odd rows show as %+v", odd)
	}
	holds(t, partsOf(t, wb), stylesName, `<dxfs count="2">`, `<color indexed="1"/>`, `<tableStyles count="2" `, mine, pivot+`</tableStyles>`+colors+ext)

	// Changed, it takes formats of its own, in colors of its own.
	odd.Fill = model.Some(model.CellFill{})
	wb.TableStyles[0].Parts[model.OddRows] = odd
	// One of Excel takes a name neither it nor another has.
	excel := model.ExcelTableStyle("TableStyleLight1", nil)
	excel.Parts[model.HeaderRow].Fill = model.FillOf(model.Some[model.Color](1))
	wb.TableStyles = append(wb.TableStyles, excel, &model.TableStyle{Name: "TableStyleLight1 2"})
	wb.Sheets[0].Tables[0].Style = "TableStyleLight1"
	got := partsOf(t, wb)
	holds(t, got, stylesName, `<dxf><font><b/></font><fill><patternFill patternType="none"/></fill><alignment horizontal="right"/><border><top style="thin"><color rgb="FFABCDEF"/></top></border></dxf>`,
		`<tableStyle name="Mine" pivot="0"`, `<tableStyle name="TableStyleLight1 3" pivot="0"`, `<tableStyle name="TableStyleLight1 2" pivot="0"`, pivot)
	holds(t, got, tablePartName, `<tableStyleInfo name="TableStyleLight1 3"`)

	// Without any left, those of pivot tables alone, and new tables take that of
	// Excel in place of one that is gone.
	change(t, parts, stylesName, `defaultTableStyle="TableStyleMedium2"`, `defaultTableStyle="mine"`)
	wb = bookOf(t, parts)
	holds(t, partsOf(t, wb), stylesName, ` defaultTableStyle="mine" `)
	wb.RemoveTableStyle(wb.TableStyles[0])
	got = partsOf(t, wb)
	holds(t, got, stylesName, `<tableStyles count="1" defaultTableStyle="TableStyleMedium2" defaultPivotStyle="PivotStyleLight16">`+pivot+`</tableStyles>`)
	holds(t, got, tablePartName, `<tableStyleInfo showFirstColumn="0"`)
}

// The parts of a file that name a table or its columns follow it.
func TestPartsOfTables(t *testing.T) {
	t.Parallel()

	const source = `<cacheSource type="worksheet"><worksheetSource name="%"/></cacheSource>`
	named := func(name string) []byte { return []byte(strings.Replace(source, "%", name, 1)) }
	slicer := func(table, column string) []byte {
		return []byte(`<x15:tableSlicerCache xmlns:x15="x" tableId="` + table + `" column="` + column + `"/>`)
	}
	kept := func(id string) *model.Original {
		return &model.Original{Format: formatName, Fragments: map[string][]byte{idKey: []byte(id)}}
	}
	const (
		pivots  = "application/vnd.openxmlformats-officedocument.spreadsheetml.pivotCacheDefinition+xml"
		slicers = "application/vnd.ms-excel.slicerCache+xml"
	)
	wb := &model.Workbook{File: model.File{Original: &model.Original{Format: formatName, Parts: []model.OriginalPart{
		{MediaType: pivots, Data: named("SALES")}, {MediaType: pivots, Data: named("Other")}, {MediaType: slicers, Data: named("Sales")},
		{MediaType: slicers, Data: slicer("7", "4")}, {MediaType: slicers, Data: slicer("8", "3")}, {MediaType: slicers, Data: slicer("7", "9")},
	}}}}
	RenameTable(wb, "Sales", "R&D")
	for i, want := range []string{"R&amp;D", "Other", "Sales"} {
		if got := wb.Original.Parts[i].Data; !bytes.Equal(got, named(want)) {
			t.Errorf("part %d: %s, want the name %s", i, got, want)
		}
	}
	table := &model.SheetTable{Original: kept("7"), Columns: []model.SheetColumn{{Original: kept("3")}, {Original: kept("4")}, {}}}
	if got := Sliced(wb, table); !slices.Equal(got, []int{1}) {
		t.Errorf("slicers filter the columns %v", got)
	}

	// Those kells makes have no such part.
	if got := Sliced(wb, &model.SheetTable{Columns: table.Columns}); got != nil {
		t.Errorf("slicers filter the columns %v of a new table", got)
	}
	created := &model.Workbook{}
	RenameTable(created, "Sales", "Other")
	if got := Sliced(created, table); got != nil {
		t.Errorf("slicers filter the columns %v of a new workbook", got)
	}
}
