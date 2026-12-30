package pptx

import (
	"fmt"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// shown lists the shapes by their alternative texts, the hidden ones in
// brackets, those of groups in parentheses.
func shown(shapes []*model.Shape) string {
	s := ""
	for _, sh := range shapes {
		name := sh.Alt
		if sh.Kind == model.GroupShape {
			name += "(" + shown(sh.Shapes) + ")"
		}
		if sh.Hidden {
			name = fmt.Sprintf("[%s]", name)
		}
		s += name + " "
	}
	return s
}

// hiddenSlide returns a presentation of a slide of a hidden shape of each kind,
// a hidden group, a hidden shape of another, and a shape that shows.
func hiddenSlide() *model.Presentation {
	shape := func(alt string, kind model.ShapeKind, hidden bool) *model.Shape {
		sh := &model.Shape{Kind: kind, Alt: alt, Hidden: hidden, Frame: model.Rect{X: 360000, Y: 360000, Width: 720000, Height: 360000}}
		switch kind {
		case model.PictureShape:
			sh.Picture = seedPicture()
		case model.TableShape:
			sh.Table = &model.Table{Cells: [][]model.TableCell{{{}}}}
		}
		return sh
	}
	group := func(alt string, hidden bool, members ...*model.Shape) *model.Shape {
		g := model.GroupOf(members)
		g.Alt, g.Hidden = alt, hidden
		return g
	}
	connector := shape("connector", model.LineShape, true)
	connector.Geometry.Preset = "bentConnector3"
	return &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{{Shapes: []*model.Shape{
		shape("rectangle", model.DrawnShape, true), shape("picture", model.PictureShape, true), shape("box", model.TextBoxShape, true),
		shape("line", model.LineShape, true), connector, shape("table", model.TableShape, true),
		group("whole", true, shape("a", model.DrawnShape, false), shape("b", model.PictureShape, false)),
		group("part", false, shape("c", model.DrawnShape, true), shape("d", model.DrawnShape, false)),
		shape("shown", model.DrawnShape, false),
	}}}}
}

const hiddenShapes = "[rectangle] [picture] [box] [line] [connector] [table] [whole(a b )] part([c] d ) shown "

func TestHiddenShapes(t *testing.T) {
	t.Parallel()

	parts := partsOf(t, hiddenSlide())
	const itself = ` hidden="1"/>`
	holds(t, parts, "ppt/slides/slide1.xml", `descr="rectangle"`+itself, `descr="picture"`+itself, `descr="box"`+itself, `descr="line"`+itself, `descr="connector"`+itself,
		`descr="table"`+itself, `descr="whole"`+itself, `descr="a"/>`, `descr="b"/>`, `descr="part"/>`, `descr="c"`+itself, `descr="d"/>`, `descr="shown"/>`)
	if got := shown(presentationOf(t, parts).Slides[0].Shapes); got != hiddenShapes {
		t.Errorf("read as\n%s\nwant\n%s", got, hiddenShapes)
	}
}
