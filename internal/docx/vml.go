package docx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The shapes of VML, which older Word writes in w:pict, and newer Word as
// the fallback of its shapes: kells reads their kind, their place, their
// fill, outline and arrowheads, their text box and their pictures, and
// their groups, the shapes of a group placed in its own space.

func v(local string) xml.Name { return xml.Name{Space: nsV, Local: local} }

// vmlStyle returns the properties of the CSS style s, by their names.
func vmlStyle(s string) map[string]string {
	m := map[string]string{}
	for decl := range strings.SplitSeq(s, ";") {
		if k, val, ok := strings.Cut(decl, ":"); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(val)
		}
	}
	return m
}

// vmlLength returns the length s, such as "12pt" or "1in", in EMU; a
// number without unit is in pixels, as VML takes it.
func vmlLength(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	for unit, f := range model.Units {
		if n, ok := strings.CutSuffix(s, unit); ok {
			v, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
			return int64(math.Round(v * f)), err == nil && !math.IsInf(v, 0) && math.Abs(v) < 1e7
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	return int64(math.Round(v * model.Pixel)), err == nil && math.Abs(v) < 1e7
}

// vmlNumber returns the number s, 0 for none.
func vmlNumber(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "fd")), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) || math.Abs(v) > 1e9 {
		return 0
	}
	if strings.HasSuffix(strings.TrimSpace(s), "fd") {
		v /= 65536 // a fixed point number
	}
	return v
}

// vmlPair returns the two numbers of s, "x,y", parse giving each.
func vmlPair[T any](s string, parse func(string) (T, bool)) (a, b T, ok bool) {
	l, r, found := strings.Cut(s, ",")
	if !found {
		return a, b, false
	}
	a, ok1 := parse(l)
	b, ok2 := parse(r)
	return a, b, ok1 && ok2
}

// vmlColors are the named colors of VML.
var vmlColors = map[string]model.Color{
	"black": 0x000000, "white": 0xFFFFFF, "red": 0xFF0000, "green": 0x008000, "lime": 0x00FF00, "blue": 0x0000FF,
	"yellow": 0xFFFF00, "aqua": 0x00FFFF, "fuchsia": 0xFF00FF, "gray": 0x808080, "silver": 0xC0C0C0,
	"maroon": 0x800000, "navy": 0x000080, "olive": 0x808000, "purple": 0x800080, "teal": 0x008080,
	"window": 0xFFFFFF, "windowText": 0x000000,
}

// vmlColor returns the color s, "#RRGGBB", "#RGB", a name, or one of those
// followed by its index in brackets.
func vmlColor(s string) (model.Color, bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
	if c, ok := vmlColors[s]; ok {
		return c, true
	}
	if h, ok := strings.CutPrefix(s, "#"); ok {
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		return model.ParseHex(h)
	}
	return 0, false
}

// vmlOn reports whether the boolean s of VML is true, def when unset.
func vmlOn(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "t", "true", "on", "1":
		return true
	case "f", "false", "off", "0":
		return false
	}
	return def
}

// vmlArrowheads are the arrowheads of the v:stroke of a line.
var vmlArrowheads = map[string]model.Arrowhead{
	"block": model.TriangleArrowhead, "classic": model.StealthArrowhead, "diamond": model.DiamondArrowhead,
	"oval": model.OvalArrowhead, "open": model.OpenArrowhead,
}

// The places of floating shapes, by mso-position-horizontal-relative and
// mso-position-vertical-relative, and by mso-position-horizontal and
// mso-position-vertical.
var (
	vmlFroms = map[string]model.PlaceFrom{
		"text": model.FromText, "margin": model.FromMargin, "page": model.FromPage, "char": model.FromCharacter, "line": model.FromCharacter,
		"left-margin-area": model.FromStartMargin, "top-margin-area": model.FromStartMargin, "inner-margin-area": model.FromStartMargin,
		"right-margin-area": model.FromEndMargin, "bottom-margin-area": model.FromEndMargin, "outer-margin-area": model.FromEndMargin,
	}
	vmlAligns = map[string]model.PlaceAlign{
		"left": model.PlaceStart, "top": model.PlaceStart, "center": model.PlaceCenter,
		"right": model.PlaceEnd, "bottom": model.PlaceEnd, "inside": model.PlaceInside, "outside": model.PlaceOutside,
	}
	vmlWraps = map[string]model.Wrap{
		"square": model.WrapSquare, "tight": model.WrapTight, "through": model.WrapThrough, "topAndBottom": model.WrapTopBottom,
	}
)

// vmlSpace is the space of the shapes of a group: its frame and the
// coordinates of its corners, coordorigin and coordsize.
type vmlSpace struct {
	frame          model.Rect
	ox, oy, cw, ch float64
}

// place returns the frame from the group of the coordinates x, y, w, h.
func (s vmlSpace) place(x, y, w, h float64) model.Rect {
	r := func(v float64) int64 { return int64(math.Round(v)) }
	sx, sy := float64(s.frame.Width)/s.cw, float64(s.frame.Height)/s.ch
	return model.Rect{X: r((x - s.ox) * sx), Y: r((y - s.oy) * sy), Width: r(math.Abs(w) * sx), Height: r(math.Abs(h) * sy)}
}

// readVML reads a w:pict: the first shape of VML it holds.
func (r *reader) readVML(x *xmlx.Reader) (*model.Shape, error) {
	var sh *model.Shape
	err := x.Children(func(se xml.StartElement) error {
		if sh != nil {
			return nil
		}
		var err error
		sh, err = r.readVMLShape(x, se, nil, 0)
		return err
	})
	return sh, err
}

// readVMLShape reads se, a shape of VML at depth among groups: in group,
// or else on the page or in the line of the text; nil for another element,
// a shape kells does not take, or the WordArt that is the watermark of the
// document, as Word writes watermarks.
func (r *reader) readVMLShape(x *xmlx.Reader, se xml.StartElement, group *vmlSpace, depth int) (*model.Shape, error) {
	if se.Name.Space != nsV || depth > model.MaxGroupDepth {
		return nil, nil
	}
	style := vmlStyle(attrNS(se, "style"))
	sh := &model.Shape{Kind: model.PresetShape}
	spt := msbin.SptRectangle // its shape type, as the binary formats give them
	switch se.Name.Local {
	case "oval":
		spt = msbin.SptEllipse
	case "roundrect":
		spt = msbin.SptRoundRectangle
	case "line":
		sh.Kind = model.LineShape
	case "rect", "polyline", "arc", "curve":
	case "shape", "image":
		switch spt = vmlType(se); spt {
		case msbin.SptTextBox:
			sh.Kind = model.TextBoxShape
		case msbin.SptLine, msbin.SptStraightConnector:
			sh.Kind = model.LineShape
		}
	case "group":
		return r.readVMLGroup(x, se, style, group, depth)
	default:
		return nil, nil
	}
	sh.Frame = vmlFrame(style, group)
	switch sh.Kind {
	case model.LineShape:
		vmlLine(sh, se, style, group)
	case model.PresetShape:
		sh.Geometry, _ = geom.MSOGeometry(spt, vmlAdjust(se), float64(sh.Frame.Width), float64(sh.Frame.Height))
	}
	sh.Rotation = model.Turn(int32(math.Round(vmlNumber(style["rotation"])*60000)), 0)
	flip := style["flip"]
	sh.FlipH, sh.FlipV = sh.FlipH != strings.Contains(flip, "x"), sh.FlipV != strings.Contains(flip, "y")
	sh.Alt = attrNS(se, "alt")
	if sh.Alt == "" {
		sh.Alt, _ = xmlx.Attr(se, nsO, "title")
	}
	// Its fill and outline, which v:fill and v:stroke may change: white
	// and black of three quarters of a point where it says nothing.
	sh.HasFill, sh.Fill = vmlOn(attrNS(se, "filled"), true), 0xFFFFFF
	if c, ok := vmlColor(attrNS(se, "fillcolor")); ok {
		sh.Fill = c
	}
	sh.HasLine, sh.Line, sh.LineWidth = vmlOn(attrNS(se, "stroked"), true), 0, model.Point*3/4
	if c, ok := vmlColor(attrNS(se, "strokecolor")); ok {
		sh.Line = c
	}
	if w, ok := vmlLength(attrNS(se, "strokeweight")); ok {
		sh.LineWidth = max(w, 0)
	}
	if style["v-text-anchor"] != "" {
		sh.Text.Anchor = model.Some(map[string]model.VAlign{"top": model.VAlignTop, "middle": model.VAlignMiddle, "bottom": model.VAlignBottom}[strings.Split(style["v-text-anchor"], "-")[0]])
	}
	sh.Text.NoWrap = style["mso-wrap-style"] == "none"
	watermark, picture := false, false
	err := x.Children(func(se xml.StartElement) error {
		switch {
		case se.Name == v("fill"):
			sh.HasFill = vmlOn(attrNS(se, "on"), sh.HasFill)
			if c, ok := vmlColor(attrNS(se, "color")); ok {
				sh.Fill = c
			}
		case se.Name == v("stroke"):
			sh.HasLine = vmlOn(attrNS(se, "on"), sh.HasLine)
			if c, ok := vmlColor(attrNS(se, "color")); ok {
				sh.Line = c
			}
			if w, ok := vmlLength(attrNS(se, "weight")); ok {
				sh.LineWidth = max(w, 0)
			}
			sh.HeadEnd, sh.TailEnd = vmlArrowheads[attrNS(se, "startarrow")], vmlArrowheads[attrNS(se, "endarrow")]
		case se.Name == v("imagedata"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && r.setPicture(sh, id) {
				picture = true
			}
		case se.Name == v("textbox"):
			if ins := attrNS(se, "inset"); ins != "" {
				sh.Text.Insets = model.Some(vmlInsets(ins))
			}
			box := vmlStyle(attrNS(se, "style"))
			if vmlOn(box["mso-fit-shape-to-text"], false) {
				sh.Text.AutoFit = model.GrowShape
			}
			if strings.HasPrefix(box["layout-flow"], "vertical") {
				sh.Text.Direction = model.Vertical
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name == w("txbxContent") {
					return r.readTextBox(x, sh)
				}
				return nil
			})
		case se.Name == xml.Name{Space: nsW10, Local: "wrap"}:
			if wr, ok := vmlWraps[attrNS(se, "type")]; ok {
				sh.Wrap = wr
			}
		default:
			if text, ok := watermarkOf(se); ok {
				if r.d.Watermark == "" {
					r.d.Watermark = text
				}
				r.watermarked, watermark = true, true
			}
		}
		return nil
	})
	if err != nil || watermark {
		return nil, err
	}
	if picture {
		sh.Kind, sh.HasFill, sh.Paragraphs = model.PictureShape, false, nil
		sh.HasLine = sh.HasLine && attrNS(se, "stroked") != "" // a picture has no outline but where it says
		if sh.Frame.Width == 0 || sh.Frame.Height == 0 {
			// A point a pixel, as Word sizes a picture of no size.
			sh.Frame.Width, sh.Frame.Height = int64(sh.Picture.PixelWidth)*model.Point, int64(sh.Picture.PixelHeight)*model.Point
		}
	} else if se.Name.Local == "image" || vmlType(se) == 75 {
		return nil, nil // a picture kells does not take
	}
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Paragraphs = false, nil
	} else {
		sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
	}
	if sh.Kind == model.TextBoxShape && !vmlOn(attrNS(se, "stroked"), true) && attrNS(se, "strokecolor") == "" {
		sh.HasLine = false
	}
	model.SettleText(sh)
	if group == nil {
		vmlPlace(sh, se, style)
	}
	return sh, nil
}

// vmlType returns the type of the shape se: its o:spt, or the number of
// the shape type it names, "#_x0000_t202" for a text box; 0 for none.
func vmlType(se xml.StartElement) int {
	if v, ok := xmlx.Attr(se, nsO, "spt"); ok {
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	if t, ok := strings.CutPrefix(attrNS(se, "type"), "#_x0000_t"); ok {
		n, _ := strconv.Atoi(t)
		return n
	}
	return 0
}

// vmlAdjust returns the adjust values of the VML shape se, as the binary
// formats store them: those of its adj, a list of numbers some of which
// it leaves out, or the radius of the corners of a v:roundrect, out of
// 21600, from its arcsize, a fraction, a percentage or a fraction of
// 65536.
func vmlAdjust(se xml.StartElement) map[int]int32 {
	adj := map[int]int32{}
	if se.Name.Local == "roundrect" {
		if v := strings.TrimSpace(attrNS(se, "arcsize")); v != "" {
			f, _ := strconv.ParseFloat(strings.TrimRight(v, "f%"), 64)
			switch {
			case strings.HasSuffix(v, "f"):
				f /= 65536
			case strings.HasSuffix(v, "%"):
				f /= 100
			}
			adj[0] = int32(math.Round(min(max(f, 0), 1) * 21600))
		}
		return adj
	}
	for i, v := range strings.Split(attrNS(se, "adj"), ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32); err == nil && i < 10 {
			adj[i] = int32(n)
		}
	}
	return adj
}

// vmlInsets returns the insets of a v:textbox, "left,top,right,bottom",
// those it leaves out those of VML: 7.2 points at the sides, 3.6 above
// and below, as office suites give.
func vmlInsets(s string) model.Insets {
	in := model.DefaultInsets
	sides := []*int64{&in.Left, &in.Top, &in.Right, &in.Bottom}
	for i, part := range strings.Split(s, ",") {
		if i < len(sides) {
			if v, ok := vmlLength(part); ok {
				*sides[i] = max(v, 0)
			}
		}
	}
	return in
}

// vmlFrame returns the frame of a shape of style: in the space of group,
// or else its offsets and its size.
func vmlFrame(style map[string]string, group *vmlSpace) model.Rect {
	if group != nil {
		return group.place(vmlNumber(style["left"]), vmlNumber(style["top"]), vmlNumber(style["width"]), vmlNumber(style["height"]))
	}
	var f model.Rect
	f.X, _ = vmlLength(style["margin-left"])
	f.Y, _ = vmlLength(style["margin-top"])
	if v, ok := vmlLength(style["left"]); ok && style["margin-left"] == "" {
		f.X = v
	}
	if v, ok := vmlLength(style["top"]); ok && style["margin-top"] == "" {
		f.Y = v
	}
	w, _ := vmlLength(style["width"])
	h, _ := vmlLength(style["height"])
	f.Width, f.Height = max(w, 0), max(h, 0)
	return f
}

// vmlLine gives the line sh its frame and its direction from its points,
// from and to: in the space of group, or lengths on the page.
func vmlLine(sh *model.Shape, se xml.StartElement, style map[string]string, group *vmlSpace) {
	point := func(s string) (int64, int64, bool) {
		if group != nil {
			x, y, ok := vmlPair(s, func(s string) (float64, bool) { return vmlNumber(s), true })
			f := group.place(x, y, 0, 0)
			return f.X, f.Y, ok
		}
		return vmlPair(s, vmlLength)
	}
	x1, y1, ok1 := point(attrNS(se, "from"))
	x2, y2, ok2 := point(attrNS(se, "to"))
	if !ok1 || !ok2 {
		return
	}
	if group == nil && style["position"] == "absolute" {
		// Points from the place of the line.
		x1, y1, x2, y2 = x1+sh.Frame.X, y1+sh.Frame.Y, x2+sh.Frame.X, y2+sh.Frame.Y
	}
	sh.Frame = model.Rect{X: min(x1, x2), Y: min(y1, y2), Width: max(x1, x2) - min(x1, x2), Height: max(y1, y2) - min(y1, y2)}
	sh.FlipH, sh.FlipV = x2 < x1, y2 < y1
}

// vmlPlace places sh, a shape of VML in the text, se of style: in the line
// of the text unless absolute, or floating, from what and how its style
// says, wrapped as its w10:wrap says, else in front of the text or, of a
// negative z-index, behind it.
func vmlPlace(sh *model.Shape, se xml.StartElement, style map[string]string) {
	if style["position"] != "absolute" {
		sh.Wrap, sh.Frame.X, sh.Frame.Y = model.WrapInline, 0, 0
		return
	}
	z, _ := strconv.Atoi(style["z-index"])
	sh.Z = z
	if sh.Wrap == model.WrapInline {
		sh.Wrap = model.WrapInFront
		if z < 0 {
			sh.Wrap = model.WrapBehind
		}
	}
	sh.Across = model.Placement{From: vmlFroms[style["mso-position-horizontal-relative"]], Align: vmlAligns[style["mso-position-horizontal"]]}
	sh.Down = model.Placement{From: vmlFroms[style["mso-position-vertical-relative"]], Align: vmlAligns[style["mso-position-vertical"]]}
	if _, ok := style["mso-position-vertical-relative"]; !ok && attrNS(se, "anchorlock") == "" {
		sh.Down.From = model.FromText
	}
}

// readVMLGroup reads the v:group se of style, at depth among groups: its
// frame, in group or on the page, and its shapes, placed in its space,
// coordorigin and coordsize, then from its top left corner; nil for a group
// of no shape.
func (r *reader) readVMLGroup(x *xmlx.Reader, se xml.StartElement, style map[string]string, group *vmlSpace, depth int) (*model.Shape, error) {
	space := vmlSpace{frame: vmlFrame(style, group), cw: 1000, ch: 1000}
	if ox, oy, ok := vmlPair(attrNS(se, "coordorigin"), func(s string) (float64, bool) { return vmlNumber(s), true }); ok {
		space.ox, space.oy = ox, oy
	}
	if cw, ch, ok := vmlPair(attrNS(se, "coordsize"), func(s string) (float64, bool) { return vmlNumber(s), true }); ok && cw > 0 && ch > 0 {
		space.cw, space.ch = cw, ch
	}
	inner := space
	inner.frame.X, inner.frame.Y = 0, 0 // its shapes from its top left corner
	g := &model.Shape{Kind: model.GroupShape, Frame: space.frame, Alt: attrNS(se, "alt")}
	err := x.Children(func(se xml.StartElement) error {
		sh, err := r.readVMLShape(x, se, &inner, depth+1)
		if sh != nil {
			g.Shapes = append(g.Shapes, sh)
		}
		return err
	})
	if err != nil || len(g.Shapes) == 0 {
		return nil, err
	}
	if group == nil {
		vmlPlace(g, se, style)
	}
	return g, nil
}
