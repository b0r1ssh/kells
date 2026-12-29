package docx

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// shapeOf returns the shape at the start of d.
func shapeOf(t *testing.T, d *model.Document) *model.Shape {
	t.Helper()
	p, ok := d.Body[0].(*model.Paragraph)
	if !ok || len(p.Runs) == 0 || p.Runs[0].Shape == nil {
		t.Fatalf("the document starts with %+v", d.Body[0])
	}
	return p.Runs[0].Shape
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
