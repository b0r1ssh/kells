package docx

import (
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadColumnWidths checks the widths of the columns of the tables of a
// text of 9000 twips: those of the cells, before those of the grid, in a table
// as wide as it says; none for columns alike over the whole text.
func TestReadColumnWidths(t *testing.T) {
	t.Parallel()

	d := &model.Document{Body: []model.Block{paragraph("here")}, Page: model.PageSetup{
		Width: 10000 * model.Twip, Height: 14000 * model.Twip, Margins: model.Some(model.Margins{Left: 400 * model.Twip, Right: 600 * model.Twip}),
	}}
	const auto, fixed = `<w:tblW w:w="0" w:type="auto"/>`, `<w:tblLayout w:type="fixed"/>`
	pct := func(v string) string { return `<w:tblW w:w="` + v + `" w:type="pct"/>` }
	for _, tt := range []struct {
		name, table string
		grid, cells []string // the widths of the columns, and of the cells of a row, with their types
		want        []int64  // in twips
	}{
		{"a grid", auto, []string{"1000", "3000"}, []string{"0 auto", "0 auto"}, []int64{1000, 3000}},
		{"a grid wider than the text", "", []string{"6000", "12000"}, nil, []int64{3000, 6000}},
		{"a grid that says nothing", `<w:tblW w:w="100" w:type="auto"/>`, []string{"100", "100"}, nil, nil},
		{"a fixed grid", auto + fixed, []string{"100", "100"}, nil, []int64{100, 100}},
		{"a fixed grid wider than the text", fixed, []string{"6000", "12000"}, nil, []int64{6000, 12000}},
		{"a grid without a width", fixed, []string{"100", "0"}, nil, nil},
		{"cells", auto, []string{"4500", "4500"}, []string{"3000 dxa", "5000 dxa"}, []int64{3000, 5000}},
		{"cells without a grid", "", nil, []string{"1000 dxa", "2000"}, []int64{1000, 2000}},
		{"cells alike", auto, []string{"2000", "2000"}, []string{"2000 dxa", "2000 dxa"}, []int64{2000, 2000}},
		{"cells alike over the text", auto, []string{"4490", "4510"}, []string{"4490 dxa", "4510 dxa"}, nil},
		{"one cell of two", auto, []string{"1000", "3000"}, []string{"3000 dxa", "0 auto"}, []int64{1000, 3000}},
		{"a length", `<w:tblW w:w="3000.0" w:type="dxa"/>`, []string{"100", "100"}, nil, []int64{1500, 1500}},
		{"the whole text", pct("5000"), []string{"1000", "2000"}, nil, []int64{3000, 6000}},
		{"the whole text, columns alike", pct("5000") + fixed, []string{"2399", "2403"}, nil, nil},
		{"half the text", pct("2500"), []string{"100", "100"}, nil, []int64{2250, 2250}},
		{"shares", pct("100%"), []string{"100", "100"}, []string{"30% pct", "70% pct"}, []int64{2700, 6300}},
		{"shares of a length", `<w:tblW w:w="6000" w:type="dxa"/>` + fixed, nil, []string{"1250 pct", "3750 pct"}, []int64{1500, 4500}},
		{"shares of the text", auto, nil, []string{"1000 pct", "2000 pct"}, []int64{1800, 3600}},
	} {
		x := `<w:tbl><w:tblPr>` + tt.table + `</w:tblPr><w:tblGrid>`
		for _, w := range tt.grid {
			x += `<w:gridCol w:w="` + w + `"/>`
		}
		x += `</w:tblGrid><w:tr>`
		for i := range 2 {
			x += `<w:tc>`
			if tt.cells != nil {
				w, kind, _ := strings.Cut(tt.cells[i], " ")
				x += `<w:tcPr><w:tcW w:w="` + w + `" w:type="` + kind + `"/></w:tcPr>`
			}
			x += `<w:p/></w:tc>`
		}
		x += `</w:tr></w:tbl>`
		parts := partsOf(t, d)
		change(t, parts, "word/document.xml", `<w:p><w:r><w:t>here</w:t></w:r></w:p>`, x)
		read := documentOf(t, parts)
		want := slices.Clone(tt.want)
		for i := range want {
			want[i] *= model.Twip
		}
		if got := read.Body[0].(*model.Table).ColumnWidths; !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%s: widths %v, want %v", tt.name, got, want)
		}
		if got := documentOf(t, partsOf(t, read)).Body[0].(*model.Table).ColumnWidths; !slices.Equal(got, want) {
			t.Errorf("%s: widths %v once written, want %v", tt.name, got, want)
		}
	}
}

// TestReadHeaderColumnWidths checks that a table of a header has the widths
// of its columns too, and one whose columns no cell shows alone those of its
// grid.
func TestReadHeaderColumnWidths(t *testing.T) {
	t.Parallel()

	const cm = 10 * model.Millimeter
	table := &model.Table{Cells: [][]model.TableCell{{{}, {}}}, ColumnWidths: []int64{4 * cm, 12 * cm}, Merges: []model.CellRange{{Right: 1}}}
	d := &model.Document{Body: []model.Block{paragraph("text")}}
	d.Headers[model.AllPages] = &model.HeaderFooter{Body: []model.Block{table, paragraph("header")}}
	parts := partsOf(t, d)
	change(t, parts, "word/header1.xml", `<w:tblW w:w="9071" w:type="dxa"/><w:tblLayout w:type="fixed"/>`, `<w:tblW w:w="5000" w:type="pct"/>`,
		`<w:gridCol w:w="2268"/><w:gridCol w:w="6803"/>`, `<w:gridCol w:w="1000"/><w:gridCol w:w="3000"/>`)
	got := documentOf(t, parts).Headers[model.AllPages].Body[0].(*model.Table).ColumnWidths
	if len(got) != 2 || got[0]/model.Millimeter != 40 || got[1]/model.Millimeter != 120 {
		t.Errorf("widths %v, want 4 and 12 cm", got)
	}
}
