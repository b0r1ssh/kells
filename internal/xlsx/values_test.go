package xlsx

import (
	"fmt"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadNumbers checks the numbers of cells, those a number format of
// dates makes dates and those that are none.
func TestReadNumbers(t *testing.T) {
	t.Parallel()

	const none = -1e9
	for _, tt := range []struct {
		value  string
		date   time.Time
		number float64
	}{
		{"0.5", time.Date(1899, 12, 31, 12, 0, 0, 0, time.UTC), 0.5},
		{" 46385.25 ", time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC), 46385.25},
		{"60.5", time.Time{}, 60.5}, // of 29 February 1900
		{"1e10", time.Time{}, 1e10},
		{"NaN", time.Time{}, none},
		{"-Inf", time.Time{}, none},
		{"1,5", time.Time{}, none},
	} {
		for _, code := range []string{"", "[h]:mm"} {
			wb := &model.Workbook{}
			wb.Sheets = []*model.Sheet{{Name: "A", Rows: []model.Row{{Cells: []model.Cell{
				{Type: model.NumberCell, Number: 7, Format: wb.FormatID(model.CellFormat{NumFmt: code})},
			}}}}}
			parts := partsOf(t, wb)
			change(t, parts, "xl/worksheets/sheet1.xml", "<v>7</v>", "<v>"+tt.value+"</v>")
			want := model.Cell{Type: model.NumberCell, Number: tt.number}
			switch {
			case tt.number == none:
				want = model.Cell{}
			case code != "" && !tt.date.IsZero():
				want = model.Cell{Type: model.DateCell, Time: tt.date}
			}
			var got model.Cell
			if c := bookOf(t, parts).Sheets[0].Cell(0, 0); c != nil {
				got = *c
			}
			if got.Type != want.Type || got.Number != want.Number || !got.Time.Equal(want.Time) {
				t.Errorf("%q as %q: %+v, want %+v", tt.value, code, got, want)
			}
		}
	}
}

// TestResults checks that the results of formulas are written with them, and
// read back, as long as they are those of the cells of the workbook.
func TestResults(t *testing.T) {
	t.Parallel()

	wb := &model.Workbook{Calculated: true}
	date := wb.FormatID(model.CellFormat{NumFmt: "yyyy-mm-dd"})
	day := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	sh := &model.Sheet{Name: "A", Arrays: []model.CellRange{{Top: 0, Left: 0, Bottom: 1, Right: 0}}}
	wb.Sheets = []*model.Sheet{sh}
	tests := []struct {
		result model.Cell
		want   string // the cell, but for its reference
	}{
		{model.Cell{Type: model.NumberCell, Number: 1.5}, `><f t="array" ref="A1:A2">B1</f><v>1.5</v></c>`},
		{model.Cell{Type: model.TextCell, Text: "of the array"}, ` t="str"><v>of the array</v></c>`},
		{model.Cell{Type: model.TextCell, Text: "a_x0041_"}, ` t="str"><f>B3</f><v>a_x005F_x0041_</v></c>`},
		{model.Cell{Type: model.TextCell}, ` t="str"><f>B4</f><v/></c>`},
		{model.Cell{Type: model.TextCell, Text: "#N/A"}, ` t="e"><f>B5</f><v>#N/A</v></c>`},
		{model.Cell{Type: model.BoolCell, Bool: true}, ` t="b"><f>B6</f><v>1</v></c>`},
		{model.Cell{Type: model.BoolCell}, ` t="b"><f>B7</f><v>0</v></c>`},
		{model.Cell{Type: model.DateCell, Time: day, Format: date}, ` s="1"><f>B8</f><v>46385.5</v></c>`},
		{model.Cell{}, `><f>B9</f></c>`},
		{model.Cell{Type: model.TextCell, Text: "Err:502"}, `><f>B10</f></c>`}, // of LibreOffice
	}
	for i, tt := range tests {
		c := model.Cell{Format: tt.result.Format, Type: model.FormulaCell, Text: fmt.Sprint("B", i+1)}
		if i == 1 {
			c = model.Cell{}
		}
		c.SetResult(tt.result)
		sh.SetCell(i, c)
	}
	parts := partsOf(t, wb)
	read := bookOf(t, parts)
	for i, tt := range tests {
		holds(t, parts, "xl/worksheets/sheet1.xml", fmt.Sprintf(`<c r="A%d"%s`, i+1, tt.want))
		want := *sh.Cell(i, 0)
		if tt.result.Text == "Err:502" {
			want.SetResult(model.Cell{})
		}
		if got := read.Sheets[0].Cell(i, 0); *got != want {
			t.Errorf("A%d: %+v, want %+v", i+1, *got, want)
		}
	}
	holds(t, parts, "xl/workbook.xml", `<calcPr calcId="0"/>`)
	if !read.Calculated {
		t.Error("the results read are not those of the cells")
	}
	// A file may say they are not.
	for _, says := range []string{`fullCalcOnLoad="1"`, `calcCompleted="0"`} {
		change(t, parts, "xl/workbook.xml", `<calcPr calcId="0"/>`, `<calcPr `+says+`/>`)
		if read := bookOf(t, parts); read.Calculated || read.Sheets[0].Cell(0, 0).Number != 1.5 {
			t.Errorf("%s: calculated %v, %+v", says, read.Calculated, read.Sheets[0].Cell(0, 0))
		}
		change(t, parts, "xl/workbook.xml", `<calcPr `+says+`/>`, `<calcPr calcId="0"/>`)
	}
	// Those of cells changed since are left to Excel.
	wb.Calculated = false
	parts = partsOf(t, wb)
	holds(t, parts, "xl/worksheets/sheet1.xml", `<f t="array" ref="A1:A2">B1</f></c>`, `<c r="A2"/>`, `<c r="A3"><f>B3</f></c>`)
	holds(t, parts, "xl/workbook.xml", `<calcPr calcId="0" fullCalcOnLoad="1"/>`)
}
