package odt

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestPictureLooks checks that pictures keep their fill, their outline and
// their effects, in the text and in groups. Those the frames of Writer do not
// show are shapes, of styles of their own.
func TestPictureLooks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	picture := func(alt string, set func(sh *model.Shape)) *model.Shape {
		sh := &model.Shape{Kind: model.PictureShape, Alt: alt, Frame: model.Rect{Width: 720000, Height: 360000}, Picture: seedPicture()}
		set(sh)
		return sh
	}
	looks := func(prefix string) []*model.Shape {
		return []*model.Shape{
			picture(prefix+"frame", func(sh *model.Shape) {
				sh.HasLine, sh.Line, sh.LineWidth, sh.Join, sh.Cap = true, th.At(model.Accent2), 25400, model.MiterJoin, model.FlatCap
			}),
			picture(prefix+"dashes", func(sh *model.Shape) {
				sh.HasLine, sh.Line, sh.LineWidth, sh.Dash = true, 0x336699, 36000, model.LongDashDot
			}),
			picture(prefix+"clear outline", func(sh *model.Shape) { sh.HasLine, sh.LineWidth, sh.LineTransparency = true, 36000, 0.25 }),
			picture(prefix+"color", func(sh *model.Shape) { sh.HasFill, sh.Fill, sh.FillTransparency = true, th.At(model.Accent1), 0.5 }),
			picture(prefix+"gradient", func(sh *model.Shape) {
				sh.HasFill, sh.Fill = true, 0xFF0000
				sh.Gradient = &model.Gradient{Stops: []model.GradientStop{{Color: 0xFF0000}, {Position: 1, Color: 0x0000FF}}}
			}),
			picture(prefix+"pattern", func(sh *model.Shape) {
				sh.HasFill, sh.Fill, sh.Pattern = true, 0x00FF00, &model.PatternFill{Pattern: 5, Foreground: 0x00FF00, Background: 0xFFFFFF}
			}),
			picture(prefix+"picture", func(sh *model.Shape) {
				sh.HasFill, sh.FillPicture = true, &model.PictureFill{Picture: seedPicture(), Tiled: true}
				sh.PictureTransparency = 0.75
			}),
			picture(prefix+"plain", func(*model.Shape) {}),
		}
	}
	paragraph := &model.Paragraph{}
	want := looks("")
	for _, sh := range want {
		paragraph.Runs = append(paragraph.Runs, &model.Run{Shape: sh})
	}
	group := &model.Shape{Kind: model.GroupShape, Shapes: looks("group ")}
	for i, sh := range group.Shapes {
		sh.Frame.X = int64(i) * 720000
	}
	group.Frame = model.Bounds(group.Shapes)
	paragraph.Runs = append(paragraph.Runs, &model.Run{Shape: group})
	want = append(want, group.Shapes...)

	parts := partsOf(t, &model.Document{Body: []model.Block{paragraph}})
	if n := strings.Count(parts["content.xml"], `style:parent-style-name="Graphics"`); n != 2 {
		t.Errorf("%d styles of frames, want those of the pictures with an outline and without:\n%s", n, parts["content.xml"])
	}
	var got []*model.Shape
	model.Drawings(documentOf(t, parts).Body, func(sh *model.Shape) {
		if sh.Kind == model.PictureShape {
			got = append(got, sh)
		}
	})
	if len(got) != len(want) {
		t.Fatalf("%d pictures, want %d", len(got), len(want))
	}
	for i, w := range want {
		if !reflect.DeepEqual(got[i], w) {
			t.Errorf("%s\n%+v\nwant\n%+v", w.Alt, *got[i], *w)
		}
	}
}
