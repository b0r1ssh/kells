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

// oneShape returns the shape of the XML s, which draws one.
func oneShape(t *testing.T, s string) *model.Shape {
	t.Helper()
	shapes := shapesIn(t, s)
	if len(shapes) != 1 {
		t.Fatalf("%d shapes in %s", len(shapes), s)
	}
	return shapes[0]
}

// pathPoints are the points of the only figure of the path of sh, rounded.
func pathPoints(sh *model.Shape) (pts [][2]int) {
	if sh.Geometry.Path == nil {
		return nil
	}
	for i := range sh.Geometry.Path.SubPaths[0].Commands {
		for _, p := range sh.Geometry.Path.SubPaths[0].Commands[i].Points() {
			pts = append(pts, [2]int{int(math.Round(p.X)), int(math.Round(p.Y))})
		}
	}
	return pts
}

// A polygon and a polyline read as paths in their view box, or in their bounds.
func TestPolygons(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		xml    string
		closed bool
		width  float64
		want   [][2]int
	}{
		{`<draw:polygon svg:x="1cm" svg:y="1cm" svg:width="2cm" svg:height="1cm" svg:viewBox="0 0 2000 1000" draw:points="0,0 2000,0 1000,1000"/>`, true, 2000, [][2]int{{0, 0}, {2000, 0}, {1000, 1000}}},
		{`<draw:polyline svg:width="2cm" svg:height="1cm" draw:points="10,10 30,10 20,40"/>`, false, 20, [][2]int{{0, 0}, {20, 0}, {10, 30}}},
		{`<draw:polygon svg:width="2cm" svg:height="1cm" draw:points="10,10"/>`, false, 0, nil},
	} {
		sh := oneShape(t, c.xml)
		if got := pathPoints(sh); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s has the points %v", c.xml, got)
		}
		if p := sh.Geometry.Path; p != nil && (p.Width != c.width || (p.SubPaths[0].Fill == model.NoPathFill) == c.closed) {
			t.Errorf("%s is %+v", c.xml, p)
		}
	}

	// A custom shape without a view box draws in that of LibreOffice.
	sh := oneShape(t, `<draw:custom-shape svg:width="2cm" svg:height="1cm"><draw:enhanced-geometry draw:type="mine" draw:enhanced-path="M 0 0 L 21600 0 10800 21600 Z N"/></draw:custom-shape>`)
	if p := sh.Geometry.Path; p == nil || p.Width != 21600 || p.Height != 21600 {
		t.Errorf("a custom shape without a view box is %+v", sh.Geometry)
	}
}

// The transforms of shapes turn them, scale them and make their outline lean; those that kells
// does not know leave them where they are.
func TestTransformedShapes(t *testing.T) {
	t.Parallel()

	const square = `<draw:polygon svg:width="2cm" svg:height="2cm" svg:viewBox="0 0 100 100" draw:points="0,0 100,0 100,100 0,100" draw:transform="`
	cm := int64(model.Inch * 50 / 127)
	at := func(x, y, w, h int64) model.Rect {
		return model.Rect{X: x * cm, Y: y * cm, Width: w * cm, Height: h * cm}
	}
	for transform, c := range map[string]struct {
		frame    model.Rect
		rotation int32
		flipV    bool
		points   [][2]int
	}{
		"scale (2)":                              {frame: at(0, 0, 4, 4)},
		"scale (2 3) translate (1cm)":            {frame: at(1, 0, 4, 6)},
		"scale (1, -1) translate (0cm 2cm)":      {frame: at(0, 0, 2, 2), flipV: true},
		"matrix (0 1 -1 0 4cm 0cm)":              {frame: at(2, 0, 2, 2), rotation: 90 * 60000},
		"skewX (-0.7853981633974483)":            {frame: at(0, 0, 4, 2), points: [][2]int{{0, 0}, {100, 0}, {200, 100}, {100, 100}}},
		"skewX (0.7853981633974483)":             {frame: at(-2, 0, 4, 2), points: [][2]int{{100, 0}, {200, 0}, {100, 100}, {0, 100}}},
		"spin (3)":                               {frame: at(0, 0, 2, 2)},
		"scale (2":                               {frame: at(0, 0, 2, 2)},
		"scale (x)":                              {frame: at(0, 0, 2, 2)},
		"translate (far)":                        {frame: at(0, 0, 2, 2)},
		"rotate ()":                              {frame: at(0, 0, 2, 2)},
		"matrix (1 0 0 1 1cm 1cm) scale (1 2 3)": {frame: at(0, 0, 2, 2)},
	} {
		if c.points == nil {
			c.points = [][2]int{{0, 0}, {100, 0}, {100, 100}, {0, 100}}
		}
		sh := oneShape(t, square+transform+`"/>`)
		if f := sh.Frame; abs(f.X-c.frame.X) > 360 || abs(f.Y-c.frame.Y) > 360 || abs(f.Width-c.frame.Width) > 360 || abs(f.Height-c.frame.Height) > 360 ||
			sh.Rotation != c.rotation || sh.FlipV != c.flipV || !reflect.DeepEqual(pathPoints(sh), c.points) {
			t.Errorf("%s puts the shape at %+v, turned by %d, mirrored %v, of the points %v; want %+v", transform, f, sh.Rotation, sh.FlipV, pathPoints(sh), c)
		}
	}

	// A skew down turns the shape, which leans the other way.
	sh := oneShape(t, square+`skewY (-0.7853981633974483)"/>`)
	if sh.Rotation != 45*60000 || pathPoints(sh)[0][0] == pathPoints(sh)[3][0] {
		t.Errorf("a skew down turns the shape by %d, of the points %v", sh.Rotation, pathPoints(sh))
	}
	// A line moves by its ends.
	line := oneShape(t, `<draw:line svg:x1="0cm" svg:y1="0cm" svg:x2="2cm" svg:y2="0cm" draw:transform="rotate (1.5707963267948966) translate (1cm 2cm)"/>`)
	if f := line.Frame; abs(f.X-cm) > 360 || abs(f.Y) > 360 || abs(f.Width) > 360 || abs(f.Height-2*cm) > 360 || !line.FlipV {
		t.Errorf("a line turned is at %+v, mirrored %v", f, line.FlipV)
	}
}

// A connector joins the glue point that it names, or the nearest one, of a shape of a group too.
func TestConnections(t *testing.T) {
	t.Parallel()

	const rect = `<draw:rect draw:id="a" svg:x="1cm" svg:y="1cm" svg:width="2cm" svg:height="2cm"/>`
	for _, c := range []struct {
		attrs string
		site  int
		free  bool
	}{
		{`draw:start-shape="a" draw:start-glue-point="0"`, 0, false},
		{`draw:start-shape="a" draw:start-glue-point="1"`, 3, false},
		{`draw:start-shape="a" draw:start-glue-point="2"`, 2, false},
		{`draw:start-shape="a" draw:start-glue-point="6"`, 2, false},
		{`draw:start-shape="a" draw:start-glue-point="99"`, 0, false},
		{`draw:start-shape="a"`, 3, false}, // where the line starts
		{`draw:start-shape="b"`, 0, true},
		{``, 0, true},
	} {
		shapes := shapesIn(t, rect+`<draw:connector svg:x1="3cm" svg:y1="2cm" svg:x2="9cm" svg:y2="2cm" `+c.attrs+`/>`)
		if got := shapes[1].Start; (got.Shape == nil) != c.free || !c.free && (got.Shape != shapes[0] || got.Site != c.site) {
			t.Errorf("%s starts at site %d of %p", c.attrs, got.Site, got.Shape)
		}
	}
	// A line is no shape to join.
	shapes := shapesIn(t, `<draw:line draw:id="a" svg:x2="1cm"/><draw:connector svg:x2="9cm" draw:end-shape="a" draw:type="line"/>`)
	if shapes[1].End.Shape != nil || shapes[1].Geometry.Preset != "" {
		t.Errorf("a connector joins a line: %+v", shapes[1].End)
	}
}

// A gradient of opacity over a plain color makes it one of that color, unless the fill is
// transparent as a whole.
func TestOpacityOfFills(t *testing.T) {
	t.Parallel()

	const opacity = `<draw:opacity draw:name="o" draw:style="linear" draw:start="100%" draw:end="0%" draw:angle="0deg"/>`
	style := func(attrs string) string {
		return opacity + `<style:style style:name="s"><style:graphic-properties draw:fill="solid" draw:fill-color="#ff0000" ` + attrs + `/></style:style><draw:rect draw:style-name="s" svg:width="1cm" svg:height="1cm"/>`
	}
	for attrs, want := range map[string]struct {
		gradient     bool
		transparency float64
	}{`draw:opacity-name="o"`: {true, 0}, `draw:opacity-name="o" draw:opacity="100%"`: {true, 0}, `draw:opacity-name="o" draw:opacity="40%"`: {false, 0.6}, `draw:opacity-name="none"`: {false, 0}} {
		f := oneShape(t, style(attrs)).Filling
		if f.Fill != 0xFF0000 || (f.Gradient != nil) != want.gradient || math.Abs(f.FillTransparency-want.transparency) > 1e-6 {
			t.Errorf("%s: the shape is filled with %+v", attrs, f)
		}
		if g := f.Gradient; g != nil && (len(g.Stops) != 2 || g.Stops[0].Color != 0xFF0000 || g.Stops[1].Color != 0xFF0000 || g.Stops[0].Transparency == g.Stops[1].Transparency) {
			t.Errorf("%s: its gradient is %+v", attrs, g)
		}
	}
}
