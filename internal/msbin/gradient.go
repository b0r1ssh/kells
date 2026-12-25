package msbin

import (
	"math"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The properties of shaded fills.
const (
	PropFillBackColor   = 0x0183
	PropFillAngle       = 0x018B // turns the shade, in degrees counterclockwise, a 16.16 fixed point number
	PropFillFocus       = 0x018C // where the colors meet, in percents: 50 runs to the middle and back
	PropFillToLeft      = 0x018D // the focus of a shade from the middle, from the left, a 16.16 fixed point proportion
	PropFillToTop       = 0x018E
	PropFillToRight     = 0x018F
	PropFillToBottom    = 0x0190
	PropFillShadeColors = 0x0197 // the colors of a shade of more than two, by position
)

// The types of fills shaded from a corner or the middle, and along the
// outline of the shape; the others run along a line.
const (
	fillShadeCenter = 5
	fillShadeShape  = 6
)

// shade returns the gradient of a shaded fill of type typ, its fill color
// fill, the fill and back colors of the transparencies t1 and t2, as
// LibreOffice reads it: its colors run from the back
// color to the fill color, which the focus swaps, or from the middle to the
// edges; the angle turns it counterclockwise from top to bottom, on the
// page, where the gradient of the model turns with its shape.
func shade(typ uint32, val func(uint16, uint32) uint32, props map[uint16]Prop, scheme []model.Color, fill model.Color, t1, t2 float64) *model.Gradient {
	fix := func(id uint16) float64 { return float64(int32(val(id, 0))) / 65536 }
	c1, c2 := fill, Color(val(PropFillBackColor, 0xFFFFFF), props, scheme)
	fillT, backT := t1, t2
	angle := fix(PropFillAngle)
	swap := angle >= 0
	focus := int32(val(PropFillFocus, 0))
	switch {
	case focus == 0:
		swap = !swap
	case focus < 0:
		focus = -max(focus, -100)
		swap = !swap
	}
	axial := focus > 40 && focus < 60
	if axial {
		swap = !swap
	}
	g := &model.Gradient{}
	switch typ {
	case fillShadeShape:
		g.Kind, g.FocusX, g.FocusY = model.PathGradient, 0.5, 0.5
		swap = !swap
	case fillShadeCenter:
		g.Kind = model.RectangularGradient
		g.FocusX, g.FocusY = (fix(PropFillToLeft)+fix(PropFillToRight))/2, (fix(PropFillToTop)+fix(PropFillToBottom))/2
		swap = !swap
	}
	if swap {
		c1, c2, t1, t2 = c2, c1, t2, t1
	}
	turn := model.Turn(model.FullTurn/4, -int32(math.Round(math.Mod(angle+fix(PropRotation), 360)*60000)))
	switch {
	case g.Kind != model.LinearGradient:
		g.Stops = shadeColors(props, scheme, !swap, fillT, backT,
			[]model.GradientStop{{Position: 0, Color: c1, Transparency: t1}, {Position: 1, Color: c2, Transparency: t2}})
	case axial:
		g.Angle = turn
		g.Stops = []model.GradientStop{{Position: 0, Color: c1, Transparency: t1}, {Position: 0.5, Color: c2, Transparency: t2},
			{Position: 1, Color: c1, Transparency: t1}}
	default:
		g.Angle = turn
		g.Stops = shadeColors(props, scheme, swap, fillT, backT,
			[]model.GradientStop{{Position: 0, Color: c2, Transparency: t2}, {Position: 1, Color: c1, Transparency: t1}})
	}
	model.SettleGradient(g)
	return g
}

// shadeColors returns the stops of a shade of more colors than two: they
// run from the fill color, at 0, to the back color, at 1, at the positions
// of the gradient when fillFirst, from its end otherwise, their
// transparencies from fillT to backT. Without such colors, it returns
// stops.
func shadeColors(props map[uint16]Prop, scheme []model.Color, fillFirst bool, fillT, backT float64, stops []model.GradientStop) []model.GradientStop {
	elems := msoArray(props[PropFillShadeColors].Complex)
	if len(elems) < 2 || len(elems[0]) < 8 {
		return stops
	}
	out := make([]model.GradientStop, 0, min(len(elems), model.MaxGradientStops))
	for _, e := range elems[:min(len(elems), model.MaxGradientStops)] {
		p := min(max(float64(int32(binx.U32(e, 4)))/65536, 0), 1)
		at := p
		if !fillFirst {
			at = 1 - p
		}
		out = append(out, model.GradientStop{Position: at, Color: Color(binx.U32(e, 0), props, scheme), Transparency: fillT + (backT-fillT)*p})
	}
	return out
}
