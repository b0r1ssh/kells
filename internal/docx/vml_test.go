package docx

import (
	"encoding/xml"
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
)

func TestVMLGradient(t *testing.T) {
	t.Parallel()

	fill := func(kv ...string) xml.StartElement {
		se := xml.StartElement{Name: xml.Name{Local: "fill"}}
		for i := 0; i+1 < len(kv); i += 2 {
			se.Attr = append(se.Attr, xml.Attr{Name: xml.Name{Local: kv[i]}, Value: kv[i+1]})
		}
		return se
	}
	stop := func(at float64, c model.Color) model.GradientStop { return model.GradientStop{Position: at, Color: c} }
	for _, tt := range []struct {
		name string
		se   xml.StartElement
		want *model.Gradient
	}{
		{"solid", fill("color2", "blue"), nil},
		{"plain", fill("type", "gradient", "color2", "#0000FF"),
			&model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"turned", fill("type", "gradient", "color2", "#0000FF", "angle", "90"),
			&model.Gradient{Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"negative", fill("type", "gradient", "color2", "#0000FF", "angle", "-90"),
			&model.Gradient{Angle: 180 * 60000, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
		{"swapped by its focus", fill("type", "gradient", "color2", "#0000FF", "focus", "100%"),
			&model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
		{"axial", fill("type", "gradient", "color2", "#0000FF", "focus", "50%", "angle", "90"),
			&model.Gradient{Stops: []model.GradientStop{stop(0, 0xFF0000), stop(0.5, 0x0000FF), stop(1, 0xFF0000)}}},
		{"axial inside out", fill("type", "gradient", "color2", "#0000FF", "focus", "-50%"),
			&model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(0.5, 0xFF0000), stop(1, 0x0000FF)}}},
		{"colors", fill("type", "gradient", "colors", "0 #FF0000;32768f #00FF00;1 blue"),
			&model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(0.5, 0x00FF00), stop(1, 0xFF0000)}}},
		{"radial", fill("type", "gradientRadial", "color2", "#0000FF", "focusposition", ".5,.25"),
			&model.Gradient{Kind: model.RectangularGradient, FocusX: 0.5, FocusY: 0.25, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"radial swapped", fill("type", "gradientRadial", "color2", "#0000FF", "focus", "100%", "focusposition", ".25,.25", "focussize", ".5,.5"),
			&model.Gradient{Kind: model.RectangularGradient, FocusX: 0.5, FocusY: 0.5, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
	} {
		if got := vmlGradient(tt.se, 0xFF0000); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestVMLPictureFill(t *testing.T) {
	t.Parallel()

	fill := func(kv ...string) xml.StartElement {
		se := xml.StartElement{Name: xml.Name{Local: "fill"}}
		for i := 0; i+1 < len(kv); i += 2 {
			name := xml.Name{Local: kv[i]}
			if kv[i] == "title" {
				name.Space = nsO
			}
			se.Attr = append(se.Attr, xml.Attr{Name: name, Value: kv[i+1]})
		}
		return se
	}
	// A pattern of its title, of the fill color over color2, white unless
	// set; a picture fill of no picture is none.
	p, pic := vmlPictureFill(fill("type", "pattern", "title", "Wide upward diagonal", "color2", "#00FF00"), 0xFF0000, dml.Pictures{})
	if pic != nil || p == nil || *p != (model.PatternFill{Pattern: model.WideUpwardDiagonalPattern, Foreground: 0xFF0000, Background: 0x00FF00}) {
		t.Errorf("pattern %+v %+v", p, pic)
	}
	if p, _ := vmlPictureFill(fill("type", "pattern", "title", "5%"), 0, dml.Pictures{}); p == nil || p.Background != 0xFFFFFF {
		t.Errorf("pattern of no color2 %+v", p)
	}
	for _, se := range []xml.StartElement{fill("type", "frame"), fill("type", "tile"), fill("type", "pattern", "title", "nothing"), fill("color2", "red")} {
		if p, pic := vmlPictureFill(se, 0, dml.Pictures{}); p != nil || pic != nil {
			t.Errorf("%v: %+v %+v", se.Attr, p, pic)
		}
	}
}

func TestVMLFraction(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]float64{"": 7, ".5": 0.5, "32768f": 0.5, "25%": 0.25, "x": 7, "-0.1": -0.1} {
		if got := vmlFraction(s, 7); got != want {
			t.Errorf("%q: %g, want %g", s, got, want)
		}
	}
}

func TestVMLShadow(t *testing.T) {
	t.Parallel()

	shadow := func(kv ...string) xml.StartElement {
		se := xml.StartElement{Name: xml.Name{Local: "shadow"}}
		for i := 0; i+1 < len(kv); i += 2 {
			se.Attr = append(se.Attr, xml.Attr{Name: xml.Name{Local: kv[i]}, Value: kv[i+1]})
		}
		return se
	}
	for _, tt := range []struct {
		name string
		se   xml.StartElement
		want model.Shadow
	}{
		{"off", shadow("on", "f"), model.Shadow{}},
		{"default", shadow(), model.Shadow{Kind: model.OuterShadow, Color: 0x808080, ScaleX: 1, ScaleY: 1,
			Distance: 35921, Angle: 45 * 60000}},
		{"set", shadow("on", "t", "color", "#C00000", "opacity", ".5", "offset", "0,3pt"), model.Shadow{Kind: model.OuterShadow,
			Color: 0xC00000, Transparency: 0.5, ScaleX: 1, ScaleY: 1, Distance: 3 * model.Point, Angle: 90 * 60000}},
	} {
		if got := vmlShadow(tt.se); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
