package doc

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// cellTexts returns the texts of the paragraphs of the cells of t.
func cellTexts(t *model.Table) [][][]string {
	out := make([][][]string, len(t.Cells))
	for r, row := range t.Cells {
		out[r] = make([][]string, len(row))
		for c, cell := range row {
			for _, p := range cell.Paragraphs {
				out[r][c] = append(out[r][c], p.Text())
			}
		}
	}
	return out
}

func TestReadTable(t *testing.T) {
	t.Parallel()

	d := readTestdata(t, "tables.doc")
	if len(d.Body) != 6 {
		t.Fatalf("%d blocks, want 6", len(d.Body))
	}
	if p, ok := d.Body[0].(*model.Paragraph); !ok || p.Text() != "Before the table" {
		t.Errorf("first block %+v", d.Body[0])
	}
	tb, ok := d.Body[1].(*model.Table)
	if !ok {
		t.Fatalf("second block %T", d.Body[1])
	}
	if p, ok := d.Body[2].(*model.Paragraph); !ok || p.Text() != "After the table" {
		t.Errorf("block after the table %+v", d.Body[2])
	}

	want := [][][]string{
		{{"A1"}, nil, {"C1"}},
		{{"A2"}, {"B2"}, {"C2"}},
		{{"A3"}, {"B3", "second paragraph"}, nil}, // C3 merged into C2
	}
	if got := cellTexts(tb); !reflect.DeepEqual(got, want) {
		t.Errorf("cells\n%q\nwant\n%q", got, want)
	}
	if want := []model.CellRange{{Top: 0, Left: 0, Bottom: 0, Right: 1}, {Top: 1, Left: 2, Bottom: 2, Right: 2}}; !reflect.DeepEqual(tb.Merges, want) {
		t.Errorf("merges %+v, want %+v", tb.Merges, want)
	}
	// 3, 4 and 5 cm, as twips.
	if want := []int64{1701 * model.Twip, 2267 * model.Twip, 2836 * model.Twip}; !reflect.DeepEqual(tb.ColumnWidths, want) {
		t.Errorf("widths %v, want %v", tb.ColumnWidths, want)
	}
	red := model.Some(model.Border{Style: model.BorderDouble, Color: 0xFF0000})
	a2 := tb.Cells[1][0]
	if a2.Fill != model.FillOf(model.Some(model.Color(0xFFFF00))) || a2.Top != red || a2.Bottom != red || a2.Left != red || a2.Right != red {
		t.Errorf("A2 %+v", a2)
	}
	thin := model.Some(model.Border{Style: model.BorderThin})
	if c := tb.Cells[2][1]; c.Fill.Set || c.Top != thin || c.Bottom != thin {
		t.Errorf("B3 %+v", c)
	}
	// The cells merged with the one above have no border between them.
	if c := tb.Cells[1][2]; c.Bottom.Set {
		t.Errorf("C2 of bottom %+v", c.Bottom)
	}
}

func TestReadPictures(t *testing.T) {
	t.Parallel()

	ps := blockParagraphs(readTestdata(t, "tables.doc").Body[2:]...)
	shapes := func(p *model.Paragraph) []*model.Shape {
		var out []*model.Shape
		for _, r := range p.Runs {
			if r.Shape != nil {
				out = append(out, r.Shape)
			}
		}
		return out
	}
	inline := shapes(ps[1])
	if len(inline) != 2 {
		t.Fatalf("%d pictures in the line of the text, want 2", len(inline))
	}
	for i, tt := range []struct {
		typ           model.PictureType
		width, height int
		frame         model.Rect
	}{
		{model.PNG, 40, 20, model.Rect{Width: 1134 * model.Twip, Height: 567 * model.Twip}},
		{model.JPEG, 30, 30, model.Rect{Width: 850 * model.Twip, Height: 850 * model.Twip}},
	} {
		sh := inline[i]
		switch {
		case sh.Kind != model.PictureShape || sh.Wrap != model.WrapInline || sh.Picture == nil:
			t.Errorf("picture %d: %+v", i, sh)
		case sh.Picture.Type != tt.typ || sh.Picture.PixelWidth != tt.width || sh.Picture.PixelHeight != tt.height:
			t.Errorf("picture %d of type %v, %d by %d", i, sh.Picture.Type, sh.Picture.PixelWidth, sh.Picture.PixelHeight)
		case sh.Frame != tt.frame:
			t.Errorf("picture %d of frame %+v, want %+v", i, sh.Frame, tt.frame)
		}
	}

	float := shapes(ps[2])
	if len(float) != 1 || float[0].Wrap != model.WrapSquare || float[0].Picture == nil || float[0].Picture.PixelWidth != 60 {
		t.Fatalf("floating picture %+v", float)
	}
	// 4 and 1 cm from where it is anchored, 3 by 2 cm.
	if want := (model.Rect{X: 2268 * model.Twip, Y: 567 * model.Twip, Width: 1700 * model.Twip, Height: 1133 * model.Twip}); float[0].Frame != want {
		t.Errorf("floating picture of frame %+v, want %+v", float[0].Frame, want)
	}
	if behind := shapes(ps[3]); len(behind) != 1 || behind[0].Wrap != model.WrapBehind {
		t.Errorf("picture behind the text %+v", behind)
	}
}

// TestReadPictureBullets checks testdata/bullets.doc, a list of a picture
// bullet: its picture, which the hidden paragraph of the picture bullets
// holds, is the bullet of its level, not a picture of the text.
func TestReadPictureBullets(t *testing.T) {
	t.Parallel()

	d := readTestdata(t, "bullets.doc")
	ps := paragraphs(d)
	texts := make([]string, 0, len(ps))
	for _, p := range ps {
		texts = append(texts, p.Text())
	}
	if want := []string{"first", "second", "after"}; !reflect.DeepEqual(texts, want) {
		t.Fatalf("paragraphs %q, want %q", texts, want)
	}
	l := ps[0].List
	if l == nil || ps[1].List != l || ps[2].List != nil {
		t.Fatalf("lists %p, %p, %p", ps[0].List, ps[1].List, ps[2].List)
	}
	if pic := l.Levels[0].Picture; pic == nil || pic.Type != model.PNG || pic.PixelWidth != 16 {
		t.Errorf("bullet picture %+v", pic)
	}
	n := 0
	model.Drawings(d.Body, func(*model.Shape) { n++ })
	if n != 0 {
		t.Errorf("%d pictures in the text", n)
	}
}

func TestReadTap(t *testing.T) {
	t.Parallel()

	// tc80 returns a TC80 of flags, whose borders are brcs, Brc80s.
	tc80 := func(flags uint16, brcs ...[]byte) []byte {
		b := le.AppendUint16(nil, flags)
		b = append(b, 0, 0) // its width
		for i := range 4 {
			if i < len(brcs) {
				b = append(b, brcs[i]...)
			} else {
				b = append(b, 0, 0, 0, 0)
			}
		}
		return b
	}
	thickRed := []byte{24, 1, 6, 0} // 3 points, single, red
	defTable := []byte{3}           // three cells
	for _, x := range []int16{0, 1000, 2000, 3000} {
		defTable = le.AppendUint16(defTable, uint16(x))
	}
	defTable = append(defTable, tc80(0x41, thickRed, thickRed)...) // vertRestart, firstMerged
	defTable = append(defTable, tc80(0x22)...)                     // vertMerge, merged
	defTable = append(defTable, 1, 2, 3)                           // a cut TC80
	brc := func(cv uint32, width, typ byte) []byte {
		return append(le.AppendUint32(nil, cv), width, typ, 0, 0)
	}
	borders := make([]byte, 0, 48)
	for range 6 {
		borders = append(borders, brc(0xFF0000, 4, 6)...) // dotted blue: a COLORREF is 0x00BBGGRR
	}
	g := grpprl(
		sprm(sprmTDefTable, append(le.AppendUint16(nil, uint16(len(defTable)+1)), defTable...)...),
		sprm(sprmTDxaGapHalf, 100, 0), sprm(sprmTDxaLeft, 0, 0),
		sprm(sprmTTableBorders, append([]byte{48}, borders...)...),
		sprm(sprmTBrcTopCv+1, 8, 0x12, 0x34, 0x56, 0, 1, 2, 3, 0),                     // left sides: the second cell has none to color
		sprm(sprmTSetBrc, append([]byte{11, 1, 3, 0x02}, brc(0xFF0000, 12, 3)...)...), // cells 1 and 2: left, double
		sprm(sprmTSetBrc80, append([]byte{7, 0, 1, 0x01}, 0xFF, 0xFF, 0xFF, 0xFF)...), // the top of cell 0: no line, whatever the table has
		sprm(sprmTSetBrc80, 7, 0, 1, 0x02, 0, 0, 0, 0),                                // its left: none set, left as it is
		sprm(sprmTTableHeader, 1), sprm(sprmPTableProps, 0x10, 0, 0, 0),
		sprm(sprmTIstd, 13, 0), sprm(sprmTTlp, 0, 0, 0x20, 0x04),
		sprm(sprmTDefTableShd80, 4, 0x06, 0x04, 0x02, 0x04),                             // solid red, then solid blue
		sprm(sprmTDefTableShd2nd, append([]byte{10}, make([]byte, 10)...)...),           // the 23rd cell, out of the table
		sprm(sprmTSetShd, append([]byte{12, 2, 3}, 0, 0, 0, 0, 0, 0xFF, 0, 0, 0, 0)...), // cell 2: clear green
		sprm(sprmTVertMerge, 2, 1, 3),                                                   // the second cell restarts a vertical merge
	)
	tp := readTap(g)
	if want := []int{-100, 1000, 2000, 3000}; !reflect.DeepEqual(tp.centers, want) { // the gap moves the first edge
		t.Errorf("edges %v, want %v", tp.centers, want)
	}
	blue := model.Some(model.Border{Style: model.BorderDotted, Color: 0x0000FF})
	for i, b := range tp.lines {
		if b != blue {
			t.Errorf("border %d of the table %+v", i, b)
		}
	}
	c0, c1, c2 := tp.tcs[0], tp.tcs[1], tp.tcs[2]
	if !c0.vertRestart || !c0.firstMerged || c0.sides[0] != model.Some(model.Border{}) ||
		c0.sides[1] != model.Some(model.Border{Style: model.BorderThick, Color: 0x123456}) || c0.sides[2].Set {
		t.Errorf("first cell %+v", c0)
	}
	if !c1.vertMerge || !c1.vertRestart || !c1.merged || c1.sides[1] != model.Some(model.Border{Style: model.BorderDouble, Color: 0x0000FF}) || !c2.sides[1].Set {
		t.Errorf("second cell %+v", c1)
	}
	if c0.fill != model.Some(model.Color(0xFF0000)) || c1.fill != model.Some(model.Color(0x0000FF)) || c2.fill != model.Some(model.Color(0x00FF00)) {
		t.Errorf("fills %+v, %+v, %+v", c0.fill, c1.fill, c2.fill)
	}
	if len(tp.tcs) > 23 {
		t.Errorf("%d cells, past those of the table", len(tp.tcs))
	}
	if !tp.header || tp.istd != 13 || tp.look != (model.TableLook{HeaderRow: true, BandedRows: true}) || tp.props != 0x10 {
		t.Errorf("repeats %v, style %d, look %+v, its own sprms at %d", tp.header, tp.istd, tp.look, tp.props)
	}

	// A change tracked defines the row again up to the last cell it changes:
	// the others stay, as the fills do, unless the row has other cells.
	again := func(cells int) tap {
		def := []byte{byte(cells)}
		for x := range cells + 1 {
			def = le.AppendUint16(def, uint16(500*x))
		}
		def = append(def, tc80(0, thickRed)...)
		return readTap(grpprl(g, sprm(sprmTDefTable, append(le.AppendUint16(nil, uint16(len(def)+1)), def...)...)))
	}
	tp = again(3)
	first := tc{fill: c0.fill}
	first.sides[0] = model.Some(model.Border{Style: model.BorderThick, Color: 0xFF0000})
	if want := []int{0, 500, 1000, 1500}; !reflect.DeepEqual(tp.centers, want) || !reflect.DeepEqual(tp.tcs[:3], []tc{first, c1, c2}) {
		t.Errorf("defined again: edges %v, cells\n%+v\nwant\n%+v", tp.centers, tp.tcs[:3], []tc{first, c1, c2})
	}
	if first.fill = (model.Opt[model.Color]{}); !reflect.DeepEqual(again(2).tcs, []tc{first}) {
		t.Errorf("defined again with other cells: %+v", again(2).tcs)
	}

	tp = readTap(sprm(sprmTTableBorders80, append([]byte{24}, repeat(6, []byte{8, 7, 2, 0})...)...))
	if b := tp.lines[model.ColumnLine]; b != model.Some(model.Border{Style: model.BorderDashed, Color: 0x0000FF}) {
		t.Errorf("Brc80 border %+v", b)
	}
}

// repeat returns b n times.
func repeat(n int, b []byte) []byte {
	out := make([]byte, 0, n*len(b))
	for range n {
		out = append(out, b...)
	}
	return out
}

func TestBorderStyle(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		typ, width byte
		want       model.BorderStyle
	}{
		{0, 8, model.NoBorder}, {0xFF, 8, model.NoBorder}, {1, 4, model.BorderThin}, {1, 12, model.BorderMedium},
		{1, 24, model.BorderThick}, {3, 4, model.BorderDouble}, {13, 4, model.BorderDouble}, {6, 4, model.BorderDotted},
		{22, 4, model.BorderDashed}, {20, 30, model.BorderThick},
	} {
		if got := borderStyle(tt.typ, tt.width); got != tt.want {
			t.Errorf("brcType %d of width %d read as %v, want %v", tt.typ, tt.width, got, tt.want)
		}
	}
	if brc80([]byte{1, 2}).Set {
		t.Errorf("a cut Brc80 sets a border")
	}
	if brc(make([]byte, 8)).Set {
		t.Errorf("a Brc of zeros sets a border")
	}
	if b := brc([]byte{0, 0, 0, 0xFF, 8, 1, 0, 0}); b != model.Some(model.Border{Style: model.BorderThin}) {
		t.Errorf("a Brc of the automatic color %+v", b)
	}
	// Those of all ones say that there is no line, over those of the table.
	none, nil80 := model.Some(model.Border{}), repeat(8, []byte{0xFF})
	if a, b := brc80(nil80), brc(nil80); a != none || b != none {
		t.Errorf("borders of all ones read as %+v, %+v", a, b)
	}
}

func TestHugePapx(t *testing.T) {
	t.Parallel()

	inData := grpprl(sprm(sprmPJc, 1), sprm(sprmPFKeep, 1))
	data := append(append([]byte("xx"), le.AppendUint16(nil, uint16(len(inData)))...), inData...)
	rd := &reader{data: data}
	if got := rd.hugePapx(sprm(sprmPHugePapx, 2, 0, 0, 0)); !reflect.DeepEqual(got, inData) {
		t.Errorf("huge PAPX % x, want % x", got, inData)
	}
	other := sprm(sprmPJc, 2)
	if got := rd.hugePapx(other); !reflect.DeepEqual(got, other) {
		t.Errorf("another grpprl % x", got)
	}
}

// TestBreaksBeforeTables checks that a table after a page break, or that starts
// a section on a new page, starts there itself, by its first cell, and that
// what is no table leaves the break to what follows it.
func TestBreaksBeforeTables(t *testing.T) {
	t.Parallel()

	para := func(text string, x paraState, mark uint16) *rawPara {
		return &rawPara{p: &model.Paragraph{Runs: []*model.Run{{Text: text}}}, x: x, mark: mark}
	}
	in, out := paraState{inTable: true}, paraState{}
	row := func(text string) []*rawPara {
		return []*rawPara{para(text, in, cellMark), para("", paraState{inTable: true, ttp: true}, cellMark)}
	}
	broken := para("a", out, paragraphMark)
	broken.breaks = []model.RunBreak{{At: 1, Kind: model.PageBreak}}
	section := para("b", out, paragraphMark)
	section.next = model.PageBreak
	last := para("c", out, paragraphMark)
	last.next = model.PageBreak
	paras := slices.Concat([]*rawPara{broken}, row("one"), []*rawPara{section}, row("two"), row("more"), []*rawPara{last, para("no row ends", in, cellMark)})

	var got []string
	starts := [...]string{model.NoBreak: "", model.PageBreak: "page:"}
	for _, b := range (&reader{d: &model.Document{}}).build(paras) {
		switch b := b.(type) {
		case *model.Paragraph:
			got = append(got, starts[b.Format.BreakBefore.Value]+b.Text())
		case *model.Table:
			got = append(got, fmt.Sprintf("table of %d rows, on a new page: %t", len(b.Cells), b.StartsPage()))
		}
	}
	if want := []string{"a", "table of 1 rows, on a new page: true", "b", "table of 2 rows, on a new page: true", "c", "page:no row ends"}; !slices.Equal(got, want) {
		t.Errorf("blocks %q, want %q", got, want)
	}
}
