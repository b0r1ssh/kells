package ods

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadNumbers checks the numbers and the times of cells: a time is the
// days since the start of the calendar, as Excel counts it, and a number
// when no date is as many days from there.
func TestReadNumbers(t *testing.T) {
	t.Parallel()

	const none = -1e9
	date := func(y int, m time.Month, d, hour, minute, ms int) time.Time {
		return time.Date(y, m, d, hour, minute, 0, ms*1e6, time.UTC)
	}
	for _, tt := range []struct {
		attrs  string
		date   time.Time
		number float64
	}{
		{`office:value-type="time" office:time-value="PT12H30M00S"`, date(1899, 12, 31, 12, 30, 0), 0},
		{`office:value-type="time" office:time-value="PT36H00M00S"`, date(1900, 1, 1, 12, 0, 0), 0},
		{`office:value-type="time" office:time-value="P1DT12H"`, date(1900, 1, 1, 12, 0, 0), 0},
		{`office:value-type="time" office:time-value="PT0.25S"`, date(1899, 12, 31, 0, 0, 250), 0},
		{`office:value-type="time" office:time-value="-PT06H00M00S"`, date(1899, 12, 30, 18, 0, 0), 0},
		{`office:value-type="time" office:time-value="PT1072453H30M00S"`, date(2022, 5, 4, 13, 30, 0), 0}, // the time of a date
		{`office:value-type="time" office:time-value="PT1452H"`, time.Time{}, 60.5},                       // of 29 February 1900
		{`office:value-type="time" office:time-value="PT240000000H"`, time.Time{}, 1e7},
		{`office:value-type="time" office:time-value="P1M"`, time.Time{}, none},
		{`office:value-type="time" office:time-value="12:30"`, time.Time{}, none},
		{`office:value-type="time" office:time-value="PT1.5.2H"`, time.Time{}, none},
		{`office:value-type="date" office:date-value="1899-12-30T12:30:00"`, date(1899, 12, 31, 12, 30, 0), 0}, // the first day, that Excel has a day later
		{`office:value-type="date" office:date-value="1899-12-29"`, date(1899, 12, 29, 0, 0, 0), 0},
		{`office:value-type="float" office:value="-1.5e3"`, time.Time{}, -1500},
		{`office:value-type="float" office:value="NaN"`, time.Time{}, none},
		{`office:value-type="float" office:value="Infinity"`, time.Time{}, none},
		{`office:value-type="float" office:value=""`, time.Time{}, none},
	} {
		sh := sheetOf(t, "", `<table:table-row><table:table-cell `+tt.attrs+`/></table:table-row>`)
		c := sh.Cell(0, 0)
		switch {
		case tt.number == none:
			if c != nil {
				t.Errorf("%s: %+v", tt.attrs, *c)
			}
		case c == nil:
			t.Errorf("%s: no value", tt.attrs)
		case !tt.date.IsZero():
			if c.Type != model.DateCell || !c.Time.Equal(tt.date) {
				t.Errorf("%s: %+v, want %v", tt.attrs, *c, tt.date)
			}
		case c.Type != model.NumberCell || c.Number != tt.number:
			t.Errorf("%s: %+v, want %v", tt.attrs, *c, tt.number)
		}
	}
}

// TestWriteNumbers checks that the number format of a cell makes the type
// of its value, a number or a date, as LibreOffice writes it.
func TestWriteNumbers(t *testing.T) {
	t.Parallel()

	noon := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	number := func(v float64) model.Cell { return model.Cell{Type: model.NumberCell, Number: v} }
	date := func(d time.Time) model.Cell { return model.Cell{Type: model.DateCell, Time: d} }
	value := regexp.MustCompile(`office:value-type=(.*?)</text:p>`)
	for _, tt := range []struct {
		cell model.Cell
		code string
		want string
	}{
		{number(0.5), "", `"float" office:value="0.5"><text:p>0.5`},
		{number(0.5), "0.00", `"float" office:value="0.5"><text:p>0.50`},
		{number(0.5), "0%", `"percentage" office:value="0.5"><text:p>50%`},
		{number(0.5), "h:mm", `"time" office:time-value="PT12H00M00S"><text:p>12:00`},
		{number(1.5), "[h]:mm", `"time" office:time-value="PT36H00M00S"><text:p>36:00`},
		{number(-1.5), "[h]:mm", `"time" office:time-value="-PT36H00M00S"><text:p>-1.5`},
		{number(1.0 / 86400000), "mm:ss.000", `"time" office:time-value="PT00H00M00.001S"><text:p>00:00.001`},
		{number(60.5), "[h]:mm", `"float" office:value="60.5"><text:p>1452:00`},
		{number(1e300), "[h]:mm", `"float" office:value="1e+300"><text:p>1E+300`},
		{number(46385), "yyyy-mm-dd", `"date" office:date-value="2026-12-29"><text:p>2026-12-29`},
		{number(0.5), "yyyy-mm-dd hh:mm", `"date" office:date-value="1899-12-30T12:00:00"><text:p>1899-12-31 12:00`},
		{number(-0.5), "yyyy-mm-dd hh:mm", `"time" office:time-value="-PT12H00M00S"><text:p>-0.5`},
		{number(1), "yyyy-mm-dd", `"date" office:date-value="1900-01-01"><text:p>1900-01-01`},
		{date(noon), "", `"date" office:date-value="2026-12-29T12:00:00"><text:p>2026-12-29 12:00:00`},
		{date(noon.Add(-12 * time.Hour)), "", `"date" office:date-value="2026-12-29"><text:p>2026-12-29`},
		{date(noon), "h:mm", `"time" office:time-value="PT1113252H00M00S"><text:p>12:00`},
		{date(noon), "0.00", `"float" office:value="46385.5"><text:p>46385.50`},
		{date(noon), "0%", `"percentage" office:value="46385.5"><text:p>4638550%`},
	} {
		wb := &model.Workbook{}
		tt.cell.Format = wb.FormatID(model.CellFormat{NumFmt: tt.code})
		wb.Sheets = []*model.Sheet{{Name: "A", Rows: []model.Row{{Cells: []model.Cell{tt.cell}}}}}
		if got := value.FindStringSubmatch(partsOf(t, wb)["content.xml"]); got == nil || got[1] != tt.want {
			t.Errorf("%+v as %q: %q, want %s", tt.cell, tt.code, got, tt.want)
		}
	}
}

// TestResults checks that the results of formulas are written with them, and
// read back, as long as they are those of the cells of the workbook.
func TestResults(t *testing.T) {
	t.Parallel()

	wb := &model.Workbook{Calculated: true}
	date := wb.FormatID(model.CellFormat{NumFmt: "yyyy-mm-dd"})
	day := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	sh := &model.Sheet{Name: "A", Arrays: []model.CellRange{{Top: 0, Left: 0, Bottom: 1, Right: 0}}}
	wb.Sheets = []*model.Sheet{sh}
	tests := []struct {
		result model.Cell
		want   string // after the formula
	}{
		{model.Cell{Type: model.NumberCell, Number: 1.5}, ` office:value-type="float" office:value="1.5"><text:p>1.5</text:p>`},
		{model.Cell{Type: model.TextCell, Text: "of the array"}, ` office:value-type="string"><text:p>of the array</text:p>`},
		{model.Cell{Type: model.TextCell, Text: "a\nb"}, ` office:value-type="string"><text:p>a</text:p><text:p>b</text:p>`},
		{model.Cell{Type: model.TextCell, Text: "#N/A"}, ` office:value-type="string" office:string-value="" calcext:value-type="error"><text:p>#N/A</text:p>`},
		{model.Cell{Type: model.TextCell, Text: "Err:502"}, ` office:value-type="string" office:string-value="" calcext:value-type="error"><text:p>Err:502</text:p>`},
		{model.Cell{Type: model.BoolCell, Bool: true}, ` office:value-type="boolean" office:boolean-value="true"><text:p>TRUE</text:p>`},
		{model.Cell{Type: model.DateCell, Time: day, Format: date}, ` office:value-type="date" office:date-value="2026-12-29"><text:p>2026-12-29</text:p>`},
		{model.Cell{}, `/>`},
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
		before := fmt.Sprintf(`table:formula="of:=[.B%d]"`, i+1)
		switch i {
		case 0:
			before += ` table:number-matrix-columns-spanned="1" table:number-matrix-rows-spanned="2"`
		case 1:
			before = `<table:table-cell`
		}
		holds(t, parts, "content.xml", before+tt.want)
		if got, want := read.Sheets[0].Cell(i, 0), *sh.Cell(i, 0); *got != want {
			t.Errorf("A%d: %+v, want %+v", i+1, *got, want)
		}
	}
	if !read.Calculated {
		t.Error("the results read are not those of the cells")
	}
	// Those of cells changed since are left to office suites.
	wb.Calculated = false
	holds(t, partsOf(t, wb), "content.xml", `table:number-matrix-rows-spanned="2"/>`, `<table:table-cell/>`, `table:formula="of:=[.B3]"/>`)
}

// TestLogicalResults checks that a formula that gives TRUE or FALSE shows it, in
// a cell of a boolean format, whichever way its file states the result.
func TestLogicalResults(t *testing.T) {
	t.Parallel()

	wb := &model.Workbook{Calculated: true}
	sh := &model.Sheet{Name: "A"}
	wb.Sheets = []*model.Sheet{sh}
	for i, result := range []model.Cell{{Type: model.BoolCell, Bool: true}, {Type: model.NumberCell, Number: 1}, {Type: model.NumberCell}} {
		c := model.Cell{Type: model.FormulaCell, Text: "B1>1"}
		c.SetResult(result)
		sh.SetCell(i, c)
	}
	const cell = `<table:table-cell table:style-name="ce1" table:formula="of:=[.B1]&gt;1" office:value-type="boolean" office:boolean-value=`
	holds(t, partsOf(t, wb), "content.xml", `<number:boolean/>`, cell+`"true"><text:p>TRUE<`, cell+`"true"><text:p>TRUE<`, cell+`"false"><text:p>FALSE<`)
}

// TestReadNames checks that a name Excel reads as a cell takes one it does not.
func TestReadNames(t *testing.T) {
	t.Parallel()

	sh := &model.Sheet{Name: "A"}
	sh.SetCell(0, model.Cell{Type: model.FormulaCell, Text: "Rate*2"})
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{sh}, Names: []model.Name{{Name: "Rate", Formula: "A!$B$1"}}})
	change(t, parts, "content.xml", `of:=Rate*2`, `of:=TAX2010*2`, `table:name="Rate"`, `table:name="TAX2010"`)
	wb := bookOf(t, parts)
	if len(wb.Names) != 1 || wb.Names[0].Name != "_TAX2010" || wb.Sheets[0].Cell(0, 0).Text != "_TAX2010*2" {
		t.Errorf("names %+v, formula %s", wb.Names, wb.Sheets[0].Cell(0, 0).Text)
	}
}
