package xls

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// The tokens of the parsed formulas the tests build, of BIFF8 unless their
// name says BIFF5.

func tInt(n int) []byte     { return append([]byte{ptgInt}, le16(n)...) }
func tNum(v float64) []byte { return append([]byte{ptgNum}, float(v)...) }
func tBool(b bool) []byte {
	if b {
		return []byte{ptgBool, 1}
	}
	return []byte{ptgBool, 0}
}
func tErr(e byte) []byte   { return []byte{ptgErr, e} }
func tStr(s string) []byte { return append([]byte{ptgStr, byte(len(s)), 0}, s...) }

// tStr16 returns a string token of characters of two bytes.
func tStr16(s string) []byte {
	u := utf16le(s)
	return append([]byte{ptgStr, byte(len(u)/2 - 1), 1}, u[:len(u)-2]...)
}

func tAttr(flags byte, data int) []byte { return append([]byte{ptgAttr, flags}, le16(data)...) }

// tSpace returns the spaces or line breaks of the kind kind, n of them.
func tSpace(kind, n byte) []byte { return []byte{ptgAttr, 0x40, kind, n} }

func tFunc(id int) []byte { return append([]byte{0x40 | ptgFunc}, le16(id)...) }
func tFuncVar(n, id int) []byte {
	return append([]byte{0x40 | ptgFuncVar, byte(n)}, le16(id)...)
}

// relCol returns the column of a reference of BIFF8, of a relative row
// and a relative column.
func relCol(c int) int { return c | 0xC000 }

// tRef returns a reference to a cell, relative.
func tRef(r, c int) []byte {
	return append([]byte{0x20 | ptgRef}, le16(r, relCol(c))...)
}

// tAbsRef returns an absolute reference to a cell.
func tAbsRef(r, c int) []byte { return append([]byte{0x20 | ptgRef}, le16(r, c)...) }

// tArea returns a reference to an area, relative.
func tArea(r0, r1, c0, c1 int) []byte {
	return append([]byte{0x20 | ptgArea}, le16(r0, r1, relCol(c0), relCol(c1))...)
}

func tName(idx int) []byte { return append([]byte{0x20 | ptgName}, le32(uint32(idx))...) }
func tNameX(ixti, idx int) []byte {
	return append([]byte{0x20 | ptgNameX}, le16(ixti, idx, 0)...)
}
func tRef3d(ixti, r, c int) []byte {
	return append([]byte{0x20 | ptgRef3d}, le16(ixti, r, relCol(c))...)
}
func tArea3d(ixti, r0, r1, c0, c1 int) []byte {
	return append([]byte{0x20 | ptgArea3d}, le16(ixti, r0, r1, relCol(c0), relCol(c1))...)
}

// formulaRec returns a FORMULA record of the cell at row and col, of the
// value result, of its tokens and of their extra data.
func formulaRec(row, col int, result []byte, rgce, extra []byte) []byte {
	return rec(recFormula, cell(row, col, 0), result, le16(0), le32(0), le16(len(rgce)), rgce, extra)
}

// nameRec returns a NAME record of BIFF8.
func nameRec(flags int, text string, itab int, rgce []byte) []byte {
	return rec(recName, le16(flags), []byte{0, byte(len(text))}, le16(len(rgce), 0, itab), make([]byte, 4), []byte{0}, []byte(text), rgce)
}

// formulaCase is a formula the tests build, and the text it is read as,
// "" for one the cell does not hold, whose value it keeps.
type formulaCase struct {
	rgce, extra []byte
	want        string
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// TestReadFormulas checks the tokens of formulas of BIFF8, the references
// to sheets, names and workbooks of the EXTERNSHEET record, the names of
// the workbook, and the formulas cells share.
func TestReadFormulas(t *testing.T) {
	t.Parallel()

	const add, mul, div, concat, union, isect, rng, paren = 0x03, 0x05, 0x06, 0x08, 0x10, 0x0F, 0x11, 0x15
	long := make([][]byte, 0, 80)
	for range 40 {
		long = append(long, tStr(strings.Repeat("x", 255)))
	}
	for range 39 {
		long = append(long, []byte{concat})
	}
	arrayExtra := join([]byte{1}, le16(1), // two columns, two rows
		[]byte{0x01}, float(1), []byte{0x02}, le16(1), []byte{0, 'a'},
		[]byte{0x04, 1}, make([]byte, 7), []byte{0x10, 0x07}, make([]byte, 7))
	cases := []formulaCase{
		{join(tInt(1), tInt(2), tInt(3), []byte{mul, add}), nil, "1+2*3"},
		{join(tRef(1, 0), []byte{0x14, 0x13}), nil, "-A2%"},
		{join(tInt(1), tInt(2), []byte{add, paren}, tInt(4), []byte{div}), nil, "(1+2)/4"},
		{join(tStr(`say "hi"`), tStr16("€"), []byte{concat}), nil, `"say ""hi"""&"€"`},
		{join(tArea(0, 1, 0, 1), tAttr(0x10, 0)), nil, "SUM(A1:B2)"},
		{join(tInt(1), tSpace(0, 2), tInt(2), []byte{add}), nil, "1+  2"},
		{join(tInt(5), tInt(1), tSpace(2, 1), tSpace(4, 1), []byte{paren, add}), nil, "5+ (1 )"},
		{join(tInt(5), tSpace(1, 1), tInt(1), tSpace(3, 1), tSpace(5, 1), []byte{paren, add}), nil, "5+\n(\n1\n)"},
		{join(tBool(true), tAttr(0x02, 0), tInt(1), tAttr(0x08, 0), tInt(2), tAttr(0x08, 0), tFuncVar(3, 1)), nil, "IF(TRUE,1,2)"},
		{join(tInt(2), tAttr(0x04, 2), le16(0, 0, 0), tInt(10), tInt(20), tFuncVar(3, 100)), nil, "CHOOSE(2,10,20)"},
		{join(tBool(false), []byte{ptgMissArg}, tInt(1), tFuncVar(3, 1)), nil, "IF(FALSE,,1)"},
		{join(tErr(0x2A), tFunc(2)), nil, "ISNA(#N/A)"},
		{join(tNum(0.1+0.2), tNum(1e20), []byte{add}, tNum(-1e-10), []byte{add}), nil, "0.3+1E+20+-1E-10"},
		{join([]byte{0x40 | ptgArray}, make([]byte, 7), tAttr(0x10, 0)), arrayExtra, `SUM({1,"a";TRUE,#DIV/0!})`},
		{join(tArea(0, 0xFFFF, 0, 0), append([]byte{0x20 | ptgArea}, le16(2, 3, 0, 0xFF)...), tFuncVar(2, 4)), nil, "SUM(A:A,$3:$4)"},
		{join(tRef(0, 0), tRef(0, 1), []byte{union}, tFuncVar(1, 4)), nil, "SUM((A1,B1))"},
		{join(tArea(0, 1, 0, 1), tArea(1, 2, 1, 2), []byte{isect}, tAbsRef(0, 0), tAbsRef(1, 1), []byte{rng}, []byte{add}), nil, "A1:B2 B2:C3+$A$1:$B$2"},
		{join([]byte{0x20 | ptgMemArea}, make([]byte, 6), tRef(0, 0), tRef(0, 1), []byte{union, paren}, tFuncVar(1, 4)),
			join(le16(2), make([]byte, 16)), "SUM((A1,B1))"},
		{join([]byte{0x20 | ptgMemFunc}, le16(0), []byte{0x20 | ptgMemNoMN}, le16(0), tRef(0, 0)), nil, "A1"},
		{join([]byte{0x20 | ptgRefErr}, make([]byte, 4), []byte{0x20 | ptgAreaErr}, make([]byte, 8), []byte{add}), nil, "#REF!+#REF!"},
		{join(tRef3d(0, 0, 0), tRef3d(1, 2, 3), tArea3d(2, 0, 1, 0, 1), []byte{0x20 | ptgRefErr3d}, le16(0), make([]byte, 4),
			tRef3d(3, 0, 0), tRef3d(7, 0, 0), tRef3d(6, 0, 0), []byte{0x20 | ptgAreaEr3d}, le16(1), make([]byte, 8), tFuncVar(8, 4)), nil,
			"SUM(Formulas!A1,'My Sheet'!D3,'Formulas:My Sheet'!A1:B2,Formulas!#REF!,#REF!A1,#REF!A1,A1,'My Sheet'!#REF!)"},
		{join(tName(1), tName(2), tName(99), tFuncVar(3, 4)), nil, "SUM(Rate,'My Sheet'!Local,#NAME?)"},
		{join(tNameX(5, 1), tInt(1), tFuncVar(2, udfFunction), tNameX(6, 1), []byte{add}, tNameX(6, 99), []byte{add}), nil, "EUROCONVERT(1)+Rate+#NAME?"},
		{join(tName(3), tArea(0, 1, 0, 0), tFuncVar(2, udfFunction)), nil, "SUMIFS(A1:A2)"},
		{join(tNameX(9, 1), tNameX(7, 1), []byte{add}), nil, "#NAME?+#NAME?"},
		// Formulas the cells do not hold: of another workbook, of a
		// command of macros, of unknown functions, damaged, too long.
		{tRef3d(4, 0, 0), nil, ""},
		{tNameX(4, 1), nil, ""},
		{join(tInt(1), tFuncVar(1, 0x8001)), nil, ""},
		{join(tInt(1), tFunc(9999)), nil, ""},
		{join(tInt(1), tFuncVar(1, 9999)), nil, ""},
		{tFuncVar(0, udfFunction), nil, ""},
		{[]byte{ptgNum, 1, 2, 3}, nil, ""},
		{join(tInt(1), tInt(2)), nil, ""},
		{[]byte{add}, nil, ""},
		{[]byte{0x13}, nil, ""},
		{[]byte{ptgParen}, nil, ""},
		{[]byte{0x18, 0x01, 0, 0, 0, 0}, nil, ""}, // of a formula of labels
		{join(long...), nil, ""},
		{join([]byte{0x40 | ptgArray}, make([]byte, 7)), join([]byte{0}, le16(0), []byte{0x05}), ""},
		{join([]byte{0x40 | ptgArray}, make([]byte, 7)), join([]byte{9}, le16(9)), ""},
	}
	rows := make([][]byte, 0, len(cases)+1)
	rows = append(rows, bof(8, 0x0010))
	for i, tt := range cases {
		rows = append(rows, formulaRec(i, 0, float(float64(i)), tt.rgce, tt.extra))
	}
	rows = append(rows, eof())

	// The formulas cells share, of arrays and of tables of data.
	exp := func(row, col int) []byte { return append([]byte{ptgExp}, le16(row, col)...) }
	shrFmla := func(top, bottom, left, right int, rgce []byte) []byte {
		return rec(recShrFmla, le16(top, bottom), []byte{byte(left), byte(right)}, le16(0, len(rgce)), rgce)
	}
	refN := func(dr, dc int) []byte {
		return append([]byte{0x20 | ptgRefN}, le16(dr&0xFFFF, relCol(dc&0xFF))...)
	}
	ref3dN := func(ixti, dr, dc int) []byte {
		return append([]byte{0x20 | ptgRef3d}, le16(ixti, dr&0xFFFF, relCol(dc&0xFF))...)
	}
	areaN := func(dr, dc int) []byte {
		return append([]byte{0x20 | ptgAreaN}, le16(dr, dr+1, relCol(dc&0xFF), relCol(dc&0xFF))...)
	}
	shared := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recNumber, cell(0, 0, 0), float(1)), rec(recNumber, cell(1, 0, 0), float(2)),
		formulaRec(0, 1, float(10), exp(0, 1), nil),
		shrFmla(0, 2, 1, 1, join(refN(0, -1), tInt(10), []byte{mul})),
		formulaRec(1, 1, float(20), exp(0, 1), nil),
		formulaRec(2, 1, float(30), exp(0, 1), nil),
		formulaRec(0, 2, float(2), exp(0, 2), nil),
		rec(recArray, le16(0, 1), []byte{2, 2}, le16(0), le32(0), le16(len(join(tArea(0, 1, 0, 0), tInt(2), []byte{mul}))),
			tArea(0, 1, 0, 0), tInt(2), []byte{mul}),
		formulaRec(1, 2, float(4), exp(0, 2), nil),
		formulaRec(0, 3, float(1), exp(0, 3), nil),
		shrFmla(0, 1, 3, 3, ref3dN(0, 0, -3)),
		formulaRec(1, 3, float(2), exp(0, 3), nil),
		formulaRec(0, 4, float(7), append([]byte{ptgTbl}, le16(0, 4)...), nil),
		rec(recTable, le16(0, 0), []byte{4, 4}, le16(0, 0, 0, 0, 0)),
		formulaRec(0, 5, float(9), exp(50, 50), nil), // of no shared formula
		formulaRec(0, 6, float(3), exp(2, 6), nil),   // of a cell of the range, as other programs write them
		shrFmla(0, 2, 6, 6, join(areaN(0, -6), tAttr(0x10, 0))),
		formulaRec(0, 7, float(0), join(tName(2), tName(1), []byte{add}), nil), // the name of this sheet
		eof(),
	}, nil)
	other := bytes.Join([][]byte{bof(8, 0x0010), eof()}, nil)
	chart := bytes.Join([][]byte{bof(8, 0x0020), eof()}, nil)

	nameCmt := rec(recNameCmt, make([]byte, 12), le16(4, 8), []byte{0}, []byte("Rate"), []byte{0}, []byte("the rate"))
	globals := [][]byte{
		rec(recSupBook, le16(4, 0x0401)),
		rec(recSupBook, le16(1, 8), []byte{0}, []byte("book.xls"), xlstr("Sheet1")),
		rec(recExternNm, le16(0), le32(0), []byte{4, 0}, []byte("Cost")),
		rec(recSupBook, le16(1, 0x3A01)),
		rec(recExternNm, le16(0), le32(0), []byte{11, 0}, []byte("EUROCONVERT")),
		rec(recExternSh, le16(8), le16(0, 0, 0), le16(0, 1, 1), le16(0, 0, 1), le16(0, 0xFFFF, 0xFFFF),
			le16(1, 0, 0), le16(2, 0xFFFE, 0xFFFE), le16(0, 0xFFFE, 0xFFFE), le16(9, 0, 0)),
		nameRec(0, "Rate", 0, join(append([]byte{0x20 | ptgRef3d}, le16(0, 0, 1)...))),
		nameRec(0, "Local", 2, join(append([]byte{0x20 | ptgArea3d}, le16(1, 0, 1, 0, 0)...))),
		nameRec(0x0E, "_xlfn.SUMIFS", 0, tErr(0x1D)),                                             // a newer function
		nameRec(0x0E, "Macro", 0, nil),                                                           // a procedure of macros
		nameRec(0x20, "\x06", 1, join(append([]byte{0x20 | ptgArea3d}, le16(0, 0, 1, 0, 1)...))), // Print_Area
		nameRec(0, "OfChart", 4, tInt(1)),                                                        // of a sheet left out
		nameRec(0x01, "Tax2010", 0, tInt(7)),                                                     // hidden, a cell for Excel 2007 and later
		nameRec(0, "Bad", 0, []byte{add}),                                                        // damaged
		nameRec(0x20, "\x63", 0, tInt(1)),                                                        // a built-in name kells does not know
		nameCmt,
	}
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{
			boundSheetRec(pos[0], 0, sheetWorksheet, "Formulas"),
			boundSheetRec(pos[1], 0, sheetWorksheet, "My Sheet"),
			boundSheetRec(pos[2], 0, sheetWorksheet, "Other"),
			boundSheetRec(pos[3], 0, sheetChart, "Chart"),
		}
	}, bytes.Join(rows, nil), shared, other, chart)
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 3 {
		t.Fatalf("%d sheets", len(wb.Sheets))
	}
	f, my := wb.Sheets[0], wb.Sheets[1]
	for i, tt := range cases {
		c := f.Cell(i, 0)
		switch {
		case c == nil:
			t.Errorf("formula %d: no cell", i)
		case tt.want == "" && (c.Type != model.NumberCell || c.Number != float64(i)):
			t.Errorf("formula %d: %+v, want its value", i, c)
		case tt.want != "" && (c.Type != model.FormulaCell || c.Text != tt.want || c.Result != model.NumberCell || c.Number != float64(i)):
			t.Errorf("formula %d: %q %+v, want %q", i, c.Text, c, tt.want)
		}
	}

	want := []value{
		{0, 0, model.NumberCell, 1.0}, {0, 1, model.FormulaCell, formulaOf{"A1*10", 10.0}},
		{0, 2, model.FormulaCell, formulaOf{"A1:A2*2", 2.0}}, {0, 3, model.FormulaCell, formulaOf{"Formulas!A1", 1.0}},
		{0, 4, model.NumberCell, 7.0}, {0, 5, model.NumberCell, 9.0}, {0, 6, model.FormulaCell, formulaOf{"SUM(A1:A2)", 3.0}},
		{0, 7, model.FormulaCell, formulaOf{"Local+Rate", 0.0}},
		{1, 0, model.NumberCell, 2.0}, {1, 1, model.FormulaCell, formulaOf{"A2*10", 20.0}},
		{1, 2, model.NoValue, resultOf{4.0}}, {1, 3, model.FormulaCell, formulaOf{"Formulas!A2", 2.0}},
		{2, 1, model.FormulaCell, formulaOf{"A3*10", 30.0}},
	}
	if got := layoutValues(my); !reflect.DeepEqual(got, want) {
		t.Errorf("shared formulas\n%v\nwant\n%v", got, want)
	}
	if want := []model.CellRange{{Top: 0, Left: 2, Bottom: 1, Right: 2}}; !reflect.DeepEqual(my.Arrays, want) {
		t.Errorf("arrays %+v", my.Arrays)
	}

	wantNames := []model.Name{
		{Name: "Rate", Formula: "Formulas!$B$1", Comment: "the rate"},
		{Name: "Local", Sheet: my, Formula: "'My Sheet'!$A$1:$A$2"},
		{Name: "_xlnm.Print_Area", Sheet: f, Formula: "Formulas!$A$1:$B$2"},
		{Name: "_Tax2010", Formula: "7", Hidden: true},
		{Name: "_c", Formula: "1"},
	}
	if !reflect.DeepEqual(wb.Names, wantNames) {
		t.Errorf("names %+v\nwant %+v", wb.Names, wantNames)
	}
}

// TestReadFormulasBIFF5 checks the tokens of formulas of Excel 95, whose
// references, names and strings are written otherwise, and its NAME and
// EXTERNSHEET records.
func TestReadFormulasBIFF5(t *testing.T) {
	t.Parallel()

	const add = 0x03
	str5 := func(s string) []byte { b := cp1251(s); return append([]byte{byte(len(b))}, b...) }
	ref5 := func(r, c int) []byte { return append([]byte{0x20 | ptgRef}, append(le16(r|0xC000), byte(c))...) }
	area5 := func(r0, r1, c0, c1 int) []byte {
		return append([]byte{0x20 | ptgArea}, append(le16(r0|0xC000, r1|0xC000), byte(c0), byte(c1))...)
	}
	ref3d5 := func(ixals, first, last, r, c int) []byte {
		return join([]byte{0x20 | ptgRef3d}, le16(ixals&0xFFFF), make([]byte, 8), le16(first&0xFFFF, last&0xFFFF, r|0xC000), []byte{byte(c)})
	}
	name5 := func(idx int) []byte { return join([]byte{0x20 | ptgName}, le16(idx), make([]byte, 12)) }
	nameX5 := func(idx int) []byte {
		return join([]byte{0x20 | ptgNameX}, le16(0xFFFF), make([]byte, 8), le16(idx), make([]byte, 12))
	}
	nameRec5 := func(text string, itab int, rgce []byte) []byte {
		return rec(recName, le16(0), []byte{0, byte(len(cp1251(text)))}, le16(len(rgce), 0, itab), make([]byte, 4), cp1251(text), rgce)
	}
	cases := []formulaCase{
		{join(ref5(0, 0), area5(0, 0x3FFF, 1, 1), []byte{add}), nil, "A1+B:B"},
		{append([]byte{ptgStr}, str5("Привет")...), nil, `"Привет"`},
		{name5(1), nil, "Итого"},
		{join(nameX5(1), nameX5(9), []byte{add}), nil, "Итого+#NAME?"},
		{join(ref3d5(-1, 1, 1, 0, 0), ref3d5(1, 0, 0, 0, 0), ref3d5(0, 0, 0, 0, 0), ref3d5(-1, 5, 5, 0, 0), tFuncVar(4, 4)), nil,
			"SUM(Лист2!A1,Лист2!A1,#REF!A1,#REF!A1)"},
		{ref3d5(2, 0, 0, 0, 0), nil, ""}, // of another workbook
		{join([]byte{0x40 | ptgArray}, make([]byte, 7), tAttr(0x10, 0)), join([]byte{0}, le16(0), []byte{0x02}, str5("да")), `SUM({"да"})`},
		{join([]byte{0x20 | ptgRefErr}, make([]byte, 3), []byte{0x20 | ptgAreaErr}, make([]byte, 6), []byte{add}), nil, "#REF!+#REF!"},
		{join(area5(0, 1, 0, 1), tAttr(0x10, 0)), nil, "SUM(A1:B2)"},
	}
	rows := make([][]byte, 0, len(cases)+6)
	rows = append(rows, bof(5, 0x0010))
	for i, tt := range cases {
		rows = append(rows, formulaRec(i, 0, float(float64(i)), tt.rgce, tt.extra))
	}
	// A formula two cells share, its references relative to each.
	refN5 := append([]byte{0x20 | ptgRefN}, append(le16(0|0xC000), 0xFF)...)
	exp := append([]byte{ptgExp}, le16(20, 1)...)
	rows = append(rows,
		formulaRec(20, 1, float(1), exp, nil),
		rec(recShrFmla, le16(20, 21), []byte{1, 1}, le16(0, len(refN5)), refN5),
		formulaRec(21, 1, float(2), exp, nil),
		eof())
	globals := [][]byte{
		rec(recCodePage, le16(1251)),
		rec(recExternSh, str5("\x03Лист2")),
		rec(recExternSh, []byte{9, 1}, []byte("book.xls")),
		nameRec5("Итого", 0, join([]byte{0x20 | ptgRef3d}, le16(0xFFFF), make([]byte, 8), le16(0, 0, 0), []byte{0})),
		nameRec5("Мест", 2, tInt(3)),
	}
	b := workbook(5, globals, func(pos []uint32) [][]byte {
		return [][]byte{
			rec(recBoundSht, le32(pos[0]), []byte{0, 0}, str5("Лист1")),
			rec(recBoundSht, le32(pos[1]), []byte{0, 0}, str5("Лист2")),
		}
	}, bytes.Join(rows, nil), bytes.Join([][]byte{bof(5, 0x0010), eof()}, nil))
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	sh := wb.Sheets[0]
	for i, tt := range cases {
		c := sh.Cell(i, 0)
		switch {
		case c == nil:
			t.Errorf("formula %d: no cell", i)
		case tt.want == "" && (c.Type != model.NumberCell || c.Number != float64(i)):
			t.Errorf("formula %d: %+v, want its value", i, c)
		case tt.want != "" && (c.Type != model.FormulaCell || c.Text != tt.want):
			t.Errorf("formula %d: %q, want %q", i, c.Text, tt.want)
		}
	}
	for r, want := range map[int]string{20: "A21", 21: "A22"} {
		if c := sh.Cell(r, 1); c == nil || c.Text != want {
			t.Errorf("shared formula of row %d: %+v, want %q", r+1, c, want)
		}
	}
	wantNames := []model.Name{{Name: "Итого", Formula: "Лист1!$A$1"}, {Name: "Мест", Sheet: wb.Sheets[1], Formula: "3"}}
	if !reflect.DeepEqual(wb.Names, wantNames) {
		t.Errorf("names %+v\nwant %+v", wb.Names, wantNames)
	}
}

// TestCalculated checks that the results of a file are taken for those of its
// cells when Excel wrote it, and no formula says it is to be computed.
func TestCalculated(t *testing.T) {
	t.Parallel()

	// summary returns summary information of the name of an application alone.
	summary := func(application string) []byte {
		fmtid := []byte{0xE0, 0x85, 0x9F, 0xF2, 0xF9, 0x4F, 0x68, 0x10, 0xAB, 0x91, 0x08, 0x00, 0x2B, 0x27, 0xB3, 0xD9}
		value := append([]byte(application), 0)
		return join(le16(0xFFFE, 0), make([]byte, 20), le32(1), fmtid, le32(48),
			le32(uint32(24+len(value)), 1, 18, 16), le32(30, uint32(len(value))), value)
	}
	for _, tt := range []struct {
		application string
		flags       byte
		want        bool
	}{
		{"Microsoft Excel", 0, true}, {"Microsoft Macintosh Excel", 1, true}, // 1: of a value that changes by itself
		{"Microsoft Excel", 2, false}, {"", 0, false},
	} {
		f := formulaRec(0, 0, float(3), tInt(3), nil)
		f[4+14] = tt.flags
		b := workbook(8, nil, func(pos []uint32) [][]byte { return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "A")} },
			join(bof(8, 0x0010), f, eof()))
		wb, _, err := readWith(compound(t, map[string][]byte{"Workbook": b, "\x05SummaryInformation": summary(tt.application)}), "")
		if err != nil {
			t.Fatal(err)
		}
		if c := wb.Sheets[0].Cell(0, 0); c.Result != model.NumberCell || c.Number != 3 || wb.Meta.Application != tt.application {
			t.Errorf("%+v of %q", c, wb.Meta.Application)
		}
		if wb.Calculated != tt.want {
			t.Errorf("%q, flags %d: calculated %v", tt.application, tt.flags, wb.Calculated)
		}
	}
}
