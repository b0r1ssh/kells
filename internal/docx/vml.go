package docx

import (
	"cmp"
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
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

// vmlThemeColors are the names of the colors of the theme, by the number VML
// gives them.
var vmlThemeColors = [...]string{"dk1", "lt1", "dk2", "lt2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
	"hlink", "folHlink", "bg1", "tx1", "bg2", "tx2"}

// vmlColor returns the color s, "#RRGGBB", "#RGB", a name, or one of those
// followed by an index in brackets, which links it to the theme when this one
// gives it so.
func (r *reader) vmlColor(s string) (model.Color, bool) {
	s, index, _ := strings.Cut(strings.TrimSpace(s), " ")
	c, ok := vmlColors[s]
	if h, hex := strings.CutPrefix(s, "#"); hex {
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		c, ok = model.ParseHex(h)
	}
	if l, linked := r.vmlLink(index); ok && linked && r.d.Theme.Gives(c.Linked(l)) {
		c = c.Linked(l)
	}
	return c, ok
}

// vmlLink returns the link to the theme of the index s, such as "[1940]", as
// Word writes it: its four low bits number the color of the theme, and those
// above say what a variant keeps of it, in half percents, an odd number for a
// lighter one. The smaller indexes are those of a palette.
func (r *reader) vmlLink(s string) (model.ColorLink, bool) {
	v, err := strconv.ParseUint(strings.Trim(s, "[]"), 10, 16)
	kept := int(v >> 4)
	if err != nil || kept == 0 || kept > 200 {
		return model.ColorLink{}, false
	}
	change := model.Darker
	if kept%2 != 0 {
		change = model.Lighter
	}
	c, _ := r.theme.Named(vmlThemeColors[v&15])
	return c.Changed(change, model.Whole-kept/2*(model.Whole/100)).Link()
}

// vmlHex returns c as VML has it, with the index that vmlLink reads when it is
// linked to the theme, but for a variant Word has not.
func vmlHex(c model.Color) string {
	l, linked := c.Link()
	if !linked || l.Change > model.Darker {
		return "#" + c.Hex()
	}
	number := int(l.To)
	if l.To < model.Accent1 { // bg1 and the three others, after the rest
		number += 12
	}
	kept := 2 * int(math.Round(float64(model.Whole-l.Amount)/(model.Whole/100)))
	if l.Change == model.Lighter {
		kept++
	}
	return "#" + c.Hex() + " [" + strconv.Itoa(kept<<4|number) + "]"
}

// vmlFraction returns the VML fraction s: a number, of 65536ths with f,
// or a percentage; def for none.
func vmlFraction(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	k := 1.0
	switch {
	case s == "":
		return def
	case strings.HasSuffix(s, "f"):
		s, k = strings.TrimSuffix(s, "f"), 1.0/65536
	case strings.HasSuffix(s, "%"):
		s, k = strings.TrimSuffix(s, "%"), 1.0/100
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f * k
}

// vmlGradient returns the gradient of the v:fill se, of the color fill,
// or nil when it fills otherwise. It reads it as Word draws it, which
// LibreOffice follows: color2 at the start of a linear gradient, whose
// angle VML counts counterclockwise from the bottom, and at the focus of
// one from a focus, but where a focus of 100% or -100%, or a negative
// angle, swaps the colors; a focus of 50% or -50% makes it axial. The
// positions of colors run from color to color2, which alone link those of the
// ends to the theme.
func (r *reader) vmlGradient(se xml.StartElement, fill model.Color) *model.Gradient {
	typ := strings.ToLower(attrNS(se, "type"))
	if typ != "gradient" && typ != "gradientradial" {
		return nil
	}
	c2, ok := r.vmlColor(attrNS(se, "color2"))
	if !ok {
		c2 = 0xFFFFFF
	}
	number := func(s string) float64 {
		s = strings.TrimSpace(s)
		k := 1.0
		switch {
		case strings.HasSuffix(s, "fd"):
			s, k = strings.TrimSuffix(s, "fd"), 1.0/65536
		case strings.HasSuffix(s, "f"):
			s, k = strings.TrimSuffix(s, "f"), 1.0/65536
		case strings.HasSuffix(s, "%"):
			s, k = strings.TrimSuffix(s, "%"), 1.0/100
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f * k
	}
	stops := []model.GradientStop{{Position: 0, Color: fill}, {Position: 1, Color: c2}} // from color to color2
	if colors := attrNS(se, "colors"); colors != "" {
		var parsed []model.GradientStop
		for part := range strings.SplitSeq(colors, ";") {
			at, c, _ := strings.Cut(strings.TrimSpace(part), " ")
			if col, ok := r.vmlColor(c); ok && len(parsed) < model.MaxGradientStops/2 {
				parsed = append(parsed, model.GradientStop{Position: number(at), Color: col})
			}
		}
		if len(parsed) >= 2 {
			for i, c := range []model.Color{fill, c2} {
				if end := &parsed[i*(len(parsed)-1)]; end.Color == c.RGB() {
					end.Color = c
				}
			}
			stops = parsed
		}
	}
	g := &model.Gradient{}
	// place gives g the stops, from color2 when reversed.
	place := func(reversed bool) {
		for _, s := range stops {
			if reversed {
				s.Position = 1 - s.Position
			}
			g.Stops = append(g.Stops, s)
		}
	}
	focus := number(attrNS(se, "focus")) // a proportion, from -1 to 1
	if typ == "gradientradial" {
		g.Kind = model.RectangularGradient
		if p, ok := vmlValues(attrNS(se, "focusposition")); ok && len(p) == 2 {
			g.FocusX, g.FocusY = p[0], p[1]
			if size, ok := vmlValues(attrNS(se, "focussize")); ok && len(size) == 2 {
				g.FocusX, g.FocusY = p[0]+size[0]/2, p[1]+size[1]/2 // the middle of the focus
			}
		}
		place(focus >= -0.5 && focus <= 0.5)
		model.SettleGradient(g)
		return g
	}
	angle := number(attrNS(se, "angle"))
	g.Angle = int32(math.Round(math.Mod(math.Mod(90-angle, 360)+360, 360) * 60000))
	if a := math.Abs(focus); a >= 0.25 && a <= 0.75 {
		// From the edges, of color when the focus is positive, to the
		// middle.
		toColor2 := focus > 0 != (angle < 0)
		for _, s := range stops {
			d := s.Position
			if !toColor2 {
				d = 1 - d
			}
			s.Position = d / 2
			g.Stops = append(g.Stops, s)
			if d < 1 {
				s.Position = 1 - d/2
				g.Stops = append(g.Stops, s)
			}
		}
	} else {
		place(math.Abs(focus) > 0.5 == (angle < 0))
	}
	model.SettleGradient(g)
	return g
}

// vmlPictureFill returns the fill of the picture of the v:fill se, of the
// color fill: a pattern, by its title or its pixels, of the color fill over
// color2, or a picture, stretched or tiled; neither for another fill.
func (r *reader) vmlPictureFill(se xml.StartElement, fill model.Color) (*model.PatternFill, *model.PictureFill) {
	typ := strings.ToLower(attrNS(se, "type"))
	if typ != "pattern" && typ != "frame" && typ != "tile" {
		return nil, nil
	}
	id, _ := xmlx.Attr(se, opc.NSRelationship, "id")
	pic := dml.Pictures{Zip: r.zr, Rels: r.rels}.Picture(id)
	if typ != "pattern" {
		if pic == nil {
			return nil, nil
		}
		return nil, &model.PictureFill{Picture: pic, Tiled: typ == "tile"}
	}
	title, _ := xmlx.Attr(se, nsO, "title")
	p, ok := model.PatternNamed(strings.TrimSpace(title))
	if bits, tile := msbin.PatternBits(pic); tile && (!ok || p.Bits() != bits) {
		if q, known := model.PatternOf(bits); known {
			p, ok = q, true
		}
	}
	if !ok {
		return nil, nil
	}
	back, set := r.vmlColor(attrNS(se, "color2"))
	if !set {
		back = 0xFFFFFF
	}
	return &model.PatternFill{Pattern: p, Foreground: fill, Background: back}, nil
}

// vmlShadow returns the shadow of the v:shadow se: none when it is off,
// or one cast at its offset, 2 points across and down by default, gray
// unless of a color, without the perspective of some kinds. It is on
// unless it says otherwise, as LibreOffice reads it.
func (r *reader) vmlShadow(se xml.StartElement) model.Shadow {
	if !vmlOn(attrNS(se, "on"), true) {
		return model.Shadow{}
	}
	s := model.Shadow{Kind: model.OuterShadow, Color: 0x808080, ScaleX: 1, ScaleY: 1,
		Transparency: model.Transparency(1 - vmlFraction(attrNS(se, "opacity"), 1))}
	if c, ok := r.vmlColor(attrNS(se, "color")); ok {
		s.Color = c
	}
	offset := [2]int64{2 * model.Point, 2 * model.Point}
	if v := strings.TrimSpace(attrNS(se, "offset")); v != "" {
		for i, part := range strings.SplitN(v, ",", 2) {
			if l, ok := vmlLength(part); ok {
				offset[i] = l
			}
		}
	}
	s.Distance, s.Angle = model.ShadowAt(offset[0], offset[1])
	model.SettleShadow(&s)
	return s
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

// The dashes, joins, ends and extents of arrowheads of a v:stroke.
var (
	vmlDashes = map[string]model.LineDash{
		"shortdash": model.ShortDash, "shortdot": model.ShortDot, "shortdashdot": model.ShortDashDot,
		"shortdashdotdot": model.ShortDashDotDot, "dot": model.Dot, "dash": model.Dash, "longdash": model.LongDash,
		"dashdot": model.DashDot, "longdashdot": model.LongDashDot, "longdashdotdot": model.LongDashDotDot,
	}
	vmlJoins   = map[string]model.LineJoin{"round": model.RoundJoin, "bevel": model.BevelJoin, "miter": model.MiterJoin}
	vmlCaps    = map[string]model.LineCap{"flat": model.FlatCap, "round": model.RoundCap, "square": model.SquareCap}
	vmlExtents = map[string]model.ArrowExtent{"narrow": model.SmallArrow, "short": model.SmallArrow, "wide": model.LargeArrow, "long": model.LargeArrow}
)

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
	sh := &model.Shape{Kind: model.DrawnShape}
	spt := msbin.SptRectangle // its shape type, as the binary formats give them
	switch se.Name.Local {
	case "oval":
		spt = msbin.SptEllipse
	case "roundrect":
		spt = msbin.SptRoundRectangle
	case "line":
		sh.Kind = model.LineShape
	case "rect", "polyline", "arc", "curve": // which vmlGeometry draws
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
	case model.DrawnShape:
		vmlGeometry(sh, se, spt, style, group)
	}
	rotation, flipH, flipV := vmlTurn(style)
	sh.Rotation, sh.FlipH, sh.FlipV = rotation, sh.FlipH != flipH, sh.FlipV != flipV
	sh.Alt = attrNS(se, "alt")
	if sh.Alt == "" {
		sh.Alt, _ = xmlx.Attr(se, nsO, "title")
	}
	// Its fill and outline, which v:fill and v:stroke may change: white
	// and black of three quarters of a point where it says nothing.
	sh.HasFill, sh.Fill = vmlOn(attrNS(se, "filled"), true), 0xFFFFFF
	if c, ok := r.vmlColor(attrNS(se, "fillcolor")); ok {
		sh.Fill = c
	}
	sh.HasLine, sh.Line, sh.LineWidth = vmlOn(attrNS(se, "stroked"), true), 0, model.Point*3/4
	if c, ok := r.vmlColor(attrNS(se, "strokecolor")); ok {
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
	shape := se                    // whose id tells the watermark of the document
	var art string                 // the text of WordArt, of its textpath
	var artStyle map[string]string // the style of its textpath
	err := x.Children(func(se xml.StartElement) error {
		switch {
		case se.Name == v("fill"):
			sh.HasFill = vmlOn(attrNS(se, "on"), sh.HasFill)
			if c, ok := r.vmlColor(attrNS(se, "color")); ok {
				sh.Fill = c
			}
			sh.FillTransparency = model.Transparency(1 - vmlFraction(attrNS(se, "opacity"), 1))
			if sh.Gradient = r.vmlGradient(se, sh.Fill); sh.Gradient != nil {
				sh.Fill = sh.Gradient.Stops[0].Color
				// The stops run from the opacity of color to that of color2.
				end, _ := xmlx.Attr(se, nsO, "opacity2")
				t1, t2 := sh.FillTransparency, model.Transparency(1-vmlFraction(end, 1-sh.FillTransparency))
				for i, st := range sh.Gradient.Stops {
					sh.Gradient.Stops[i].Transparency = t1 + (t2-t1)*st.Position
				}
				sh.FillTransparency = 0
			}
			sh.Pattern, sh.FillPicture = r.vmlPictureFill(se, sh.Fill)
		case se.Name == v("stroke"):
			sh.HasLine = vmlOn(attrNS(se, "on"), sh.HasLine)
			if c, ok := r.vmlColor(attrNS(se, "color")); ok {
				sh.Line = c
			}
			sh.LineTransparency = model.Transparency(1 - vmlFraction(attrNS(se, "opacity"), 1))
			if w, ok := vmlLength(attrNS(se, "weight")); ok {
				sh.LineWidth = max(w, 0)
			}
			sh.HeadEnd, sh.TailEnd = vmlArrowheads[attrNS(se, "startarrow")], vmlArrowheads[attrNS(se, "endarrow")]
			sh.HeadSize = model.ArrowSize{Width: vmlExtents[attrNS(se, "startarrowwidth")], Length: vmlExtents[attrNS(se, "startarrowlength")]}
			sh.TailSize = model.ArrowSize{Width: vmlExtents[attrNS(se, "endarrowwidth")], Length: vmlExtents[attrNS(se, "endarrowlength")]}
			sh.Dash, sh.Join, sh.Cap = vmlDashes[attrNS(se, "dashstyle")], vmlJoins[attrNS(se, "joinstyle")], vmlCaps[attrNS(se, "endcap")]
		case se.Name == v("shadow"):
			sh.Shadow = r.vmlShadow(se)
		case se.Name == v("imagedata"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && r.setPicture(sh, id) {
				picture = true
			}
			sh.Crop = model.Crop{Left: vmlFraction(attrNS(se, "cropleft"), 0), Top: vmlFraction(attrNS(se, "croptop"), 0),
				Right: vmlFraction(attrNS(se, "cropright"), 0), Bottom: vmlFraction(attrNS(se, "cropbottom"), 0)}
			model.SettleCrop(&sh.Crop)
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
			text, ok := watermarkOf(se)
			switch {
			case !ok:
			case strings.HasPrefix(attrNS(shape, "id"), "PowerPlusWaterMarkObject"):
				if r.d.Watermark == "" {
					r.d.Watermark = text
				}
				r.watermarked, watermark = true, true
			default:
				art, artStyle = text, vmlStyle(attrNS(se, "style"))
			}
		}
		return nil
	})
	if err != nil || watermark {
		return nil, err
	}
	if art != "" {
		vmlWordArt(sh, shape, art, artStyle)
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
	}
	if sh.Kind == model.TextBoxShape && !vmlOn(attrNS(se, "stroked"), true) && attrNS(se, "strokecolor") == "" {
		sh.HasLine = false
	}
	model.SettleText(sh)
	r.d.SettleParagraphs(sh, r.index, model.AlignLeft, model.AutoColor(sh.Filling, r.d.Background))
	model.SettleOutline(sh)
	if group == nil {
		vmlPlace(sh, se, style)
	}
	return sh, nil
}

// vmlWordArt makes sh, the VML shape se painted, the WordArt of text it
// draws: a text box of its lines, warped to the preset of its shape type,
// of the adjustments of se, its letters of the font, bold and italic of
// the style of its textpath and of the fill of the shape, in a box of no
// geometry, fill nor outline.
func vmlWordArt(sh *model.Shape, se xml.StartElement, text string, style map[string]string) {
	preset := model.WarpOfShapeType(vmlType(se))
	if preset == "" {
		preset = "textPlain"
	}
	var values []float64
	adj := vmlAdjust(se)
	for i := range model.WarpAdjusts(preset) {
		v, ok := adj[i]
		if !ok {
			break
		}
		values = append(values, float64(v))
	}
	sh.Kind, sh.Geometry, sh.Paragraphs = model.TextBoxShape, model.Geometry{}, nil
	sh.Text.Warp = model.WarpFromOfficeAdjusts(preset, values)
	format := model.RunFormat{Font: strings.Trim(style["font-family"], `"' `)}
	if style["font-weight"] == "bold" {
		format.Bold = model.Some(true)
	}
	if style["font-style"] == "italic" {
		format.Italic = model.Some(true)
	}
	if sh.HasFill {
		format.Color = model.Some(sh.Fill)
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		p := &model.Paragraph{}
		if line != "" {
			p.Runs = []*model.Run{{Text: line, Format: format}}
		}
		sh.Paragraphs = append(sh.Paragraphs, p)
	}
	sh.Filling, sh.HasLine, sh.Line, sh.LineWidth = model.Filling{}, false, 0, 0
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

// vmlGeometry gives sh, the VML shape se of type spt and style, in group,
// its outline: the path of the points of a polyline or a curve, which
// frame it, an arc of an ellipse, the path of a freeform shape, or the
// preset of its type.
func vmlGeometry(sh *model.Shape, se xml.StartElement, spt int, style map[string]string, group *vmlSpace) {
	w, h := float64(sh.Frame.Width), float64(sh.Frame.Height)
	switch se.Name.Local {
	case "polyline", "curve":
		pts := vmlPoints(se, group)
		if len(pts) < 2 || se.Name.Local == "curve" && len(pts) != 4 {
			return
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range pts {
			x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
		}
		at := model.PathPoint{}
		if group == nil && style["position"] == "absolute" {
			at = model.PathPoint{X: float64(sh.Frame.X), Y: float64(sh.Frame.Y)} // points from the place of the shape
		}
		r := func(v float64) int64 { return int64(math.Round(v)) }
		sh.Frame = model.Rect{X: r(at.X + x0), Y: r(at.Y + y0), Width: r(x1 - x0), Height: r(y1 - y0)}
		for i := range pts {
			pts[i].X, pts[i].Y = pts[i].X-x0, pts[i].Y-y0
		}
		var sp model.SubPath
		if se.Name.Local == "curve" {
			sp.Commands = []model.PathCommand{{Op: model.MoveTo, Pts: [3]model.PathPoint{pts[0]}}, {Op: model.CubicTo, Pts: [3]model.PathPoint{pts[1], pts[2], pts[3]}}}
		} else {
			sp = geom.Polygon(pts, len(pts) > 2 && pts[0] == pts[len(pts)-1])
		}
		if sp.Commands[len(sp.Commands)-1].Op != model.ClosePath {
			sp.Fill = model.NoPathFill // an open line fills nothing
		}
		sh.Geometry = model.Geometry{Path: &model.Path{Width: max(x1-x0, 1), Height: max(y1-y0, 1), SubPaths: []model.SubPath{sp}}}
	case "arc":
		// The angles of VML run clockwise from the top, those of the
		// preset from the right, in 60,000ths of a degree.
		angle := func(local string, def float64) int64 {
			v := def
			if s := strings.TrimSpace(attrNS(se, local)); s != "" {
				v = vmlNumber(strings.TrimSuffix(s, "fd"))
				if strings.HasSuffix(s, "fd") {
					v /= 65536
				}
			}
			return int64(math.Round(math.Mod(math.Mod(v-90, 360)+360, 360) * 60000))
		}
		sh.Geometry = model.Geometry{Preset: "arc"}
		if a1, a2 := angle("startangle", 0), angle("endangle", 90); a1 != 16200000 || a2 != 0 {
			sh.Geometry.Adjust = map[string]int64{"adj1": a1, "adj2": a2}
		}
	default:
		var ok bool
		if spt != vmlFreeform {
			sh.Geometry, ok = geom.MSOGeometry(spt, vmlAdjust(se), w, h)
		}
		if p, drawn := vmlPath(se, w, h); !ok && drawn {
			sh.Geometry = model.Geometry{Path: p}
		}
	}
}

// vmlFreeform is the type of the freeform shapes of VML, which their path
// draws.
const vmlFreeform = 100

// vmlPoints returns the points of the v:polyline or v:curve se: in the
// coordinates of group placed on its frame, or else in EMU.
func vmlPoints(se xml.StartElement, group *vmlSpace) []model.PathPoint {
	var vals []string
	if se.Name.Local == "polyline" {
		vals = strings.FieldsFunc(attrNS(se, "points"), func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
		})
	} else {
		for _, a := range []struct{ local, def string }{{"from", "0,0"}, {"control1", "10,10"}, {"control2", "20,0"}, {"to", "30,10"}} {
			v := cmp.Or(attrNS(se, a.local), a.def)
			x, y, _ := strings.Cut(v, ",")
			vals = append(vals, x, y)
		}
	}
	var pts []model.PathPoint
	for i := 0; i+1 < len(vals) && len(pts) < geom.MaxCommands; i += 2 {
		var p model.PathPoint
		if group != nil {
			f := group.place(vmlNumber(vals[i]), vmlNumber(vals[i+1]), 0, 0)
			p = model.PathPoint{X: float64(f.X), Y: float64(f.Y)}
		} else {
			x, okx := vmlLength(vals[i])
			y, oky := vmlLength(vals[i+1])
			if !okx || !oky {
				return nil
			}
			p = model.PathPoint{X: float64(x), Y: float64(y)}
		}
		pts = append(pts, p)
	}
	return pts
}

// vmlCommands are the commands of VML paths, with the commands of ODF
// enhanced paths they are and the number of values each takes; relative
// ones are made absolute.
var vmlCommands = map[string]struct {
	odf  string
	args int
}{
	"m": {"M", 2}, "l": {"L", 2}, "c": {"C", 6}, "x": {"Z", 0}, "e": {"N", 0}, "t": {"M", 2}, "r": {"L", 2},
	"v": {"C", 6}, "nf": {"F", 0}, "ns": {"S", 0}, "ae": {"T", 6}, "al": {"U", 6}, "at": {"A", 8}, "ar": {"B", 8},
	"wa": {"W", 8}, "wr": {"V", 8}, "qx": {"X", 2}, "qy": {"Y", 2}, "qb": {"Q", 4},
}

// vmlPath returns the path of the VML shape se, of its path in the space
// of its coordorigin and coordsize, on a frame of w × h; false for a shape
// of no path, or a path that takes the formulas of the shape.
func vmlPath(se xml.StartElement, w, h float64) (*model.Path, bool) {
	path := attrNS(se, "path")
	if path == "" || strings.Contains(path, "@") {
		return nil, false
	}
	ox, oy, ok := vmlPair(attrNS(se, "coordorigin"), func(s string) (float64, bool) { return vmlNumber(s), true })
	if !ok {
		ox, oy = 0, 0
	}
	cw, ch, ok := vmlPair(attrNS(se, "coordsize"), func(s string) (float64, bool) { return vmlNumber(s), true })
	if !ok || cw <= 0 || ch <= 0 {
		cw, ch = 1000, 1000
	}
	var b strings.Builder
	var cx, cy float64 // the current point
	for i := 0; i < len(path) && b.Len() < 1<<20; {
		c := path[i]
		if c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c < 'a' || c > 'z' {
			return nil, false
		}
		name := string(c)
		if i+1 < len(path) {
			if _, two := vmlCommands[path[i:i+2]]; two {
				name = path[i : i+2]
			}
		}
		i += len(name)
		cmd, ok := vmlCommands[name]
		if !ok {
			return nil, false
		}
		// The values of the command run to the next command; commas
		// separate them, and an empty one is 0.
		j := i
		for j < len(path) && (path[j] < 'a' || path[j] > 'z') {
			j++
		}
		nums, ok := vmlValues(path[i:j])
		if !ok {
			return nil, false
		}
		i = j
		if cmd.args == 0 {
			b.WriteString(cmd.odf + " ")
			continue
		}
		relative := name == "t" || name == "r" || name == "v"
		for k := 0; k+cmd.args <= len(nums); k += cmd.args {
			seg := nums[k : k+cmd.args]
			b.WriteString(cmd.odf)
			for m := 0; m < len(seg); m += 2 {
				if relative { // the points of a relative segment are from the point it starts at
					seg[m], seg[m+1] = seg[m]+cx, seg[m+1]+cy
				}
				b.WriteString(" " + strconv.FormatFloat(seg[m], 'f', -1, 64) + " " + strconv.FormatFloat(seg[m+1], 'f', -1, 64))
			}
			b.WriteByte(' ')
			// Where the segment ends: its last point, or for an arc the
			// point of its ellipse on the ray to its last point.
			n := len(seg)
			x, y := seg[n-2], seg[n-1]
			if cmd.args == 8 {
				l, t, r, bt := seg[0], seg[1], seg[2], seg[3]
				ecx, ecy, rx, ry := (l+r)/2, (t+bt)/2, math.Abs(r-l)/2, math.Abs(bt-t)/2
				if d := math.Hypot((x-ecx)/max(rx, 1e-9), (y-ecy)/max(ry, 1e-9)); d > 0 {
					x, y = ecx+(x-ecx)/d, ecy+(y-ecy)/d
				}
			}
			cx, cy = x, y
		}
	}
	e := geom.Enhanced{ViewBox: [4]float64{ox, oy, cw, ch}, Path: b.String(), LogWidth: w, LogHeight: h}
	p, err := e.Eval()
	if err != nil || len(p.SubPaths) == 0 {
		return nil, false
	}
	return &p, true
}

// vmlValues returns the values of a command of a VML path: numbers that
// commas or spaces separate, an empty one between commas being 0.
func vmlValues(s string) ([]float64, bool) {
	var out []float64
	parts := strings.Split(s, ",")
	for n, part := range parts {
		f := strings.Fields(part)
		if len(f) == 0 && len(parts) > 1 && (n < len(parts)-1 || strings.TrimSpace(part) == "") {
			out = append(out, 0)
			continue
		}
		for _, v := range f {
			x, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, false
			}
			out = append(out, x)
		}
	}
	return out, true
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
	rotation, flipH, flipV := vmlTurn(style)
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
	model.TurnShapes(g, rotation, flipH, flipV)
	return g, nil
}

// vmlTurn returns the rotation and the flips of the style of a shape or a group, which VML
// mirrors once turned.
func vmlTurn(style map[string]string) (rotation int32, flipH, flipV bool) {
	flipH, flipV = strings.Contains(style["flip"], "x"), strings.Contains(style["flip"], "y")
	r := math.Mod(vmlNumber(style["rotation"]), 360)
	return model.MirroredTurn(model.Turn(int32(math.Round(r*60000)), 0), flipH, flipV), flipH, flipV
}
