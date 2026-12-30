package odf

import (
	"encoding/xml"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The border of a frame of Writer, its own or that of the styles it inherits
// from, is the outline of its picture or of its text, unless it has one of a
// shape, and a background without a fill, as OpenOffice writes one, its fill.
func TestFrameStyles(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	accent := th.At(model.Accent1)
	styles := NewGraphicStyles(nil)
	for _, s := range []struct{ name, parent, properties string }{
		{"Frame", "", `<style:graphic-properties fo:border="0.06pt solid #000000" fo:background-color="#FFFFCC" draw:stroke-linejoin="miter"/>`},
		{"heir", "Frame", `<style:graphic-properties fo:padding="0.1cm"/>`},
		{"none", "Frame", `<style:graphic-properties fo:border="none" fo:background-color="transparent" draw:fill="none"/>`},
		{"dashed", "Frame", `<style:graphic-properties fo:border="3pt dashed #FF0000" draw:fill="solid" draw:fill-color="#00FF00" fo:background-color="#0000FF"/>`},
		{"dotted", "", `<style:graphic-properties fo:border="1pt dotted #4472C4"><loext:border-top-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:graphic-properties>`},
		{"shape", "", `<style:graphic-properties draw:stroke="solid" svg:stroke-color="#FF0000" svg:stroke-width="1pt"/>`},
		{"both", "", `<style:graphic-properties draw:stroke="solid" svg:stroke-color="#FF0000" svg:stroke-width="1pt" fo:border="3pt dashed #00FF00"/>`},
	} {
		g := &GraphicStyle{Parent: s.parent}
		styles.Add(s.name, g)
		readIn(t, s.properties, func(x *xmlx.Reader, se xml.StartElement) error { return g.ReadProperties(x, se, nil) })
	}
	pt := int64(model.Point)
	line := func(c model.Color, width int64) model.Shape {
		return model.Shape{HasLine: true, Line: c, LineWidth: width}
	}
	filled := func(sh model.Shape, c model.Color) model.Shape {
		sh.HasFill, sh.Fill = true, c
		return sh
	}
	frame := filled(line(0, 762), 0xFFFFCC)
	frame.Join = model.MiterJoin
	dashed := filled(line(0xFF0000, 3*pt), 0x00FF00)
	dashed.Join, dashed.Dash = model.MiterJoin, model.Dash
	dotted := line(accent, pt)
	dotted.Dash = model.Dot
	for name, want := range map[string]model.Shape{
		"Frame": frame, "heir": frame, "none": {}, "dashed": dashed, "dotted": dotted, "shape": line(0xFF0000, pt), "both": line(0xFF0000, pt), "gone": {},
	} {
		for _, kind := range []model.ShapeKind{model.PictureShape, model.TextBoxShape} {
			sh := &model.Shape{Kind: kind}
			styles.Look(name).Apply(sh)
			want.Kind, want.Text = kind, sh.Text
			if !reflect.DeepEqual(*sh, want) {
				t.Errorf("%s, of kind %d:\n%+v\nwant\n%+v", name, kind, *sh, want)
			}
		}
		// A shape has no frame.
		sh := &model.Shape{Kind: model.DrawnShape}
		if styles.Look(name).Apply(sh); sh.HasLine != (name == "shape" || name == "both") {
			t.Errorf("%s gives a shape an outline: %v", name, sh.HasLine)
		}
	}
}

// A box of text that states the least height it takes grows with its text, and
// one that states the least width does not wrap it.
func TestReadFrames(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		xml           string
		width, height int64
		fit           model.AutoFit
		noWrap        bool
	}{
		{`<draw:frame svg:width="3cm" svg:height="1cm"><draw:text-box/></draw:frame>`, 1080000, 360000, model.NoAutoFit, false},
		{`<draw:frame svg:width="3cm"><draw:text-box fo:min-height="2cm"/></draw:frame>`, 1080000, 720000, model.GrowShape, false},
		{`<draw:frame svg:width="3cm" svg:height="1cm"><draw:text-box fo:min-height="2cm"/></draw:frame>`, 1080000, 360000, model.NoAutoFit, false},
		{`<draw:frame svg:width="3cm"><draw:text-box fo:min-height="20%"/></draw:frame>`, 1080000, 0, model.NoAutoFit, false},
		{`<draw:frame svg:height="1cm"><draw:text-box fo:min-width="2cm"/></draw:frame>`, 720000, 360000, model.NoAutoFit, true},
		{`<draw:frame svg:width="3cm"><draw:text-box fo:min-height="2cm" fo:min-width="1cm"/></draw:frame>`, 1080000, 720000, model.GrowShape, true},
	} {
		readIn(t, tt.xml, func(x *xmlx.Reader, se xml.StartElement) error {
			sh, textBox, err := ReadShape(x, se, model.TextBoxShape, func(*model.Shape, xml.StartElement) error { return nil }, nil)
			if err != nil || !textBox || sh.Frame != (model.Rect{Width: tt.width, Height: tt.height}) || sh.Text.AutoFit != tt.fit || sh.Text.NoWrap != tt.noWrap {
				t.Errorf("%s: %+v, text %+v, %v", tt.xml, sh.Frame, sh.Text, err)
				return err
			}
			// Its style, which says nothing of it, keeps it.
			if (GraphicStyle{}).Apply(sh); sh.Text.AutoFit != tt.fit {
				t.Errorf("%s: fit %d of its style", tt.xml, sh.Text.AutoFit)
			}
			return nil
		})
	}
}

// A text box wraps its text unless it widens with it, whatever its style says
// of wrapping, which it says of the other shapes.
func TestReadWrapping(t *testing.T) {
	t.Parallel()

	for properties, want := range map[string]map[model.ShapeKind]bool{
		``:                            {model.TextBoxShape: false, model.DrawnShape: false},
		`fo:wrap-option="no-wrap"`:    {model.TextBoxShape: false, model.DrawnShape: true},
		`draw:auto-grow-width="true"`: {model.TextBoxShape: true, model.DrawnShape: false},
		`fo:wrap-option="wrap" draw:auto-grow-width="false"`: {model.TextBoxShape: false, model.DrawnShape: false},
	} {
		styles := NewGraphicStyles(nil)
		base, heir := &GraphicStyle{}, &GraphicStyle{Parent: "base"}
		styles.Add("base", base)
		styles.Add("heir", heir)
		readIn(t, `<style:graphic-properties `+properties+`/>`, func(x *xmlx.Reader, se xml.StartElement) error { return base.ReadProperties(x, se, nil) })
		for kind, noWrap := range want {
			for _, name := range []string{"base", "heir"} {
				sh := &model.Shape{Kind: kind}
				if styles.Look(name).Apply(sh); sh.Text.NoWrap != noWrap {
					t.Errorf("%s of a shape of kind %d, in %s: no wrap %v", properties, kind, name, sh.Text.NoWrap)
				}
			}
		}
		if got := styles.Look("heir").Parent; got != "base" {
			t.Errorf("the parent of heir reads as %q", got)
		}
	}
}

// Text that does not wrap goes past the edges of its shape from where it is
// aligned, and a text box widens with it.
func TestWriteWrapping(t *testing.T) {
	t.Parallel()

	const grows, fixed, noWrap, from = `draw:auto-grow-width="true"`, `draw:auto-grow-width="false"`, `fo:wrap-option="no-wrap"`, `draw:textarea-horizontal-align=`
	right := []*model.Paragraph{{Format: model.ParagraphFormat{Align: model.Some(model.AlignRight)}}}
	for _, tt := range []struct {
		name       string
		sh         model.Shape
		wants, not []string
	}{
		{"a text box", model.Shape{Paragraphs: right}, []string{fixed}, []string{noWrap, from}},
		{"a text box that does not wrap", model.Shape{Paragraphs: right, Text: model.TextFrame{NoWrap: true}}, []string{grows, noWrap, from + `"right"`}, nil},
		{"a text box without text", model.Shape{Text: model.TextFrame{NoWrap: true}}, []string{grows, noWrap, from + `"left"`}, nil},
		{"a text box of vertical text", model.Shape{Paragraphs: right, Text: model.TextFrame{NoWrap: true, Direction: model.Vertical}}, []string{grows, noWrap}, []string{from}},
		{"a shape that does not wrap", model.Shape{Kind: model.DrawnShape, Paragraphs: []*model.Paragraph{{}}, Text: model.TextFrame{NoWrap: true}}, []string{noWrap, from + `"center"`}, []string{"auto-grow-width"}},
	} {
		g := NewGraphics(nil, "", false, &Pictures{})
		g.Add(&tt.sh)
		written := xmlOf(t, g.Write)
		for _, want := range tt.wants {
			if !strings.Contains(written, want) {
				t.Errorf("%s has no %s:\n%s", tt.name, want, written)
			}
		}
		for _, not := range tt.not {
			if strings.Contains(written, not) {
				t.Errorf("%s has %s:\n%s", tt.name, not, written)
			}
		}
	}
}

// The shadow of a frame of Writer is that of its shape, unless the style says
// whether the shape has one.
func TestReadFrameShadows(t *testing.T) {
	t.Parallel()

	gray := model.Shadow{Kind: model.OuterShadow, Color: 0x808080, ScaleX: 1, ScaleY: 1}
	gray.Distance, gray.Angle = model.ShadowAt(72000, 36000)
	for properties, want := range map[string]model.Shadow{
		`style:shadow="#808080 0.2cm 0.1cm"`:                      gray,
		`style:shadow="none"`:                                     {},
		`style:shadow="#808080 0.2cm"`:                            {},
		`style:shadow="gray 0.2cm 0.1cm"`:                         {},
		`style:shadow="#808080 20% 0.1cm"`:                        {},
		`draw:shadow="hidden" style:shadow="#808080 0.2cm 0.1cm"`: {},
	} {
		var g GraphicStyle
		readIn(t, `<style:graphic-properties `+properties+`/>`, func(x *xmlx.Reader, se xml.StartElement) error { return g.ReadProperties(x, se, nil) })
		sh := &model.Shape{Kind: model.TextBoxShape}
		if g.Apply(sh); sh.Shadow != want {
			t.Errorf("%s reads as\n%+v\nwant\n%+v", properties, sh.Shadow, want)
		}
	}
}

// The drawings of a text document that hold its text are of the style of
// frames, which LibreOffice wants to give that text its styles, with the border
// and the shadow of a frame, and wrap their text; a text box in a group is a
// shape. They read back as they were.
func TestTextOfDrawings(t *testing.T) {
	t.Parallel()

	shadow := model.Shadow{Kind: model.OuterShadow, Color: 0x808080, ScaleX: 1, ScaleY: 1}
	shadow.Distance, shadow.Angle = model.ShadowAt(72000, 36000)
	centered := []*model.Paragraph{{Format: model.ParagraphFormat{Align: model.Some(model.AlignCenter)}, Runs: []*model.Run{{Text: "text"}}}}
	const frame, wrap = `style:parent-style-name="Frame"`, `fo:wrap-option="wrap"`
	for _, tt := range []struct {
		name       string
		set        func(sh *model.Shape)
		inGroup    bool
		wants, not []string
	}{
		{"a text box", func(sh *model.Shape) {}, false, []string{frame, wrap, `draw:auto-grow-width="false"`, "<draw:frame ", "<draw:text-box>"}, []string{"fo:border", "style:shadow", "fo:min-"}},
		{"a text box of an outline and a shadow", func(sh *model.Shape) {
			sh.HasLine, sh.Line, sh.LineWidth, sh.Dash, sh.Shadow = true, 0x336699, 12700, model.Dash, shadow
		}, false, []string{frame, `fo:border="1pt dashed #336699"`, `style:shadow="#808080 0.2cm 0.1cm"`}, nil},
		{"a text box of a dotted outline", func(sh *model.Shape) { sh.HasLine, sh.LineWidth, sh.Dash = true, 25400, model.Dot }, false, []string{`fo:border="2pt dotted #000000"`}, nil},
		{"a text box of the thinnest outline", func(sh *model.Shape) { sh.HasLine = true }, false, []string{`fo:border="0.06pt solid #000000"`}, nil},
		{"a text box that grows", func(sh *model.Shape) { sh.Text.AutoFit, sh.Text.NoWrap = model.GrowShape, true }, false,
			[]string{frame, `draw:auto-grow-width="true"`, `draw:textarea-horizontal-align="center"`, `<draw:text-box fo:min-height="1cm" fo:min-width="3cm">`}, []string{wrap}},
		{"a turned text box", func(sh *model.Shape) { sh.Rotation = 90 * 60000 }, false, []string{wrap}, []string{frame, "fo:border"}},
		{"a text box in a group", func(sh *model.Shape) { sh.HasLine, sh.Line, sh.LineWidth = true, 0x336699, 12700 }, true,
			[]string{frame, wrap, "<draw:custom-shape ", `draw:type="mso-spt202"`}, []string{"<draw:frame ", "<draw:text-box"}},
		{"a shape", func(sh *model.Shape) { sh.Kind, sh.HasLine, sh.LineWidth = model.DrawnShape, true, 12700 }, false, []string{frame, wrap, "<draw:custom-shape "}, []string{"fo:border", "mso-spt202"}},
		{"a shape without text", func(sh *model.Shape) { sh.Kind, sh.Paragraphs = model.DrawnShape, nil }, false, nil, []string{frame}},
	} {
		sh := &model.Shape{Kind: model.TextBoxShape, Frame: model.Rect{Width: 1080000, Height: 360000}, Paragraphs: centered}
		tt.set(sh)
		g := NewGraphics(nil, "", true, &Pictures{})
		g.Add(sh)
		place := func() {}
		if tt.inGroup {
			place = nil
		}
		written := xmlOf(t, func(x *xmlx.Writer) {
			WriteDrawStyles(x, g)
			g.Write(x)
			WriteShape(x, sh, g.Name(sh), place, nil, true, TextUnit, nil, func() { x.Raw("<text:p/>") })
		})
		for _, want := range tt.wants {
			if !strings.Contains(written, want) {
				t.Errorf("%s has no %s:\n%s", tt.name, want, written)
			}
		}
		for _, not := range tt.not {
			if strings.Contains(written, not) {
				t.Errorf("%s has %s:\n%s", tt.name, not, written)
			}
		}

		styles := NewGraphicStyles(nil)
		var got *model.Shape
		readIn(t, written, func(x *xmlx.Reader, se xml.StartElement) (err error) {
			kind := model.DrawnShape
			switch se.Name.Local {
			case "stroke-dash":
				styles.AddDash(se)
				return x.Skip()
			case "style":
				s := &GraphicStyle{Parent: attr(se, NSStyle, "parent-style-name")}
				styles.Add(attr(se, NSStyle, "name"), s)
				return ReadGraphicStyle(x, nil, s)
			case "frame":
				kind = model.TextBoxShape
			}
			got, _, err = ReadShape(x, se, kind, func(*model.Shape, xml.StartElement) error { return x.Skip() }, nil)
			return err
		})
		styles.Look("gr1").Apply(got)
		summary := func(sh *model.Shape) string {
			return fmt.Sprintf("kind %d at %+v, turned by %d, outline %v of color %v, width %s and dash %d, shadow %+v, no wrap %v, fit %d", sh.Kind, sh.Frame, sh.Rotation,
				sh.HasLine, sh.Line, Length(sh.LineWidth), sh.Dash, sh.Shadow, sh.Text.NoWrap, sh.Text.AutoFit)
		}
		if got, want := summary(got), summary(sh); got != want {
			t.Errorf("%s reads as\n%s\nwant\n%s", tt.name, got, want)
		}
	}

	// Those of a slide or a sheet are of no style of frames.
	sh := &model.Shape{Kind: model.TextBoxShape, Frame: model.Rect{Width: 1080000, Height: 360000}, Paragraphs: centered, HasLine: true, Text: model.TextFrame{NoWrap: true, AutoFit: model.GrowShape}}
	g := NewGraphics(nil, "", false, &Pictures{})
	g.Add(sh)
	written := xmlOf(t, func(x *xmlx.Writer) {
		g.Write(x)
		WriteShape(x, sh, g.Name(sh), nil, nil, true, DrawUnit, nil, func() {})
	})
	for _, not := range []string{frame, "fo:border", "fo:min-", "draw:custom-shape"} {
		if strings.Contains(written, not) {
			t.Errorf("a text box of a slide has %s:\n%s", not, written)
		}
	}
}
