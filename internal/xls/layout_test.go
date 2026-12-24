package xls

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// testdata/layout.xls, which LibreOffice saved, holds a sheet "Layout" of
// a wide column B, a hidden column C, a row 2 of 1 cm, a hidden row 3,
// cells A5:C6 merged, a row 8 and a column E of fills of their own, a red
// tab and a hyperlink in A10; a sheet "My Sheet" of formulas: a sum, a
// formula copied down B1:B3, which LibreOffice shares, an array formula
// in C1:C2, a reference to the other sheet, a formula of a string and one
// of a name; a name of the workbook and one of the sheet "Layout".

// resultOf is the value an array formula gave a cell of its range other
// than its first, as the tests compare them.
type resultOf struct{ v any }

// layoutValues returns the cells of sh as values, those of the range of
// an array formula as their results.
func layoutValues(sh *model.Sheet) []value {
	out := values(sh)
	for i, v := range out {
		if v.typ == model.NoValue {
			if c := sh.Cell(v.row, v.col); c.Result != model.NoValue {
				out[i].v = resultOf{valueOf(c.ResultValue())}
			}
		}
	}
	return out
}

func TestReadLayout(t *testing.T) {
	t.Parallel()

	wb := readFile(t, "testdata/layout.xls")
	if len(wb.Sheets) != 2 {
		t.Fatalf("%d sheets", len(wb.Sheets))
	}
	lay, my := wb.Sheets[0], wb.Sheets[1]
	wantNames := []model.Name{
		{Name: "Total", Formula: "'My Sheet'!$A$3"},
		{Name: "Local", Sheet: lay, Formula: "Layout!$A$1"},
	}
	if !reflect.DeepEqual(wb.Names, wantNames) {
		t.Errorf("names %+v", wb.Names)
	}

	// The sheet of the layout.
	if lay.TabColor != model.Some(model.Color(0xFF0000)) {
		t.Errorf("tab %+v", lay.TabColor)
	}
	if want := []model.CellRange{{Top: 4, Left: 0, Bottom: 5, Right: 2}}; !reflect.DeepEqual(lay.Merges, want) {
		t.Errorf("merges %+v", lay.Merges)
	}
	// The width LibreOffice gives the columns that state none, 2.26 cm,
	// counted in characters of 7 pixels, as xlsx reads it.
	const std = 769107
	cols := make([]model.Column, 0, len(lay.Columns))
	for _, c := range lay.Columns {
		c.Format = min(c.Format, 1) // 1 for a format of its own
		cols = append(cols, c)
	}
	wantCols := []model.Column{
		{Index: 0, Width: std}, {Index: 1, Width: 1703078}, {Index: 2, Width: std, Hidden: true},
		{Index: 3, Width: std}, {Index: 4, Width: std, Format: 1},
	}
	if !reflect.DeepEqual(cols, wantCols) {
		t.Errorf("columns %+v\nwant %+v", cols, wantCols)
	}
	if f := wb.Format(lay.Columns[4].Format).Fill; f != model.Some(model.Color(0x00FF00)) {
		t.Errorf("fill of column E %+v", f)
	}
	rows := map[int]model.Row{}
	for _, r := range lay.Rows {
		if r.Height != 0 || r.Hidden || r.Format != 0 {
			rows[r.Index] = model.Row{Index: r.Index, Height: r.Height, Hidden: r.Hidden, Format: min(r.Format, 1)}
		}
	}
	wantRows := map[int]model.Row{
		1: {Index: 1, Height: 567 * model.Twip}, // 1 cm
		2: {Index: 2, Hidden: true},
		7: {Index: 7, Format: 1},
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Errorf("rows %+v", rows)
	}
	if c := lay.Cell(9, 0); c == nil || c.Text != "kells" || c.Link != "https://example.com/kells" {
		t.Errorf("hyperlink %+v", c)
	}

	// The sheet of formulas.
	want := []value{
		{0, 0, model.NumberCell, 1.0}, {0, 1, model.FormulaCell, formulaOf{"A1*10", 10.0}},
		{0, 2, model.FormulaCell, formulaOf{"A1:A2*2", 2.0}}, {0, 3, model.FormulaCell, formulaOf{"Layout!B1*2", 40.0}},
		{1, 0, model.NumberCell, 2.0}, {1, 1, model.FormulaCell, formulaOf{"A2*10", 20.0}},
		{1, 2, model.NoValue, resultOf{4.0}}, {1, 3, model.FormulaCell, formulaOf{`IF(A1>0,"pos","neg")`, "pos"}},
		{2, 0, model.FormulaCell, formulaOf{"SUM(A1:A2)", 3.0}}, {2, 1, model.FormulaCell, formulaOf{"A3*10", 30.0}},
		{2, 3, model.FormulaCell, formulaOf{"Total*2", 6.0}},
	}
	if got := layoutValues(my); !reflect.DeepEqual(got, want) {
		t.Errorf("formulas\n%v\nwant\n%v", got, want)
	}
	if want := []model.CellRange{{Top: 0, Left: 2, Bottom: 1, Right: 2}}; !reflect.DeepEqual(my.Arrays, want) {
		t.Errorf("arrays %+v", my.Arrays)
	}
}

// utf16le returns the little-endian UTF-16 of s, and a NUL after it.
func utf16le(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return append(b, 0, 0)
}

// hlinkString returns a HyperlinkString of s: its count of characters, its
// NUL counted, then its characters.
func hlinkString(s string) []byte {
	return append(le32(uint32(len(utf16.Encode([]rune(s)))+1)), utf16le(s)...)
}

// hlink returns an HLINK record of the cell at row and col, of the flags
// of its hyperlink, and of the parts that follow them.
func hlink(row, col int, flags uint32, parts ...[]byte) []byte {
	return rec(recHLink, le16(row, row, col, col), make([]byte, 16), le32(2, flags), bytes.Join(parts, nil))
}

// The classes of the monikers of hyperlinks ([MS-OSHARED] 2.3.7).
var (
	urlMoniker  = []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	fileMoniker = []byte{0x03, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}
)

// fileMonikerOf returns a file moniker of a path up levels up, of its
// path in the code page of the workbook and, when uni is not empty, of
// its Unicode extension.
func fileMonikerOf(up int, ansi, uni string) []byte {
	b := append(slices.Clone(fileMoniker), le16(up)...)
	b = append(b, le32(uint32(len(ansi)+1))...)
	b = append(b, ansi...)
	b = append(b, 0)
	b = append(b, le16(0xFFFF, 0xDEAD)...)
	b = append(b, make([]byte, 20)...)
	if uni == "" {
		return append(b, le32(0)...)
	}
	u := utf16le(uni)
	u = u[:len(u)-2] // no NUL in the extension
	b = append(b, le32(uint32(len(u)+6), uint32(len(u)))...)
	b = append(b, le16(3)...)
	return append(b, u...)
}

// TestReadLayoutBuilt checks what LibreOffice does not write: frozen panes
// and split ones, the default widths of DEFCOLWIDTH and STANDARDWIDTH,
// COLINFO records of Excel, rows of a height of their own, of the default
// one and too high, merged cells out of the model, colors of tabs of
// Excel 2007 and of the palette, and hyperlinks to files and to places.
func TestReadLayoutBuilt(t *testing.T) {
	t.Parallel()

	const auto = 64
	globals := [][]byte{
		fontRec("Arial", 200, false, false, 0x7FFF),
		xf8(0, 0x20, 0, 0, 0), xf8(0, 0x20, 0, 1<<26, 10|auto<<7), // the default, solid red
	}
	window := func(grbit int) []byte { return rec(recWindow2, le16(grbit, 0, 0), make([]byte, 12)) }
	colInfo := func(first, last, width, xf, flags int) []byte {
		return rec(recColInfo, le16(first, last, width, xf, flags, 0))
	}
	row := func(r, height, flags, xf int) []byte { return rec(recRow, le16(r, 0, 1, height, 0, 0, flags, xf)) }
	sheetExt := func(icv uint32, ext ...byte) []byte {
		if len(ext) == 0 {
			return rec(recSheetExt, make([]byte, 12), le32(0x14, icv))
		}
		return rec(recSheetExt, make([]byte, 12), le32(0x28, icv, 0, 2), ext, float(0))
	}
	num := func(r, c int) []byte { return rec(recNumber, cell(r, c, 0), float(1)) }
	label := func(r, c int) []byte { return rec(recLabel, cell(r, c, 0), xlstr("link")) }
	sheetA := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recDefColW, le16(10)), // 80 pixels
		colInfo(1, 1, 20*256, 0, 0x02),
		colInfo(5, 5, 2340, 0, 0),    // of the default width, not set: left out
		colInfo(6, 6, 2340, 0, 0x02), // of the default width, set
		colInfo(4, 3, 9999, 0, 0x02), // no column
		colInfo(300, 400, 9999, 0, 0x01),
		rec(recDefRowH, le16(0x01, 400)), // 20 points
		row(1, 600, 0x40, 0),             // 30 points
		row(2, 0, 0x20, 0),               // hidden, of the default height
		row(3, 0x7FFF, 0x40, 0),          // higher than Excel allows
		row(4, 0, 0x80, 1),               // of a format
		num(0, 0), num(0, 3),
		label(2, 0), label(2, 1), label(2, 2), num(2, 3), label(2, 4), label(2, 5), label(2, 6),
		// A URL of a display name and a frame; a file two levels up and a
		// place in it; a place in the workbook; a link on a number; a
		// URL saved as a string; a file of a Unicode name; a damaged one
		// of no cell.
		hlink(2, 0, 0x01|0x02|0x10|0x80, hlinkString("shown"), hlinkString("_blank"),
			urlMoniker, le32(uint32(len(utf16le("https://example.com/a")))), utf16le("https://example.com/a")),
		hlink(2, 1, 0x01|0x08, fileMonikerOf(2, `docs\a.xls`, ""), hlinkString("Sheet1!A1")),
		hlink(2, 2, 0x08, hlinkString("Sheet2!B2")),
		hlink(2, 3, 0x08, hlinkString("Sheet2!B2")),
		hlink(2, 4, 0x01|0x100, hlinkString("https://saved.example/")),
		hlink(2, 5, 0x01, fileMonikerOf(0, "x", `dossier\café.xls`)),
		hlink(3, 0, 0x08, le32(9999)),
		rec(recMerge, le16(5, 0, 1, 0, 2, 3, 3, 0, 0, 5, 4, 0, 0, 0, 0, 20000, 20001)),
		window(0x0008 | 0x0100), rec(recPane, le16(2, 3, 3, 2), []byte{0, 0}),
		sheetExt(10, 0x12, 0x34, 0x56, 0),
		eof(),
	}, nil)
	sheetB := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recStdWidth, le16(2157)), // 8.43 characters: the width of Excel
		rec(recDefColW, le16(10)),    // which STANDARDWIDTH says better
		num(0, 0),
		window(0), rec(recPane, le16(2, 3, 3, 2), []byte{0, 0}), // split, not frozen
		sheetExt(12),
		eof(),
	}, nil)
	sheetC := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recStdWidth, le16(2962)),   // 11.57 characters
		colInfo(0, 0, 10*256, 0, 0x02), // as LibreOffice writes them
		colInfo(1, 256, 2953, 0, 0),
		num(0, 0), num(0, 2),
		eof(),
	}, nil)
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{
			boundSheetRec(pos[0], 0, sheetWorksheet, "A"),
			boundSheetRec(pos[1], 0, sheetWorksheet, "B"),
			boundSheetRec(pos[2], 0, sheetWorksheet, "C"),
		}
	}, sheetA, sheetB, sheetC)
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	a, sb, sc := wb.Sheets[0], wb.Sheets[1], wb.Sheets[2]
	if a.FrozenRows != 3 || a.FrozenCols != 2 || sb.FrozenRows != 0 || sb.FrozenCols != 0 {
		t.Errorf("frozen %d,%d and %d,%d", a.FrozenRows, a.FrozenCols, sb.FrozenRows, sb.FrozenCols)
	}
	px80 := int64(80 * model.Pixel)
	wantCols := []model.Column{
		{Index: 0, Width: px80}, {Index: 1, Width: colWidth(20)}, {Index: 2, Width: px80},
		{Index: 3, Width: px80}, {Index: 4, Width: px80}, {Index: 5, Width: px80}, {Index: 6, Width: colWidth(2340.0 / 256)},
	}
	if !reflect.DeepEqual(a.Columns, wantCols) {
		t.Errorf("columns %+v\nwant %+v", a.Columns, wantCols)
	}
	if len(sb.Columns) != 0 {
		t.Errorf("columns of the default width %+v", sb.Columns)
	}
	lo := colWidth(2953.0 / 256)
	if want := []model.Column{{Index: 0, Width: colWidth(10)}, {Index: 1, Width: lo}, {Index: 2, Width: lo}}; !reflect.DeepEqual(sc.Columns, want) {
		t.Errorf("columns as LibreOffice writes them %+v\nwant %+v", sc.Columns, want)
	}
	pt20 := int64(20 * model.Point)
	rows := make([]model.Row, 0, len(a.Rows))
	for _, r := range a.Rows {
		rows = append(rows, model.Row{Index: r.Index, Height: r.Height, Hidden: r.Hidden, Format: min(r.Format, 1)})
	}
	wantRows := []model.Row{
		{Index: 0}, {Index: 1, Height: int64(30 * model.Point)}, {Index: 2, Height: pt20, Hidden: true},
		{Index: 3, Height: model.MaxRowHeight}, {Index: 4, Height: pt20, Format: 1},
	}
	if !reflect.DeepEqual(rows, wantRows) {
		t.Errorf("rows %+v\nwant %+v", rows, wantRows)
	}
	if f := wb.Format(a.Rows[4].Format).Fill; f != model.Some(model.Color(0xFF0000)) {
		t.Errorf("fill of row 5 %+v", f)
	}
	if want := []model.CellRange{{Top: 0, Left: 0, Bottom: 1, Right: 2}}; !reflect.DeepEqual(a.Merges, want) {
		t.Errorf("merges %+v", a.Merges)
	}
	if a.TabColor != model.Some(model.Color(0x123456)) || sb.TabColor != model.Some(model.Color(0x0000FF)) || sc.TabColor.Set {
		t.Errorf("tabs %+v %+v %+v", a.TabColor, sb.TabColor, sc.TabColor)
	}
	links := make([]string, 0, len(a.Rows[2].Cells))
	for _, c := range a.Rows[2].Cells {
		links = append(links, c.Link)
	}
	wantLinks := []string{"https://example.com/a", "../../docs/a.xls#Sheet1!A1", "#Sheet2!B2", "",
		"https://saved.example/", "dossier/café.xls", ""}
	if !reflect.DeepEqual(links, wantLinks) {
		t.Errorf("links %q\nwant %q", links, wantLinks)
	}
}
