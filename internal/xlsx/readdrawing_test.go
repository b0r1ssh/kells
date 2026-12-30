package xlsx

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/zipx"
)

const drawingPartName = "xl/drawings/drawing1.xml"

// sheetOf returns the sheet of the anchors anchors, of the properties format,
// "" for none, whose columns and rows state no size.
func sheetOf(t *testing.T, format, anchors string) *model.Sheet {
	t.Helper()

	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{{Name: "A", Drawings: []*model.Shape{{Kind: model.DrawnShape}}}}})
	parts[drawingPartName] = `<xdr:wsDr xmlns:xdr="` + nsXDR + `" xmlns:a="` + opc.NSDrawing + `">` + anchors + `</xdr:wsDr>`
	if format != "" {
		change(t, parts, "xl/worksheets/sheet1.xml", "<sheetData", format+"<sheetData")
	}
	return bookOf(t, parts).Sheets[0]
}

// point returns the corner called name of an anchor, dx and dy pixels in the
// cell at col and row.
func point(name string, col, row, dx, dy int) string {
	return fmt.Sprintf("<xdr:%s><xdr:col>%d</xdr:col><xdr:colOff>%d</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>%d</xdr:rowOff></xdr:%[1]s>",
		name, col, dx*model.Pixel, row, dy*model.Pixel)
}

// transform returns the a:xfrm of attributes attrs and of a size in pixels,
// followed by children.
func transform(attrs string, width, height int, children string) string {
	return fmt.Sprintf(`<a:xfrm%s><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/>%s</a:xfrm>`, attrs, width*model.Pixel, height*model.Pixel, children)
}

const rectGeometry = `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`

// rectangle returns a rectangle of the transform xfrm.
func rectangle(xfrm string) string {
	return `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="2" name="r"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr>` + xfrm + rectGeometry + `</xdr:spPr></xdr:sp>`
}

// inPixels returns the frame f in pixels, its place then its size.
func inPixels(f model.Rect) string {
	px := func(v int64) int { return int(math.Round(float64(v) / model.Pixel)) }
	return fmt.Sprintf("%d,%d %dx%d", px(f.X), px(f.Y), px(f.Width), px(f.Height))
}

// TestReadAnchors checks where the anchors of the three kinds place a shape:
// between their cells, whatever size its own frame says, at a size of its own
// from a cell, or on the sheet, one turned about a quarter turn by the box it
// covers. A cell is of 64 by 20 pixels.
func TestReadAnchors(t *testing.T) {
	t.Parallel()

	const (
		end     = "<xdr:clientData/>"
		ext     = `<xdr:ext cx="952500" cy="476250"/>` // 100 by 50 pixels
		quarter = ` rot="5400000"`
	)
	own := transform("", 7, 7, "")
	two := func(attrs, shape string) string {
		return "<xdr:twoCellAnchor" + attrs + ">" + point("from", 1, 2, 4, 6) + point("to", 3, 6, 10, 0) + shape + end + "</xdr:twoCellAnchor>"
	}
	one := func(shape string) string {
		return "<xdr:oneCellAnchor>" + point("from", 1, 2, 4, 6) + ext + shape + end + "</xdr:oneCellAnchor>"
	}
	absolute := func(shape string) string {
		return `<xdr:absoluteAnchor><xdr:pos x="1270000" y="381000"/>` + ext + shape + end + "</xdr:absoluteAnchor>"
	}
	for _, tt := range []struct {
		name, anchor, want string
		move               model.CellMove
	}{
		{"two cells", two("", rectangle(own)), "68,46 134x74 of 1,2 to 3,6", model.MoveAndResize},
		{"two cells, moved only", two(` editAs="oneCell"`, rectangle(own)), "68,46 134x74 of 1,2 to 3,6", model.MoveOnly},
		{"two cells, fixed", two(` editAs="absolute"`, rectangle(own)), "68,46 134x74 of 1,2 to 3,6", model.Fixed},
		{"two cells, turned", two("", rectangle(transform(quarter, 7, 7, ""))), "98,16 74x134 of 1,0 to 2,7", model.MoveAndResize},
		{"a cell", one(rectangle(own)), "68,46 100x50 of 1,2 to 2,4", model.MoveOnly},
		{"a cell, turned", one(rectangle(transform(quarter, 7, 7, ""))), "93,21 50x100 of 1,1 to 2,6", model.MoveOnly},
		{"the sheet", absolute(rectangle(own)), "133,40 100x50 of 2,2 to 3,4", model.Fixed},
		{"another anchor", "<xdr:other/>" + absolute(rectangle(own)), "133,40 100x50 of 2,2 to 3,4", model.Fixed},
	} {
		drawings := sheetOf(t, "", tt.anchor).Drawings
		if len(drawings) != 1 {
			t.Fatalf("%s: %d drawings", tt.name, len(drawings))
		}
		c := drawings[0].Cells
		got := fmt.Sprintf("%s of %d,%d to %d,%d", inPixels(drawings[0].Frame), c.From.Col, c.From.Row, c.To.Col, c.To.Row)
		if got != tt.want || c.Move != tt.move {
			t.Errorf("%s: %s, moves %d, want %s, %d", tt.name, got, c.Move, tt.want, tt.move)
		}
	}
}

// TestReadGroups checks that a group takes the size its cells give it, its
// shapes with it, and not that of its own frame.
func TestReadGroups(t *testing.T) {
	t.Parallel()

	group := func(attrs string) string {
		member := func(x int) string {
			return strings.Replace(rectangle(transform("", 50, 10, "")), `<a:off x="0"`, fmt.Sprintf(`<a:off x="%d"`, x*model.Pixel), 1)
		}
		return "<xdr:twoCellAnchor>" + point("from", 0, 0, 0, 0) + point("to", 2, 4, 0, 0) +
			`<xdr:grpSp><xdr:nvGrpSpPr><xdr:cNvPr id="5" name="g"/><xdr:cNvGrpSpPr/></xdr:nvGrpSpPr><xdr:grpSpPr>` +
			transform(attrs, 100, 10, fmt.Sprintf(`<a:chOff x="0" y="0"/><a:chExt cx="%d" cy="%d"/>`, 100*model.Pixel, 10*model.Pixel)) +
			"</xdr:grpSpPr>" + member(0) + member(50) + "</xdr:grpSp><xdr:clientData/></xdr:twoCellAnchor>"
	}
	// The cells cover 128 by 80 pixels, as a group of 80 by 128 does once
	// turned a quarter turn, its left shape at the top.
	for _, tt := range []struct {
		attrs, want string
		turn        int32
	}{
		{"", "0,0 128x80: 0,0 64x80, 64,0 64x80", 0},
		{` rot="5400000"`, "24,-24 80x128: 20,-20 40x128, 20,20 40x128", 5400000},
	} {
		drawings := sheetOf(t, "", group(tt.attrs)).Drawings
		if len(drawings) != 1 || len(drawings[0].Shapes) != 2 {
			t.Fatalf("group%s read as %+v", tt.attrs, drawings)
		}
		g := drawings[0]
		got := inPixels(g.Frame) + ": " + inPixels(g.Shapes[0].Frame) + ", " + inPixels(g.Shapes[1].Frame)
		if got != tt.want || g.Shapes[0].Rotation != tt.turn || g.Shapes[1].Rotation != tt.turn {
			t.Errorf("group%s: %s, turned by %d and %d, want %s", tt.attrs, got, g.Shapes[0].Rotation, g.Shapes[1].Rotation, tt.want)
		}
	}
}

// TestReadDefaultWidth checks that the columns under a drawing take the width
// the file gives those that state none, as those of the cells, and that the
// drawing is placed with it.
func TestReadDefaultWidth(t *testing.T) {
	t.Parallel()

	sh := sheetOf(t, `<sheetFormatPr defaultColWidth="20" defaultRowHeight="15"/>`,
		"<xdr:twoCellAnchor>"+point("from", 1, 0, 0, 0)+point("to", 2, 2, 5, 0)+rectangle("")+"<xdr:clientData/></xdr:twoCellAnchor>")
	if len(sh.Columns) != 3 {
		t.Fatalf("columns read as %+v", sh.Columns)
	}
	const width = 140 // 20 digits of 7 pixels
	for i, c := range sh.Columns {
		if c.Index != i || c.Width != width*model.Pixel {
			t.Errorf("column %d reads as %+v", i, c)
		}
	}
	if got := inPixels(sh.Drawings[0].Frame); got != "140,0 145x40" {
		t.Errorf("the drawing is at %s", got)
	}
}

// TestWriteAnchors checks that the drawings of a sheet are written at the
// frames their cells give them, a group with its shapes, within the sheet, a
// shape turned about a quarter turn by the box it covers.
func TestWriteAnchors(t *testing.T) {
	t.Parallel()

	const width, height = model.ExcelColumnWidth, model.ExcelRowHeight
	at := func(s *model.Shape, from, to model.CellPoint, move model.CellMove) *model.Shape {
		s.Cells = model.CellAnchor{From: from, To: to, Move: move}
		return s
	}
	link := model.Action{Kind: model.LinkAction, Target: "https://example.com/"}
	group := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 200, Height: 100}, Shapes: []*model.Shape{
		{Kind: model.DrawnShape, Frame: model.Rect{Width: 100, Height: 100}},
		{Kind: model.DrawnShape, Frame: model.Rect{X: 100, Width: 100, Height: 100}, Action: link},
	}}
	sheet := &model.Sheet{Name: "A", Drawings: []*model.Shape{
		at(group, model.CellPoint{Col: 1, Row: 1}, model.CellPoint{Col: 3, Row: 5}, model.MoveAndResize),
		at(&model.Shape{Kind: model.DrawnShape, Rotation: 5400000}, model.CellPoint{Col: 4, Row: 10}, model.CellPoint{Col: 7, Row: 12}, model.MoveAndResize),
		at(&model.Shape{Kind: model.DrawnShape, Rotation: 5400000}, model.CellPoint{}, model.CellPoint{Col: 3, Row: 2}, model.Fixed),
		at(&model.Shape{Kind: model.DrawnShape}, model.CellPoint{X: -width, Y: -height}, model.CellPoint{Col: 1, Row: 1}, model.MoveAndResize),
		at(&model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: width, Height: height}}, model.CellPoint{Col: 8, Row: 1, X: width / 2}, model.CellPoint{}, model.MoveOnly),
	}}
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{sheet}})
	if parts[drawingPartName] == "" {
		t.Fatal("no drawing")
	}
	got := bookOf(t, parts).Sheets[0].Drawings
	want := []string{
		"64,20 128x80 of 1,1 to 3,5",
		"256,200 192x40 of 4,10 to 7,12",
		"0,76 192x40 of 0,3 to 3,5", // down by 76 pixels, half of what its turn adds to its height
		"0,0 128x40 of 0,0 to 2,2",
		"544,20 64x20 of 8,1 to 9,2",
	}
	if len(got) != len(want) {
		t.Fatalf("%d drawings", len(got))
	}
	for i, s := range got {
		c := s.Cells
		if g := fmt.Sprintf("%s of %d,%d to %d,%d", inPixels(s.Frame), c.From.Col, c.From.Row, c.To.Col, c.To.Row); g != want[i] || c.Move != sheet.Drawings[i].Cells.Move {
			t.Errorf("drawing %d: %s, moves %d, want %s, %d", i+1, g, c.Move, want[i], sheet.Drawings[i].Cells.Move)
		}
	}
	if m := got[0].Shapes; len(m) != 2 || inPixels(m[0].Frame) != "0,0 64x80" || inPixels(m[1].Frame) != "64,0 64x80" || m[1].Action != link {
		t.Errorf("the shapes of the group read as %+v", m)
	}
	if group.Shapes[0].Frame.Width != 100 {
		t.Error("writing a group sized its shapes")
	}
}

// TestLinkedPictures checks the relationships of linked pictures: one for the
// pictures of a file, apart from that of a text that links to it, a relative
// path from the folder of the file when it is known.
func TestLinkedPictures(t *testing.T) {
	t.Parallel()

	const target = "a.png"
	cells := func(row int) model.CellAnchor {
		return model.CellAnchor{From: model.CellPoint{Row: row}, To: model.CellPoint{Col: 1, Row: row + 2}}
	}
	book := &model.Workbook{Sheets: []*model.Sheet{{Name: "A", Drawings: []*model.Shape{
		{Kind: model.TextBoxShape, Cells: cells(0), Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "picture", Link: target}}}}},
		{Kind: model.PictureShape, Cells: cells(3), PictureLink: target},
		{Kind: model.PictureShape, Cells: cells(6), PictureLink: target},
	}}}}
	dir := t.TempDir()
	full := opc.LinkTarget(target, dir)
	for _, tt := range []struct{ dir, want string }{{"", target}, {dir, full}} {
		var b bytes.Buffer
		if err := (Codec{}).Write(&b, book, codec.Options{Dir: tt.dir}); err != nil {
			t.Fatal(err)
		}
		zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		rels, err := opc.ReadRels(zr, drawingPartName)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(rels))
		for _, r := range rels {
			got = append(got, r.Type+" "+r.Target)
		}
		if want := []string{opc.RelHyperlink + " " + target, opc.RelImage + " " + tt.want}; !slices.Equal(got, want) {
			t.Errorf("from %q, the relationships %q, want %q", tt.dir, got, want)
		}
		wb, err := Codec{}.Read(&codec.Source{Zip: zr})
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range wb.Sheets[0].Drawings[1:] {
			if s.Kind != model.PictureShape || s.PictureLink != tt.want {
				t.Errorf("from %q, picture %d reads as %+v", tt.dir, i+1, s)
			}
		}
	}
}
