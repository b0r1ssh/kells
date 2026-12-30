package xls

import (
	"bytes"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
)

// readWith reads the file of c with password, as kells reads it: its
// model, and whether it needs password.
func readWith(c *cfb.Reader, password string) (*model.Workbook, bool, error) {
	src := &codec.Source{CFB: c, Password: password}
	m, err := Codec{}.Read(src)
	return m, src.Protected, err
}

// The files of testdata, which LibreOffice saved: values.xls holds a
// sheet of a text, numbers, a boolean, a date and a time, formulas of a
// number, a string, an error and a boolean, a long text the SST splits
// over CONTINUE records, a text of Japanese and a negative number; a
// hidden sheet; and a third sheet. formats.xls holds cells of fonts,
// fills, borders, alignments and number formats, and blank cells of a
// fill alone.

func readFile(t *testing.T, path string) *model.Workbook {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	wb, _, err := readWith(c, "")
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

// value is a cell read, as the tests compare them.
type value struct {
	row, col int
	typ      model.CellType
	v        any
}

// formulaOf is a formula read, and the value it gave when its file was
// saved, as the tests compare them.
type formulaOf struct {
	text   string
	result any
}

// valueOf returns the value of c as the tests compare it.
func valueOf(c model.Cell) any {
	switch c.Type {
	case model.TextCell:
		return c.Text
	case model.NumberCell:
		return c.Number
	case model.BoolCell:
		return c.Bool
	case model.DateCell:
		return c.Time
	case model.FormulaCell:
		return formulaOf{c.Text, valueOf(c.ResultValue())}
	}
	return nil
}

// values returns the cells of sh as values.
func values(sh *model.Sheet) []value {
	var out []value
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			out = append(out, value{row: r.Index, col: c.Col, typ: c.Type, v: valueOf(c)})
		}
	}
	return out
}

func TestRead(t *testing.T) {
	t.Parallel()

	wb := readFile(t, "testdata/values.xls")
	if wb.Meta.Title != "Values of kells" || wb.Date1904 || wb.Active != 0 || len(wb.Sheets) != 3 {
		t.Fatalf("workbook %+v", wb)
	}
	names := make([]string, 0, len(wb.Sheets))
	for _, sh := range wb.Sheets {
		names = append(names, sh.Name)
	}
	if !reflect.DeepEqual(names, []string{"Values", "Hidden", "Second"}) || wb.Sheets[0].Hidden || !wb.Sheets[1].Hidden {
		t.Errorf("sheets %q, hidden %v %v", names, wb.Sheets[0].Hidden, wb.Sheets[1].Hidden)
	}
	long := "long " + strings.Repeat("é", 4000) + " " + strings.Repeat("a", 5000) + " end"
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	want := []value{
		{0, 0, model.TextCell, "Café"}, {0, 1, model.NumberCell, 3.5}, {0, 2, model.NumberCell, 42.0},
		{0, 3, model.FormulaCell, formulaOf{"TRUE", true}}, {0, 4, model.DateCell, day}, {0, 5, model.DateCell, day.Add(18 * time.Hour)},
		{1, 0, model.FormulaCell, formulaOf{"B1*2", 7.0}}, {1, 1, model.FormulaCell, formulaOf{`"x"&"y"`, "xy"}},
		{1, 2, model.FormulaCell, formulaOf{"1/0", "#DIV/0!"}}, {1, 3, model.FormulaCell, formulaOf{"B1>1", true}},
		{2, 0, model.TextCell, long}, {2, 1, model.TextCell, "日本語"},
		{4, 0, model.NumberCell, -0.25},
	}
	if got := values(wb.Sheets[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("cells\n%v\nwant\n%v", got, want)
	}
	if got := values(wb.Sheets[1]); !reflect.DeepEqual(got, []value{{0, 0, model.TextCell, "secret"}}) {
		t.Errorf("hidden sheet %v", got)
	}
}

// cp1251 returns the text s in Windows-1251, of Cyrillic.
func cp1251(s string) []byte {
	var b []byte
	for _, r := range s {
		switch {
		case r < 0x80:
			b = append(b, byte(r))
		case r >= 'А' && r <= 'я':
			b = append(b, byte(r-'А'+0xC0))
		}
	}
	return b
}

// TestReadBIFF5 checks a workbook of Excel 95, which LibreOffice no longer
// writes: its strings of 8 bits in the code page of the workbook, its
// number formats and the string a formula gives.
func TestReadBIFF5(t *testing.T) {
	t.Parallel()

	str5 := func(s string) []byte { b := cp1251(s); return append([]byte{byte(len(b))}, b...) }
	label5 := func(s string) []byte { b := cp1251(s); return append(le16(len(b)), b...) }
	xf5 := func(format int) []byte { return rec(recXF, le16(0, format), make([]byte, 12)) }
	globals := [][]byte{
		rec(recCodePage, le16(1251)),
		rec(recWindow1, make([]byte, 10), le16(1), make([]byte, 6)),
		rec(recFormat, le16(164), str5("dd/mm/yy")),
		xf5(0), xf5(164),
	}
	sheet1 := bytes.Join([][]byte{
		bof(5, 0x0010),
		rec(recLabel, cell(0, 0, 0), label5("Привет")),
		rec(recNumber, cell(0, 1, 1), float(46378)),
		eof(),
	}, nil)
	sheet2 := bytes.Join([][]byte{
		bof(5, 0x0010),
		rec(recFormula, cell(0, 0, 0), []byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}, le16(0), le32(0), le16(0)),
		rec(recString, label5("итог")),
		eof(),
	}, nil)
	b := workbook(5, globals, func(pos []uint32) [][]byte {
		return [][]byte{
			rec(recBoundSht, le32(pos[0]), []byte{0, 0}, str5("Лист1")),
			rec(recBoundSht, le32(pos[1]), []byte{0, 0}, str5("Лист2")),
		}
	}, sheet1, sheet2)
	wb, _, err := readWith(compound(t, map[string][]byte{"Book": b}), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 2 || wb.Sheets[0].Name != "Лист1" || wb.Active != 1 {
		t.Fatalf("sheets %+v, active %d", wb.Sheets, wb.Active)
	}
	want := []value{{0, 0, model.TextCell, "Привет"}, {0, 1, model.DateCell, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)}}
	if got := values(wb.Sheets[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("cells %v, want %v", got, want)
	}
	if got := values(wb.Sheets[1]); !reflect.DeepEqual(got, []value{{0, 0, model.TextCell, "итог"}}) {
		t.Errorf("formula %v", got)
	}
}

// TestReadRecords checks the records of cells of every kind, and what a
// damaged file or one of Excel holds that LibreOffice does not write.
func TestReadRecords(t *testing.T) {
	t.Parallel()

	formula := func(row, col int, result []byte) []byte {
		return rec(recFormula, cell(row, col, 0), result, le16(0), le32(0), le16(0))
	}
	special := func(typ, v byte) []byte { return []byte{typ, 0, v, 0, 0, 0, 0xFF, 0xFF} }
	sheet := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recCalcCount, le16(50)), rec(recIteration, le16(1)), rec(recDelta, float(0.25)),
		rec(recMulRK, cell(0, 1, 0), le32(2<<2|2), le16(0), le32(12345<<2|3), le16(2)),
		rec(recRK, cell(0, 0, 0), le32(uint32(math.Float64bits(1.5)>>32))),
		rec(recBoolErr, cell(1, 0, 0), []byte{0x2A, 1}),
		rec(recBoolErr, cell(1, 1, 0), []byte{0x99, 1}), // an error kells does not know
		rec(recBoolErr, cell(1, 2, 0), []byte{0, 0}),
		rec(recNumber, cell(2, 0, 0), float(math.NaN())),
		rec(recNumber, cell(2, 1, 0), float(9)),
		rec(recNumber, cell(2, 1, 0), float(10)), // the same cell again: the last wins
		rec(recLabelSST, cell(3, 0, 0), le32(1)),
		rec(recLabelSST, cell(3, 1, 0), le32(9)), // a string the SST has not
		rec(recLabel, cell(4, 0, 0), xlstr("label")),
		rec(recNumber, le16(5, 20000, 0), float(1)), // a column out of the model
		formula(6, 0, special(1, 1)),
		formula(6, 1, special(2, 0x07)),
		formula(6, 2, special(3, 0)),
		rec(recString, xlstr("orphan")), // after a formula of no string
		// A chart in the sheet, whose records are skipped.
		bof(8, 0x0020), rec(recNumber, cell(7, 0, 0), float(99)), eof(),
		eof(),
	}, nil)
	chart := bytes.Join([][]byte{bof(8, 0x0020), rec(recNumber, cell(0, 0, 0), float(1)), eof()}, nil)
	sst := rec(recSST, le32(2, 2), xlstr("zero"), xlstr("one"))
	b := workbook(8, [][]byte{sst, rec(recDateMode, le16(1)), rec(recPrecision, le16(0))}, func(pos []uint32) [][]byte {
		return [][]byte{
			boundSheetRec(pos[0], 0, sheetWorksheet, "Cells"),
			boundSheetRec(pos[1], 0, sheetWorksheet, "Chart"),  // a chart it calls a worksheet
			boundSheetRec(pos[1], 0, sheetMacro, "Macros"),     // left out
			boundSheetRec(0, 2, sheetWorksheet, "Very hidden"), // no place: after the last read
		}
	}, sheet, chart, bytes.Join([][]byte{bof(8, 0x0010), rec(recNumber, cell(0, 0, 0), float(3)), eof()}, nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(wb.Sheets))
	for _, sh := range wb.Sheets {
		names = append(names, sh.Name)
	}
	if !wb.Date1904 || !reflect.DeepEqual(names, []string{"Cells", "Very hidden"}) || !wb.Sheets[1].Hidden {
		t.Fatalf("sheets %q, date1904 %v", names, wb.Date1904)
	}
	if want := (model.Calculation{Iterate: true, MaxIterations: model.Some(50), MaxChange: model.Some(0.25), AsDisplayed: true}); wb.Calculation != want {
		t.Errorf("formulas computed %+v, want %+v", wb.Calculation, want)
	}
	want := []value{
		{0, 0, model.NumberCell, 1.5}, {0, 1, model.NumberCell, 2.0}, {0, 2, model.NumberCell, 123.45},
		{1, 0, model.TextCell, "#N/A"}, {1, 1, model.TextCell, "#VALUE!"}, {1, 2, model.BoolCell, false},
		{2, 0, model.NoValue, nil}, {2, 1, model.NumberCell, 10.0},
		{3, 0, model.TextCell, "one"}, {4, 0, model.TextCell, "label"},
		{6, 0, model.BoolCell, true}, {6, 1, model.TextCell, "#DIV/0!"}, {6, 2, model.NoValue, nil},
	}
	if got := values(wb.Sheets[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("cells\n%v\nwant\n%v", got, want)
	}
	if got := values(wb.Sheets[1]); !reflect.DeepEqual(got, []value{{0, 0, model.NumberCell, 3.0}}) {
		t.Errorf("sheet after the last %v", got)
	}
}

// TestReadFormats checks testdata/formats.xls, which LibreOffice saved:
// fonts, fills, borders, alignments and number formats, and blank cells
// of a fill alone.
func TestReadFormats(t *testing.T) {
	t.Parallel()

	wb := readFile(t, "testdata/formats.xls")
	if wb.Font != (model.RunFormat{Font: "Arial", Size: model.Some(int64(10 * model.Point))}) {
		t.Errorf("default font %+v", wb.Font)
	}
	sh := wb.Sheets[0]
	format := func(row, col int) model.CellFormat { return wb.Format(sh.FormatAt(row, col)) }
	red, blue := model.Color(0xFF0000), model.Color(0x0000FF)
	for _, tt := range []struct {
		row, col int
		want     model.CellFormat
	}{
		{0, 0, model.CellFormat{Bold: model.Some(true)}},
		{1, 0, model.CellFormat{Italic: model.Some(true)}},
		{2, 0, model.CellFormat{Underline: model.Some(model.UnderlineDouble)}},
		{3, 0, model.CellFormat{Strike: model.Some(true)}},
		{4, 0, model.CellFormat{Font: "Times New Roman", Size: model.Some(int64(14 * model.Point))}},
		{5, 0, model.CellFormat{Color: model.Some(red)}},
		{0, 1, model.CellFormat{Fill: model.Some(model.Color(0xFFFF00))}},
		{1, 1, model.CellFormat{Top: model.Border{Style: model.BorderDashed, Color: blue}, Bottom: model.Border{Style: model.BorderThin, Color: red},
			Left: model.Border{Style: model.BorderThin}, Right: model.Border{Style: model.BorderThin}}},
		{2, 1, model.CellFormat{Align: model.Some(model.AlignCenter)}},
		{3, 1, model.CellFormat{VAlign: model.Some(model.VAlignTop)}},
		{4, 1, model.CellFormat{Wrap: model.Some(true)}},
		{0, 2, model.CellFormat{NumFmt: "[$-409]0.00%"}},
		{1, 2, model.CellFormat{NumFmt: "[$-409]#,##0.00"}},
		{2, 2, model.CellFormat{NumFmt: "[$-409]dd/mm/yyyy"}},
		{0, 3, model.CellFormat{Fill: model.Some(model.Color(0x00FF00))}},
		{1, 3, model.CellFormat{Fill: model.Some(model.Color(0x00FF00))}},
		{0, 4, model.CellFormat{Fill: model.Some(model.Color(0x00FF00))}},
	} {
		if got := format(tt.row, tt.col); got != tt.want {
			t.Errorf("format of %d,%d: %+v\nwant %+v", tt.row, tt.col, got, tt.want)
		}
	}
	if c := sh.Cell(2, 2); c == nil || c.Type != model.DateCell {
		t.Errorf("date of a format of its own %+v", c)
	}
	if c := sh.Cell(0, 3); c == nil || c.Type != model.NoValue {
		t.Errorf("blank cell %+v", c)
	}
}

// TestReadFormatsBuilt checks the formats LibreOffice does not write:
// fills of patterns, colors of the palette of the workbook, of Excel 2007
// and automatic, the font numbered 5, alignments distributed and the XF
// records of Excel 95.
func TestReadFormatsBuilt(t *testing.T) {
	t.Parallel()

	const auto = 64
	palette := rec(recPalette, le16(1), []byte{0x12, 0x34, 0x56, 0})
	globals := [][]byte{
		fontRec("Arial", 200, false, false, 0x7FFF), fontRec("Courier", 240, true, false, 10),
		fontRec("Arial", 200, false, false, 0x7FFF), fontRec("Arial", 200, false, false, 0x7FFF),
		fontRec("Verdana", 200, false, true, auto), fontRec("Arial", 200, false, false, 0), palette,
		xf8(0, 0x20, 0, 0, 0),                                             // the default: bottom, general
		xf8(1, 0x20, 0, 0, 0),                                             // a font of its own
		xf8(0, 0x20, 0, 1<<26, 8|auto<<7),                                 // solid, of the palette of the workbook
		xf8(0, 0x20, 0, 2<<26, 12|9<<7),                                   // half blue over white
		xf8(0, 0x20, 0, 1<<26, auto|auto<<7),                              // solid, automatic: none
		xf8(5, 0x7|0x08|0x40, 0, 0, 0),                                    // distributed, wrapped, the font numbered 5
		xf8(0, 0x20, 13|6<<4|5<<8|2<<12|10<<16|auto<<23, auto|auto<<7, 0), // borders
		xf8(0, 0x20, 1<<12|auto<<16|auto<<23, auto|auto<<7|1<<26, 0),      // colors of Excel 2007
		xf8(0, 0x24, 0, 0, 0),                                             // fill and bottom: the default
		xf8(6, 0x20, 0, 0, 0),                                             // black, where the default font is automatic
		xfExt(7, [4]uint32{extFore, 2, 0x00CCBBAA, 0}, [4]uint32{extText, 3, 4, 0}, [4]uint32{extBottom, 1, 10, 0}),
		xfExt(99, [4]uint32{extFore, 2, 0, 0}), // of no XF
	}
	cells := make([][]byte, 0, 15)
	cells = append(cells, bof(8, 0x0010))
	for i := range 10 {
		cells = append(cells, rec(recNumber, cell(i, 0, i), float(1)))
	}
	cells = append(cells, rec(recBlank, cell(0, 1, 2)), rec(recBlank, cell(1, 1, 0)),
		rec(recMulBlank, cell(2, 1, 2), le16(0, 3)), eof())
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Formats")}
	}, bytes.Join(cells, nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	if wb.Font != (model.RunFormat{Font: "Arial", Size: model.Some(int64(10 * model.Point))}) {
		t.Errorf("default font %+v", wb.Font)
	}
	sh := wb.Sheets[0]
	for i, want := range []model.CellFormat{
		{},
		{Font: "Courier", Size: model.Some(int64(12 * model.Point)), Bold: model.Some(true), Color: model.Some(model.Color(0xFF0000))},
		{Fill: model.Some(model.Color(0x123456))},
		{Fill: model.Some(model.Color(0x8080FF))},
		{},
		{Font: "Verdana", Italic: model.Some(true), Align: model.Some(model.AlignJustify), VAlign: model.Some(model.VAlignTop), Wrap: model.Some(true)},
		{Left: model.Border{Style: model.BorderDashed, Color: 0xFF0000}, Right: model.Border{Style: model.BorderDouble},
			Top: model.Border{Style: model.BorderThick}, Bottom: model.Border{Style: model.BorderMedium}},
		{Color: model.Some(officeTheme.At(model.Accent1)), Fill: model.Some(model.Color(0xAABBCC)), Bottom: model.Border{Style: model.BorderThin, Color: 0xFF0000}},
		{},
		{Color: model.Some(model.Color(0))},
	} {
		if got := wb.Format(sh.FormatAt(i, 0)); got != want {
			t.Errorf("format of XF %d: %+v\nwant %+v", i, got, want)
		}
	}
	// The blank cells of a format of their own, the others left out.
	var blanks []int
	for _, r := range sh.Rows {
		for _, c := range r.Cells {
			if c.Col > 0 {
				blanks = append(blanks, r.Index*10+c.Col)
			}
		}
	}
	if !reflect.DeepEqual(blanks, []int{1, 21}) {
		t.Errorf("blank cells %v", blanks)
	}

	// The XF records of Excel 95: solid red, a thin blue bottom.
	font5 := rec(recFont, le16(200, 0, 0x7FFF, 400, 0), []byte{0, 0, 0, 0}, []byte{5}, []byte("Arial"))
	xf5 := rec(recXF, le16(0, 0, 0), []byte{0x20, 0}, le32(10|auto<<7|1<<16|1<<22|12<<25, 0))
	b5 := workbook(5, [][]byte{font5, xf5}, func(pos []uint32) [][]byte {
		return [][]byte{rec(recBoundSht, le32(pos[0]), []byte{0, 0}, []byte{1, 'A'})}
	}, bytes.Join([][]byte{bof(5, 0x0010), rec(recNumber, cell(0, 0, 0), float(1)), eof()}, nil))
	wb5, err := readStream(b5)
	if err != nil {
		t.Fatal(err)
	}
	if got := wb5.Format(wb5.Sheets[0].FormatAt(0, 0)); got != (model.CellFormat{Fill: model.Some(model.Color(0xFF0000)), Bottom: model.Border{Style: model.BorderThin, Color: 0x0000FF}}) {
		t.Errorf("format of Excel 95 %+v", got)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	sheets := func(pos []uint32) [][]byte { return nil }
	encrypted := workbook(8, [][]byte{rec(recFilePass, le16(0, 0, 0))}, sheets)
	one := func([]uint32) [][]byte { return [][]byte{boundSheetRec(0, 0, sheetWorksheet, "One")} }
	two := func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "One"), boundSheetRec(pos[0], 0, sheetWorksheet, "Two")}
	}
	for _, tt := range []struct {
		name    string
		streams map[string][]byte
		want    error
	}{
		{"no workbook stream", map[string][]byte{"Other": {1}}, errs.ErrCorrupt},
		{"no BOF", map[string][]byte{"Workbook": rec(recEOF)}, errs.ErrCorrupt},
		{"Excel 4", map[string][]byte{"Workbook": rec(recBOF4, le16(0, 0x10))}, errs.ErrUnsupported},
		{"Excel 3 by its version", map[string][]byte{"Workbook": rec(recBOF, le16(0x0300, 5))}, errs.ErrUnsupported},
		{"encrypted", map[string][]byte{"Workbook": encrypted}, errs.ErrPassword},
		{"cut short in its globals", map[string][]byte{"Workbook": bof(8, 0x0005)}, errs.ErrCorrupt},
		{"cut short before its sheet", map[string][]byte{"Workbook": workbook(8, nil, one)}, errs.ErrCorrupt},
		{"cut short in its sheet", map[string][]byte{"Workbook": workbook(8, nil, one, bof(8, 0x0010))}, errs.ErrCorrupt},
		{"two sheets in one place", map[string][]byte{"Workbook": workbook(8, nil, two, append(bof(8, 0x0010), eof()...))}, errs.ErrCorrupt},
	} {
		if _, _, err := readWith(compound(t, tt.streams), ""); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
	for _, tt := range []struct {
		name   string
		stream []byte
		want   bool
	}{
		{"encrypted", encrypted, true},
		{"plain", workbook(8, nil, sheets), false},
	} {
		if enc, err := IsEncrypted(compound(t, map[string][]byte{"Workbook": tt.stream})); enc != tt.want || err != nil {
			t.Errorf("IsEncrypted of %s: %v, %v", tt.name, enc, err)
		}
	}
	if _, err := IsEncrypted(compound(t, map[string][]byte{"Workbook": {1, 2}})); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("IsEncrypted of a damaged stream: %v", err)
	}
	if _, err := IsEncrypted(compound(t, map[string][]byte{"Other": {1, 2}})); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("IsEncrypted without stream: %v", err)
	}
}

// TestCursor checks strings split over CONTINUE records, each part of its
// characters stored on one byte or two.
func TestCursor(t *testing.T) {
	t.Parallel()

	r := &record{data: []byte{3, 0, 0, 'a'}, more: [][]byte{{1, 'b', 0}, {0, 'c'}}}
	c := newCursor(r, 0)
	if s := richString(c, c.u16()); s != "abc" || c.bad {
		t.Errorf("%q, bad %v", s, c.bad)
	}
	if s := c.chars(2, false); s != "" || !c.bad {
		t.Errorf("past the end %q, bad %v", s, c.bad)
	}
	c = newCursor(r, 0)
	if b := c.bytes(-1); len(b) != 0 || c.bad {
		t.Errorf("a negative number of bytes %v, bad %v", b, c.bad)
	}
	if b := c.bytes(9); len(b) != 9 || c.bad {
		t.Errorf("bytes %v, bad %v", b, c.bad)
	}
	c.skip(1)
	if !c.bad || c.u32() != 0 {
		t.Error("skipped past the end")
	}
}

// FuzzRead fuzzes the reader with the Workbook stream of the files of
// testdata and of one of a table: reading it may fail, never panic nor hang.
func FuzzRead(f *testing.F) {
	f.Add(tableSeed())
	for _, name := range []string{"testdata/values.xls", "testdata/formats.xls", "testdata/layout.xls", "testdata/password.xls"} {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			f.Fatal(err)
		}
		s, err := workbookStream(c)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _, _, _ = read(b, "kells") // errors are expected: only panics and hangs fail
	})
}

// TestReadLines checks the texts of several lines, which show as one in a
// cell that does not wrap.
func TestReadLines(t *testing.T) {
	t.Parallel()

	label := func(row, xf int, text string) []byte { return rec(recLabel, cell(row, 0, xf), xlstr(text)) }
	globals := [][]byte{fontRec("Arial", 200, false, false, 0x7FFF), xf8(0, 0x20, 0, 0, 0), xf8(0, 0x28, 0, 0, 0)}
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Lines")}
	}, bytes.Join([][]byte{bof(8, 0x0010), label(0, 0, "one\ntwo"), label(1, 1, "one\ntwo"), label(2, 0, "one two"), eof()}, nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	for row, want := range []model.Opt[bool]{model.Some(false), model.Some(true), {}} {
		c := wb.Sheets[0].Cell(row, 0)
		if c == nil || wb.Format(c.Format) != (model.CellFormat{Wrap: want}) {
			t.Errorf("row %d: %+v, want a format of wrapping %+v", row, c, want)
		}
	}
}
