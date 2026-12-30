package kells

import (
	"bytes"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
)

func TestCheckFormula(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"SUM(A1:A3)":            "SUM(A1:A3)",
		" =SUM(A1:A3) ":         "SUM(A1:A3)",
		`IF(A1>1,"a ("")","b")`: `IF(A1>1,"a ("")","b")`,
		`'O''Brien (2)'!A1*2`:   `'O''Brien (2)'!A1*2`,
		"SUM({1,2;3,4})":        "SUM({1,2;3,4})",
		"Table1[Col]":           "Table1[Col]",
		"A1\n+A2":               "A1\n+A2",
	} {
		got, err := checkFormula(in)
		if err != nil || got != want {
			t.Errorf("checkFormula(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "=", " = ", "SUM(A1", "SUM(A1))", `"open`, "'Sheet!A1", "{1,2", "A1]", "(]", strings.Repeat("A", formula.MaxLength+1)} {
		if _, err := checkFormula(in); err == nil {
			t.Errorf("checkFormula(%q) succeeded", in)
		}
	}
}

func TestFormulas(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellFormula("A4", "=SUM(A1:A3)"))
	if f, ok := s.CellFormula("A4"); !ok || f != "SUM(A1:A3)" {
		t.Errorf("CellFormula(A4) = %q, %v", f, ok)
	}
	if c, _ := s.Cell("A4"); c.Type != FormulaCell || c.Formula != "SUM(A1:A3)" || c.Type.String() != "formula" {
		t.Errorf("Cell(A4) = %+v", c)
	}
	if text, _ := s.CellText("A4"); text != "=SUM(A1:A3)" {
		t.Errorf("CellText(A4) = %q", text)
	}
	if _, ok := s.CellFormula("A5"); ok {
		t.Error("an empty cell holds a formula")
	}
	check(t, s.SetCellNumber("A4", 3)) // a value in the place of the formula
	if _, ok := s.CellFormula("A4"); ok {
		t.Error("SetCellNumber kept the formula")
	}
	for name, err := range map[string]error{
		"bad ref":     s.SetCellFormula("A0", "1"),
		"empty":       s.SetCellFormula("A1", "="),
		"open paren":  s.SetCellFormula("A1", "SUM(A1"),
		"array range": s.SetArrayFormula("A1:", "1"),
		"bad array":   s.SetArrayFormula("B1:B2", "(1"),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestArrayFormulas(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellNumber("C2", 7))
	r, _ := s.Range("C2")
	r.SetBold(true)
	check(t, s.SetArrayFormula("C1:C3", "A1:A3*B1:B3"))
	for _, ref := range []string{"C1", "C2", "C3"} {
		rng, f, ok := s.ArrayFormula(ref)
		if !ok || rng != "C1:C3" || f != "A1:A3*B1:B3" {
			t.Errorf("ArrayFormula(%s) = %q, %q, %v", ref, rng, f, ok)
		}
	}
	if f, ok := s.CellFormula("C1"); !ok || f != "A1:A3*B1:B3" {
		t.Errorf("CellFormula(C1) = %q, %v", f, ok)
	}
	// The other cells show results: their values cleared, formats kept.
	if c, _ := s.Cell("C2"); c.Type != EmptyCell {
		t.Errorf("C2 kept %+v", c)
	}
	if on, _ := r.Bold(); !on {
		t.Error("C2 lost its format")
	}
	if _, _, ok := s.ArrayFormula("C4"); ok {
		t.Error("C4 in an array")
	}
	if s.SetCellText("C2", "x") == nil {
		t.Error("a value in the results of an array formula")
	}
	if s.SetArrayFormula("C3:D4", "1") == nil {
		t.Error("an array formula over another")
	}
	check(t, s.SetArrayFormula("C1:C3", "A1:A3+1")) // the same range: replaced
	if _, f, _ := s.ArrayFormula("C2"); f != "A1:A3+1" {
		t.Errorf("replaced formula %q", f)
	}
	check(t, s.SetCellText("C1", "x")) // a value in the place of the formula
	if _, _, ok := s.ArrayFormula("C2"); ok {
		t.Error("the array formula stayed")
	}
	check(t, s.SetCellText("C2", "free"))
}

// formulasWorkbook returns a workbook of every formula S4 writes.
func formulasWorkbook(t *testing.T, format Format) *Workbook {
	t.Helper()

	book, _ := NewWorkbook(format)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellNumber("A1", 2))
	check(t, s.SetCellFormula("A4", `IF(SUM(A1:A3)>1,"big",CONCAT("a","b"))`))
	check(t, s.SetArrayFormula("C1:C3", "A1:A3*B1:B3"))
	check(t, s.SetCellFormula("D1", `'Other sheet'!A1*2`))
	return book
}

func TestFormulasWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Xlsx: {
			"xl/workbook.xml": {`</sheets><calcPr calcId="0" fullCalcOnLoad="1"/></workbook>`},
			"xl/worksheets/sheet1.xml": {
				// Newer functions take the prefix of xlsx files; no values.
				`<c r="A4"><f>IF(SUM(A1:A3)&gt;1,"big",_xlfn.CONCAT("a","b"))</f></c>`,
				`<c r="C1"><f t="array" ref="C1:C3">A1:A3*B1:B3</f></c>`,
				`<c r="D1"><f>'Other sheet'!A1*2</f></c>`,
			},
		},
		Ods: {
			"content.xml": {
				`xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2"`,
				`<table:table-cell table:formula="of:=IF(SUM([.A1:.A3])&gt;1;&quot;big&quot;;COM.MICROSOFT.CONCAT(&quot;a&quot;;&quot;b&quot;))"/>`,
				`<table:table-cell table:formula="of:=[.A1:.A3]*[.B1:.B3]" table:number-matrix-columns-spanned="1" table:number-matrix-rows-spanned="3"/>`,
				`<table:table-cell table:formula="of:=[$'Other sheet'.A1]*2"/>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := formulasWorkbook(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
	// A workbook without formulas asks for no computing.
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		s, _ := book.AddSheet("Data")
		check(t, s.SetCellNumber("A1", 1))
		var b bytes.Buffer
		check(t, book.Write(&b))
		got, _ := readZip(t, b.Bytes())
		if bytes.Contains(got["xl/workbook.xml"], []byte("calcPr")) || bytes.Contains(got["content.xml"], []byte("xmlns:of=")) {
			t.Errorf("%v: formula settings without formulas", format)
		}
	}
}

// TestFormulaResults checks that the results of formulas stay in a saved file as
// long as nothing they may depend on changes.
func TestFormulaResults(t *testing.T) {
	t.Parallel()

	calculated := func(format Format) (*Workbook, *Sheet) {
		wb, err := NewWorkbook(format)
		check(t, err)
		s, err := wb.AddSheet("Data")
		check(t, err)
		_, err = wb.AddSheet("Other")
		check(t, err)
		for i, name := range []string{"Item", "Pen", "Cup"} {
			check(t, s.SetCellText(cellRef(i, 0), name))
		}
		_, err = s.AddTable("A1:A3", "Items")
		check(t, err)
		check(t, s.SetCellFormula("C1", "COUNTA(A1:A3)"))
		s.model.Cell(0, 2).SetResult(model.Cell{Type: model.NumberCell, Number: 3})
		wb.model.Calculated = true
		wb = resaved(t, wb)
		return wb, wb.Sheets()[0]
	}
	range1 := func(s *Sheet, ref string) *Range {
		r, err := s.Range(ref)
		check(t, err)
		return r
	}
	for _, tt := range []struct {
		name  string
		edit  func(wb *Workbook, s *Sheet) error
		stays bool
	}{
		{"nothing", func(*Workbook, *Sheet) error { return nil }, true},
		{"a format", func(_ *Workbook, s *Sheet) error { range1(s, "A1:C3").SetBold(true); return nil }, true},
		{"a width", func(_ *Workbook, s *Sheet) error { return s.SetColumnWidth("A", Cm(3)) }, true},
		{"a row shown already", func(_ *Workbook, s *Sheet) error { return s.SetRowHidden(2, false) }, true},
		{"the same dates", func(wb *Workbook, _ *Sheet) error { return wb.SetDate1904(false) }, true},
		{"an empty cell cleared", func(_ *Workbook, s *Sheet) error { return s.ClearCell("E9") }, true},
		{"a value", func(_ *Workbook, s *Sheet) error { return s.SetCellText("A2", "Ink") }, false},
		{"a formula", func(_ *Workbook, s *Sheet) error { return s.SetCellFormula("D1", "C1") }, false},
		{"an array formula", func(_ *Workbook, s *Sheet) error { return s.SetArrayFormula("D1:D3", "A1:A3") }, false},
		{"a cell cleared", func(_ *Workbook, s *Sheet) error { return s.ClearCell("A2") }, false},
		{"a range cleared", func(_ *Workbook, s *Sheet) error { return range1(s, "A2:A3").Clear() }, false},
		{"a row hidden", func(_ *Workbook, s *Sheet) error { return s.SetRowHidden(2, true) }, false},
		{"dates from 1904", func(wb *Workbook, _ *Sheet) error { return wb.SetDate1904(true) }, false},
		{"a sheet added", func(wb *Workbook, _ *Sheet) error { _, err := wb.AddSheet("New"); return err }, false},
		{"a sheet removed", func(wb *Workbook, _ *Sheet) error { return wb.RemoveSheet("Other") }, false},
		{"a table added", func(_ *Workbook, s *Sheet) error { _, err := s.AddTable("E1:E3", "T"); return err }, false},
		{"a table moved", func(_ *Workbook, s *Sheet) error { return s.Tables()[0].SetRef("A1:A4") }, false},
		{"a total row", func(_ *Workbook, s *Sheet) error { return s.Tables()[0].SetTotalRow(true) }, false},
	} {
		for _, format := range []Format{Xlsx, Ods} {
			wb, s := calculated(format)
			check(t, tt.edit(wb, s))
			want := Cell{Type: FormulaCell, Formula: "COUNTA(A1:A3)"}
			if tt.stays {
				want.Result, want.Number = NumberCell, 3
			}
			if got, err := resaved(t, wb).Sheets()[0].Cell("C1"); err != nil || got != want {
				t.Errorf("%v, %s: %+v, %v, want %+v", format, tt.name, got, err, want)
			}
		}
	}
}
