package odf

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

func TestReadGradient(t *testing.T) {
	t.Parallel()

	stop := func(at float64, c model.Color) model.GradientStop { return model.GradientStop{Position: at, Color: c} }
	for _, tt := range []struct {
		name, xml string
		want      model.Gradient
	}{
		{"linear of tenths of a degree, a border, intensities",
			`draw:style="linear" draw:start-color="#FF0000" draw:end-color="#0000FF" draw:end-intensity="50%" draw:angle="450" draw:border="20%"`,
			model.Gradient{Angle: 45 * 60000, Stops: []model.GradientStop{stop(0.2, 0xFF0000), stop(1, 0x000080)}}},
		{"axial", `draw:style="axial" draw:start-color="#FF0000" draw:end-color="#0000FF" draw:angle="0deg"`,
			model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(0.5, 0xFF0000), stop(1, 0x0000FF)}}},
		{"axial of a border", `draw:style="axial" draw:start-color="#FF0000" draw:end-color="#0000FF" draw:border="50%"`,
			model.Gradient{Angle: 90 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(0.25, 0xFF0000), stop(0.75, 0xFF0000), stop(1, 0x0000FF)}}},
		{"ellipsoid", `draw:style="ellipsoid" draw:cx="25%" draw:cy="75%" draw:start-color="#FF0000" draw:end-color="#0000FF"`,
			model.Gradient{Kind: model.RadialGradient, FocusX: 0.25, FocusY: 0.75, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"square, of no colors", `draw:style="square"`,
			model.Gradient{Kind: model.RectangularGradient, FocusX: 0.5, FocusY: 0.5, Stops: []model.GradientStop{stop(0, 0xFFFFFF), stop(1, 0)}}},
		{"stops of LibreOffice 7.6", `draw:style="linear" draw:start-color="#FF0000" draw:end-color="#0000FF" draw:angle="90deg">` +
			`<loext:gradient-stop svg:offset="0" loext:color-value="#FF0000"/><loext:gradient-stop svg:offset="0.4" loext:color-value="#00FF00"/>` +
			`<loext:gradient-stop svg:offset="x" loext:color-value="#000000"/><loext:gradient-stop svg:offset="1" loext:color-value="#0000FF"/></draw:gradient`,
			model.Gradient{Stops: []model.GradientStop{stop(0, 0xFF0000), stop(0.4, 0x00FF00), stop(1, 0x0000FF)}}},
	} {
		doc := `<draw:gradient xmlns:draw="` + NSDraw + `" xmlns:svg="` + NSSVG + `" xmlns:loext="` + NSLoext + `" ` + tt.xml
		if !strings.HasSuffix(doc, "</draw:gradient") {
			doc += "/"
		}
		x := xmlx.NewReader(strings.NewReader(doc + ">"))
		se, err := x.Root()
		if err != nil {
			t.Fatal(err)
		}
		if got := readGradient(x, se); !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, *got, tt.want)
		}
	}
}

func TestGradientStyles(t *testing.T) {
	t.Parallel()

	// A gradient of two stops, the first at the edge, is drawn by a border;
	// another by the stops of LibreOffice 7.6. Both come back.
	for _, g := range []*model.Gradient{
		{Kind: model.RadialGradient, FocusX: 0.5, FocusY: 0.25, Stops: []model.GradientStop{{Position: 0, Color: 0xFF0000}, {Position: 0.6, Color: 0x0000FF}}},
		{Angle: 30 * 60000, Stops: []model.GradientStop{{Position: 0.1, Color: 0xFF0000}, {Position: 0.9, Color: 0x0000FF}}},
	} {
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		writeGradient(x, "G", g)
		if err := x.Flush(); err != nil {
			t.Fatal(err)
		}
		doc := strings.Replace(b.String(), "<draw:gradient", `<draw:gradient xmlns:draw="`+NSDraw+`" xmlns:svg="`+NSSVG+`" xmlns:loext="`+NSLoext+`"`, 1)
		r := xmlx.NewReader(strings.NewReader(doc))
		se, err := r.Root()
		if err != nil {
			t.Fatal(err)
		}
		if got := readGradient(r, se); !reflect.DeepEqual(got, g) {
			t.Errorf("%s: read %+v", doc, got)
		}
		if bordered(odfStops(g)) == strings.Contains(doc, "loext:gradient-stop") {
			t.Errorf("%s: border and stops", doc)
		}
	}
}
