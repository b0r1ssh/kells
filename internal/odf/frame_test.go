package odf

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The border of a frame of Writer, its own or that of the styles it inherits
// from, is the outline of its picture or of its text, and a background without
// a fill, as OpenOffice writes one, its fill.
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
		"Frame": frame, "heir": frame, "none": {}, "dashed": dashed, "dotted": dotted, "shape": line(0xFF0000, pt), "gone": {},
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
		if styles.Look(name).Apply(sh); sh.HasLine != (name == "shape") {
			t.Errorf("%s gives a shape an outline: %v", name, sh.HasLine)
		}
	}
}

// A box of text that states the least height it takes grows with its text.
func TestReadFrames(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		xml    string
		height int64
		fit    model.AutoFit
	}{
		{`<draw:frame svg:width="3cm" svg:height="1cm"><draw:text-box/></draw:frame>`, 360000, model.NoAutoFit},
		{`<draw:frame svg:width="3cm"><draw:text-box fo:min-height="2cm"/></draw:frame>`, 720000, model.GrowShape},
		{`<draw:frame svg:width="3cm" svg:height="1cm"><draw:text-box fo:min-height="2cm"/></draw:frame>`, 360000, model.NoAutoFit},
		{`<draw:frame svg:width="3cm"><draw:text-box fo:min-height="20%"/></draw:frame>`, 0, model.NoAutoFit},
	} {
		readIn(t, tt.xml, func(x *xmlx.Reader, se xml.StartElement) error {
			sh, textBox, err := ReadShape(x, se, model.TextBoxShape, func(*model.Shape, xml.StartElement) error { return nil }, nil)
			if err != nil || !textBox || sh.Frame.Height != tt.height || sh.Text.AutoFit != tt.fit {
				t.Errorf("%s: %+v, fit %d, %v", tt.xml, sh.Frame, sh.Text.AutoFit, err)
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
