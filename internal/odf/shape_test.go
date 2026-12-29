package odf

import (
	"encoding/xml"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// drawnXML returns the XML that draws shapes as those of a slide: the styles of their
// gradients, dashes and arrowheads, their graphic styles, and the shapes.
func drawnXML(t *testing.T, shapes ...*model.Shape) string {
	t.Helper()
	g := NewGraphics(&model.DefaultTheme, "", false, nil)
	for _, sh := range shapes {
		g.Add(sh)
	}
	ids := ConnectionIDs(shapes, "id")
	return xmlOf(t, func(x *xmlx.Writer) {
		WriteDrawStyles(x, g)
		g.Write(x)
		for _, sh := range shapes {
			WriteShape(x, sh, g.Name(sh), nil, nil, true, DrawUnit, ids, func(*model.Paragraph) {})
		}
	})
}

// shapesIn returns the shapes of the XML s, in the look of its styles.
func shapesIn(t *testing.T, s string) []*model.Shape {
	t.Helper()
	gs := NewGraphicStyles(nil)
	var shapes []*model.Shape
	var conns Connections
	readIn(t, s, func(x *xmlx.Reader, se xml.StartElement) error {
		switch se.Name {
		case xml.Name{Space: NSDraw, Local: "gradient"}:
			gs.AddGradient(x, se)
		case xml.Name{Space: NSDraw, Local: "opacity"}:
			gs.AddOpacity(x, se)
		case xml.Name{Space: NSDraw, Local: "stroke-dash"}:
			gs.AddDash(se)
		case xml.Name{Space: NSStyle, Local: "style"}:
			g := &GraphicStyle{Parent: attr(se, NSStyle, "parent-style-name")}
			gs.Add(attr(se, NSStyle, "name"), g)
			return ReadGraphicStyle(x, nil, g)
		}
		kind, ok := ShapeKinds[se.Name]
		if !ok {
			return nil
		}
		none := func(*model.Shape, xml.StartElement) error { return nil }
		sh, _, err := ReadShape(x, se, kind, none, none)
		if err != nil {
			return err
		}
		conns.Read(se, sh)
		gs.Look(attr(se, NSDraw, "style-name")).Apply(sh)
		shapes = append(shapes, sh)
		return nil
	})
	conns.Resolve()
	return shapes
}

// ODF mirrors a shape once turned, and neither mirrors nor turns its gradient with it: the
// shapes come back as they were, however they are turned and mirrored.
func TestTurnedShapes(t *testing.T) {
	t.Parallel()

	stops := []model.GradientStop{{Position: 0, Color: 0xFF0000}, {Position: 1, Color: 0x0000FF}}
	for _, tt := range []struct {
		name         string
		flipH, flipV bool
		gradient     model.Gradient
		want         []string
	}{
		{"turned", false, false, model.Gradient{Stops: stops}, []string{"rotate (-0.52", `draw:angle="60deg"`}},
		{"mirrored across", true, false, model.Gradient{Stops: stops}, []string{"rotate (-5.75", `draw:angle="240deg"`, `draw:mirror-horizontal="true"`}},
		{"mirrored down", false, true, model.Gradient{Angle: 45 * 60000, Stops: stops}, []string{"rotate (-5.75", `draw:angle="105deg"`, `draw:mirror-vertical="true"`}},
		{"mirrored twice", true, true, model.Gradient{Angle: 45 * 60000, Stops: stops}, []string{"rotate (-0.52", `draw:angle="195deg"`}},
		{"of rectangles", true, false, model.Gradient{Kind: model.RectangularGradient, FocusX: 0.25, FocusY: 0.75, Stops: stops}, []string{`draw:angle="60deg"`}},
	} {
		sh := &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{X: 360000, Y: 720000, Width: 1440000, Height: 720000}, Rotation: 30 * 60000,
			FlipH: tt.flipH, FlipV: tt.flipV, Geometry: model.Geometry{Preset: "homePlate"}}
		sh.HasFill, sh.Fill, sh.Gradient = true, 0xFF0000, &tt.gradient
		s := drawnXML(t, sh)
		for _, want := range tt.want {
			if !strings.Contains(s, want) {
				t.Errorf("%s: no %s in\n%s", tt.name, want, s)
			}
		}
		got := shapesIn(t, s)
		if len(got) != 1 {
			t.Fatalf("%s: %d shapes in\n%s", tt.name, len(got), s)
		}
		b := got[0]
		if b.Rotation != sh.Rotation || b.FlipH != sh.FlipH || b.FlipV != sh.FlipV || b.Geometry.Preset != "homePlate" ||
			abs(b.Frame.X-sh.Frame.X) > 360 || abs(b.Frame.Y-sh.Frame.Y) > 360 {
			t.Errorf("%s: read as %+v", tt.name, b)
		}
		if g := b.Gradient; g == nil || math.Abs(g.FocusX-tt.gradient.FocusX) > 1e-3 || math.Abs(g.FocusY-tt.gradient.FocusY) > 1e-3 ||
			g.Angle != tt.gradient.Angle || !reflect.DeepEqual(g.Stops, stops) {
			t.Errorf("%s: gradient %+v", tt.name, b.Gradient)
		}
	}
}
