package xlsx

import (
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
