package xls

import (
	"bytes"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// shapes.xls, which LibreOffice saved from a workbook kells wrote, holds
// on its sheet a picture, a rectangle, an ellipse, which LibreOffice saves
// as a shape of its own, read as a rectangle, a text box, which it saves
// as a rectangle, and a line.
func TestReadDrawings(t *testing.T) {
	wb := readFile(t, "testdata/shapes.xls")
	got := wb.Sheets[0].Drawings
	want := []struct {
		kind     model.ShapeKind
		from, to model.CellPoint
		text     string
	}{
		{model.PictureShape, model.CellPoint{Col: 1, Row: 2}, model.CellPoint{Col: 2, Row: 6}, ""},
		{model.DrawnShape, model.CellPoint{Col: 3, Row: 2}, model.CellPoint{Col: 4, Row: 5}, "Rectangle"},
		{model.DrawnShape, model.CellPoint{Col: 6, Row: 2}, model.CellPoint{Col: 7, Row: 5}, "Ellipse"},
		{model.DrawnShape, model.CellPoint{Col: 1, Row: 8}, model.CellPoint{Col: 3, Row: 10}, "Zone de texte\nsur deux lignes"},
		{model.LineShape, model.CellPoint{Col: 5, Row: 8}, model.CellPoint{Col: 7, Row: 10}, ""},
	}
	if len(got) != len(want) {
		t.Fatalf("%d drawings, want %d", len(got), len(want))
	}
	for i, w := range want {
		s := got[i]
		from, to := s.Cells.From, s.Cells.To
		from.X, from.Y, to.X, to.Y = 0, 0, 0, 0
		if s.Kind != w.kind || from != w.from || to != w.to || shapeText(s) != w.text {
			t.Errorf("drawing %d: %v %+v-%+v %q, want %v %+v-%+v %q", i, s.Kind, from, to, shapeText(s), w.kind, w.from, w.to, w.text)
		}
	}
	if p := got[0].Picture; p == nil || p.Type != model.PNG || len(p.Data) == 0 {
		t.Errorf("picture %+v", p)
	}
	if r := got[1]; !r.HasFill || r.Fill != 0x4472C4 || !r.HasLine {
		t.Errorf("rectangle fill %v/%06x, line %v", r.HasFill, r.Fill, r.HasLine)
	}
	if l := got[4]; !l.HasLine || l.HasFill || l.TailEnd != model.TriangleArrowhead {
		t.Errorf("line %v, fill %v, arrowhead %v", l.HasLine, l.HasFill, l.TailEnd)
	}
}

// shapeText returns the text of the paragraphs of s, a line each.
func shapeText(s *model.Shape) string {
	var b bytes.Buffer
	for i, p := range s.Paragraphs {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// The OfficeArt of the drawings the tests build.

// art returns an OfficeArt record of type typ, of the instance inst,
// its body the concatenation of data.
func art(typ uint16, inst int, data ...[]byte) []byte {
	ver := 0
	switch typ {
	case msbin.RecDgContainer, msbin.RecSpgrContainer, msbin.RecSpContainer:
		ver = 0xF
	case msbin.RecFOPT:
		ver = 3
	case msbin.RecFSP:
		ver = 2
	}
	body := bytes.Join(data, nil)
	b := append(le16(inst<<4|ver, int(typ)), le32(uint32(len(body)))...)
	return append(b, body...)
}

// opt returns an FOPT record of the properties, ids then values.
func opt(props ...uint32) []byte {
	var b []byte
	for i := 0; i+1 < len(props); i += 2 {
		b = append(b, le16(int(props[i]))...)
		b = append(b, le32(props[i+1])...)
	}
	return art(msbin.RecFOPT, len(props)/2, b)
}

// spOf returns the SpContainer of a shape of the type spt, of the
// properties, placed by the client anchor of the flags and of the
// corners, the column, its offset, the row and its offset of each: its
// records up to its client data, then its client text box when it has
// one, which an MSODRAWING record of its own holds.
func spOf(spt int, props []uint32, flags int, corners [8]int, textBox bool) (head, box []byte) {
	anchor := le16(flags)
	for _, v := range corners {
		anchor = append(anchor, le16(v)...)
	}
	body := bytes.Join([][]byte{
		art(msbin.RecFSP, spt, le32(1024, 0x0A00)),
		opt(props...),
		art(msbin.RecClientAnchor, 0, anchor),
		art(msbin.RecClientData, 0),
	}, nil)
	if textBox {
		box = art(msbin.RecClientTextbox, 0, le32(0))
	}
	head = append(le16(0xF, msbin.RecSpContainer), le32(uint32(len(body)+len(box)))...)
	return append(head, body...), box
}

// objRec returns an OBJ record of an object of the type ot.
func objRec(ot int) []byte {
	return rec(recObj, le16(0x15, 0x12, ot, 1, 0x6011), make([]byte, 12), le16(0, 0))
}

// txoRecs returns a TXO record of the Latin-1 text s, aligned across by
// align, its runs of fonts each the character it starts at then its
// font, and the CONTINUE records of its text and of its runs.
func txoRecs(s string, align int, runs ...int) []byte {
	var rb []byte
	for _, v := range runs {
		rb = append(rb, le16(v)...)
		if len(rb)%8 == 4 {
			rb = append(rb, 0, 0, 0, 0)
		}
	}
	rb = append(rb, le16(len(s), 0, 0, 0)...) // the last run, at the end of the text
	return bytes.Join([][]byte{
		rec(recTxo, le16(align<<1, 0), make([]byte, 6), le16(len(s), len(rb), 0), make([]byte, 4)),
		rec(recContinue, append([]byte{0}, s...)),
		rec(recContinue, rb),
	}, nil)
}

// A sheet of drawings whose OfficeArt is split as Excel and others write
// it: a text box of two lines and two fonts, centered, its shape held in
// MSODRAWING records; a line whose shape a CONTINUE record after the
// text of the text box holds, and a rectangle whose shape a CONTINUE
// record after the OBJ record of the line holds, of a fill of the
// palette, kept in place when the cells move; a group, whose shapes kells
// leaves out; a comment, which it leaves out but whose text it reads; and
// an ellipse of a text.
func TestReadDrawingsBuilt(t *testing.T) {
	// The group of all the shapes, of no anchor nor object.
	group := art(msbin.RecSpContainer, 0, art(msbin.RecFSPGR, 1, make([]byte, 16)), art(msbin.RecFSP, 0, le32(1024, 0x0005)))
	box, boxText := spOf(msbin.SptTextBox, nil, 2, [8]int{1, 512, 1, 128, 3, 0, 4, 0}, true)
	line, _ := spOf(msbin.SptLine, []uint32{msbin.PropLineColor, 0x0800000C}, 0, [8]int{4, 0, 6, 0, 6, 0, 8, 0}, false)
	rect, _ := spOf(msbin.SptRectangle, []uint32{msbin.PropFillColor, 0x0800000A}, 1, [8]int{0, 0, 10, 0, 2, 0, 12, 0}, false)
	// A group turned a quarter turn, whose anchor, A15:C17, is the box of
	// the group turned, as Office stores it, its space 1000 by 1000, and a
	// rectangle over its left half.
	innerGroup, _ := spOf(0, []uint32{msbin.PropRotation, 90 << 16}, 0, [8]int{0, 0, 14, 0, 2, 0, 16, 0}, false)
	innerGroup = bytes.Replace(innerGroup, art(msbin.RecFSP, 0, le32(1024, 0x0A00)),
		append(art(msbin.RecFSPGR, 1, le32(0, 0, 1000, 1000)), art(msbin.RecFSP, 0, le32(1025, 0x0A01))...), 1)
	innerGroup = append(le16(0xF, msbin.RecSpContainer), append(le32(uint32(len(innerGroup)-8)), innerGroup[8:]...)...)
	inner := art(msbin.RecSpContainer, 0, art(msbin.RecFSP, msbin.SptRectangle, le32(1026, 0x0A00)), opt(),
		art(msbin.RecChildAnchor, 0, le32(0, 0, 500, 1000)), art(msbin.RecClientData, 0))
	note, noteText := spOf(msbin.SptTextBox, nil, 0, [8]int{5, 0, 1, 0, 7, 0, 3, 0}, true)
	oval, ovalText := spOf(msbin.SptEllipse, nil, 0, [8]int{8, 0, 1, 0, 9, 0, 3, 0}, true)
	nested := append(le16(0xF, msbin.RecSpgrContainer), le32(uint32(len(innerGroup)+len(inner)))...)
	nested = append(append(nested, innerGroup...), inner...)
	shapes := [][]byte{group, box, boxText, line, rect, nested, note, noteText, oval, ovalText}
	size := 0
	for _, s := range shapes {
		size += len(s)
	}
	spgr := append(le16(0xF, msbin.RecSpgrContainer), le32(uint32(size))...)
	fdg := art(0xF008, 1, le32(7, 1025))
	dg := append(le16(0xF, msbin.RecDgContainer), le32(uint32(len(fdg)+len(spgr)+size))...)
	head := bytes.Join([][]byte{dg, fdg, spgr, group, box}, nil)

	sheet := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recMsoDrawing, head), objRec(6),
		rec(recMsoDrawing, boxText), txoRecs("Bold\nplain", 2, 0, 5, 4, 0),
		rec(recContinue, line), objRec(1),
		rec(recContinue, rect), objRec(2),
		rec(recMsoDrawing, nested[:8+len(innerGroup)]), objRec(0),
		rec(recMsoDrawing, inner), objRec(2),
		rec(recMsoDrawing, note), objRec(0x19),
		rec(recMsoDrawing, noteText), txoRecs("A comment", 0, 0, 0),
		rec(recMsoDrawing, oval), objRec(3),
		rec(recMsoDrawing, ovalText), txoRecs("Oval", 0, 0, 0),
		eof(),
	}, nil)
	globals := [][]byte{
		fontRec("Arial", 200, false, false, 0x7FFF), fontRec("Arial", 200, false, false, 0x7FFF),
		fontRec("Arial", 200, false, false, 0x7FFF), fontRec("Arial", 200, false, false, 0x7FFF),
		fontRec("Courier", 240, true, false, 10),
		xf8(0, 0x20, 0, 0, 0),
	}
	b := workbook(8, globals, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Drawings")}
	}, sheet)
	wb, err := readStream(b)
	if err != nil {
		t.Fatal(err)
	}
	got := wb.Sheets[0].Drawings
	kinds := []model.ShapeKind{model.TextBoxShape, model.LineShape, model.DrawnShape, model.GroupShape, model.DrawnShape}
	if len(got) != len(kinds) {
		t.Fatalf("%d drawings, want %d", len(got), len(kinds))
	}
	for i, k := range kinds {
		if got[i].Kind != k {
			t.Errorf("drawing %d: %v, want %v", i, got[i].Kind, k)
		}
	}
	if p := got[4].Geometry.Preset; p != "ellipse" {
		t.Errorf("the ellipse is a %q", p)
	}
	tb := got[0]
	w, h := int64(model.ExcelColumnWidth), int64(model.ExcelRowHeight)
	if c := tb.Cells; c.Move != model.MoveOnly || c.From != (model.CellPoint{Col: 1, Row: 1, X: w / 2, Y: h / 2}) ||
		c.To != (model.CellPoint{Col: 3, Row: 4}) {
		t.Errorf("text box cells %+v", c)
	}
	if f := tb.Frame; f.X != w+w/2 || f.Y != h+h/2 || f.Width != w+w/2 || f.Height != 2*h+h/2 {
		t.Errorf("text box frame %+v", f)
	}
	if len(tb.Paragraphs) != 2 || shapeText(tb) != "Bold\nplain" {
		t.Fatalf("text box text %q", shapeText(tb))
	}
	bold, plain := tb.Paragraphs[0].Runs[0].Format, tb.Paragraphs[1].Runs[0].Format
	if bold.Font != "Courier" || !bold.Bold.Value || bold.Size != model.Some[int64](12*model.Point) || bold.Color != model.Some[model.Color](0xFF0000) {
		t.Errorf("first run %+v", bold)
	}
	if plain.Font != "Arial" || plain.Bold.Value {
		t.Errorf("second run %+v", plain)
	}
	if a := tb.Paragraphs[1].Format.Align; a != model.Some(model.AlignCenter) {
		t.Errorf("alignment %+v", a)
	}
	if l := got[1]; !l.HasLine || l.Line != 0x0000FF || l.Cells.From != (model.CellPoint{Col: 4, Row: 6}) {
		t.Errorf("line %v %06x %+v", l.HasLine, l.Line, l.Cells.From)
	}
	if r := got[2]; r.Cells.Move != model.Fixed || !r.HasFill || r.Fill != 0xFF0000 {
		t.Errorf("rectangle %v %v %06x", r.Cells.Move, r.HasFill, r.Fill)
	}
	// The group, its frame the box of its anchor turned back, 2 rows wide
	// and 2 columns high: its rectangle, over its left half, turned with
	// it about its center, to its top half.
	if g := got[3]; g.Frame.Width != 2*h || g.Frame.Height != 2*w || len(g.Shapes) != 1 ||
		g.Shapes[0].Rotation != 90*60000 || g.Shapes[0].Frame != (model.Rect{X: h / 2, Y: -h / 2, Width: h, Height: 2 * w}) {
		t.Errorf("group %+v, shapes %d", g.Frame, len(g.Shapes))
		for _, sh := range g.Shapes {
			t.Logf("%v %+v %d", sh.Kind, sh.Frame, sh.Rotation)
		}
	}
	if shapeText(got[4]) != "Oval" {
		t.Errorf("ellipse text %q", shapeText(got[4]))
	}
	if c := got[4].Paragraphs[0].Runs[0].Format.Color; c != model.Some[model.Color](0) { // that of a shape is white without one
		t.Errorf("the automatic color of the text of the ellipse is %+v", c)
	}
}

// The columns under a drawing take the width the file gives those that state
// none, as those of the cells, and the drawing is placed with it.
func TestDefaultWidthUnderDrawings(t *testing.T) {
	head, _ := spOf(msbin.SptRectangle, nil, 0, [8]int{1, 512, 0, 0, 3, 0, 2, 0}, false)
	spgr := art(msbin.RecSpgrContainer, 0, art(msbin.RecSpContainer, 0, art(msbin.RecFSPGR, 1, make([]byte, 16)), art(msbin.RecFSP, 0, le32(1024, 0x0005))), head)
	sheet := bytes.Join([][]byte{
		bof(8, 0x0010), rec(recStdWidth, le16(2962)),
		rec(recMsoDrawing, art(msbin.RecDgContainer, 0, art(0xF008, 1, le32(2, 1025)), spgr)), objRec(2), eof(),
	}, nil)
	wb, err := readStream(workbook(8, [][]byte{xf8(0, 0x20, 0, 0, 0)}, func(pos []uint32) [][]byte {
		return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "A")}
	}, sheet))
	if err != nil {
		t.Fatal(err)
	}
	sh := wb.Sheets[0]
	if len(sh.Drawings) != 1 || len(sh.Columns) != 4 {
		t.Fatalf("%d drawings over the columns %+v", len(sh.Drawings), sh.Columns)
	}
	w := sh.Columns[0].Width
	for i, c := range sh.Columns {
		if c.Index != i || c.Width != w || w < 85*model.Pixel || w > 87*model.Pixel {
			t.Errorf("column %d: %+v", i, c)
		}
	}
	if f := sh.Drawings[0].Frame; f != (model.Rect{X: w + w/2, Width: 3*w - w - w/2, Height: 2 * model.ExcelRowHeight}) {
		t.Errorf("the frame of the drawing is %+v over columns %d wide", f, w)
	}
}

// A drawing a boolean hides is read as hidden.
func TestReadHiddenDrawings(t *testing.T) {
	for value, want := range map[uint32]bool{0x00020002: true, 0x00020000: false} {
		head, _ := spOf(msbin.SptRectangle, []uint32{msbin.PropGroupShape, value}, 0, [8]int{1, 0, 0, 0, 3, 0, 2, 0}, false)
		spgr := art(msbin.RecSpgrContainer, 0, art(msbin.RecSpContainer, 0, art(msbin.RecFSPGR, 1, make([]byte, 16)), art(msbin.RecFSP, 0, le32(1024, 0x0005))), head)
		sheet := bytes.Join([][]byte{bof(8, 0x0010), rec(recMsoDrawing, art(msbin.RecDgContainer, 0, art(0xF008, 1, le32(2, 1025)), spgr)), objRec(2), eof()}, nil)
		wb, err := readStream(workbook(8, [][]byte{xf8(0, 0x20, 0, 0, 0)}, func(pos []uint32) [][]byte {
			return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "A")}
		}, sheet))
		if err != nil {
			t.Fatal(err)
		}
		if ds := wb.Sheets[0].Drawings; len(ds) != 1 || ds[0].Hidden != want {
			t.Errorf("of the booleans %#x: %d drawings, the first hidden %v", value, len(ds), !want)
		}
	}
}
