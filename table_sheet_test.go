package kells

import (
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// salesBook returns a workbook of format with a sheet "Data", whose cells B2 to
// D6 are a table called Sales, of a header row, three rows of data and a total
// row, and a sheet "Other", with formulas that refer to it.
func salesBook(t *testing.T, format Format) (*Workbook, *Sheet, *SheetTable) {
	t.Helper()

	wb, err := NewWorkbook(format)
	check(t, err)
	s, err := wb.AddSheet("Data")
	check(t, err)
	for i, title := range []string{"Item", "Qty", "Price"} {
		check(t, s.SetCellText(cellRef(1, i+1), title))
	}
	for i, item := range []string{"Pen", "Ink", "Pad"} {
		check(t, s.SetCellText(cellRef(2+i, 1), item))
		check(t, s.SetCellNumber(cellRef(2+i, 2), float64(10*i+10)))
		check(t, s.SetCellNumber(cellRef(2+i, 3), 1.5))
	}
	table, err := s.AddTable("B2:D6", "Sales")
	check(t, err)
	check(t, s.SetCellText("B6", "Total"))
	check(t, s.SetCellFormula("C6", "SUBTOTAL(109,Sales[Qty])"))
	check(t, table.SetTotalRow(true))
	other, err := wb.AddSheet("Other")
	check(t, err)
	check(t, other.SetCellFormula("A1", "SUM(Sales[Qty])"))
	check(t, other.SetCellFormula("A2", "SUM(Sales)"))
	check(t, s.SetCellFormula("F3", "Sales[@Qty]*Sales[@Price]"))
	return wb, s, table
}

func TestSheetTable(t *testing.T) {
	t.Parallel()

	wb, s, table := salesBook(t, Xlsx)
	if table.Name() != "Sales" || table.Ref() != "B2:D6" || table.Style() != StyleTableMedium2 || !slices.Equal(table.ColumnNames(), []string{"Item", "Qty", "Price"}) {
		t.Errorf("table %s of %s, %s, columns %q", table.Name(), table.Ref(), table.Style(), table.ColumnNames())
	}
	if !table.HeaderRow() || !table.TotalRow() || !table.BandedRows() || table.BandedColumns() || table.FirstColumn() || table.LastColumn() || !table.FilterButtons() {
		t.Error("the parts of a new table")
	}
	got := written(t, wb)
	wantIn(t, got, "xl/worksheets/sheet1.xml", `xmlns:r=`, `<c r="F3"><f>Sales[[#This Row],[Qty]]*Sales[[#This Row],[Price]]</f></c>`, `<c r="C6"><f>SUBTOTAL(109,Sales[Qty])</f></c>`,
		`</sheetData><tableParts count="1"><tablePart r:id="rId1"/></tableParts></worksheet>`)
	wantIn(t, got, "xl/worksheets/_rels/sheet1.xml.rels", `<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/>`)
	wantIn(t, got, "xl/worksheets/sheet2.xml", `<f>SUM(Sales[Qty])</f>`, `<f>SUM(Sales[])</f>`)
	wantIn(t, got, "[Content_Types].xml", `<Override PartName="/xl/tables/table1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.table+xml"/>`)
	wantIn(t, got, "xl/tables/table1.xml", `<table xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" id="1" name="Sales" displayName="Sales" ref="B2:D6" totalsRowCount="1"><autoFilter ref="B2:D5"/>`+
		`<tableColumns count="3"><tableColumn id="1" name="Item" totalsRowLabel="Total"/><tableColumn id="2" name="Qty" totalsRowFunction="sum"/><tableColumn id="3" name="Price"/></tableColumns>`+
		`<tableStyleInfo name="TableStyleMedium2" showFirstColumn="0" showLastColumn="0" showRowStripes="1" showColumnStripes="0"/></table>`)
	wantNone(t, got, "xl/styles.xml", "<dxfs", "tableStyle ") // a style of Excel needs no definition

	check(t, table.SetStyle(StyleGridTable4Accent1))
	check(t, table.SetTotalRow(false))
	table.SetBandedRows(false)
	table.SetBandedColumns(true)
	table.SetFirstColumn(true)
	table.SetLastColumn(true)
	table.SetFilterButtons(false)
	for _, format := range []Format{Xlsx, Ods} {
		wb.format = format
		read := resaved(t, wb)
		sheet, _ := read.Sheet("Data")
		tables := sheet.Tables()
		if len(tables) != 1 {
			t.Fatalf("%v: %d tables", format, len(tables))
		}
		again, ok := sheet.Table("SALES")
		if !ok || again.Name() != "Sales" || again.Ref() != "B2:D6" || again.TotalRow() || again.FilterButtons() || !again.HeaderRow() || !slices.Equal(again.ColumnNames(), table.ColumnNames()) {
			t.Errorf("%v: table %s of %s", format, again.Name(), again.Ref())
		}
		if format == Xlsx && (again.Style() != StyleGridTable4Accent1 || again.BandedRows() || !again.BandedColumns() || !again.FirstColumn() || !again.LastColumn()) {
			t.Errorf("the style %s and its parts", again.Style())
		}
	}
	check(t, table.SetStyle(""))
	if table.Style() != "" {
		t.Errorf("style %q taken off", table.Style())
	}
	wb.format = Xlsx
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `ref="B2:D6" totalsRowShown="0"><tableColumns`, `<tableStyleInfo showFirstColumn="1"`)
	if _, ok := s.Table("Lost"); ok {
		t.Error("the sheet has a table Lost")
	}
}

// The cells of a table show the fill and the borders they have, then those of
// its style, which none takes off: those the cells of an ods file, which has no
// table styles, have themselves.
func TestRangesOfTable(t *testing.T) {
	t.Parallel()

	wb, s, table := salesBook(t, Xlsx)
	style, err := wb.AddTableStyle("House")
	check(t, err)
	for part, fill := range map[TablePart]Color{TableHeaderRow: RGB(1, 1, 1), TableOddRows: RGB(3, 3, 3)} {
		p, _ := style.Part(part)
		p.SetFillColor(fill)
	}
	whole, _ := style.Part(TableWhole)
	check(t, whole.SetBorder(BorderOutline, BorderThick, Color{}))
	check(t, whole.SetBorder(BorderInsideHorizontal, BorderThin, Color{}))
	check(t, table.SetStyle("House"))
	cells := func(ref string) *Range {
		r, err := s.Range(ref)
		check(t, err)
		return r
	}
	looks := func(s *Sheet) []string {
		rows := make([]string, 7)
		for row := range rows {
			cells := make([]string, 5)
			for col := range cells {
				r, err := s.Range(cellRef(row, col))
				check(t, err)
				cells[col] = cellLook(r)
			}
			rows[row] = strings.Join(cells, " ")
		}
		return rows
	}
	// want checks how the cells A1 to E7 show, in wb and in the files of it.
	want := func(name string, want ...string) {
		t.Helper()
		want = append(append([]string{"-:0000 -:0000 -:0000 -:0000 -:0000"}, want...), "-:0000 -:0000 -:0000 -:0000 -:0000")
		if got := looks(s); !slices.Equal(got, want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, format := range []Format{Xlsx, Ods} {
			wb.format = format
			read, _ := resaved(t, wb).Sheet("Data")
			if got := looks(read); !slices.Equal(got, want) {
				t.Errorf("%s, in %v:\n%s\nwant\n%s", name, format, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
	}
	styled := []string{
		"-:0000 010101:3013 010101:3010 010101:3310 -:0000",
		"-:0000 030303:1013 030303:1010 030303:1310 -:0000",
		"-:0000 -:1013 -:1010 -:1310 -:0000",
		"-:0000 030303:1013 030303:1010 030303:1310 -:0000",
		"-:0000 -:1033 -:1030 -:1330 -:0000",
	}
	want("those of the style", styled...)

	// Those of the cells go over them, and the line of a cell over that of the
	// style of the one across it.
	cells("C3:C4").SetFillColor(RGB(9, 9, 9))
	check(t, cells("C4").SetBorder(BorderOutline, BorderDashed, Color{}))
	check(t, cells("E5").SetBorder(BorderLeft, BorderDotted, Color{}))
	want("those of cells", styled[0],
		"-:0000 030303:1013 090909:1000 030303:1310 -:0000",
		"-:0000 -:1013 090909:4444 -:1310 -:0000",
		"-:0000 030303:1013 030303:0010 030303:1010 -:0005",
		styled[4])

	cells("A1:E7").RemoveFill()
	check(t, cells("A1:E7").SetBorder(BorderAll, BorderNone, Color{}))
	want("those of the style again", styled...)
	check(t, table.SetStyle(""))
	none := "-:0000 -:0000 -:0000 -:0000 -:0000"
	want("none", none, none, none, none, none)
}

// Excel repairs, or does not open, a file whose tables break its rules.
func TestAddTableFails(t *testing.T) {
	t.Parallel()

	_, s, table := salesBook(t, Xlsx)
	merged, _ := s.Range("A20:B20")
	check(t, merged.Merge())
	check(t, s.SetArrayFormula("A25:A26", "C3:C4*2"))
	check(t, s.SetCellFormula("A30", "1+1"))
	s.book.Names = []model.Name{{Name: "Rate", Formula: "1"}}
	for _, tt := range []struct{ ref, name, why string }{
		{"A", "T", "no row number"}, {"A10:C10", "T", "no row of data"}, {"A1:C3", "T", "overlaps the table Sales"},
		{"A19:C22", "T", "merged cells A20:B20"}, {"A24:B28", "T", "array formula of A25:A26"}, {"A30:B31", "T", "cell A30 names a column"},
		{"H1:I2", "sales", "taken by the table of B2:D6 of sheet Data"}, {"H1:I2", "rate", "taken by a name"}, {"H1:I2", "My table", "table name"},
		{"H1:I2", "A1", "no cell reference"}, {"H1:I2", strings.Repeat("a", 256), "255 at most"},
	} {
		if _, err := s.AddTable(tt.ref, tt.name); err == nil || !strings.Contains(err.Error(), tt.why) {
			t.Errorf("table %.20s of %s: %v, want %s", tt.name, tt.ref, err, tt.why)
		}
	}
	if len(s.Tables()) != 1 {
		t.Errorf("%d tables added in all", len(s.Tables()))
	}
	for i, want := range []string{"Table1", "Table2"} {
		added, err := s.AddTable([]string{"H1:H2", "J1:J2"}[i], "")
		check(t, err)
		if added.Name() != want {
			t.Errorf("a table without a name is %s, want %s", added.Name(), want)
		}
	}

	inside, _ := s.Range("C3:D3")
	for what, err := range map[string]error{
		"merged cells":         inside.Merge(),
		"an array formula":     s.SetArrayFormula("D3:E3", "1"),
		"a formula as a title": s.SetCellFormula("B2", "A1"),
		"an array as a title":  s.SetArrayFormula("B2", "A1"),
		"a name taken":         table.SetName("table1"),
		"cells of another":     table.SetRef("B2:H6"),
		"cells of no row":      table.SetRef("B2:D3"), // the header and the total
		"an unknown style":     table.SetStyle("Nothing"),
		"no such cells":        table.SetRef("B2:"),
		"a table without a row": func() error {
			check(t, table.SetTotalRow(false))
			check(t, table.SetRef("B2:D3"))
			return table.SetTotalRow(true)
		}(),
		"a header row of formulas": func() error {
			check(t, table.SetHeaderRow(false))
			check(t, s.SetCellFormula("B2", "A1"))
			return table.SetHeaderRow(true)
		}(),
	} {
		if err == nil {
			t.Errorf("a table takes %s", what)
		}
	}
	check(t, s.SetArrayFormula("C3", "1")) // of one cell
}

// The formulas that refer to a table follow its name, those of its columns and
// its cells.
func TestSheetTableNames(t *testing.T) {
	t.Parallel()

	formulas := func(wb *Workbook) string {
		t.Helper()
		data, _ := wb.Sheet("Data")
		other, _ := wb.Sheet("Other")
		all := make([]string, 0, 4)
		for _, f := range []struct {
			s   *Sheet
			ref string
		}{{data, "C6"}, {data, "F3"}, {other, "A1"}, {other, "A2"}} {
			text, ok := f.s.CellFormula(f.ref)
			if !ok {
				t.Errorf("no formula in %s", f.ref)
			}
			all = append(all, text)
		}
		return strings.Join(all, " ")
	}
	wb, s, table := salesBook(t, Xlsx)
	wb.model.Names = []model.Name{{Name: "Sum", Formula: "SUM(Sales[Qty])"}}
	step := func(what, want string, err error) {
		t.Helper()
		check(t, err)
		if got := formulas(wb); got != want {
			t.Errorf("%s: formulas %s, want %s", what, got, want)
		}
	}
	step("another title", "SUBTOTAL(109,Sales[Units]) Sales[[#This Row],[Units]]*Sales[@Price] SUM(Sales[Units]) SUM(Sales)", s.SetCellText("C2", "Units"))
	step("another name", "SUBTOTAL(109,Ventes[Units]) Ventes[[#This Row],[Units]]*Ventes[[#This Row],[Price]] SUM(Ventes[Units]) SUM(Ventes)", table.SetName("Ventes"))
	if wb.model.Names[0].Formula != "SUM(Ventes[Units])" {
		t.Errorf("the name is %s", wb.model.Names[0].Formula)
	}
	titles, _ := s.Range("B2:C2")
	step("no title", "SUBTOTAL(109,Ventes[Column2]) Ventes[[#This Row],[Column2]]*Ventes[[#This Row],[Price]] SUM(Ventes[Column2]) SUM(Ventes)", titles.Clear())
	step("a number as a title", "SUBTOTAL(109,Ventes[2024]) Ventes[[#This Row],[2024]]*Ventes[[#This Row],[Price]] SUM(Ventes[2024]) SUM(Ventes)", s.SetCellNumber("C2", 2024))
	named := formulas(wb)
	step("no header row", named, table.SetHeaderRow(false))
	if got := table.ColumnNames(); !slices.Equal(got, []string{"Column1", "2024", "Price"}) {
		t.Errorf("columns %q without a header row", got)
	}
	wantIn(t, written(t, wb), "xl/tables/table1.xml", `ref="B2:D6" headerRowCount="0" totalsRowCount="1"><tableColumns count="3">`, `<tableColumn id="2" name="2024" totalsRowFunction="sum"/>`)
	step("its header row again", named, table.SetHeaderRow(true))
	step("fewer columns", "SUBTOTAL(109,Ventes[2024]) Ventes[[#This Row],[2024]]*$D3 SUM(Ventes[2024]) SUM(Ventes)", table.SetRef("B2:C6"))
	check(t, s.SetCellText("E2", "Rebate"))
	step("other columns", "SUBTOTAL(109,Ventes[2024]) Ventes[[#This Row],[2024]]*$D3 SUM(Ventes[2024]) SUM(Ventes)", table.SetRef("C2:E6"))
	if got := table.ColumnNames(); !slices.Equal(got, []string{"2024", "Price", "Rebate"}) {
		t.Errorf("columns %q of other cells", got)
	}
}

func TestRemoveSheetTable(t *testing.T) {
	t.Parallel()

	wb, s, table := salesBook(t, Xlsx)
	other, _ := wb.Sheet("Other")
	if other.RemoveTable(table) == nil || s.RemoveTable(nil) == nil {
		t.Error("a table of another sheet, or none, was removed")
	}
	check(t, s.RemoveTable(table))
	if len(s.Tables()) != 0 || s.RemoveTable(table) == nil {
		t.Error("the table stayed")
	}
	for ref, want := range map[string]string{"C6": "SUBTOTAL(109,$C$3:$C$5)", "F3": "$C3*$D3"} {
		if got, _ := s.CellFormula(ref); got != want {
			t.Errorf("%s: %s, want %s", ref, got, want)
		}
	}
	if got, _ := other.CellFormula("A2"); got != "SUM(Data!$B$3:$D$5)" {
		t.Errorf("on another sheet, %s", got)
	}
	header, _ := s.Range("B2")
	band, _ := s.Range("D3")
	if c, ok := header.FillColor(); !ok || c != accent {
		t.Errorf("the header row is filled with %v", c)
	}
	if c, ok := band.FillColor(); !ok || c.Hex() != "D9E1F2" {
		t.Errorf("the first row is filled with %v", c)
	}
	got := written(t, wb)
	wantNone(t, got, "xl/worksheets/sheet1.xml", "tablePart", "Sales")
	if got["xl/tables/table1.xml"] != nil {
		t.Error("the part of the table stayed")
	}

	// The sheet of the table removed, its cells are lost.
	wb, _, _ = salesBook(t, Xlsx)
	wb.model.Names = []model.Name{{Name: "Sum", Formula: "SUM(Sales[Qty])"}}
	check(t, wb.RemoveSheet("Data"))
	other, _ = wb.Sheet("Other")
	for _, ref := range []string{"A1", "A2"} {
		if got, _ := other.CellFormula(ref); got != "SUM(#REF!)" {
			t.Errorf("%s: %s once the sheet is removed", ref, got)
		}
	}
	if wb.model.Names[0].Formula != "SUM(#REF!)" {
		t.Errorf("the name is %s", wb.model.Names[0].Formula)
	}
}
