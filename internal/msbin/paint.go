package msbin

import (
	"math"

	"github.com/b0r1ssh/kells/internal/model"
)

// The properties of the look of shapes read ([MS-ODRAW] 2.3).
const (
	PropRotation           = 0x0004 // the rotation, in degrees clockwise, a 16.16 fixed point number
	PropFillType           = 0x0180
	PropFillColor          = 0x0181
	PropFillBlip           = 0x0186 // the picture of a fill, from 1 in the pictures of the drawing group
	PropFillBools          = 0x01BF // the booleans of the fill, Filled among them
	PropFillOpacity        = 0x0182 // a 16.16 fixed point proportion, opaque at 1
	PropFillBackOpacity    = 0x0184
	PropLineColor          = 0x01C0
	PropLineOpacity        = 0x01C1
	PropLineWidth          = 0x01CB // in EMU
	PropLineDashing        = 0x01CE // the dashes, MSOLINEDASHING, in the order of the model
	PropLineStartArrowhead = 0x01D0
	PropLineEndArrowhead   = 0x01D1
	PropLineStartArrowSize = 0x01D2 // its width, then its length at 0x01D3
	PropLineEndArrowSize   = 0x01D4 // its width, then its length at 0x01D5
	PropLineJoinStyle      = 0x01D6
	PropLineEndCapStyle    = 0x01D7
	PropLineBools          = 0x01FF // the booleans of the line, Lined among them
	PropShadowColor        = 0x0201
	PropShadowOpacity      = 0x0204
	PropShadowOffsetX      = 0x0205 // in EMU, and down at 0x0206
	PropShadowBools        = 0x023F // the booleans of the shadow, Shadowed among them
)

// The joins of PropLineJoinStyle, the ends of PropLineEndCapStyle and the
// extents of the arrowheads, narrow or short, medium, wide or long, in the
// model.
var (
	joins   = [...]model.LineJoin{model.BevelJoin, model.MiterJoin, model.RoundJoin}
	caps    = [...]model.LineCap{model.RoundCap, model.SquareCap, model.FlatCap}
	extents = [...]model.ArrowExtent{model.SmallArrow, model.MediumArrow, model.LargeArrow}
)

// The booleans of PropFillBools and PropLineBools.
const (
	Filled   = 1 << 4 // fFilled: the shape is filled
	Lined    = 1 << 3 // fLine: the shape has an outline
	Shadowed = 1 << 1 // fShadow: the shape casts a shadow
)

// The types of fills: shaded ones, from fillShade to fillShadeTitle, and
// the one that shows what is behind the shape.
const (
	fillShade      = 4
	fillShadeTitle = 8
	fillBackground = 9
)

// The defaults of the properties of the look of shapes.
const (
	defaultFill      = 0xFFFFFF
	defaultLine      = 0x000000
	defaultLineWidth = 9525 // ¾ point
	defaultShadow    = 0x808080
	defaultOffset    = 25400 // 2 points, across and down
	// maxLineWidth bounds the width of an outline read: 1 m.
	maxLineWidth = 36_000_000
)

// arrowheads are the arrowheads of PropLineStartArrowhead and
// PropLineEndArrowhead, by their value (MSOLINEEND): the chevrons are open
// arrowheads.
var arrowheads = []model.Arrowhead{model.NoArrowhead, model.TriangleArrowhead, model.StealthArrowhead,
	model.DiamondArrowhead, model.OvalArrowhead, model.OpenArrowhead, model.OpenArrowhead, model.OpenArrowhead}

// Paint gives sh the fill, the outline, the arrowheads and the shadow of
// the shape of props, its colors of the scheme picked from scheme, the
// pictures of its fills, by their index from 1, from blip, nil for none:
// filled and lined tell whether the shape has a fill and an outline when
// props does not say, as their defaults differ between kinds of shapes.
// The shadow is cast at its offset, as LibreOffice casts it, without the
// perspective of some kinds of shadows; the 3D look of a drawn shape is
// that of its extrusion.
func Paint(sh *model.Shape, props map[uint16]Prop, scheme []model.Color, blip func(int) *model.Picture, filled, lined bool) {
	val := func(id uint16, def uint32) uint32 {
		if p, ok := props[id]; ok && p.Complex == nil {
			return p.Value
		}
		return def
	}
	if v, set := props[PropFillBools].Bool(Filled); set {
		filled = v
	}
	opacity := func(id uint16) float64 { return model.Transparency(1 - float64(int32(val(id, 0x10000)))/65536) }
	if typ := val(PropFillType, 0); filled && typ != fillBackground {
		sh.HasFill, sh.Fill = true, Color(val(PropFillColor, defaultFill), props, scheme)
		sh.FillTransparency = opacity(PropFillOpacity)
		switch {
		case typ >= fillShade && typ <= fillShadeTitle:
			sh.Gradient = shade(typ, val, props, scheme, sh.Fill, sh.FillTransparency, opacity(PropFillBackOpacity))
			if sh.Gradient.Kind == model.LinearGradient {
				sh.Gradient = sh.Gradient.Unturned(sh) // it runs on the page
			}
			sh.Fill, sh.FillTransparency = sh.Gradient.Stops[0].Color, 0
		case typ >= fillPattern && typ <= fillPicture:
			sh.Pattern, sh.FillPicture = fillOf(typ, val, props, scheme, sh.Fill, blip)
		}
	}
	if v, set := props[PropLineBools].Bool(Lined); set {
		lined = v
	}
	if lined {
		sh.HasLine, sh.Line = true, Color(val(PropLineColor, defaultLine), props, scheme)
		sh.LineTransparency = opacity(PropLineOpacity)
		sh.LineWidth = int64(min(val(PropLineWidth, defaultLineWidth), maxLineWidth))
		if sh.LineWidth == 0 {
			sh.LineWidth = model.Pixel // the outline Office draws when it gives no width
		}
	}
	arrowhead := func(id uint16) model.Arrowhead {
		if v := val(id, 0); v < uint32(len(arrowheads)) {
			return arrowheads[v]
		}
		return model.NoArrowhead
	}
	sh.HeadEnd, sh.TailEnd = arrowhead(PropLineStartArrowhead), arrowhead(PropLineEndArrowhead)
	if v := val(PropLineDashing, 0); v <= uint32(model.LongDashDotDot) {
		sh.Dash = model.LineDash(v)
	}
	if p, ok := props[PropLineJoinStyle]; ok && p.Value < uint32(len(joins)) {
		sh.Join = joins[p.Value]
	}
	if p, ok := props[PropLineEndCapStyle]; ok && p.Value < uint32(len(caps)) {
		sh.Cap = caps[p.Value]
	}
	extent := func(id uint16) model.ArrowExtent {
		if v := val(id, 1); v < uint32(len(extents)) {
			return extents[v]
		}
		return model.MediumArrow
	}
	sh.HeadSize = model.ArrowSize{Width: extent(PropLineStartArrowSize), Length: extent(PropLineStartArrowSize + 1)}
	sh.TailSize = model.ArrowSize{Width: extent(PropLineEndArrowSize), Length: extent(PropLineEndArrowSize + 1)}
	model.SettleOutline(sh)
	readThreeD(sh, props, scheme)
	if on, _ := props[PropShadowBools].Bool(Shadowed); on && sh.Kind != model.GroupShape && sh.Kind != model.TableShape {
		s := model.Shadow{Kind: model.OuterShadow, Color: Color(val(PropShadowColor, defaultShadow), props, scheme),
			Transparency: opacity(PropShadowOpacity), ScaleX: 1, ScaleY: 1}
		s.Distance, s.Angle = model.ShadowAt(int64(int32(val(PropShadowOffsetX, defaultOffset))), int64(int32(val(PropShadowOffsetX+1, defaultOffset))))
		model.SettleShadow(&s)
		sh.Shadow = s
	}
}

// maxColorDepth bounds the colors that refer to other colors of a shape.
const maxColorDepth = 4

// Color returns the color of the OfficeArtCOLORREF v of the shape of props
// ([MS-ODRAW] 2.2.2): an RGB value, an index in scheme, the color scheme
// of the slide, or another color of the shape, changed, as Office makes
// the second color of a gradient of one color.
func Color(v uint32, props map[uint16]Prop, scheme []model.Color) model.Color {
	return color(v, props, scheme, 0)
}

func color(v uint32, props map[uint16]Prop, scheme []model.Color, depth int) model.Color {
	switch flags := byte(v >> 24); {
	case flags&0x19 == 0:
		return rgb(byte(v), byte(v>>8), byte(v>>16))
	case flags&0x08 != 0 || flags&0x10 == 0: // fSchemeIndex, or fPaletteIndex
		if i := int(v & 0xFF); i < len(scheme) {
			return scheme[i]
		}
		return 0
	}
	return sysColor(v, props, scheme, depth)
}

func rgb(r, g, b byte) model.Color { return model.Color(r)<<16 | model.Color(g)<<8 | model.Color(b) }

// sysColor returns the color v with fSysIndex: a color of the shape, or of
// the system, then changed by a function of a parameter.
func sysColor(v uint32, props map[uint16]Prop, scheme []model.Color, depth int) model.Color {
	ref := func(id uint16, def uint32) model.Color {
		if depth >= maxColorDepth {
			return 0
		}
		if p, ok := props[id]; ok && p.Complex == nil {
			def = p.Value
		}
		return color(def, props, scheme, depth+1)
	}
	set := func(id uint16, bit uint32) bool {
		on, set := props[id].Bool(bit)
		return on || !set
	}
	var c model.Color
	switch v & 0xFF {
	case 0xF0: // the fill color
		c = ref(PropFillColor, defaultFill)
	case 0xF1: // the line color, or the fill color of a shape without line
		if set(PropLineBools, Lined) {
			c = ref(PropLineColor, defaultLine)
		} else {
			c = ref(PropFillColor, defaultFill)
		}
	case 0xF2:
		c = ref(PropLineColor, defaultLine)
	case 0xF7: // the fill color, or the line color of an unfilled shape
		if set(PropFillBools, Filled) {
			c = ref(PropFillColor, defaultFill)
		} else {
			c = ref(PropLineColor, defaultLine)
		}
	case 0x05, 0x14: // window and button highlight colors
		c = 0xFFFFFF
	case 0x0F, 0x16: // button face, 3D light
		c = 0xC0C0C0
	}
	if v&0xFF00 != 0 {
		c = c.RGB() // changed, it is linked to no color of the theme
	}
	p := int((v >> 16) & 0xFF)
	ch := func(f func(x int) int) {
		r, g, b := int(c>>16), int(c>>8&0xFF), int(c&0xFF)
		clamp := func(x int) byte { return byte(min(max(f(x), 0), 255)) }
		c = rgb(clamp(r), clamp(g), clamp(b))
	}
	switch (v >> 8) & 0x0F {
	case 1: // darken
		ch(func(x int) int { return x * p >> 8 })
	case 2: // lighten
		ch(func(x int) int { return ((255-p)*255 + x*p) >> 8 })
	case 3: // add gray
		ch(func(x int) int { return x + p })
	case 4: // subtract gray
		ch(func(x int) int { return x - p })
	case 5: // subtract from gray
		ch(func(x int) int { return p - x })
	case 6: // black or white
		ch(func(x int) int {
			if x < p {
				return 0
			}
			return 255
		})
	}
	if v&0x8000 != 0 { // gray
		y := byte((int(c>>16)*77 + int(c>>8&0xFF)*151 + int(c&0xFF)*28) >> 8)
		c = rgb(y, y, y)
	}
	if v&0x4000 != 0 { // invert
		c ^= 0xFFFFFF
	}
	return c
}

// QuarterTurns returns the quarter turns, from 0 to 3 clockwise, the
// rotation of the shape of props is nearest.
func QuarterTurns(props map[uint16]Prop) int {
	p, ok := props[PropRotation]
	if !ok || p.Complex != nil {
		return 0
	}
	deg := math.Mod(float64(int32(p.Value))/65536, 360)
	if deg < 0 {
		deg += 360
	}
	return int(math.Floor((deg+45)/90)) % 4
}

// Unturned returns the frame of the shape of props whose anchor is r. The
// anchor of a shape turned nearer an odd number of quarter turns than not
// is the box of the shape turned: its frame is that box turned back about
// its center.
func Unturned(r model.Rect, props map[uint16]Prop) model.Rect {
	if QuarterTurns(props)%2 == 0 {
		return r
	}
	cx, cy := r.X+r.Width/2, r.Y+r.Height/2
	return model.Rect{X: cx - r.Height/2, Y: cy - r.Width/2, Width: r.Height, Height: r.Width}
}
