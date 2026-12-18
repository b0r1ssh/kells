package kells

import (
	"bytes"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/formula"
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
