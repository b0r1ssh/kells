package xlsx

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestLines checks the texts of several lines: they wrap where their format
// says nothing, for Excel to show them, and those of a file that do not wrap
// keep showing as one.
func TestLines(t *testing.T) {
	t.Parallel()

	wb := &model.Workbook{}
	bold, one := model.CellFormat{Bold: model.Some(true)}, model.CellFormat{Wrap: model.Some(false)}
	sh := &model.Sheet{Name: "A"}
	for row, f := range []model.CellFormat{{}, bold, one} {
		sh.SetCell(row, model.Cell{Type: model.TextCell, Text: "one\ntwo", Format: wb.FormatID(f)})
	}
	sh.SetCell(3, model.Cell{Type: model.TextCell, Text: "one two", Format: wb.FormatID(bold)})
	wb.Sheets = []*model.Sheet{sh}

	parts := partsOf(t, wb)
	bold.Wrap = model.Some(true)
	wrapped := model.CellFormat{Wrap: model.Some(true)}
	check := func(name string, wants ...model.CellFormat) {
		t.Helper()
		read := bookOf(t, parts)
		for row, want := range wants {
			if got := read.Format(read.Sheets[0].Cell(row, 0).Format); got != want {
				t.Errorf("%s: format of row %d: %+v, want %+v", name, row, got, want)
			}
		}
	}
	check("as written", wrapped, bold, one, model.CellFormat{Bold: model.Some(true)})

	// The cell of row 0 takes a format that says nothing of wrapping.
	change(t, parts, "xl/worksheets/sheet1.xml", `<c r="A1" s="1" `, `<c r="A1" `)
	check("of the default format", one, bold, one)
}
