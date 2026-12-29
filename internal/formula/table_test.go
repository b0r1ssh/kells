package formula

import (
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// tableSheet returns the sheet called sheet with a table called name at B2,
// whose columns are of these names, of three rows of data between a header and
// a total row.
func tableSheet(sheet, name string, columns ...string) *model.Sheet {
	t := &model.SheetTable{
		Name: name, Range: model.CellRange{Top: 1, Left: 1, Bottom: 5, Right: len(columns)},
		Look: model.TableLook{HeaderRow: true, TotalRow: true}, Columns: make([]model.SheetColumn, len(columns)),
	}
	sh := &model.Sheet{Name: sheet, Tables: []*model.SheetTable{t}}
	for i, c := range columns {
		sh.SetCell(1, model.Cell{Col: i + 1, Type: model.TextCell, Text: c})
	}
	return sh
}

// tablesOf returns the tables of a workbook of one table: see tableSheet.
func tablesOf(name string, columns ...string) Tables {
	return TablesOf([]*model.Sheet{tableSheet("S", name, columns...)})
}

func TestTableRefs(t *testing.T) {
	t.Parallel()

	// The references as Excel writes them, and others it reads as the same.
	for want, others := range map[string][]string{
		"T[Qty]":                         {"T[[Qty]]"},
		"T[Unit price]":                  {"T[[Unit price]]"},
		"T[[ Qty ]]":                     {"T[ Qty ]"},
		"T[[#This Row],[Qty]]":           {"T[@Qty]", "T[@[Qty]]", "T[[#this row], [Qty]]"},
		"T[[#This Row],[Qty]:[Price]]":   {"T[@[Qty]:[Price]]"},
		"T[#This Row]":                   {"T[@]"},
		"T[#Headers]":                    {"T[#HEADERS]", "T[[#Headers]]"},
		"T[[#Headers],[#Data],[Qty]]":    {"T[ [#Headers],[#Data] , [Qty] ]"},
		"T[[Qty]:[Price]]":               nil,
		"T[It''s '[a'] '# '@]":           {"T[[It''s '[a'] '# '@]]"},
		"T[calc='#*'#]":                  {"T[[calc='#*'#]]"},
		"T[[#Totals],[Été (€)]]":         nil,
		"SUM(T)":                         nil,
		"SUM(T[Qty],T[Price])*T[[#All]]": nil,
	} {
		for _, f := range append(others, want) {
			got := MapTables(f, func(r TableRef) (string, bool) { return r.String(), true })
			if want := strings.ReplaceAll(want, "T[[#All]]", "T[#All]"); got != want {
				t.Errorf("%s: %s, want %s", f, got, want)
			}
		}
	}
	// What is no reference to a table of the workbook stays.
	for _, f := range []string{
		`"T[Qty]"&'T'!A1`, "[1]!T[Qty]", "[1]Sheet1!T[Qty]", "'[1]My sheet'!T[Qty]", "Sheet1!T[Qty]", "SUM(A1:B2,C:C,1:2)", "SUM(A:B)", "T(1)", "#REF!",
		"T[", "T[[a],[b],[c]]", "T[[a]b]", "T[[a],b]", "1.5E+3+#N/A",
		"LET(t,1,T+1)", "LAMBDA(a,T,T+a)(1,2)", "SUM(T:Sheet2!B2)+SUM(T:Sheet2!Rate)",
	} {
		if got := MapTables(f, func(TableRef) (string, bool) { return "?", true }); got != f {
			t.Errorf("%s became %s", f, got)
		}
	}
}

func TestResolveTables(t *testing.T) {
	t.Parallel()

	sales := tableSheet("Sales 1", "Sales", "Item", "Qty", "Price")
	other := &model.Sheet{Name: "Other"}
	bare := tableSheet("Bare", "Bare", "a", "b")
	bare.Tables[0].Look = model.TableLook{}
	bare.Tables[0].Columns = []model.SheetColumn{{Name: "Column1"}, {Name: "Column2"}}
	ts := TablesOf([]*model.Sheet{sales, other, bare})
	own := sales.Tables[0]
	for _, tt := range []struct {
		f     string
		sheet *model.Sheet
		row   int
		own   *model.SheetTable
		want  string
	}{
		{"SUM(Sales[Qty])", sales, 0, nil, "SUM($C$3:$C$5)"},
		{"SUM(sales[QTY])", other, 0, nil, "SUM('Sales 1'!$C$3:$C$5)"},
		{"SUM(Sales)", other, 0, nil, "SUM('Sales 1'!$B$3:$D$5)"},
		{"SUM([Qty])", sales, 5, own, "SUM($C$3:$C$5)"},
		{"[@Qty]*[@Price]", sales, 3, own, "$C4*$D4"},
		{"Sales[[#This Row],[Qty]:[Price]]", sales, 4, nil, "$C5:$D5"},
		{"Sales[@Qty]", sales, 9, nil, "#VALUE!"},
		{"Sales[@Qty]", other, 3, nil, "#VALUE!"},
		{"Sales[#Headers]", sales, 9, nil, "$B$2:$D$2"},
		{"Sales[[#Totals],[Qty]]", sales, 9, nil, "$C$6"},
		{"Sales[[#Data],[#Totals],[Qty]]", sales, 9, nil, "$C$3:$C$6"},
		{"Sales[[#Headers],[#Data],[Qty]]", sales, 9, nil, "$C$2:$C$5"},
		{"Sales[#All]", sales, 9, nil, "$B$2:$D$6"},
		{"Sales[[Price]:[Qty]]", sales, 9, nil, "$C$3:$D$5"},
		{"Sales[Cost]", sales, 9, nil, "#REF!"},
		{"Bare[Column2]", bare, 9, nil, "$C$2:$C$6"},
		{"Bare[[#Headers],[Column2]]", bare, 9, nil, "#REF!"},
		{"Bare[#Totals]", bare, 9, nil, "#REF!"},
		{"Lost[Qty]+Rate", sales, 9, nil, "Lost[Qty]+Rate"},
		{"SUM(Sales[Qty])", nil, 0, nil, "SUM('Sales 1'!$C$3:$C$5)"}, // of a name
		{"LET(sales,Sales[Qty],SUM(sales)+1)", sales, 9, nil, "LET(sales,$C$3:$C$5,SUM(sales)+1)"},
	} {
		if got := ts.Resolve(tt.f, tt.sheet, tt.row, tt.own); got != tt.want {
			t.Errorf("%s at row %d is %s, want %s", tt.f, tt.row, got, tt.want)
		}
	}

	for f, want := range map[string]string{
		"SUM([qty])":          "SUM(Sales[qty])",
		"[@Qty]":              "Sales[[#This Row],[Qty]]",
		"sales[#All]":         "Sales[#All]",
		"Sales[Cost]+1":       "#REF!+1",
		"Lost[Qty]":           "#REF!",
		"SUM(Lost)":           "SUM(Lost)",
		"SUM(sales)+Sales[]":  "SUM(Sales[])+Sales[]",
		`"[Qty]"&[1]!Lost[a]`: `"[Qty]"&[1]!Lost[a]`,
		"SUM(A1:B2)":          "SUM(A1:B2)",
		"LET(sales,1,sales)":  "LET(sales,1,sales)",
	} {
		if got := ts.Written(f, own); got != want {
			t.Errorf("%s is written %s, want %s", f, got, want)
		}
	}
}

func TestRenamedTables(t *testing.T) {
	t.Parallel()

	sh := tableSheet("S", "Sales", "Item", "Qty", "Price")
	table := sh.Tables[0]
	old := *table
	before := TableOf(sh, &old)
	table.Name = "Ventes"
	sh.Cell(1, 2).Text = "Quantité (u)"
	after := TableOf(sh, table)
	inside := Place{Sheet: sh, Row: 3, Table: table}
	for f, want := range map[string]string{
		"SUM(Sales[Qty])":               "SUM(Ventes[Quantité (u)])",
		"SUM(sales)":                    "SUM(Ventes)",
		"Sales[[#This Row],[Qty]]*2":    "Ventes[[#This Row],[Quantité (u)]]*2",
		"Sales[[Item]:[QTY]]":           "Ventes[[Item]:[Quantité (u)]]",
		"[@Qty]*[@Price]":               "[[#This Row],[Quantité (u)]]*[@Price]",
		"Other[Qty]+Qty+\"Sales[Qty]\"": "Other[Qty]+Qty+\"Sales[Qty]\"",
		"LET(sales,Sales[Qty],sales)":   "LET(sales,Ventes[Quantité (u)],sales)",
	} {
		if got := Renamed(f, before, after, inside); got != want {
			t.Errorf("%s became %s, want %s", f, got, want)
		}
	}
	if got := Renamed("[@Qty]", before, after, Place{Sheet: sh}); got != "[@Qty]" {
		t.Errorf("a reference out of the table became %s", got)
	}

	// The table moves to the columns from the second one on.
	table.Range.Left, table.Range.Right = 2, 4
	sh.SetCell(1, model.Cell{Col: 4, Type: model.TextCell, Text: "Item"})
	after = TableOf(sh, table)
	for f, want := range map[string]string{
		"SUM(Sales[Price])":         "SUM(Ventes[Price])",
		"SUM(Sales[Item])":          "SUM($B$3:$B$5)", // no longer in it
		"Sales[[Item]:[Qty]]":       "$B$3:$C$5",
		"Sales[[#This Row],[Item]]": "$B4",
		"Sales[[Qty]:[Price]]":      "Ventes[[Quantité (u)]:[Price]]",
	} {
		if got := Renamed(f, before, after, inside); got != want {
			t.Errorf("of other cells, %s became %s, want %s", f, got, want)
		}
	}
}

func TestRemovedTables(t *testing.T) {
	t.Parallel()

	for f, want := range map[string]string{
		"SUM(Sales[Qty])+sales[@Item]": "SUM(#REF!)+#REF!", "SUM(Sales)": "SUM(#REF!)", "[Qty]+Lost[Qty]+A1": "[Qty]+Lost[Qty]+A1",
	} {
		if got := tablesOf("Sales", "Item", "Qty").Removed(f); got != want {
			t.Errorf("%s became %s, want %s", f, got, want)
		}
	}
}

func TestSubtotal(t *testing.T) {
	t.Parallel()

	st := TableOf(tableSheet("S", "Sales", "Item", "Qty"), tableSheet("S", "Sales", "Item", "Qty").Tables[0])
	for f, want := range map[string]int{
		"SUBTOTAL(109,Sales[Qty])": 109, "subtotal( 101 , [Qty] )": 101, "SUBTOTAL(103,[QTY])": 103,
		"SUBTOTAL(109,$C$3:$C$5)": 109, "SUBTOTAL(109,C3:C5)": 109, "SUBTOTAL(109,C3:C6)": 0,
		"SUBTOTAL(109,Sales[Item])": 0, "SUBTOTAL(109,Other[Qty])": 0, "SUBTOTAL(109,Sales[[#All],[Qty]])": 0, "SUBTOTAL(109,Sales)": 0,
		"SUM(Sales[Qty])": 0, "SUBTOTAL(109,Sales[Qty])+1": 0, "SUBTOTAL(109,Sales[Qty],Sales[Item])": 0, "SUBTOTAL(x,Sales[Qty])": 0,
	} {
		if got := st.Subtotal(f, 1); got != want {
			t.Errorf("%s: %d, want %d", f, got, want)
		}
	}
}

func TestEdit(t *testing.T) {
	t.Parallel()

	sh := tableSheet("S", "Sales", "Item", "Qty")
	table := sh.Tables[0]
	table.Columns[1].Formula = "[a]"
	in, out := model.Cell{Col: 2, Type: model.FormulaCell, Text: "[a]"}, model.Cell{Col: 9, Type: model.FormulaCell, Text: "[a]"}
	in.SetResult(model.Cell{Type: model.NumberCell, Number: 1})
	out.SetResult(model.Cell{Type: model.NumberCell, Number: 2})
	sh.SetCell(3, in)
	sh.SetCell(3, out)
	wb := &model.Workbook{Sheets: []*model.Sheet{sh}, Names: []model.Name{{Name: "N", Formula: "[a]"}}}
	var places []Place
	Edit(wb, false, func(f string, at Place) string {
		places = append(places, at)
		if at.Table != nil {
			return "[b]"
		}
		return f
	})
	if want := []Place{{sh, 3, table}, {sh, 3, nil}, {sh, 2, table}, {}}; len(places) != 4 || places[0] != want[0] || places[1] != want[1] ||
		places[2] != want[2] || places[3] != want[3] {
		t.Errorf("formulas at %v, want %v", places, want)
	}
	if c := sh.Cell(3, 2); c.Text != "[b]" || c.Result != model.NoValue {
		t.Errorf("a formula changed is %+v", c)
	}
	if c := sh.Cell(3, 9); c.Text != "[a]" || c.Result != model.NumberCell {
		t.Errorf("one that stays is %+v", c)
	}
	Edit(wb, true, func(f string, _ Place) string { return f + "+0" })
	if c := sh.Cell(3, 9); c.Text != "[a]+0" || c.Result != model.NumberCell || table.Columns[1].Formula != "[b]+0" || wb.Names[0].Formula != "[a]+0" {
		t.Errorf("formulas of the same value: %+v, %q, %q", c, table.Columns[1].Formula, wb.Names[0].Formula)
	}
}

func TestSettleTables(t *testing.T) {
	t.Parallel()

	table := func(name string, top int) *model.SheetTable {
		return &model.SheetTable{Name: name, Range: model.CellRange{Top: top, Bottom: top + 1}, Look: model.TableLook{HeaderRow: true}}
	}
	wb := &model.Workbook{
		Names: []model.Name{{Name: "Rate"}},
		Sheets: []*model.Sheet{
			{Name: "S", Tables: []*model.SheetTable{table("rate", 0), table("My table", 2), table("A1", 4), table("", 6), table("T", 8), table("Lost", 9)}},
			{Tables: []*model.SheetTable{table("t", 0), table("T", 2), table("Table", 4), table(strings.Repeat("a", 300), 6)}},
		},
	}
	const f = "SUM(Lost)+SUM(Lost[Column1])+SUM(T)"
	wb.Sheets[0].SetCell(20, model.Cell{Type: model.FormulaCell, Text: f, Result: model.NumberCell, Number: 1})
	wb.Sheets[1].SetCell(20, model.Cell{Type: model.FormulaCell, Text: f})
	SettleTables(wb)
	if c := wb.Sheets[0].Cell(20, 0); c.Text != "SUM($A$11)+SUM($A$11)+SUM(T)" || c.Number != 1 {
		t.Errorf("a formula that refers to a table left out is %+v", c)
	}
	if c := wb.Sheets[1].Cell(20, 0); c.Text != "SUM(S!$A$11)+SUM(S!$A$11)+SUM(T)" {
		t.Errorf("that of another sheet is %+v", c)
	}
	var got []string
	for _, sh := range wb.Sheets {
		for _, t := range sh.Tables {
			got = append(got, t.Name)
		}
	}
	want := "rate_2 My_table _A1 Table T t_2 T_3 Table_2 " + strings.Repeat("a", 250)
	if s := strings.Join(got, " "); s != want {
		t.Errorf("tables %s, want %s", s, want)
	}
}

// A formula of a total row that is but a value is this value.
func TestSettleTotals(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, 12, 24, 18, 30, 0, 0, time.UTC)
	number, date := model.Cell{Type: model.NumberCell, Number: 42}, model.Cell{Type: model.DateCell, Time: day}
	yes, text := model.Cell{Type: model.BoolCell, Bool: true}, model.Cell{Type: model.TextCell, Text: "42"}
	for i, tt := range []struct {
		formula string
		result  model.Cell
		value   bool
	}{
		{"42", number, true}, {"-4.25E+1", number, true}, {"46380.7708333333", date, true}, {"TRUE", yes, true}, {"true", yes, true},
		{"42%", number, false}, {"C3", number, false}, {"Inf", number, false}, {"nan", number, false}, {"Yes", yes, false},
		{"42", text, false}, {"42", model.Cell{}, false},
	} {
		for _, in := range []string{"total row", "array", "data"} {
			sh := &model.Sheet{Name: "S", Tables: []*model.SheetTable{{Name: "T", Range: model.CellRange{Top: 1, Left: 2, Bottom: 5, Right: 3}, Look: model.TableLook{TotalRow: in != "data"}}}}
			c := model.Cell{Col: 3, Type: model.FormulaCell, Text: tt.formula, Format: 7}
			c.SetResult(tt.result)
			sh.SetCell(5, c)
			if in == "array" {
				sh.Arrays = []model.CellRange{{Top: 5, Left: 3, Bottom: 5, Right: 3}}
			}
			SettleTables(&model.Workbook{Sheets: []*model.Sheet{sh}})
			want := c
			if tt.value && in == "total row" {
				want = tt.result
				want.Col, want.Format = 3, 7
			}
			if got := *sh.Cell(5, 3); got != want {
				t.Errorf("%d: %s in the %s is %+v, want %+v", i, tt.formula, in, got, want)
			}
		}
	}
}
