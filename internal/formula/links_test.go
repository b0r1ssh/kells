package formula

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestLinksOf(t *testing.T) {
	t.Parallel()

	for f, want := range map[string]Links{
		"PrevSheet":                          {Names: []string{"PREVSHEET"}},
		`INDIRECT("'"&PrevSheet&"'!C6")`:     {Names: []string{"PREVSHEET"}},
		"Sales*2+Sheet2!Rate":                {Names: []string{"SALES", "RATE"}, Scoped: true},
		"Table1[Col]":                        {Tables: []TableRef{{Table: "Table1", First: "Col", Last: "Col"}}},
		"SUM(Table1[[#All],[It''s]])+[@Qty]": {Tables: []TableRef{{Table: "Table1", Items: []string{"#All"}, First: "It's", Last: "It's"}, {Items: []string{"#This Row"}, First: "Qty", Last: "Qty"}}},
		"[1]!Sales[Qty]+T[[a],[b],[c]]":      {Books: true, Tables: []TableRef{{Table: "T", First: "[[a],[b],[c]]", Last: "[[a],[b],[c]]"}}},
		"[1]Sheet1!A1+[12]!Total":            {Books: true, Names: []string{"TOTAL"}},
		"[2]":                                {Tables: []TableRef{{First: "2", Last: "2"}}},
		"[0]!Rate":                           {Self: true, Names: []string{"RATE"}},
		"'[1]My sheet'!$A$1:B2":              {Books: true},
		"'[file:///tmp/b.ods]S'!A1":          {Files: true},
		"'Sales' 'May'":                      {Files: true},
		`CELL("filename",!A1)`:               {Files: true, Bare: true},
		"SUM(A1:Last)":                       {Bare: true, Names: []string{"LAST"}},
		"SUM (A1:$B$2,A:A,$1:$3,2:4)":        {Bare: true},
		"'my sheet'!A1&Sheet2!$B2":           {},
		"SUM(Sheet1:Sheet3!A1:B2)":           {},
		"SUM(Sheet1!A:A,Sheet1!1:2)":         {},
		"IF(true,#N/A,1.5E-3)":               {},
		`"[1]"&"a""["`:                       {},
		"LET(x,1,x*2)+PI()%":                 {},
		"SUM({1,2;3,4})":                     {},
		"Sheet1!#REF!+#REF!":                 {},
	} {
		if got := LinksOf(f); !reflect.DeepEqual(got, want) {
			t.Errorf("LinksOf(%q) = %+v, want %+v", f, got, want)
		}
	}
}

func TestKnownStates(t *testing.T) {
	t.Parallel()

	k := Known{Names: map[string]bool{"RATE": true}}
	for f, want := range map[string]bool{"Rate*A1": true, "Other": false, "T[a]": false, "[1]S!A1": false, "'a' 'b'": false} {
		if got := k.States(f); got != want {
			t.Errorf("States(%q) = %v", f, got)
		}
	}
	k = Known{AnyName: true, Tables: tablesOf("T", "a", "b"), Books: true}
	for f, want := range map[string]bool{
		"Other": true, "T[a]": true, "t[[A]:[B]]": true, "T[#All]": true, "T[c]": false, "U[a]": false, "[@a]": true,
		"[1]S!A1": true, "'[b.xls]S'!A1": false,
	} {
		if got := k.States(f); got != want {
			t.Errorf("with all, States(%q) = %v", f, got)
		}
	}
}

func TestStated(t *testing.T) {
	t.Parallel()

	sh := &model.Sheet{Name: "S", Arrays: []model.CellRange{{Top: 1, Bottom: 2}, {Top: 4, Bottom: 5}}}
	formula := func(row, col int, f string, result float64) {
		c := model.Cell{Col: col, Type: model.FormulaCell, Text: f, Format: 3}
		if result != 0 {
			c.SetResult(model.Cell{Type: model.NumberCell, Number: result})
		}
		sh.SetCell(row, c)
	}
	formula(0, 0, "A9", 1)
	formula(0, 1, "Rate", 2)
	formula(0, 2, "Rate", 0) // a value unknown
	formula(1, 0, "T[a]", 3)
	formula(4, 0, "B1:B2", 4)
	for _, row := range []int{2, 5} {
		c := model.Cell{}
		c.SetResult(model.Cell{Type: model.TextCell, Text: "r"})
		sh.SetCell(row, c)
	}
	if got := Stated(sh, Known{AnyName: true, Tables: tablesOf("T", "a")}); got != sh {
		t.Error("a sheet whose formulas are all known was copied")
	}
	before := *sh.Cell(0, 1)
	got := Stated(sh, Known{})
	for _, c := range []struct {
		row, col int
		want     model.Cell
	}{
		{0, 0, *sh.Cell(0, 0)},
		{0, 1, model.Cell{Col: 1, Type: model.NumberCell, Number: 2, Format: 3}},
		{0, 2, *sh.Cell(0, 2)},
		{1, 0, model.Cell{Type: model.NumberCell, Number: 3, Format: 3}},
		{2, 0, model.Cell{Type: model.TextCell, Text: "r"}},
		{4, 0, *sh.Cell(4, 0)},
		{5, 0, *sh.Cell(5, 0)},
	} {
		if g := got.Cell(c.row, c.col); g == nil || *g != c.want {
			t.Errorf("cell %d, %d: %+v, want %+v", c.row, c.col, g, c.want)
		}
	}
	if want := sh.Arrays[1:]; !reflect.DeepEqual(got.Arrays, want) {
		t.Errorf("array formulas %v, want %v", got.Arrays, want)
	}
	if *sh.Cell(0, 1) != before || len(sh.Arrays) != 2 {
		t.Error("the sheet itself changed")
	}
	formula(7, 0, "SUM(t)", 5)
	if got := Stated(sh, Known{AnyName: true, Tables: tablesOf("T", "a")}).Cell(7, 0).Text; got != "SUM(T[])" {
		t.Errorf("a table alone is written %s", got)
	}
}

func TestRemoveSheet(t *testing.T) {
	t.Parallel()

	for f, want := range map[string]string{
		"Data!A1+1":                      "#REF!+1",
		"SUM(data!$A$1:B2,Data!A:A)":     "SUM(#REF!,#REF!)",
		"'Data'!A1&\"Data!A1\"":          "#REF!&\"Data!A1\"",
		"SUM(Data:Other!A1)+Data2!A1":    "SUM(#REF!)+Data2!A1",
		"SUM('First:Data'!A1)":           "SUM(#REF!)",
		"Data!Rate*2":                    "#REF!*2",
		"Data!#REF!":                     "#REF!",
		"[1]Data!A1+'[1]Data'!A1":        "[1]Data!A1+'[1]Data'!A1",
		"Data+Data(1)":                   "Data+Data(1)",
		"T[Data!A1]":                     "T[Data!A1]",
		"IF(A1>0,Other!A1,'My Data'!B2)": "IF(A1>0,Other!A1,'My Data'!B2)",
	} {
		if got := RemoveSheet(f, "Data"); got != want {
			t.Errorf("RemoveSheet(%q) = %q, want %q", f, got, want)
		}
	}
	if got := RemoveSheet("'It''s'!A1", "It's"); got != "#REF!" {
		t.Errorf("a quoted name: %q", got)
	}
}

func TestValidName(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"Sales": true, "_x.1": true, `\a`: true, "Été": true, "AB1": false, "A": true, "R1C1": false, "": false,
		"a b": false, "1a": false, "a-b": false, "a$": false, strings.Repeat("a", 256): false, "ABCD1": true,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v", name, got)
		}
	}
}

// TestFreeNames checks that the names Excel reads as cells take a "_", or more
// when the workbook has that name too, in the formulas as well.
func TestFreeNames(t *testing.T) {
	t.Parallel()

	sh := &model.Sheet{Name: "TAX2010", Tables: []*model.SheetTable{{Name: "Tab1", Range: model.CellRange{Bottom: 1}}}}
	cell := func(f string) model.Cell { return model.Cell{Type: model.FormulaCell, Text: f} }
	sh.SetCell(0, cell(`TAX2010*2+tax2010+TAX2010!A1+"TAX2010"+Rate`))
	sh.SetCell(1, cell("SUM(Tab1[Qty])+LOG10(R1C1)+A1"))
	wb := &model.Workbook{Sheets: []*model.Sheet{sh}, Names: []model.Name{
		{Name: "TAX2010", Formula: "1"}, {Name: "_Tax2010", Formula: "2"}, {Name: "tax2010", Sheet: sh, Formula: "3"},
		{Name: "R1C1", Formula: "TAX2010+1"}, {Name: "Rate", Formula: "4"},
	}}
	FreeNames(wb)
	names := make([]string, len(wb.Names))
	for i, n := range wb.Names {
		names[i] = n.Name
	}
	if want := []string{"__TAX2010", "_Tax2010", "__TAX2010", "_R1C1", "Rate"}; !slices.Equal(names, want) || sh.Tables[0].Name != "_Tab1" {
		t.Errorf("names %q and table %q, want %q and _Tab1", names, sh.Tables[0].Name, want)
	}
	for f, want := range map[string]string{
		sh.Cell(0, 0).Text:  `__TAX2010*2+__TAX2010+TAX2010!A1+"TAX2010"+Rate`,
		sh.Cell(1, 0).Text:  "SUM(_Tab1[Qty])+LOG10(_R1C1)+A1",
		wb.Names[3].Formula: "__TAX2010+1",
	} {
		if f != want {
			t.Errorf("formula %s, want %s", f, want)
		}
	}
	// Without such a name, all stays.
	wb = &model.Workbook{Names: []model.Name{{Name: "Rate", Formula: "A1"}}}
	if FreeNames(wb); wb.Names[0] != (model.Name{Name: "Rate", Formula: "A1"}) {
		t.Errorf("a name no reference became %+v", wb.Names[0])
	}
}
