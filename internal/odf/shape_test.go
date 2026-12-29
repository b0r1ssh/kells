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
			WriteShape(x, sh, g.Name(sh), nil, nil, true, DrawUnit, ids, func() {})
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
			return gs.Read(x, nil, g)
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
// transparent as a whole; the background of a page is that of its style.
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

	gs := NewGraphicStyles(nil)
	for name, properties := range map[string]string{"filled": `draw:fill="solid" draw:fill-color="#ff0000"`, "none": `draw:fill="none"`, "silent": ``} {
		g := &GraphicStyle{}
		gs.Add(name, g)
		readIn(t, `<style:style><style:graphic-properties `+properties+`/></style:style>`, func(x *xmlx.Reader, _ xml.StartElement) error { return gs.Read(x, nil, g) })
	}
	for name, want := range map[string][2]bool{"filled": {true, true}, "none": {false, true}, "silent": {false, false}, "missing": {false, false}} {
		if f, ok := gs.Fill(name); f.HasFill != want[0] || ok != want[1] {
			t.Errorf("the background %s is %+v, %v", name, f, ok)
		}
	}
}

// The text of a box wraps unless the box grows with it, and that of a shape unless it is told
// not to; a text that runs down has its insets and its place on the page.
func TestTextFrames(t *testing.T) {
	t.Parallel()

	const box, shape = `<draw:frame draw:style-name="s"/>`, `<draw:rect draw:style-name="s"/>`
	for _, c := range []struct {
		name, properties, paragraph, element string
		want                                 model.TextFrame
	}{
		{"a box", `fo:wrap-option="no-wrap"`, ``, box, model.TextFrame{}},
		{"a box that grows", `draw:auto-grow-width="true"`, ``, box, model.TextFrame{NoWrap: true}},
		{"a shape", `draw:auto-grow-width="true"`, ``, shape, model.TextFrame{}},
		{"a shape that does not wrap", `fo:wrap-option="no-wrap"`, ``, shape, model.TextFrame{NoWrap: true}},
		{"a box whose text runs down", `fo:padding-top="1pt" fo:padding-right="2pt" fo:padding-bottom="3pt" fo:padding-left="4pt" draw:textarea-horizontal-align="right" draw:textarea-vertical-align="middle"`,
			`style:writing-mode="tb-rl"`, box, model.TextFrame{Direction: model.Vertical, Anchor: model.Some(model.VAlignTop),
				Insets: model.Some(model.Insets{Left: model.Point, Top: 2 * model.Point, Right: 3 * model.Point, Bottom: 4 * model.Point})}},
		{"a box in the middle", `draw:textarea-horizontal-align="center"`, `style:writing-mode="tb-rl"`, box, model.TextFrame{Direction: model.Vertical, Anchor: model.Some(model.VAlignMiddle)}},
		{"a box at the left", `draw:textarea-horizontal-align="left"`, `style:writing-mode="tb"`, box, model.TextFrame{Direction: model.Vertical, Anchor: model.Some(model.VAlignBottom)}},
		{"a box that says it twice", `loext:writing-mode="bt-lr" draw:textarea-vertical-align="bottom"`, `style:writing-mode="tb-rl"`, box,
			model.TextFrame{Direction: model.Vertical270, Anchor: model.Some(model.VAlignBottom)}},
		{"a box across", ``, `style:writing-mode="lr-tb"`, box, model.TextFrame{}},
	} {
		sh := oneShape(t, `<style:style style:name="s"><style:graphic-properties `+c.properties+`/><style:paragraph-properties `+c.paragraph+`/></style:style>`+c.element)
		if sh.Text != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, sh.Text, c.want)
		}
	}

	// A placeholder has no insets by itself.
	if f := (GraphicStyle{}).textFrame(&model.Shape{Kind: model.TextBoxShape, Placeholder: model.TitlePlaceholder}); f.Insets != model.Some(model.Insets{}) {
		t.Errorf("a placeholder has the insets %+v", f.Insets)
	}

	// Written, a text that does not wrap says where its line starts from.
	for align, want := range map[model.Align]string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right"} {
		sh := &model.Shape{Kind: model.TextBoxShape, Text: model.TextFrame{NoWrap: true}, Paragraphs: []*model.Paragraph{{Format: model.ParagraphFormat{Align: model.Some(align)}}}}
		if s := drawnXML(t, sh); !strings.Contains(s, `draw:auto-grow-width="true"`) || !strings.Contains(s, `draw:textarea-horizontal-align="`+want+`"`) {
			t.Errorf("aligned as %d, the text is written %s", align, s)
		}
	}
}

// A shape without what its style gives says so.
func TestWriteUnset(t *testing.T) {
	t.Parallel()

	shades := &model.Gradient{Stops: []model.GradientStop{{Color: 1}, {Color: 1, Position: 1, Transparency: 0.5}}}
	red := model.Filling{HasFill: true, Fill: 0xFF0000}
	clear, graded := red, red
	clear.FillTransparency, graded.Gradient = 0.5, shades
	blurred := model.Effects{Shadow: model.Shadow{Kind: model.OuterShadow, Blur: 5}, Glow: model.Glow{Radius: 5}, SoftEdges: 5}
	sharp := model.Effects{Shadow: model.Shadow{Kind: model.OuterShadow}, Glow: model.Glow{Radius: 2}, SoftEdges: 2}
	for _, c := range []struct {
		name      string
		sh, under model.Shape
		e, shown  model.Effects
		want      string
	}{
		{"nothing", model.Shape{Filling: red}, model.Shape{Filling: red}, model.Effects{}, model.Effects{}, `<a/>`},
		{"an opaque fill", model.Shape{Filling: red}, model.Shape{Filling: clear}, model.Effects{}, model.Effects{}, `<a draw:opacity="100%"/>`},
		{"a plain fill", model.Shape{Filling: clear}, model.Shape{Filling: graded}, model.Effects{}, model.Effects{}, `<a draw:opacity-name=""/>`},
		{"no fill", model.Shape{}, model.Shape{Filling: clear}, model.Effects{}, model.Effects{}, `<a/>`},
		{"an opaque line", model.Shape{HasLine: true}, model.Shape{HasLine: true, LineTransparency: 0.5}, model.Effects{}, model.Effects{}, `<a svg:stroke-opacity="100%"/>`},
		{"no effects", model.Shape{}, model.Shape{}, model.Effects{}, blurred, `<a draw:shadow="hidden" loext:glow-radius="0cm" loext:softedge-radius="0cm"/>`},
		{"a sharp shadow", model.Shape{}, model.Shape{}, sharp, blurred, `<a loext:shadow-blur="0cm"/>`},
	} {
		got := xmlOf(t, func(x *xmlx.Writer) {
			x.Start("a")
			WriteUnset(x, PaintOf(&c.sh), PaintOf(&c.under), c.e, c.shown)
			x.End()
		})
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// The shapes of a page take the style of its text.
func TestGraphicsOfPages(t *testing.T) {
	t.Parallel()

	own := model.DefaultTheme.WithFonts("Georgia", "Verdana")
	g, sh := NewGraphics(nil, "", false, &Pictures{}), &model.Shape{Kind: model.DrawnShape}
	g.Add(sh)
	first := g.Name(sh)
	g.On(&own, "Page: Text")
	if g.Name(sh) != "" {
		t.Error("a shape of another page has the style of the first")
	}
	g.Add(sh)
	if second := g.Name(sh); second == first || !strings.Contains(xmlOf(t, g.Write), `<style:style style:name="`+second+`" style:family="graphic" style:parent-style-name="Page: Text">`) {
		t.Errorf("on the second page, the shape is of style %q", second)
	}
}
