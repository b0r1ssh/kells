package kells

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestRemoveSheet(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		sheets         []string // hidden ones after "-", the active one after "*"
		remove, errors string
		want           []string
	}{
		{[]string{"*A", "B", "C"}, "c", "", []string{"*A", "B"}},
		{[]string{"A", "B", "*C"}, "A", "", []string{"B", "*C"}},
		{[]string{"A", "*B", "C"}, "B", "", []string{"A", "*C"}},
		{[]string{"A", "*B", "-C", "D"}, "B", "", []string{"A", "C", "*D"}},
		{[]string{"A", "-B", "*C"}, "C", "", []string{"*A", "B"}},
		{[]string{"*A"}, "A", "", []string{}},
		{[]string{"*A", "-B"}, "A", "kells: sheet A is the last one shown", []string{"*A", "B"}},
		{[]string{"*A", "B"}, "X", "kells: no sheet X", []string{"*A", "B"}},
	} {
		wb, _ := NewWorkbook(Xlsx)
		for i, n := range c.sheets {
			s, err := wb.AddSheet(n[len(n)-1:])
			check(t, err)
			switch n[0] {
			case '-':
				check(t, s.SetHidden(true))
			case '*':
				wb.model.Active = i
			}
		}
		err := wb.RemoveSheet(c.remove)
		if got := ""; err != nil {
			got = err.Error()
			if got != c.errors {
				t.Errorf("%v without %s: %q, want %q", c.sheets, c.remove, got, c.errors)
			}
		} else if c.errors != "" {
			t.Errorf("%v without %s succeeded", c.sheets, c.remove)
		}
		if got := sheetNames(wb); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v without %s: %v, want %v", c.sheets, c.remove, got, c.want)
		}
	}
}

func TestRemoveSheetFormulas(t *testing.T) {
	t.Parallel()

	wb, _ := NewWorkbook(Xlsx)
	a, _ := wb.AddSheet("A")
	data, _ := wb.AddSheet("My data")
	check(t, a.SetCellFormula("A1", "SUM('My data'!A1:A3)+B1"))
	check(t, a.SetCellFormula("A2", "B1*2"))
	for _, ref := range []string{"A1", "A2"} {
		row := map[string]int{"A1": 0, "A2": 1}[ref]
		a.model.Cell(row, 0).SetResult(model.Cell{Type: model.NumberCell, Number: 5})
	}
	wb.model.Names = []model.Name{{Name: "Local", Sheet: data.model, Formula: "1"}, {Name: "Total", Formula: "'My data'!$A$1"}}
	check(t, wb.RemoveSheet("My data"))
	for ref, want := range map[string]Cell{
		"A1": {Type: FormulaCell, Formula: "SUM(#REF!)+B1"},
		"A2": {Type: FormulaCell, Formula: "B1*2", Result: NumberCell, Number: 5},
	} {
		if got, _ := a.Cell(ref); got != want {
			t.Errorf("%s: %+v, want %+v", ref, got, want)
		}
	}
	if want := []model.Name{{Name: "Total", Formula: "#REF!"}}; !reflect.DeepEqual(wb.model.Names, want) {
		t.Errorf("names %+v, want %+v", wb.model.Names, want)
	}
}

func TestClearCells(t *testing.T) {
	t.Parallel()

	wb, _ := NewWorkbook(Ods)
	s, _ := wb.AddSheet("S")
	check(t, s.SetCellLink("A1", "kells", "https://example.com"))
	check(t, s.SetCellNumber("B2", 2))
	check(t, s.SetArrayFormula("C1:C3", "A1:A3*2"))
	all, _ := s.Range("A1:C3")
	all.SetBold(true)

	check(t, s.ClearCell("A1"))
	check(t, s.ClearCell("Z99")) // nothing there
	if c, _ := s.Cell("A1"); c != (Cell{Type: EmptyCell}) {
		t.Errorf("A1 %+v", c)
	}
	if err := s.ClearCell("C2"); err == nil {
		t.Error("a result of an array formula was cleared")
	}
	if err := s.ClearCell("1A"); err == nil {
		t.Error("cleared 1A")
	}
	part, _ := s.Range("B1:C2")
	if err := part.Clear(); err == nil {
		t.Error("a part of an array formula was cleared")
	}
	if c, _ := s.Cell("B2"); c.Number != 2 {
		t.Error("a Clear that fails cleared B2")
	}
	check(t, all.Clear())
	if _, _, ok := s.ArrayFormula("C1"); ok {
		t.Error("the array formula stayed")
	}
	for _, ref := range []string{"A1", "B2", "C1", "C3"} {
		if c, _ := s.Cell(ref); c != (Cell{Type: EmptyCell}) {
			t.Errorf("%s after Clear: %+v", ref, c)
		}
	}
	if on, set := all.Bold(); !on || !set {
		t.Error("Clear took the format away")
	}
	check(t, s.SetCellNumber("B2", 3))
	all.ClearFormat()
	if _, set := all.Bold(); set {
		t.Error("ClearFormat left the cells bold")
	}
	if c, _ := s.Cell("B2"); c.Number != 3 {
		t.Error("ClearFormat took the value away")
	}

	check(t, s.SetColumnWidth("A:C", Cm(3)))
	check(t, s.SetColumnHidden("B", true))
	check(t, s.RemoveColumnWidth("B:D"))
	if want := []model.Column{{Index: 0, Width: int64(Cm(3))}, {Index: 1, Hidden: true}}; !reflect.DeepEqual(s.model.Columns, want) {
		t.Errorf("columns %+v, want %+v", s.model.Columns, want)
	}
	check(t, s.SetRowHeight(2, Pt(30)))
	check(t, s.RemoveRowHeight(2))
	check(t, s.RemoveRowHeight(50))
	if _, set := s.RowHeight(2); set {
		t.Error("the height of row 2 stayed")
	}
	if s.RemoveColumnWidth("1") == nil || s.RemoveRowHeight(0) == nil {
		t.Error("a column or a row out of the sheet was taken")
	}
}

// TestEditKeptParts checks that what a workbook keeps of its file follows
// its edits.
func TestEditKeptParts(t *testing.T) {
	t.Parallel()

	// A header changed: the table goes, with the formulas that refer to it.
	wb := openBook(t, richXlsx(t))
	s, _ := wb.Sheet("Data")
	check(t, s.SetCellText("A1", "Product"))
	got := written(t, wb)
	if got["xl/tables/table1.xml"] != nil {
		t.Error("a table whose header changed was kept")
	}
	wantIn(t, got, "xl/worksheets/sheet1.xml", `<c r="C2"><v>3</v></c>`, `<legacyDrawing r:id="rId4"/></worksheet>`)

	// A sheet removed: its references become #REF!, wherever they are.
	wb = openBook(t, richXlsx(t))
	check(t, wb.RemoveSheet("Old"))
	got = written(t, wb)
	wantIn(t, got, "xl/workbook.xml", `<definedName name="Was" hidden="1">#REF!*2</definedName>`)
	wantNone(t, got, "xl/workbook.xml", "Gone", "Old")
	wantIn(t, got, "xl/worksheets/sheet1.xml", `<formula>#REF!&gt;1</formula>`)
	wantIn(t, got, "xl/charts/chart1.xml", `<c:f>#REF!</c:f><c:f>Data!$C$1</c:f>`)

	wb = openBook(t, richXlsx(t))
	check(t, wb.RemoveSheet("Data"))
	got = written(t, wb)
	for n := range got {
		for _, gone := range []string{"table", "chart", "drawing", "comments", "printerSettings"} {
			if strings.Contains(n, gone) {
				t.Errorf("%s stayed after its sheet", n)
			}
		}
	}
	wantIn(t, got, "xl/workbook.xml", `<definedName name="Gone" localSheetId="0">Old!$A$1</definedName><definedName name="Rate" comment="VAT">#REF!</definedName>`)
	wantIn(t, got, "xl/worksheets/sheet1.xml", `<pageMargins left="2"`)
}
