package docx

import (
	"encoding/xml"
	"reflect"
	"testing"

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
		{"linear", fill("type", "gradient", "color2", "#0000FF", "angle", "-90"),
			&model.Gradient{Angle: 270 * 60000, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
		{"swapped by its focus", fill("type", "gradient", "color2", "#0000FF", "focus", "100%"),
			&model.Gradient{Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"axial", fill("type", "gradient", "color2", "#0000FF", "focus", "50%", "angle", "90"),
			&model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(0.5, 0x0000FF), stop(1, 0xFF0000)}}},
		{"colors", fill("type", "gradient", "colors", "0 #FF0000;32768f #00FF00;1 blue"),
			&model.Gradient{Stops: []model.GradientStop{stop(0, 0xFF0000), stop(0.5, 0x00FF00), stop(1, 0x0000FF)}}},
		{"radial", fill("type", "gradientRadial", "color2", "#0000FF", "focusposition", ".5,.25"),
			&model.Gradient{Kind: model.RectangularGradient, FocusX: 0.5, FocusY: 0.25, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
	} {
		if got := vmlGradient(tt.se, 0xFF0000); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
