package docx

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// groupOf returns a group of the shapes given, in the text of a document.
func groupOf(shapes ...*model.Shape) *model.Document {
	g := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 720000, Height: 720000}, Shapes: shapes}
	return &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Shape: g}}}}}
}

// shapeOf returns the shape at the start of d.
func shapeOf(t *testing.T, d *model.Document) *model.Shape {
	t.Helper()
	p, ok := d.Body[0].(*model.Paragraph)
	if !ok || len(p.Runs) == 0 || p.Runs[0].Shape == nil {
		t.Fatalf("the document starts with %+v", d.Body[0])
	}
	return p.Runs[0].Shape
}

// The shapes of a group that take its fill have it, those of the groups in it too.
func TestGroupFills(t *testing.T) {
	t.Parallel()

	drawn := func(c model.Color) *model.Shape {
		return &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: 360000, Height: 360000}, Filling: model.Filling{HasFill: true, Fill: c}}
	}
	inner := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 360000, Height: 360000}, Shapes: []*model.Shape{drawn(0x00C001)}}
	parts := partsOf(t, groupOf(inner, drawn(0x00C002), drawn(0x00C003)))
	fill := func(c string) string { return `<a:solidFill><a:srgbClr val="` + c + `"/></a:solidFill>` }
	space := func(size string) string {
		return `<a:chExt cx="` + size + `" cy="` + size + `"/></a:xfrm></wpg:grpSpPr>`
	}
	change(t, parts, documentName, space("720000"), `<a:chExt cx="720000" cy="720000"/></a:xfrm>`+fill("C00000")+`</wpg:grpSpPr>`,
		space("360000"), `<a:chExt cx="360000" cy="360000"/></a:xfrm><a:grpFill/></wpg:grpSpPr>`,
		fill("00C001"), `<a:grpFill/>`, fill("00C002"), `<a:grpFill/>`)
	g := shapeOf(t, documentOf(t, parts))
	if got := [3]model.Color{g.Shapes[0].Shapes[0].Fill, g.Shapes[1].Fill, g.Shapes[2].Fill}; got != [3]model.Color{0xC00000, 0xC00000, 0x00C003} {
		t.Errorf("the shapes are filled with %x", got)
	}
}

// VML mirrors a shape, or a group, once turned.
func TestVMLTurns(t *testing.T) {
	t.Parallel()

	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "x"}}}}})
	change(t, parts, documentName, `<w:t>x</w:t>`, `<w:pict><v:group xmlns:v="urn:schemas-microsoft-com:vml" style="width:100pt;height:100pt;rotation:30;flip:x" coordsize="100,100">`+
		`<v:rect style="position:absolute;left:10;top:10;width:20;height:40" fillcolor="red"/><v:rect style="position:absolute;left:40;top:40;width:20;height:20;rotation:-400;flip:y" fillcolor="blue"/></v:group></w:pict>`)
	g := shapeOf(t, documentOf(t, parts))
	const pt = 12700
	near := func(a, b int64) bool { return a-b <= pt/10 && b-a <= pt/10 }
	// Its center, 30 points left of that of the group and 20 above, turned by 30 degrees then
	// mirrored.
	sh := g.Shapes[0]
	x, y := g.Frame.X+sh.Frame.X+sh.Frame.Width/2, g.Frame.Y+sh.Frame.Y+sh.Frame.Height/2
	if !near(x, 65.98*pt) || !near(y, 17.68*pt) || sh.Rotation != 330*60000 || !sh.FlipH || sh.FlipV {
		t.Errorf("the shape is at %d, %d, turned by %d, %v %v", x/pt, y/pt, sh.Rotation/60000, sh.FlipH, sh.FlipV)
	}
	// The one in the middle, turned by -40 degrees then mirrored, then as the group is.
	if sh := g.Shapes[1]; sh.Rotation != 290*60000 || !sh.FlipH || !sh.FlipV {
		t.Errorf("the shape in the middle is turned by %d, %v %v", sh.Rotation/60000, sh.FlipH, sh.FlipV)
	}
}

// The labels of lists keep their color, and the levels without one their indents.
func TestLabelsOfLists(t *testing.T) {
	t.Parallel()

	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NoLabel, Start: 1, Indent: int64(i) * 360 * model.Twip}
	}
	l.Levels[0] = model.ListLevel{Style: model.NumBullet, Text: "•", Font: "Arial", Color: model.Some((*model.Theme)(nil).At(model.Accent2)), Start: 1, Indent: 720 * model.Twip, Hanging: 360 * model.Twip}
	item := func(level int) *model.Paragraph {
		return &model.Paragraph{List: l, ListLevel: level, Runs: []*model.Run{{Text: "item"}}}
	}
	parts := partsOf(t, &model.Document{Body: []model.Block{item(0), item(1)}})
	holds(t, parts, "word/numbering.xml", `<w:numFmt w:val="bullet"/>`, `<w:color w:val="ED7D31" w:themeColor="accent2"/>`, `<w:numFmt w:val="none"/>`)
	if got := documentOf(t, parts).Body[1].(*model.Paragraph).List; got == nil || got.Levels != l.Levels {
		t.Errorf("the list reads as %+v, want %+v", got, l)
	}
}
