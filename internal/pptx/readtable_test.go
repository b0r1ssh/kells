package pptx

import (
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// The lines PowerPoint shows along a merged cell, of three cells, whose cells
// and those across each set theirs, or do not.
func TestShareBorders(t *testing.T) {
	t.Parallel()

	const red, green, blue = 1, 2, 3
	line := func(c model.Color) model.Opt[model.Border] {
		return model.Opt[model.Border]{Value: model.Border{Style: model.BorderThick, Color: c}, Set: c != 0}
	}
	table := func(merges ...model.CellRange) *model.Table {
		tb := &model.Table{Merges: merges}
		for range 4 {
			tb.Cells = append(tb.Cells, make([]model.TableCell, 4))
		}
		return tb
	}
	row, column := model.CellRange{Bottom: 0, Right: 2}, model.CellRange{Bottom: 2, Right: 0}
	type lines [3]model.Color // 0 for none set
	for _, tt := range []struct {
		name        string
		first, last model.CellRange // the cells on both sides of the lines, above and below, or on the left and the right
		ends        lines           // the lines at the bottom, or on the right, of the first ones
		starts      lines           // those at the top, or on the left, of the last ones
		want        lines
	}{
		{"above, its line alone", row, model.CellRange{Top: 1}, lines{red}, lines{}, lines{red}},
		{"above, alike on both sides", row, model.CellRange{Top: 1}, lines{red}, lines{red, red, red}, lines{red, red, red}},
		{"above, the lines below alone", row, model.CellRange{Top: 1}, lines{}, lines{red, red, red}, lines{0, red, red}},
		{"above, others below", row, model.CellRange{Top: 1}, lines{red}, lines{red, green, blue}, lines{red, green, blue}},
		{"above, others on both sides", row, model.CellRange{Top: 1}, lines{red, green, blue}, lines{red, green, blue}, lines{red, green, blue}},
		{"above, those of the cells it covers", row, model.CellRange{Top: 1}, lines{red, green, blue}, lines{}, lines{red}},
		{"below, one line", model.CellRange{}, model.CellRange{Top: 1, Bottom: 1, Right: 2}, lines{red, green, blue}, lines{red}, lines{red, green, blue}},
		{"below, no line", model.CellRange{}, model.CellRange{Top: 1, Bottom: 1, Right: 2}, lines{red, green, blue}, lines{}, lines{red, green, blue}},
		{"below, those of the cells it covers", model.CellRange{}, model.CellRange{Top: 1, Bottom: 1, Right: 2}, lines{red, green, blue}, lines{red, green, blue}, lines{red, green, blue}},
		{"above another further on", row, model.CellRange{Top: 1, Left: 1, Bottom: 1, Right: 3}, lines{red, blue, blue}, lines{blue, green, blue}, lines{red, green, green}},
		{"below another further on", model.CellRange{Left: 1, Right: 3}, model.CellRange{Top: 1, Bottom: 1, Right: 2}, lines{0, red, blue}, lines{green, blue, blue}, lines{0, red, red}},
		{"on the left, others on the right", column, model.CellRange{Left: 1}, lines{red}, lines{red, green, blue}, lines{red, green, blue}},
		{"on the left, others on both sides", column, model.CellRange{Left: 1}, lines{red, green, blue}, lines{red, green, blue}, lines{red, green, blue}},
		{"on the left of another further down", column, model.CellRange{Top: 1, Left: 1, Bottom: 3, Right: 1}, lines{red, blue, blue}, lines{blue, green, blue}, lines{red, green, green}},
		{"on the right of another further down", model.CellRange{Top: 1, Bottom: 3}, model.CellRange{Left: 1, Bottom: 2, Right: 1}, lines{0, red, blue}, lines{green, blue, blue}, lines{0, red, red}},
	} {
		tb := table()
		for _, m := range []model.CellRange{tt.first, tt.last} {
			if m.Top != m.Bottom || m.Left != m.Right {
				tb.Merges = append(tb.Merges, m)
			}
		}
		want := table(tb.Merges...)
		for i := range 3 {
			if tt.first.Bottom == 0 && tt.last.Top == 1 { // one above the other
				tb.Cells[0][i].Bottom, tb.Cells[1][i].Top = line(tt.ends[i]), line(tt.starts[i])
				want.Cells[0][i].Bottom, want.Cells[1][i].Top = line(tt.want[i]), line(tt.want[i])
			} else {
				tb.Cells[i][0].Right, tb.Cells[i][1].Left = line(tt.ends[i]), line(tt.starts[i])
				want.Cells[i][0].Right, want.Cells[i][1].Left = line(tt.want[i]), line(tt.want[i])
			}
		}
		shareBorders(tb)
		if !reflect.DeepEqual(tb, want) {
			t.Errorf("%s:\n%+v\nwant\n%+v", tt.name, tb.Cells, want.Cells)
		}
	}

	// Along the sides of the table, the first cell has them all, and the ones it
	// covers show nothing of their own but the text they keep.
	text := func(s string) []*model.Paragraph { return []*model.Paragraph{{Runs: []*model.Run{{Text: s}}}} }
	fill := model.Some(model.CellFill{Filled: true, Color: red})
	tb, want := table(model.CellRange{Bottom: 3, Right: 3}), table(model.CellRange{Bottom: 3, Right: 3})
	for r := range tb.Cells {
		for c := range tb.Cells[r] {
			tb.Cells[r][c] = model.TableCell{Paragraphs: text("covered"), Fill: fill, Top: line(green), Left: line(green), Bottom: line(green), Right: line(green)}
			want.Cells[r][c].Paragraphs = text("covered")
		}
	}
	tb.Cells[0][0] = model.TableCell{Paragraphs: text("first"), Fill: fill, Top: line(red), Left: line(blue), Bottom: line(blue), Right: line(red)}
	want.Cells[0][0].Paragraphs, want.Cells[0][0].Fill = text("first"), fill
	for i := range 4 {
		want.Cells[0][i].Top, want.Cells[i][0].Left = line(red), line(blue)
		want.Cells[3][i].Bottom, want.Cells[i][3].Right = line(blue), line(red)
	}
	shareBorders(tb)
	if !reflect.DeepEqual(tb, want) {
		t.Errorf("a table of one cell:\n%+v\nwant\n%+v", tb.Cells, want.Cells)
	}
}
