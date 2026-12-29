package model

import (
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// titled returns a sheet with a table at its cell at 1, 1, of the texts titles in
// its header row, over two rows of data.
func titled(titles ...string) (*Sheet, *SheetTable) {
	t := &SheetTable{Name: "T", Range: CellRange{1, 1, 3, len(titles)}, Look: TableLook{HeaderRow: true}, Columns: make([]SheetColumn, len(titles))}
	sh := &Sheet{Tables: []*SheetTable{t}}
	for i, title := range titles {
		if title != "" {
			sh.SetCell(1, Cell{Col: i + 1, Type: TextCell, Text: title})
		}
	}
	return sh, t
}

func TestColumnNames(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", 300)
	for _, tt := range []struct{ titles, want []string }{
		{[]string{"Item", "Qty"}, []string{"Item", "Qty"}},
		{[]string{"Total", "total", "Total2", "TOTAL"}, []string{"Total", "total3", "Total2", "TOTAL4"}},
		{[]string{"", "Column2", ""}, []string{"Column1", "Column2", "Column3"}},
		{[]string{" ", " "}, []string{" ", " 2"}},
		{[]string{long, long}, []string{long[:2*255], long[:2*254] + "2"}},
		{[]string{strings.Repeat("a", 254) + "😀"}, []string{strings.Repeat("a", 254)}},
		{[]string{long[:2*255]}, []string{long[:2*255]}},
	} {
		sh, table := titled(tt.titles...)
		if got := sh.ColumnNames(table); !slices.Equal(got, tt.want) {
			t.Errorf("columns %.80q, want %.80q", got, tt.want)
		}
	}

	// The values that are no text, written out.
	sh, table := titled("", "", "", "", "", "", "")
	result := Cell{Col: 5, Type: FormulaCell, Text: "A1"}
	result.SetResult(Cell{Type: TextCell, Text: "of A1"})
	for _, c := range []Cell{
		{Col: 1, Type: NumberCell, Number: 2024.5}, {Col: 2, Type: BoolCell, Bool: true},
		{Col: 3, Type: DateCell, Time: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)},
		{Col: 4, Type: DateCell, Time: time.Date(2026, 12, 29, 10, 30, 0, 0, time.UTC)},
		result, {Col: 6, Type: FormulaCell, Text: "A1"},
	} {
		sh.SetCell(1, c)
	}
	if got, want := sh.ColumnNames(table), []string{"2024.5", "TRUE", "2026-12-29", "2026-12-29 10:30:00", "of A1", "Column1", "Column2"}; !slices.Equal(got, want) {
		t.Errorf("columns %q, want %q", got, want)
	}
	// Without a header row, the names the table keeps.
	table.Look.HeaderRow = false
	table.Columns[1].Name = "Kept"
	if got, want := sh.ColumnNames(table)[:3], []string{"Column1", "Kept", "Column2"}; !slices.Equal(got, want) {
		t.Errorf("columns without header row %q, want %q", got, want)
	}
}

// Excel repairs a file whose header cells are not the names of the columns.
func TestTitled(t *testing.T) {
	t.Parallel()

	sh, _ := titled("Item", "Qty")
	if sh.Titled() != sh {
		t.Error("a sheet whose tables have their titles is copied")
	}
	sh, _ = titled("Item", "", "item")
	sh.SetCell(1, Cell{Col: 0, Type: NumberCell, Number: 1})
	sh.SetCell(1, Cell{Col: 2, Type: FormulaCell, Text: "A1", Format: 3})
	sh.SetCell(2, Cell{Col: 1, Type: NumberCell, Number: 2})
	sh.Arrays = []CellRange{{1, 2, 1, 2}, {2, 1, 2, 1}}
	got := sh.Titled()
	if got == sh {
		t.Fatal("no title was given")
	}
	want := []Row{
		{Index: 1, Cells: []Cell{{Col: 0, Type: NumberCell, Number: 1}, {Col: 1, Type: TextCell, Text: "Item"}, {Col: 2, Type: TextCell, Text: "Column1", Format: 3}, {Col: 3, Type: TextCell, Text: "item2"}}},
		{Index: 2, Cells: []Cell{{Col: 1, Type: NumberCell, Number: 2}}},
	}
	if !reflect.DeepEqual(got.Rows, want) || !reflect.DeepEqual(got.Arrays, []CellRange{{2, 1, 2, 1}}) {
		t.Errorf("titled %+v, %v, want %+v", got.Rows, got.Arrays, want)
	}
	if c := sh.Cell(1, 2); c.Type != FormulaCell || sh.Cell(1, 3).Text != "item" || len(sh.Arrays) != 2 {
		t.Errorf("the sheet changed: %+v", sh.Rows)
	}
	if &got.Rows[1].Cells[0] != &sh.Rows[1].Cells[0] {
		t.Error("the rows that stay are copied")
	}
}

// The table of each cell, found as the cells come, is the one that holds it.
func TestTablesAcross(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewSource(1))
	for range 100 {
		sh := &Sheet{}
		for range 30 {
			top, left := rnd.Intn(30), rnd.Intn(30)
			sh.Tables = append(sh.Tables, &SheetTable{Range: CellRange{top, left, top + 1 + rnd.Intn(8), left + rnd.Intn(5)}, Look: TableLook{HeaderRow: true}})
		}
		(&Workbook{Sheets: []*Sheet{sh}}).SettleTables(func(*Sheet, *SheetTable) {})
		tableAt := sh.TablesAcross()
		for row := 0; row < 40; row += 1 + rnd.Intn(3) {
			for range 40 {
				if col := rnd.Intn(40); tableAt(row, col) != sh.TableAt(row, col) {
					t.Fatalf("at %d, %d: %v, want %v", row, col, tableAt(row, col), sh.TableAt(row, col))
				}
			}
		}
	}
}

func TestSettleSheetTables(t *testing.T) {
	t.Parallel()

	table := func(top, left, bottom, right int, style string) *SheetTable {
		return &SheetTable{Range: CellRange{top, left, bottom, right}, Look: TableLook{HeaderRow: true}, Style: style}
	}
	own := &TableStyle{Name: "Mine"}
	wide := table(5, 0, 7, 2, "tablestylemedium2")
	wide.Columns = []SheetColumn{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}
	short := table(0, 0, 1, 1, "mine")
	short.Columns = []SheetColumn{{Name: "a"}}
	alone := table(9, 0, 9, 1, "")
	total := table(11, 0, 12, 1, "")
	total.Look.TotalRow = true
	over, merged, array := table(1, 1, 3, 3, ""), table(30, 0, 33, 2, ""), table(40, 0, 43, 2, "")
	wb := &Workbook{File: File{TableStyles: TableStyles{own}}, Sheets: []*Sheet{
		{Tables: []*SheetTable{wide, array, short, merged, over, alone, total, table(0, MaxColumns-1, 3, MaxColumns, ""), table(MaxRows-1, 0, MaxRows, 1, ""), table(20, 0, 22, 0, "Unknown")},
			Merges: []CellRange{{4, 0, 4, 2}, {5, 3, 7, 4}, {33, 2, 34, 2}}, Arrays: []CellRange{{6, 0, 6, 0}, {42, 0, 43, 0}}},
		{Tables: []*SheetTable{table(0, 0, 3, 0, "TableStyleMedium2")}},
	}}
	var gone []*SheetTable
	wb.SettleTables(func(sh *Sheet, t *SheetTable) {
		if sh == wb.Sheets[0] && len(t.Columns) == 3 {
			gone = append(gone, t)
		}
	})
	if want := []*SheetTable{over, merged, array}; !slices.Equal(gone, want) {
		t.Errorf("tables left out %v, want %v", gone, want)
	}
	got := make([]CellRange, len(wb.Sheets[0].Tables))
	for i, table := range wb.Sheets[0].Tables {
		got[i] = table.Range
	}
	if want := []CellRange{{0, 0, 1, 1}, {5, 0, 7, 2}, {20, 0, 22, 0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("tables %v, want %v", got, want)
	}
	if len(short.Columns) != 2 || short.Columns[0].Name != "a" || len(wide.Columns) != 3 {
		t.Errorf("columns %v and %v", short.Columns, wide.Columns)
	}
	if short.Style != "Mine" || wide.Style != "TableStyleMedium2" || wb.Sheets[0].Tables[2].Style != "" {
		t.Errorf("styles %q, %q, %q", short.Style, wide.Style, wb.Sheets[0].Tables[2].Style)
	}
	if len(wb.TableStyles) != 2 || wb.TableStyles[1].Name != "TableStyleMedium2" {
		t.Errorf("the workbook has the table styles %v", wb.TableStyles)
	}
}
