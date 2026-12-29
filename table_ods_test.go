package kells

import (
	"slices"
	"strings"
	"testing"
)

// An ods file has the tables of a workbook as database ranges, whose cells have
// the look of their style and which formulas refer to by their cells.
func TestOdsTables(t *testing.T) {
	t.Parallel()

	wb, s, _ := salesBook(t, Ods)
	own, _ := s.Range("C3")
	own.SetFillColor(RGB(255, 255, 0))
	got := written(t, wb)
	wantIn(t, got, "content.xml", `xmlns:calcext="`, `table:formula="of:=[.$C3]*[.$D3]"`, `table:formula="of:=SUBTOTAL(109;[.$C$3:.$C$5])"`, `table:formula="of:=SUM([$Data.$C$3:.$C$5])"`,
		`table:formula="of:=SUM([$Data.$B$3:.$D$5])"`, `</table:table><table:database-ranges><table:database-range table:name="Sales" table:target-range-address="Data.B2:Data.D6" `+
			`table:display-filter-buttons="true" calcext:contains-footer="true"/></table:database-ranges></office:spreadsheet>`)

	read := resaved(t, wb)
	s, _ = read.Sheet("Data")
	table, ok := s.Table("Sales")
	if !ok || table.Ref() != "B2:D6" || !table.HeaderRow() || !table.TotalRow() || !table.FilterButtons() || table.Style() != "" ||
		!slices.Equal(table.ColumnNames(), []string{"Item", "Qty", "Price"}) {
		t.Errorf("read again, %+v", s.model.Tables)
	}
	for _, tt := range []struct {
		ref    string
		fill   string
		linked bool // the fill, to the first accent color
		bold   bool
		line   BorderStyle // at the bottom
	}{
		{"B2", "4472C4", true, true, BorderThin}, {"B3", "D9E1F2", true, false, BorderThin}, {"C3", "FFFF00", false, false, BorderThin},
		{"D4", "000000", false, false, BorderThin}, {"D5", "D9E1F2", true, false, BorderDouble}, {"D6", "000000", false, true, BorderThin},
		{"E3", "000000", false, false, BorderNone},
	} {
		cell, _ := s.Range(tt.ref)
		fill, _ := cell.FillColor()
		to, linked := fill.Theme()
		bold, _ := cell.Bold()
		if line, _ := cell.Border(BorderBottom); fill.Hex() != tt.fill || linked != tt.linked || linked && to != Accent1 || bold != tt.bold || line != tt.line {
			t.Errorf("%s shows as %v, bold %v, line %v, want %+v", tt.ref, fill, bold, line, tt)
		}
	}
	// Without header row, whose cells are values like the others.
	check(t, table.SetHeaderRow(false))
	wantIn(t, written(t, read), "content.xml", `<table:database-range table:name="Sales" table:target-range-address="Data.B2:Data.D6" table:contains-header="false" table:display-filter-buttons="true"`)
	check(t, table.SetHeaderRow(true))

	// Its look is that of its cells only once.
	if again := written(t, read); strings.Count(string(again["content.xml"]), "<style:style ") != strings.Count(string(got["content.xml"]), "<style:style ") {
		t.Errorf("the formats of the cells change once saved again:\n%s\nwas\n%s", again["content.xml"], got["content.xml"])
	}
}

func TestReadOdsTables(t *testing.T) {
	t.Parallel()

	cells := `<table:table-row table:number-rows-repeated="9"><table:table-cell table:number-columns-repeated="4" office:value-type="float" office:value="1"/></table:table-row>`
	wb := openBook(t, handmadeOds(t, "", `<table:table table:name="It&apos;s">`+cells+`</table:table><table:table table:name="B">`+cells+`</table:table><table:database-ranges>`+
		`<table:database-range table:name="Mine" table:target-range-address="&apos;It&apos;&apos;s&apos;.A1:&apos;It&apos;&apos;s&apos;.C3"/>`+
		`<table:database-range table:name="My range" table:target-range-address="$B.$A$1:$B.$B$4" table:contains-header="false" table:display-filter-buttons="true"/>`+
		`<table:database-range table:name="Over" table:target-range-address="B.B2:B.D5"/>`+
		`<table:database-range table:name="__Anonymous_Sheet_DB__0" table:target-range-address="B.A6:B.B8" table:display-filter-buttons="true"/>`+
		`<table:database-range table:name="Fields" table:target-range-address="B.C6:B.D8" table:orientation="column"/>`+
		`<table:database-range table:name="Row" table:target-range-address="B.A9:B.D9"/>`+
		`<table:database-range table:name="Lost" table:target-range-address="C.A9:C.D9"/><table:database-range table:name="Bad" table:target-range-address="B"/></table:database-ranges>`, ""))
	var got []string
	for _, s := range wb.Sheets() {
		for _, table := range s.Tables() {
			got = append(got, s.Name()+" "+table.Name()+" "+table.Ref()+" "+strings.Join(table.ColumnNames(), ","))
			if table.HeaderRow() != (table.Name() == "Mine") || table.FilterButtons() == table.HeaderRow() || table.TotalRow() || table.Style() != "" {
				t.Errorf("table %s: header row %v, buttons %v", table.Name(), table.HeaderRow(), table.FilterButtons())
			}
		}
	}
	if want := []string{"It's Mine A1:C3 1,12,13", "B My_range A1:B4 Column1,Column2"}; !slices.Equal(got, want) {
		t.Errorf("tables %q, want %q", got, want)
	}
}

// LibreOffice lets a range hold merged cells, which Excel repairs a table with:
// the formulas that refer to it have its cells instead.
func TestReadOdsMergedTable(t *testing.T) {
	t.Parallel()

	row := strings.Repeat(`<table:table-cell office:value-type="float" office:value="1"/>`, 2)
	wb := openBook(t, handmadeOds(t, "", `<table:table table:name="S"><table:table-row>`+row+`</table:table-row><table:table-row><table:table-cell table:number-columns-spanned="2" table:number-rows-spanned="1"/>`+
		`<table:covered-table-cell/></table:table-row><table:table-row>`+row+`<table:table-cell table:formula="of:=SUM(Sales)"/></table:table-row></table:table>`+
		`<table:database-ranges><table:database-range table:name="Sales" table:target-range-address="S.A1:S.B3"/></table:database-ranges>`, ""))
	s, _ := wb.Sheet("S")
	if n := len(s.Tables()); n != 0 {
		t.Errorf("%d tables", n)
	}
	if f, _ := s.CellFormula("C3"); f != "SUM($A$2:$B$3)" {
		t.Errorf("the formula is %s", f)
	}
}

// A workbook keeps its tables from a format to the other: from xlsx to ods but
// their styles, which its cells have instead.
func TestConvertSheetTables(t *testing.T) {
	t.Parallel()

	wb, _, _ := salesBook(t, Xlsx)
	wb.format = Ods
	ods := resaved(t, wb)
	ods.format = Xlsx
	got := written(t, ods)
	wantIn(t, got, "xl/tables/table1.xml", `displayName="Sales" ref="B2:D6" totalsRowCount="1"><autoFilter ref="B2:D5"/>`, `name="Qty" totalsRowFunction="sum"/>`, `<tableStyleInfo showFirstColumn="0"`)
	wantIn(t, got, "xl/worksheets/sheet1.xml", `<c r="C6" s="`, `<f>SUBTOTAL(109,Sales[Qty])</f>`)
	wantIn(t, got, "xl/styles.xml", `<fgColor theme="4"/>`, `<fgColor theme="4" tint="0.7999816888943144"/>`)
}
