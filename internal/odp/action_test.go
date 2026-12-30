package odp

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestClicks checks that shapes, groups and tables keep what a click on them
// opens, a link to a place no page is called after among them.
func TestClicks(t *testing.T) {
	t.Parallel()

	frame := model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}
	second := &model.Slide{}
	link := func(target string) model.Action { return model.Action{Kind: model.LinkAction, Target: target} }
	actions := []model.Action{link("https://example.com/"), link("#nowhere"), {Kind: model.SlideAction, Slide: second}, {Kind: model.LastSlideAction}}
	shapes := make([]*model.Shape, 0, 3*len(actions))
	for _, a := range actions {
		shapes = append(shapes,
			&model.Shape{Kind: model.DrawnShape, Frame: frame, Action: a},
			&model.Shape{Kind: model.TableShape, Frame: frame, Action: a, Table: &model.Table{Cells: [][]model.TableCell{{{}}}}},
			&model.Shape{Kind: model.GroupShape, Frame: frame, Action: a, Shapes: []*model.Shape{{Kind: model.DrawnShape, Frame: model.Rect{Width: 360000, Height: 360000}}}})
	}
	p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{{Shapes: shapes}, second}}
	got := presentationOf(t, partsOf(t, p))
	if len(got.Slides) != 2 || len(got.Slides[0].Shapes) != len(shapes) {
		t.Fatalf("read as %d slides of %d shapes", len(got.Slides), len(got.Slides[0].Shapes))
	}
	for i, sh := range got.Slides[0].Shapes {
		want := shapes[i].Action
		if want.Slide != nil {
			want.Slide = got.Slides[1]
		}
		if sh.Kind != shapes[i].Kind || sh.Action != want {
			t.Errorf("shape %d, of kind %d, opens %+v, want %+v", i, sh.Kind, sh.Action, want)
		}
	}
}

// TestReadLinks checks that the shapes of a draw:a open its link, or the page
// it names, but those a click on which does something else.
func TestReadLinks(t *testing.T) {
	t.Parallel()

	frame := model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}
	p := &model.Presentation{SlideWidth: 9144000, SlideHeight: 6858000, Slides: []*model.Slide{{Shapes: []*model.Shape{
		{Kind: model.DrawnShape, Frame: frame},
		{Kind: model.DrawnShape, Frame: frame, Action: model.Action{Kind: model.EndShowAction}},
		{Kind: model.DrawnShape, Frame: frame},
	}}, {}}}
	for _, tt := range []struct {
		href string
		want model.Action
	}{
		{"https://example.com/", model.Action{Kind: model.LinkAction, Target: "https://example.com/"}},
		{"#nowhere", model.Action{Kind: model.LinkAction, Target: "#nowhere"}},
		{"#page2", model.Action{Kind: model.SlideAction}},
		{"", model.Action{}},
	} {
		parts := partsOf(t, p)
		change(t, parts, "content.xml", `draw:name="page1" draw:master-page-name="Default">`, `draw:name="page1" draw:master-page-name="Default"><draw:a xlink:href="`+tt.href+`">`,
			"</draw:custom-shape></draw:page>", "</draw:custom-shape></draw:a></draw:page>")
		got := presentationOf(t, parts)
		if tt.want.Kind == model.SlideAction {
			tt.want.Slide = got.Slides[1]
		}
		shapes := got.Slides[0].Shapes
		if len(shapes) != 3 {
			t.Fatalf("%q: %d shapes", tt.href, len(shapes))
		}
		if shapes[0].Action != tt.want || shapes[1].Action.Kind != model.EndShowAction || shapes[2].Action != tt.want {
			t.Errorf("%q: the shapes open %+v, %+v and %+v, want %+v", tt.href, shapes[0].Action, shapes[1].Action, shapes[2].Action, tt.want)
		}
	}
}
