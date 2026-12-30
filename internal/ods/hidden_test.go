package ods

import (
	"fmt"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// shown lists the drawings by their alternative texts, the hidden ones in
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

// hiddenSheet returns a workbook of a sheet of a hidden drawing of each kind, a
// hidden group, a hidden shape of another, and a shape that shows.
func hiddenSheet() *model.Workbook {
	shape := func(alt string, kind model.ShapeKind, hidden bool) *model.Shape {
		sh := &model.Shape{Kind: kind, Alt: alt, Hidden: hidden, Frame: model.Rect{X: 360000, Y: 360000, Width: 720000, Height: 360000}}
		if kind == model.PictureShape {
			sh.PictureLink = "file:///a.png"
		}
		sh.Cells.From, sh.Cells.To = model.CellPoint{Col: 1, Row: 1}, model.CellPoint{Col: 2, Row: 2}
		return sh
	}
	group := func(alt string, hidden bool, members ...*model.Shape) *model.Shape {
		g := model.GroupOf(members)
		g.Alt, g.Hidden, g.Cells = alt, hidden, members[0].Cells
		return g
	}
	return &model.Workbook{Sheets: []*model.Sheet{{Name: "A", Drawings: []*model.Shape{
		shape("rectangle", model.DrawnShape, true), shape("picture", model.PictureShape, true), shape("box", model.TextBoxShape, true),
		shape("line", model.LineShape, true), group("whole", true, shape("a", model.DrawnShape, false), shape("b", model.DrawnShape, false)),
		group("part", false, shape("c", model.DrawnShape, true), shape("d", model.DrawnShape, false)),
		shape("shown", model.DrawnShape, false),
	}}}}
}

const hiddenDrawings = "[rectangle] [picture] [box] [line] [whole(a b )] part([c] d ) shown "

func TestHiddenDrawings(t *testing.T) {
	t.Parallel()

	parts := partsOf(t, hiddenSheet())
	const itself = ` xmlns:drawooo="http://openoffice.org/2010/draw" drawooo:display="none"`
	holds(t, parts, "content.xml", `<draw:custom-shape draw:style-name="gr1"`+itself, `<draw:frame draw:style-name="gr2"`+itself, `<draw:image`,
		`<draw:frame draw:style-name="gr3"`+itself, `<draw:text-box`, `<draw:line `, itself, `<draw:g `, itself, `whole</svg:desc>`,
		`<draw:g `, `part</svg:desc>`, `<draw:custom-shape `, itself, `<draw:custom-shape `)
	if got := shown(bookOf(t, parts).Sheets[0].Drawings); got != hiddenDrawings {
		t.Errorf("read as\n%s\nwant\n%s", got, hiddenDrawings)
	}
}
