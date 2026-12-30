package ods

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadDefaultStyle checks the formats cells take from the style Default,
// theirs when they have none, and what their own styles take away from it.
// Its fill and its borders are those of the whole sheet.
func TestReadDefaultStyle(t *testing.T) {
	t.Parallel()

	const (
		plain  = `<table:table-cell office:value-type="string"><text:p>one</text:p></table:table-cell>`
		styled = `<table:table-cell table:style-name="ce1" office:value-type="string"><text:p>one</text:p></table:table-cell>`
		lines  = `<table:table-cell table:style-name="ce1" office:value-type="string"><text:p>one</text:p><text:p>two</text:p></table:table-cell>`
		middle = `style:vertical-align="middle"`
		yellow = `fo:background-color="#ffff00"`
		right  = `style:text-align-source="fix"/><style:paragraph-properties fo:text-align="end"`
	)
	fill, border := model.Some(model.Color(0xFFFF00)), model.Border{Style: model.BorderThin}
	painted := model.CellFormat{Fill: fill}
	for _, tt := range []struct {
		name, def, own, cell string
		want, column         model.CellFormat
	}{
		{"nothing", "", "", plain, model.CellFormat{}, model.CellFormat{}},
		{"where text goes", `style:vertical-align="bottom"`, "", plain, model.CellFormat{}, model.CellFormat{}},
		{"an alignment", middle, "", plain, model.CellFormat{VAlign: model.Some(model.VAlignMiddle)}, model.CellFormat{}},
		{"a fill", yellow, "", plain, painted, painted},
		{"borders", `fo:border="0.74pt solid #000000"`, "", plain, model.CellFormat{Top: border, Bottom: border, Left: border, Right: border},
			model.CellFormat{Top: border, Bottom: border, Left: border, Right: border}},
		{"a fill under a style", yellow, middle, styled, model.CellFormat{Fill: fill, VAlign: model.Some(model.VAlignMiddle)}, painted},
		{"a fill taken away", yellow, `fo:background-color="transparent"`, styled, model.CellFormat{}, painted},
		{"an alignment taken away", middle, `style:vertical-align="automatic"`, styled, model.CellFormat{}, model.CellFormat{}},
		{"a side", right, "", plain, model.CellFormat{Align: model.Some(model.AlignRight)}, model.CellFormat{}},
		{"a side taken away", right, `style:text-align-source="value-type"`, styled, model.CellFormat{}, model.CellFormat{}},
		{"a text that does not wrap", "", `fo:wrap-option="no-wrap"`, styled, model.CellFormat{Wrap: model.Some(false)}, model.CellFormat{}},
		{"lines, which show all the same", "", `fo:wrap-option="no-wrap"`, lines, model.CellFormat{}, model.CellFormat{}},
		{"lines that wrap", "", `fo:wrap-option="wrap"`, lines, model.CellFormat{Wrap: model.Some(true)}, model.CellFormat{}},
	} {
		// LibreOffice states in its own defaults a wrapping no cell has.
		wb := styledBook(t, `<office:styles><style:default-style style:family="table-cell"><style:table-cell-properties fo:wrap-option="wrap"/></style:default-style>`+
			`<style:style style:name="Default" style:family="table-cell"><style:table-cell-properties `+tt.def+`/></style:style></office:styles>`,
			`<style:style style:name="ce1" style:family="table-cell" style:parent-style-name="Default"><style:table-cell-properties `+tt.own+`/></style:style>`,
			`<table:table-column table:default-cell-style-name="Default"/><table:table-column table:number-columns-repeated="1023"/>`+
				`<table:table-row>`+tt.cell+`<table:table-cell table:number-columns-repeated="1023"/></table:table-row>`)
		sh := wb.Sheets[0]
		if got := wb.Format(sh.FormatAt(0, 0)); got != tt.want {
			t.Errorf("%s: the cell has %+v, want %+v", tt.name, got, tt.want)
		}
		for _, col := range []int{0, 1, 1023} {
			if got := wb.Format(sh.FormatAt(5, col)); got != tt.column {
				t.Errorf("%s: column %d has %+v, want %+v", tt.name, col, got, tt.column)
			}
		}
		if n := len(sh.Rows[0].Cells); n != 1 {
			t.Errorf("%s: %d cells, want 1", tt.name, n)
		}
	}
}

// TestReadColumnStyles checks how far the default style of the cells of a
// column goes: down to the last row of the file, or to the end of the sheet
// when the rows go there.
func TestReadColumnStyles(t *testing.T) {
	t.Parallel()

	const (
		styles = `<style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties fo:background-color="#ffff00"/></style:style>` +
			`<style:style style:name="ce2" style:family="table-cell"><style:table-cell-properties fo:background-color="#ff0000"/></style:style>`
		columns = `<table:table-column table:default-cell-style-name="ce1" table:number-columns-repeated="2"/><table:table-column table:number-columns-repeated="16382"/>`
		value   = `<table:table-cell office:value-type="float" office:value="1"/>`
		plain   = `<table:table-cell table:style-name="Default"/>`
		// A1 and B1 of the column, A2 and B2 empty, A3 of Default.
		rows = `<table:table-row>` + value + `<table:table-cell/></table:table-row><table:table-row><table:table-cell table:number-columns-repeated="16384"/></table:table-row>` +
			`<table:table-row>` + plain + value + `</table:table-row>`
	)
	yellow, red := model.Some(model.Color(0xFFFF00)), model.Some(model.Color(0xFF0000))
	none := model.Opt[model.Color]{}
	type place struct{ row, col int }
	for _, tt := range []struct {
		name, common, columns, rows string
		cells                       int // those the sheet holds
		want                        map[place]model.Opt[model.Color]
	}{
		{"the rows of the file", "", columns, rows, 6, map[place]model.Opt[model.Color]{
			{0, 0}: yellow, {0, 1}: yellow, {1, 0}: yellow, {1, 1}: yellow, {2, 0}: none, {2, 1}: yellow, {3, 0}: none, {99, 1}: none, {0, 2}: none}},
		{"rows up to the end", "", columns, rows + `<table:table-row table:number-rows-repeated="1048573"><table:table-cell table:number-columns-repeated="16384"/></table:table-row>`, 3,
			map[place]model.Opt[model.Color]{{0, 0}: yellow, {1, 1}: yellow, {2, 0}: none, {2, 1}: yellow, {3, 0}: yellow, {99, 1}: yellow, {0, 2}: none}},
		{"a sheet of a fill", `<office:styles><style:style style:name="Default" style:family="table-cell"><style:table-cell-properties fo:background-color="#ff0000"/></style:style></office:styles>`,
			columns, rows, 6, map[place]model.Opt[model.Color]{{0, 0}: yellow, {1, 1}: yellow, {2, 0}: red, {3, 0}: red, {99, 1}: red, {0, 2}: red}},
		{"more cells than a sheet may hold", "", columns, `<table:table-row table:number-rows-repeated="100000"><table:table-cell/></table:table-row>` + rows, 3,
			map[place]model.Opt[model.Color]{{0, 0}: yellow, {100000, 1}: yellow, {100002, 0}: none, {200000, 0}: yellow}},
		{"a row of the format of its own", "", columns, `<table:table-row><table:table-cell table:style-name="ce2" table:number-columns-repeated="16384"/></table:table-row>`, 0,
			map[place]model.Opt[model.Color]{{0, 0}: red, {0, 99}: red, {1, 0}: none}},
		{"a row of the sheets of Excel 97", "", `<table:table-column table:number-columns-repeated="256"/>`,
			`<table:table-row><table:table-cell table:style-name="ce2" table:number-columns-repeated="256"/></table:table-row>`, 0,
			map[place]model.Opt[model.Color]{{0, 0}: red, {0, 255}: red, {1, 0}: none}},
		{"256 cells of a wider sheet", "", `<table:table-column table:number-columns-repeated="1024"/>`,
			`<table:table-row><table:table-cell table:style-name="ce2" table:number-columns-repeated="256"/><table:table-cell table:number-columns-repeated="768"/></table:table-row>`, 256,
			map[place]model.Opt[model.Color]{{0, 0}: red, {0, 255}: red, {0, 256}: none, {1, 0}: none}},
	} {
		wb := styledBook(t, tt.common, styles, tt.columns+tt.rows)
		sh := wb.Sheets[0]
		for p, want := range tt.want {
			if got := wb.Format(sh.FormatAt(p.row, p.col)).Fill; got != want {
				t.Errorf("%s: %s has the fill %+v, want %+v", tt.name, cellName(p.row, p.col), got, want)
			}
		}
		n := 0
		for _, r := range sh.Rows {
			n += len(r.Cells)
		}
		if n != tt.cells {
			t.Errorf("%s: %d cells, want %d", tt.name, n, tt.cells)
		}
	}
}
