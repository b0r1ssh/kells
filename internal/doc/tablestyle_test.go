package doc

import (
	"reflect"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// std returns the STD of a style of kind stk, on the style base, of UPXs upx.
func std(sti, stk, base int, name string, upx ...[]byte) []byte {
	b := le.AppendUint16(nil, uint16(sti))
	b = le.AppendUint16(b, uint16(stk|base<<4))
	b = le.AppendUint16(b, uint16(len(upx)|istdNone<<4))
	b = append(b, 0, 0, 0, 0)
	b = le.AppendUint16(b, uint16(len(name)))
	for _, u := range utf16.Encode([]rune(name)) {
		b = le.AppendUint16(b, u)
	}
	b = append(b, 0, 0)
	for _, u := range upx {
		b = append(le.AppendUint16(b, uint16(len(u))), u...)
		b = append(b, make([]byte, len(b)&1)...)
	}
	return b
}

// operand returns the sprm op of operand arg after its size.
func operand(op uint16, arg ...[]byte) []byte {
	b := grpprl(arg...)
	return sprm(op, append([]byte{byte(len(b))}, b...)...)
}

// cnf returns the sprms of the part of a cnfc, those of the sprm op.
func cnf(op, cnfc uint16, sprms ...[]byte) []byte {
	return operand(op, append([][]byte{le.AppendUint16(nil, cnfc)}, sprms...)...)
}

// shade10 returns an SHD of the color c behind, clear; automatic for none.
func shade10(c ...byte) []byte {
	b := append([]byte{0, 0, 0, 0xFF}, 0, 0, 0, 0xFF, 0, 0)
	if len(c) > 0 {
		copy(b[4:], append(c, 0))
	}
	return b
}

// brc8 returns a Brc of the color c, of brcType typ, 0.5 point wide.
func brc8(typ byte, c ...byte) []byte { return append(append([]byte{}, c...), 0, 4, typ, 0, 0) }

// styledSTSH returns the STSH of the styles 12, Table Grid under the name of
// another language, and 13, Facture, based on it, with a look for some of
// its parts.
func styledSTSH() []byte {
	grid := repeat(6, brc8(1, 0, 0, 0))
	facture := grpprl(
		sprm(sprmTIstd, 13, 0),
		sprm(sprmTCHorzBands, 1),
		cnf(sprmTCnf, 0x0001, operand(sprmTCellShdStyle, shade10(0, 0, 0x80)), operand(sprmTCellBrcBottomStyle, brc8(3, 0xFF, 0, 0))),
		cnf(sprmTCnf, 0x0008, operand(sprmTCellShdStyle, shade10()), operand(sprmTCellBrcLeftStyle, repeat(8, []byte{0xFF}))),
		cnf(sprmTCnf, 0x0040, operand(sprmTCellShdStyle, shade10(0xDD, 0xEE, 0xFF))),
		cnf(sprmTCnf, 0x0010, operand(sprmTCellShdStyle, shade10(1, 2, 3))), // columns banded, of no size
		cnf(sprmTCnf, 0x1000, operand(sprmTCellShdStyle, shade10(1, 2, 3))), // no part
	)
	stds := make([][]byte, 14)
	stds[istdNormal] = std(stiNormal, 1, istdNone, "Standard", make([]byte, 2), nil)
	stds[istdTableNormal] = std(105, 3, istdNone, "Normale Tabelle", nil, nil, nil)
	stds[12] = std(stiTableGrid, 3, istdTableNormal, "Tabellenraster", operand(sprmTTableBorders, grid), grpprl([]byte{12, 0}, sprm(sprmPDyaAfter, 0, 0)), nil)
	stds[13] = std(0xFFE, 3, 12, "Facture", facture,
		grpprl([]byte{13, 0}, cnf(sprmPCnf, 0x0001, sprm(sprmPJc, 1))),
		grpprl(sprm(sprmCFItalic, 1), cnf(sprmCCnf, 0x0001, sprm(sprmCFBold, 1), sprm(sprmCCv, 0, 0, 0, 0xFF)), cnf(sprmCCnf, 0x0400, sprm(sprmCCv, 9, 8, 7, 0))))
	b := le.AppendUint16(nil, 18) // the size of the Stshi
	b = le.AppendUint16(b, uint16(len(stds)))
	b = append(b, make([]byte, 16)...)
	for _, s := range stds {
		b = append(le.AppendUint16(b, uint16(len(s))), s...)
	}
	return b
}

// styledReader returns a reader of the styles of styledSTSH.
func styledReader() *reader {
	rd := &reader{d: &model.Document{}}
	rd.styles, _ = readStyles(styledSTSH())
	rd.buildStyles()
	rd.tableStyles = rd.d.TableStyles.Index()
	return rd
}

func TestReadTableStyles(t *testing.T) {
	t.Parallel()

	d := styledReader().d
	if len(d.Styles) != 1 || d.Styles[0].Name != model.NormalStyle {
		t.Errorf("%d styles of text", len(d.Styles))
	}
	grid := &model.TableStyle{Name: "Table Grid"}
	grid.Parts[model.WholeTable].Paragraph.SpaceAfter = model.Some(int64(0))
	for i := range grid.Parts[model.WholeTable].Lines {
		grid.Parts[model.WholeTable].Lines[i] = model.Some(model.Border{Style: model.BorderThin})
	}
	facture := &model.TableStyle{Name: "Facture", BasedOn: "Table Grid"}
	facture.Parts[model.WholeTable].Run.Italic = model.Some(true)
	header := &facture.Parts[model.HeaderRow]
	header.Fill = model.FillOf(model.Some(model.Color(0x000080)))
	header.Lines[model.BottomLine] = model.Some(model.Border{Style: model.BorderDouble, Color: 0xFF0000})
	header.Paragraph.Align = model.Some(model.AlignCenter)
	header.Run = model.RunFormat{Bold: model.Some(true), Color: model.Some(model.Color(0xFFFFFF))} // the automatic color, on navy
	facture.Parts[model.LastColumn].Fill = model.Some(model.CellFill{})
	facture.Parts[model.LastColumn].Lines[model.LeftLine] = model.Some(model.Border{})
	facture.Parts[model.OddRows].Fill = model.FillOf(model.Some(model.Color(0xDDEEFF)))
	facture.Parts[model.OddRows].Band, facture.Parts[model.EvenRows].Band = 1, 1
	facture.Parts[model.BottomRightCell].Run.Color = model.Some(model.Color(0x090807))
	want := model.TableStyles{grid, facture}
	if len(d.TableStyles) != len(want) {
		t.Fatalf("%d table styles, want %d", len(d.TableStyles), len(want))
	}
	for i, s := range d.TableStyles {
		if !reflect.DeepEqual(s, want[i]) {
			t.Errorf("table style\n%+v\nwant\n%+v", s, want[i])
		}
	}
}

// Of the cells of a table of the style Facture, the colors of their fills
// and their sides, Brc80s: thin black, double red, and none.
var (
	navy, light, red = []byte{0, 0, 0x80}, []byte{0xDD, 0xEE, 0xFF}, []byte{0xFF, 0, 0}
	thin, double     = []byte{4, 1, 1, 0}, []byte{4, 3, 6, 0}
	none             = []byte{0xFF, 0xFF, 0xFF, 0xFF}
)

// rowSprms returns the sprms of the end of a row of two cells, each filled
// with the color of fills, nil for none, and of the sides of sides, top,
// left, bottom, right. The Data stream has those it sets itself from byte 2.
func rowSprms(header bool, fills [2][]byte, sides [2][4][]byte) []byte {
	def := []byte{2, 0, 0, 100, 0, 200, 0}
	for _, cell := range sides {
		def = append(def, 0, 0, 0, 0)
		for _, s := range cell {
			def = append(def, s...)
		}
	}
	g := grpprl(
		sprm(sprmPTableProps, 2, 0, 0, 0),
		sprm(sprmTDefTable, append(le.AppendUint16(nil, uint16(len(def)+1)), def...)...),
		operand(sprmTDefTableShd, shade10(fills[0]...), shade10(fills[1]...)),
	)
	if header {
		g = append(g, sprm(sprmTTableHeader, 1)...)
	}
	return g
}

// styledData returns the Data stream of a table of the style istd, of a look
// of a header row, a last column and banded rows.
func styledData(istd byte) []byte {
	g := grpprl(sprm(sprmTIstd, istd, 0), sprm(sprmTTlp, 0, 0, 0x20, 0x05))
	return append(le.AppendUint16([]byte("xx"), uint16(len(g))), g...)
}

// styledFile returns a doc file of a table of the style Facture, of two rows
// of two cells, the first one repeated.
func styledFile(t testing.TB) []byte {
	const text, page = 512, 1024 // where the WordDocument stream keeps the text and the PAPXs
	doc := make([]byte, page+512)
	copy(doc, fibOf(nFibWord97, 0))
	chars := "a\ab\a\ac\ad\a\a"
	copy(doc[text:], chars)
	doc[34], doc[48], doc[52] = 4, byte(len(chars)), fcClx+1 // of FibRgLw97, ccpText; of FibRgFcLcb, up to the Clx

	// The paragraphs: that of each cell, with its mark, and the end of each
	// row, whose PAPXs fill the page from its end.
	fkp := doc[page:]
	inTable := grpprl([]byte{0, 0}, sprm(sprmPFInTable, 1))
	ends := [2][]byte{
		rowSprms(true, [2][]byte{navy, navy}, [2][4][]byte{{thin, thin, double, thin}, {thin, none, double, thin}}),
		rowSprms(false, [2][]byte{light, nil}, [2][4][]byte{{thin, thin, thin, thin}, {thin, none, thin, thin}}),
	}
	at, paras := 511, []int{2, 2, 1, 2, 2, 1}
	fc := text
	for i, n := range paras {
		papx := inTable
		if n == 1 {
			papx = grpprl(inTable, sprm(sprmPFTtp, 1), ends[i/3])
		}
		at = (at - len(papx) - 2) &^ 1
		copy(fkp[at:], append([]byte{0, byte((len(papx) + 1) / 2)}, papx...))
		le.PutUint32(fkp[4*i:], uint32(fc))
		fkp[4*(len(paras)+1)+13*i] = byte(at / 2)
		fc += n
	}
	le.PutUint32(fkp[4*len(paras):], uint32(fc))
	fkp[511] = byte(len(paras))

	var table []byte
	add := func(i int, b []byte) {
		le.PutUint32(doc[54+8*i:], uint32(len(table)))
		le.PutUint32(doc[58+8*i:], uint32(len(b)))
		table = append(table, b...)
	}
	u32 := func(vs ...uint32) []byte {
		var b []byte
		for _, v := range vs {
			b = le.AppendUint32(b, v)
		}
		return b
	}
	add(fcStshf, styledSTSH())
	add(fcPlcfBtePapx, u32(text, uint32(fc), page/512))
	pcd := grpprl(u32(0, uint32(len(chars))), []byte{0, 0}, u32(text*2|0x40000000), []byte{0, 0})
	add(fcClx, grpprl([]byte{2}, u32(uint32(len(pcd))), pcd))
	return compound(t, "WordDocument", doc, "0Table", table, "Data", styledData(13))
}

func TestReadStyledFile(t *testing.T) {
	t.Parallel()

	d, err := readBytes(styledFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.TableStyles) != 2 || len(d.Body) != 1 {
		t.Fatalf("%d table styles, %d blocks", len(d.TableStyles), len(d.Body))
	}
	tb, ok := d.Body[0].(*model.Table)
	if !ok || tb.Style != "Facture" || tb.HeaderRows != 1 || !tb.Look.LastColumn {
		t.Fatalf("read %+v", d.Body[0])
	}
	if got, want := cellTexts(tb), ([][][]string{{{"a"}, {"b"}}, {{"c"}, {"d"}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("cells %q, want %q", got, want)
	}
	for r, row := range tb.Cells {
		for c, cell := range row {
			cell.Paragraphs = nil
			if !reflect.DeepEqual(cell, model.TableCell{}) {
				t.Errorf("cell %d, %d sets %+v, which its style gives", r, c, cell)
			}
		}
	}
}

// The rows of a doc file have the look of the style of their table drawn:
// what the table shows as its style is left to it, the rest set.
func TestReadStyledTable(t *testing.T) {
	t.Parallel()

	row := func(header bool, fills [2][]byte, sides [2][4][]byte) rawRow {
		return rawRow{sprms: rowSprms(header, fills, sides), cells: [][]*rawPara{{{p: &model.Paragraph{}}}, {{p: &model.Paragraph{}}}}}
	}
	rows := []rawRow{
		row(true, [2][]byte{navy, navy}, [2][4][]byte{{thin, thin, double, thin}, {thin, none, double, thin}}),
		row(false, [2][]byte{light, nil}, [2][4][]byte{{thin, thin, thin, thin}, {thin, none, thin, thin}}),
		row(true, [2][]byte{red, light}, [2][4][]byte{{thin, thin, none, thin}, {thin, thin, thin, thin}}), // repeats no longer
		row(false, [2][]byte{nil, nil}, [2][4][]byte{{thin, thin, thin, thin}, {thin, none, thin, thin}}),
	}
	for _, tt := range []struct {
		name string
		data []byte
	}{{"no such style", styledData(99)}, {"a style of text", styledData(istdNormal)}, {"Table Normal", styledData(istdTableNormal)}, {"no sprms of its own", nil}} {
		rd := styledReader()
		rd.data = tt.data
		tb := rd.table(rows)
		fill := tb.Cells[1][0].Fill
		if tb.Style != "" || tb.Look != (model.TableLook{}) || fill != model.FillOf(model.Some(model.Color(0xDDEEFF))) || !tb.Cells[0][0].Top.Set || tb.Cells[1][1].Left.Set {
			t.Errorf("%s: a table of style %q, of look %+v, of cells %+v", tt.name, tb.Style, tb.Look, tb.Cells)
		}
	}

	rd := styledReader()
	rd.data = styledData(13)
	tb := rd.table(rows)
	if want := (model.TableLook{HeaderRow: true, LastColumn: true, BandedRows: true}); tb.Style != "Facture" || tb.Look != want || tb.HeaderRows != 1 {
		t.Errorf("style %q, look %+v, %d rows repeat", tb.Style, tb.Look, tb.HeaderRows)
	}
	type cell = model.TableCell
	line := model.Some(model.Border{Style: model.BorderThin})
	want := [][]cell{
		{{}, {}},
		{{}, {}},
		{{Fill: model.FillOf(model.Some(model.Color(0xFF0000))), Bottom: model.Some(model.Border{})}, {Fill: model.FillOf(model.Some(model.Color(0xDDEEFF))), Left: line}},
		{{Fill: model.Some(model.CellFill{})}, {}},
	}
	for r := range want {
		for c, w := range want[r] {
			got := tb.Cells[r][c]
			got.Paragraphs = nil
			if !reflect.DeepEqual(got, w) {
				t.Errorf("cell %d, %d sets %+v, want %+v", r, c, got, w)
			}
		}
	}
}
