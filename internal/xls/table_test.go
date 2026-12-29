package xls

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// frt returns the header of a record of Excel 2007 of type typ.
func frt(typ uint16) []byte { return append(le16(int(typ)), make([]byte, frtHeader-2)...) }

// tableOf is a table of the records the tests build.
type tableOf struct {
	rng           [4]int // its first and last rows, then its first and last columns
	source        uint32
	header, total bool
	flags         uint32
	name          string
	columns       [][]byte
}

// record returns the record of t, of type typ and of number id.
func (t tableOf) record(typ uint16, id uint32) []byte { return rec(typ, t.data(typ, id)) }

func (t tableOf) data(typ uint16, id uint32) []byte {
	is := map[bool]uint32{true: 1}
	b := bytes.Join([][]byte{frt(typ), le16(sharedTable), make([]byte, 5), le16(1), make([]byte, 6), le16(t.rng[:]...),
		le32(t.source, id, is[t.header], is[t.total], 9, 64, 0, t.flags), make([]byte, 32), xlstr(t.name), le16(len(t.columns))}, nil)
	if t.flags&tableProvider != 0 {
		b = append(b, xlstr("provider")...)
	}
	if t.flags&tableEntryID != 0 {
		b = append(b, xlstr("1")...)
	}
	return append(b, bytes.Join(t.columns, nil)...)
}

// columnOf returns the column called name of a table: its flags, the formats of
// its cells in the total row and in the row of new ones, then what follows them.
func columnOf(name string, flags uint32, total, insert []byte, more ...[]byte) []byte {
	return bytes.Join([][]byte{le32(1, 0, 0, 0, uint32(len(total)), 0xFFFFFFFF, flags, uint32(len(insert)), 0xFFFFFFFF),
		xlstr("source of " + name), xlstr(name), total, insert, bytes.Join(more, nil)}, nil)
}

// lookRec and tableNameRec return the LIST12 records of the look and of the
// name of the table before them.
func lookRec(flags int, style string) []byte {
	return rec(recTableInfo, frt(recTableInfo), le16(1), le32(1), le16(flags), xlstr(style))
}

func tableNameRec(name string) []byte {
	return rec(recTableInfo, frt(recTableInfo), le16(2), le32(1), xlstr(name), xlstr("a comment"))
}

// tablesBook returns the Workbook stream of a sheet of the records cells, after
// the globals.
func tablesBook(globals [][]byte, cells ...[]byte) []byte {
	return workbook(8, append([][]byte{fontRec("Arial", 200, false, false, 0x7FFF), xf8(0, 0x20, 0, 0, 0)}, globals...), func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "S")}
	}, bytes.Join(append(append([][]byte{bof(8, 0x0010)}, cells...), eof()), nil))
}

func TestReadTables(t *testing.T) {
	t.Parallel()

	noFilter := le32(0, 0)[:6]
	filter := append(le32(4), 0, 0, 1, 2, 3, 4)
	// A formula of a total row, of its size, then an array one, of a size not
	// stated.
	totals := append(le16(3), 1, 2, 3)
	long := make([]byte, 9000)
	plain := tableOf{rng: [4]int{0, 3, 0, 1}, header: true, flags: tableFilter | tableEntryID, name: "Plain",
		columns: [][]byte{columnOf("A", 1, nil, []byte{1, 2, 3}, noFilter), columnOf("B", 1, []byte{4, 5}, nil, filter)}}
	bare := tableOf{rng: [4]int{5, 9, 0, 3}, source: fromQuery, total: true, flags: tableProvider, name: "Bare", columns: [][]byte{
		columnOf("One", columnXMLMap, nil, nil, le16(1), le32(2, 7), xlstr("/a/b"), le32(1), le32(0)),
		columnOf("Two", columnTotal|columnFormula|columnStyleName, nil, nil, totals, totals, le32(2), le32(2), []byte{7, 7}, xlstr("Normal")),
		columnOf("Three", columnTotalText, nil, []byte{1}, xlstr("Total"), le32(3), le32(0)),
		columnOf("Four", columnXMLMap|columnTotal|columnTotalArray, nil, nil, le16(0)),
	}}
	continued := tableOf{rng: [4]int{11, 12, 0, 1}, name: "Long", columns: [][]byte{columnOf("Ends", 0, nil, long, le32(0)), columnOf("After", 0, nil, nil, le32(0))}}.data(recTable11, 3)
	shared := tableOf{rng: [4]int{14, 16, 0, 2}, source: fromSharePoint, name: "Provided", columns: [][]byte{columnOf("Id", 0, nil, nil, []byte{1, 2, 3}), columnOf("Lost", 0, nil, nil)}}
	hidden := tableOf{rng: [4]int{18, 19, 0, 1}, header: true, flags: tableFilter, name: "Hidden",
		columns: [][]byte{columnOf("A", 1|columnButtonHidden, nil, nil, noFilter), columnOf("B", 1|columnButtonHidden, nil, nil, noFilter)}}
	cell1 := tableOf{rng: [4]int{25, 25, 0, 0}, flags: tableCell, name: "Cell", columns: [][]byte{columnOf("A", 0, nil, nil)}}
	cut := tableOf{rng: [4]int{30, 32, 0, 0}, name: "Cut", columns: [][]byte{columnOf("A", 0, nil, nil)}}.data(recTable11, 9)

	wb, err := readStream(tablesBook(nil,
		rec(recLabel, cell(0, 0, 0), xlstr("Item")), rec(recNumber, cell(0, 1, 0), float(2026)),
		plain.record(recTable11, 1), lookRec(1|8|0x40, "tablestylelight3"), tableNameRec(""),
		bare.record(recTable12, 2), lookRec(2|4, ""), tableNameRec("Renamed"),
		rec(recTable11, continued[:8000]), rec(recContinue11, frt(recContinue11), continued[8000:]), lookRec(4, "No such style"),
		shared.record(recTable11, 4), hidden.record(recTable11, 5),
		cell1.record(recTable11, 6), tableNameRec("Not a table"), // told of none
		rec(recTable11, cut[:len(cut)-40]),
		rec(recTable11, cut[:40]), rec(recTable11), tableNameRec("Lost"), rec(recTableInfo)))
	if err != nil {
		t.Fatal(err)
	}
	names := func(names ...string) (columns []model.SheetColumn) {
		for _, n := range names {
			columns = append(columns, model.SheetColumn{Name: n})
		}
		return columns
	}
	want := []model.SheetTable{
		{Name: "Plain", Range: model.CellRange{Bottom: 3, Right: 1}, Style: "TableStyleLight3", Filter: true, Columns: names("A", "B"),
			Look: model.TableLook{HeaderRow: true, FirstColumn: true, BandedColumns: true}},
		{Name: "Renamed", Range: model.CellRange{Top: 5, Bottom: 9, Right: 3}, Columns: names("One", "Two", "Three", "Four"),
			Look: model.TableLook{TotalRow: true, LastColumn: true, BandedRows: true}},
		{Name: "Long", Range: model.CellRange{Top: 11, Bottom: 12, Right: 1}, Columns: names("Ends", "After"), Look: model.TableLook{BandedRows: true}},
		{Name: "Provided", Range: model.CellRange{Top: 14, Bottom: 16, Right: 2}, Columns: names("Id", "", "")},
		{Name: "Hidden", Range: model.CellRange{Top: 18, Bottom: 19, Right: 1}, Columns: names("A", "B"), Look: model.TableLook{HeaderRow: true}},
		{Name: "Cut", Range: model.CellRange{Top: 30, Bottom: 32}, Columns: names("")},
	}
	sh := wb.Sheets[0]
	if len(sh.Tables) != len(want) {
		t.Fatalf("%d tables, want %d", len(sh.Tables), len(want))
	}
	for i, got := range sh.Tables {
		if !reflect.DeepEqual(*got, want[i]) {
			t.Errorf("table %d is\n%+v\nwant\n%+v", i, *got, want[i])
		}
	}
	if got := sh.ColumnNames(sh.Tables[0]); !reflect.DeepEqual(got, []string{"Item", "2026"}) {
		t.Errorf("columns %q", got)
	}
}

// tableSeed returns the Workbook stream of a table of a style of its own, for
// the fuzzing of the reader.
func tableSeed() []byte {
	totals := append(le16(3), 1, 2, 3)
	return tablesBook([][]byte{
		dxfRec(property(propBack, []byte{3<<1 | 1, 4, 0x65, 0x66, 0xDC, 0xE6, 0xF1, 0xFF}), property(propBold, le16(700)), property(0x06, make([]byte, 8), le16(5))),
		styleRec(4, "Mine"), elementRec(0, 1, 0), elementRec(5, 3, 0)},
		tableOf{rng: [4]int{0, 4, 0, 1}, source: fromQuery, total: true, flags: tableFilter | tableEntryID, name: "Sales", columns: [][]byte{
			columnOf("Item", columnXMLMap|columnTotalText, []byte{1}, nil, le32(1), []byte{0, 0, 9}, le16(1), le32(2, 7), xlstr("/a"), xlstr("Total"), le32(1), le32(0)),
			columnOf("Qty", columnTotal, nil, []byte{2}, le32(0), le16(0), totals, le32(2), le32(0)),
		}}.record(recTable12, 1), lookRec(1|4, "Mine"), tableNameRec("Renamed"))
}

// property returns a property of a DXF record, of its type and its value.
func property(typ int, value ...[]byte) []byte {
	v := bytes.Join(value, nil)
	return append(le16(typ, len(v)+4), v...)
}

// dxfRec returns a DXF record of properties.
func dxfRec(properties ...[]byte) []byte {
	return rec(recDXF, frt(recDXF), le16(3, 0, len(properties)), bytes.Join(properties, nil))
}

func styleRec(flags int, name string) []byte {
	return rec(recTableStyle, frt(recTableStyle), le16(flags), le32(1), le16(len(name)), utf16le(name))
}

func elementRec(typ, band, dxf uint32) []byte {
	return rec(recStyleElement, frt(recStyleElement), le32(typ, band, dxf))
}

func TestReadTableStyles(t *testing.T) {
	t.Parallel()

	red, automatic := []byte{2<<1 | 1, 0xFF, 0, 0, 0xFF, 0, 0, 0xFF}, []byte{1, 64, 0, 0, 0, 0, 0, 0}
	themed := []byte{3<<1 | 1, 4, 0x65, 0x66, 0xDC, 0xE6, 0xF1, 0xFF} // as Excel writes accent 1, lighter 80%
	lighter := model.Color(0xDCE6F1).Linked(model.ColorLink{To: model.Accent1, Change: model.Lighter, Amount: 80000})
	other := []byte{3<<1 | 1, 5, 0, 0, 0x11, 0x22, 0x33, 0xFF} // accent 2 of another theme
	wb, err := readStream(tablesBook([][]byte{
		dxfRec(property(propText, red), property(propBold, le16(700)), property(propItalic, []byte{1}), property(propStrike, []byte{0}),
			property(propUnderline, le16(0x21)), property(propFont, le16(6), utf16le("a font")), property(propSize, le32(400)), property(propAlign, []byte{2})),
		dxfRec(property(propBack, themed), property(0x06, red, le16(5)), property(0x07, automatic, le16(1)), property(0x0B, red, le16(0)), property(0x0C, themed, le16(4)), property(0x0A, red, le16(1))),
		dxfRec(property(propPattern, []byte{2}), property(propFore, red), property(propText, automatic)),
		dxfRec(property(propPattern, []byte{1}), property(propFore, red)),
		dxfRec(property(0x03, make([]byte, 44)), property(propStop, make([]byte, 10), red), property(propStop, make([]byte, 10), themed)),
		dxfRec(property(propPattern, []byte{0}), property(propBack, red), property(propText, other), property(propScheme, []byte{2}), property(propFont, le16(7), utf16le("Calibri"))),
		rec(recDXF, frt(recDXF), le16(3, 0, 9), property(propBold, le16(400)), le16(propText, 500)),
		rec(recDXF, frt(recDXF), le16(3, 0, 2), le16(propPattern, 0), property(propBold, le16(700))),
		styleRec(4, "Mine"), elementRec(0, 1, 0), elementRec(5, 3, 1), elementRec(8, 200, 2), elementRec(1, 0, 3), elementRec(2, 0, 4), elementRec(12, 0, 5),
		elementRec(3, 0, 6), elementRec(4, 0, 7), elementRec(4, 0, 99), elementRec(13, 0, 0), rec(recStyleElement, frt(recStyleElement), le32(1)),
		styleRec(2, "Of pivot tables"), elementRec(0, 1, 0), styleRec(6, "Both"), elementRec(0, 1, 3),
		styleRec(4, "tablestylelight21"), elementRec(0, 1, 0), // which Excel has another of
	}, tableOf{rng: [4]int{0, 3, 0, 0}, name: "T"}.record(recTable11, 1), lookRec(4, "both")))
	if err != nil {
		t.Fatal(err)
	}
	line := func(s model.BorderStyle, c model.Color) model.Opt[model.Border] {
		return model.Some(model.Border{Style: s, Color: c})
	}
	fill := func(c model.Color) model.Opt[model.CellFill] { return model.FillOf(model.Some(c)) }
	mine := model.TableStyle{Name: "Mine"}
	none := model.Some(model.CellFill{})
	mine.Parts[model.WholeTable].Run = model.RunFormat{Font: "a font", Size: model.Some[int64](20 * model.Point), Bold: model.Some(true), Italic: model.Some(true),
		Strike: model.Some(false), Underline: model.Some(model.UnderlineSingle), Color: model.Some(model.Color(0xFF0000))}
	mine.Parts[model.WholeTable].Paragraph.Align = model.Some(model.AlignCenter)
	mine.Parts[model.OddRows] = model.PartFormat{Band: 3, Fill: fill(lighter), Lines: [model.PartLines]model.Opt[model.Border]{
		model.TopLine: line(model.BorderThick, 0xFF0000), model.BottomLine: line(model.BorderThin, 0), model.RowLine: line(model.BorderDotted, lighter),
		model.ColumnLine: line(model.NoBorder, 0)}}
	mine.Parts[model.EvenColumns] = model.PartFormat{Band: 9, Fill: fill(0xFF8080)}
	mine.Parts[model.HeaderRow].Fill = fill(0xFF0000)
	mine.Parts[model.TotalRow].Fill = fill(0xEE7379)
	mine.Parts[model.FirstColumn].Run.Bold = model.Some(false)
	mine.Parts[model.LastColumn] = model.PartFormat{Fill: none, Run: model.RunFormat{Bold: model.Some(true)}}
	mine.Parts[model.BottomRightCell] = model.PartFormat{Fill: none, Run: model.RunFormat{Font: "+mn-lt", Color: model.Some(model.Color(0x112233))}}
	both := model.TableStyle{Name: "Both"}
	both.Parts[model.WholeTable].Fill = fill(0xFF0000)
	if len(wb.TableStyles) != 2 {
		t.Fatalf("%d styles", len(wb.TableStyles))
	}
	for i, want := range []model.TableStyle{mine, both} {
		got := *wb.TableStyles[i]
		if got.Name != want.Name {
			t.Errorf("style %d is called %q", i, got.Name)
		}
		for part, f := range want.Parts {
			if got.Parts[part] != f {
				t.Errorf("part %d of %s is\n%+v\nwant\n%+v", part, want.Name, got.Parts[part], f)
			}
		}
	}
	if s := wb.Sheets[0].Tables[0].Style; s != "Both" {
		t.Errorf("the table has the style %q", s)
	}
}

// xfTheme returns an XFEXT record of the XF i, as Excel writes them: its text
// of the color color of the theme, its font that of the scheme scheme.
func xfTheme(i, color, scheme int) []byte {
	return rec(recXFExt, make([]byte, 12), le16(0, i, 0, 2, extText, 20, 3, 0), le32(uint32(color)), make([]byte, 8), le16(extScheme, 5), []byte{byte(scheme)})
}

// The fonts and the text that Excel 2007 says are those of the theme are, the
// default ones of the workbook included.
func TestReadThemeFonts(t *testing.T) {
	t.Parallel()

	globals := [][]byte{
		fontRec("Calibri", 220, false, false, 0x7FFF), fontRec("Cambria", 220, false, false, 0x7FFF), fontRec("Arial", 220, false, false, 0x7FFF), fontRec("Calibri", 220, true, false, 0x7FFF),
		xf8(0, 0x20, 0, 0, 0), xf8(1, 0x20, 0, 0, 0), xf8(2, 0x20, 0, 0, 0), xf8(3, 0x20, 0, 0, 0), xf8(0, 0x20, 0, 0, 0),
		xfTheme(0, 1, 2), xfTheme(1, 3, 1), xfTheme(2, 1, 2), xfTheme(3, 1, 0),
		rec(recXFExt, make([]byte, 12), le16(0, 4, 0, 1, extScheme, 4)), // which says nothing
	}
	cells := make([][]byte, 0, 7)
	cells = append(cells, bof(8, 0x0010))
	for i := range 5 {
		cells = append(cells, rec(recNumber, cell(i, 0, i), float(1)))
	}
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Fonts")}
	}, bytes.Join(append(cells, eof()), nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	if wb.Font != (model.RunFormat{}) || *wb.Theme != officeTheme {
		t.Errorf("the default font is %+v, the theme %+v", wb.Font, wb.Theme)
	}
	for i, want := range []model.CellFormat{
		{}, {Font: "+mj-lt", Color: model.Some(officeTheme.At(model.Text2))}, {Font: "Arial"}, {Font: "Calibri", Bold: model.Some(true)}, {Font: "Calibri"},
	} {
		if got := wb.Format(wb.Sheets[0].FormatAt(i, 0)); got != want {
			t.Errorf("format of XF %d: %+v\nwant %+v", i, got, want)
		}
	}
}

// The first font is the default one, whatever that of the first XF.
func TestFirstFont(t *testing.T) {
	t.Parallel()

	b := workbook(8, [][]byte{fontRec("Calibri", 220, false, false, 0x7FFF), fontRec("Cambria", 220, false, false, 0x7FFF), xf8(1, 0x20, 0, 0, 0), xfTheme(0, 1, 1)}, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Fonts")}
	}, bytes.Join([][]byte{bof(8, 0x0010), rec(recNumber, cell(0, 0, 0), float(1)), eof()}, nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	if wb.Font != (model.RunFormat{Font: "Calibri"}) {
		t.Errorf("the default font is %+v", wb.Font)
	}
	if f := wb.Format(wb.Sheets[0].FormatAt(0, 0)); f.Font != "+mj-lt" {
		t.Errorf("the cell is of the format %+v", f)
	}
}

// A workbook of another theme than the one of Office 2007 has its colors, those
// of cells and of the table styles of Excel.
func TestReadTheme(t *testing.T) {
	t.Parallel()

	th := officeTheme
	th.Colors[model.Background1], th.Colors[model.Text2], th.Colors[model.Accent1] = 0xFFFFEE, 0x44546A, 0x5B9BD5
	th.Fonts[model.HeadingFont], th.Fonts[model.BodyFont] = "Georgia", "Arial"
	var pkg bytes.Buffer
	w := zipx.NewWriter(&pkg)
	if err := w.Stored("theme/theme/theme1.xml", []byte(dml.ThemeXML(&th, dml.DefaultColorMap))); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	custom := append(append(frt(recTheme), le32(0)...), pkg.Bytes()...)
	filled := [][]byte{xf8(0, 0x20, 0, 1<<26, 8), xfExt(1, [4]uint32{extFore, 3, 4, 0})}
	cells := [][]byte{rec(recBlank, cell(9, 0, 1)), tableOf{rng: [4]int{0, 3, 0, 0}, header: true, name: "T"}.record(recTable11, 1), lookRec(4, "TableStyleMedium2")}
	for name, tt := range map[string]struct {
		theme [][]byte
		want  model.Theme
	}{
		"of Office 2007": {[][]byte{rec(recTheme, frt(recTheme), le32(124226))}, officeTheme},
		"custom":         {[][]byte{rec(recTheme, custom)}, th},
		"continued":      {[][]byte{rec(recTheme, custom[:99]), rec(recContinue12, frt(recContinue12), custom[99:])}, th},
		"damaged":        {[][]byte{rec(recTheme, custom[:len(custom)-9])}, officeTheme},
		"none":           {nil, officeTheme},
	} {
		wb, err := readStream(tablesBook(append(filled, tt.theme...), cells...))
		if err != nil {
			t.Fatal(err)
		}
		if wb.Theme == nil || *wb.Theme != tt.want {
			t.Errorf("%s: theme %+v, want %+v", name, wb.Theme, tt.want)
		}
		accent := tt.want.At(model.Accent1)
		if f := wb.Format(wb.Sheets[0].FormatAt(9, 0)); f.Fill != model.Some(accent) {
			t.Errorf("%s: the cell is filled with %+v", name, f.Fill)
		}
		if s := wb.TableStyles.Index().Style("TableStyleMedium2"); s == nil || s.Parts[model.HeaderRow].Fill != model.FillOf(model.Some(accent)) {
			t.Errorf("%s: the style of the table is %+v", name, s)
		}
	}
}
