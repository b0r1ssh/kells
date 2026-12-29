package docx

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// picturesOf returns the pictures of d, those of its groups included, by
// their alternative texts.
func picturesOf(d *model.Document) map[string]*model.Shape {
	pictures := map[string]*model.Shape{}
	model.Drawings(d.Body, func(sh *model.Shape) { pictures[sh.Alt] = sh })
	return pictures
}

// TestPictureLooks checks that pictures keep their fill, their outline and
// their effects, in the text and in groups, where they keep their frames,
// their alternative texts and their links too.
func TestPictureLooks(t *testing.T) {
	t.Parallel()

	picture := func(alt string, set func(sh *model.Shape)) *model.Shape {
		sh := &model.Shape{Kind: model.PictureShape, Alt: alt, Frame: model.Rect{Width: 720000, Height: 360000}, Picture: seedPicture()}
		set(sh)
		return sh
	}
	looks := func(prefix string) []*model.Shape {
		return []*model.Shape{
			picture(prefix+"outline", func(sh *model.Shape) {
				sh.HasLine, sh.Line, sh.LineWidth, sh.LineTransparency = true, 0x336699, 25400, 0.25
				sh.Dash, sh.Join, sh.Cap = model.LongDashDot, model.BevelJoin, model.SquareCap
			}),
			picture(prefix+"color", func(sh *model.Shape) { sh.HasFill, sh.Fill, sh.FillTransparency = true, 0xFFCC00, 0.5 }),
			picture(prefix+"gradient", func(sh *model.Shape) {
				sh.HasFill, sh.Fill = true, 0xFF0000
				sh.Gradient = &model.Gradient{Stops: []model.GradientStop{{Color: 0xFF0000}, {Position: 1, Color: 0x0000FF}}}
			}),
			picture(prefix+"pattern", func(sh *model.Shape) {
				sh.HasFill, sh.Fill, sh.Pattern = true, 0x00FF00, &model.PatternFill{Pattern: 5, Foreground: 0x00FF00, Background: 0xFFFFFF}
			}),
			picture(prefix+"picture", func(sh *model.Shape) {
				sh.HasFill, sh.FillPicture = true, &model.PictureFill{Picture: seedPicture(), Tiled: true}
				sh.PictureTransparency, sh.Crop = 0.75, model.Crop{Left: 0.1, Bottom: 0.2}
			}),
			picture(prefix+"turned", func(sh *model.Shape) {
				sh.Rotation, sh.FlipH, sh.Shadow = 45*60000, true, model.Shadow{Kind: model.OuterShadow, Blur: 12700, ScaleX: 1, ScaleY: 1}
			}),
			picture(prefix+"linked", func(sh *model.Shape) { sh.Picture, sh.PictureLink = nil, "https://example.com/a.png" }),
		}
	}
	paragraph := &model.Paragraph{}
	for _, sh := range looks("") {
		paragraph.Runs = append(paragraph.Runs, &model.Run{Shape: sh})
	}
	inner := &model.Shape{Kind: model.GroupShape, Alt: "inner", Frame: model.Rect{X: 100000, Y: 200000, Width: 900000, Height: 900000},
		Action: model.Action{Kind: model.LinkAction, Target: "https://example.com/inner"}, Shapes: looks("inner ")}
	outer := &model.Shape{Kind: model.GroupShape, Alt: "outer", Frame: model.Rect{Width: 1800000, Height: 1800000}, Shapes: append(looks("group "), inner)}
	for i, sh := range append(outer.Shapes[:7:7], inner.Shapes...) {
		sh.Frame.X, sh.Frame.Y = int64(i+1)*36000, int64(i+1)*18000
		sh.Action = model.Action{Kind: model.LinkAction, Target: "#" + sh.Alt}
	}
	paragraph.Runs = append(paragraph.Runs, &model.Run{Shape: outer})
	d := &model.Document{Body: []model.Block{paragraph}}

	want := picturesOf(d)
	got := picturesOf(documentOf(t, partsOf(t, d)))
	if len(got) != len(want) {
		t.Errorf("%d drawings, want %d", len(got), len(want))
	}
	for alt, w := range want {
		g := got[alt]
		if g == nil {
			t.Errorf("%s is lost", alt)
			continue
		}
		wanted := *w
		wanted.Shapes = g.Shapes // each compared on its own
		if !reflect.DeepEqual(*g, wanted) {
			t.Errorf("%s\n%+v\nwant\n%+v", alt, *g, wanted)
		}
	}
}

// TestReadDrawingNames checks which alternative text and link a drawing has:
// its own, those its graphic repeats or, for old pictures, the name of their
// file, being for when it has none.
func TestReadDrawingNames(t *testing.T) {
	t.Parallel()

	const (
		drawing = `<w:r><w:drawing><wp:inline><wp:extent cx="720000" cy="360000"/><wp:docPr id="9" name="d"%1/><a:graphic><a:graphicData uri="u">%2</a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
		held    = `<a:blip r:embed="rIdPicture1"/><a:stretch><a:fillRect/></a:stretch>`
		frame   = `<a:xfrm><a:off x="1" y="2"/><a:ext cx="3" cy="4"/></a:xfrm><a:prstGeom prst="rect"/>`
	)
	picture := `<pic:pic><pic:nvPicPr><pic:cNvPr id="0" name="p" descr="C:\file.png"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill>` + held + `</pic:blipFill><pic:spPr>` + frame + `</pic:spPr></pic:pic>`
	shape := `<wps:wsp><wps:cNvPr id="0" name="s" descr="shape"/><wps:cNvSpPr/><wps:spPr>` + frame + `</wps:spPr><wps:bodyPr/></wps:wsp>`
	canvas := `<lc:lockedCanvas xmlns:lc="http://schemas.openxmlformats.org/drawingml/2006/lockedCanvas"><a:nvGrpSpPr/><a:grpSpPr/><a:pic><a:nvPicPr><a:cNvPr id="0" name="c"/></a:nvPicPr><a:blipFill>` +
		held + `</a:blipFill><a:spPr>` + frame + `</a:spPr></a:pic><a:pic/></lc:lockedCanvas>`
	for _, tt := range []struct {
		name, alt, graphic, want string
		kind                     model.ShapeKind
	}{
		{"a picture", ` descr="own"`, picture, "own", model.PictureShape},
		{"a picture without a text", "", picture, "", model.PictureShape},
		{"a shape", ` descr="own"`, shape, "own", model.DrawnShape},
		{"a shape without a text", "", shape, "shape", model.DrawnShape},
		{"a picture of a canvas", ` descr="own"`, canvas, "own", model.PictureShape},
	} {
		parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{
			{Text: "here"}, {Shape: &model.Shape{Kind: model.PictureShape, Frame: model.Rect{Width: 9525, Height: 9525}, Picture: seedPicture()}},
		}}}})
		change(t, parts, "word/document.xml", "<w:r><w:t>here</w:t></w:r>", replace(drawing, tt.alt, tt.graphic))
		runs := documentOf(t, parts).Body[0].(*model.Paragraph).Runs
		if len(runs) != 2 || runs[0].Shape == nil {
			t.Errorf("%s: %d runs", tt.name, len(runs))
			continue
		}
		sh := runs[0].Shape
		if sh.Alt != tt.want || sh.Kind != tt.kind || sh.Frame != (model.Rect{Width: 720000, Height: 360000}) || (sh.Picture != nil) != (tt.kind == model.PictureShape) {
			t.Errorf("%s: %q of kind %d at %+v, want %q", tt.name, sh.Alt, sh.Kind, sh.Frame, tt.want)
		}
	}

	parts := partsOf(t, &model.Document{Body: []model.Block{paragraph("here")}})
	change(t, parts, "word/document.xml", "<w:r><w:t>here</w:t></w:r>", replace(drawing, "", picture))
	if runs := documentOf(t, parts).Body[0].(*model.Paragraph).Runs; len(runs) != 0 {
		t.Errorf("a picture of no relationship gives %d runs", len(runs))
	}
}

// replace returns s, its %1 and its %2 replaced.
func replace(s, one, two string) string { return strings.NewReplacer("%1", one, "%2", two).Replace(s) }
