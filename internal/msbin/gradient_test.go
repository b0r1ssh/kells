package msbin

import (
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestShade(t *testing.T) {
	t.Parallel()

	const red, blue = 0x0000FF, 0xFF0000 // as OfficeArt writes them, blue first
	stop := func(at float64, c model.Color) model.GradientStop { return model.GradientStop{Position: at, Color: c} }
	colors := func(elems ...[2]uint32) Prop {
		b := make([][]byte, 0, len(elems))
		for _, e := range elems {
			b = append(b, le.AppendUint32(le.AppendUint32(nil, e[0]), e[1]))
		}
		return Prop{Complex: msoArrayOf(8, b...)}
	}
	for _, tt := range []struct {
		name  string
		flags uint32
		props map[uint16]Prop
		want  model.Gradient
	}{
		{"linear, from the back color", 0, simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue),
			model.Gradient{Angle: model.FullTurn / 4, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"turned back, its focus at the end", 0, simple(PropFillType, 4, PropFillColor, red, PropFillBackColor, blue,
			PropFillAngle, uint32(0xFFD30000), PropFillFocus, 100),
			model.Gradient{Angle: 135 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"turned, its focus at the end", 0, simple(PropFillType, 4, PropFillColor, red, PropFillBackColor, blue,
			PropFillAngle, 45<<16, PropFillFocus, 100),
			model.Gradient{Angle: 45 * 60000, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(1, 0x0000FF)}}},
		{"axial", 0, simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue, PropFillFocus, 50),
			model.Gradient{Angle: model.FullTurn / 4, Stops: []model.GradientStop{stop(0, 0xFF0000), stop(0.5, 0x0000FF), stop(1, 0xFF0000)}}},
		{"on a shape turned", 0, simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue, PropRotation, 30<<16),
			model.Gradient{Angle: 60 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"on a shape turned, then mirrored down", FSPFlipV, simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue, PropRotation, 30<<16),
			model.Gradient{Angle: 240 * 60000, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"from the middle", 0, simple(PropFillType, 5, PropFillColor, red, PropFillBackColor, blue,
			PropFillToLeft, 0x8000, PropFillToTop, 0x8000, PropFillToRight, 0x8000, PropFillToBottom, 0x8000),
			model.Gradient{Kind: model.RectangularGradient, FocusX: 0.5, FocusY: 0.5, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
		{"along the outline", 0, simple(PropFillType, 6, PropFillColor, red, PropFillBackColor, blue),
			model.Gradient{Kind: model.PathGradient, FocusX: 0.5, FocusY: 0.5, Stops: []model.GradientStop{stop(0, 0x0000FF), stop(1, 0xFF0000)}}},
	} {
		var sh model.Shape
		sh.Rotation, sh.FlipH, sh.FlipV = Turns(tt.props, tt.flags)
		Paint(&sh, tt.props, scheme, nil, true, false)
		if sh.Gradient == nil || !reflect.DeepEqual(*sh.Gradient, tt.want) || sh.Fill != tt.want.Stops[0].Color {
			t.Errorf("%s: %+v, fill %06X, want %+v", tt.name, sh.Gradient, sh.Fill, tt.want)
		}
	}
	// The stops take the transparencies of the fill and back colors.
	var transparent model.Shape
	Paint(&transparent, simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue, PropFillOpacity, 0x8000, PropFillBackOpacity, 0),
		scheme, nil, true, false)
	if g := transparent.Gradient; g == nil || g.Stops[0].Transparency != 1 || g.Stops[1].Transparency != 0.5 || transparent.FillTransparency != 0 {
		t.Errorf("transparent shade %+v", transparent.Gradient)
	}
	// Shade colors run from the fill color to the back color, here from the
	// end of a linear gradient.
	props := simple(PropFillType, 7, PropFillColor, red, PropFillBackColor, blue)
	props[PropFillShadeColors] = colors([2]uint32{red, 0}, [2]uint32{0x00FF00, 0x4000}, [2]uint32{blue, 0x10000})
	var sh model.Shape
	Paint(&sh, props, scheme, nil, true, false)
	want := []model.GradientStop{stop(0, 0x0000FF), stop(0.75, 0x00FF00), stop(1, 0xFF0000)}
	if sh.Gradient == nil || !reflect.DeepEqual(sh.Gradient.Stops, want) {
		t.Errorf("shade colors %+v, want %+v", sh.Gradient, want)
	}
	// A solid fill, and a shade of a shape not filled, have no gradient.
	for _, props := range []map[uint16]Prop{simple(PropFillColor, red), simple(PropFillType, 7, PropFillBools, Filled<<16)} {
		var sh model.Shape
		Paint(&sh, props, scheme, nil, true, false)
		if sh.Gradient != nil {
			t.Errorf("%v: a gradient", props)
		}
	}
}
