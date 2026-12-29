package msbin

import (
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// scheme is a color scheme of eight colors, those of the tests.
var scheme = []model.Color{0xFFFFFF, 0x000000, 0x808080, 0x000000, 0x00FF00, 0x112233, 0x0000FF, 0xFF00FF}

// simple returns the simple properties of the pairs of an id and a value.
func simple(pairs ...uint32) map[uint16]Prop {
	out := map[uint16]Prop{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[uint16(pairs[i])] = Prop{Value: pairs[i+1]}
	}
	return out
}

func TestColor(t *testing.T) {
	t.Parallel()

	props := simple(PropFillColor, 0x08000004, PropLineColor, 0x00336699, PropLineBools, Lined<<16)
	for _, tt := range []struct {
		v    uint32
		want model.Color
	}{
		{0x00563412, 0x123456},        // red, green and blue
		{0x08000006, 0x0000FF},        // the scheme
		{0x01000005, 0x112233},        // the palette, as the scheme
		{0x08000009, 0},               // out of the scheme
		{0x100000F0, 0x00FF00},        // the fill color, of the scheme
		{0x100000F1, 0x00FF00},        // the line color of a shape without line: its fill color
		{0x100000F2, 0x996633},        // the line color
		{0x100000F7, 0x00FF00},        // the fill color of a shape filled by default
		{0x10000005, 0xFFFFFF},        // the highlight of the system
		{0x10000016, 0xC0C0C0},        // its 3D light
		{0x108001F2, 0x4C3319},        // darkened by half
		{0x108002F2, 0xCBB198},        // lightened by half
		{0x108003F2, 0xFFE6B3},        // gray added
		{0x108004F2, 0x190000},        // gray subtracted
		{0x108005F2, 0x001A4D},        // subtracted from gray
		{0x108006F2, 0xFF0000},        // black or white
		{0x10008000 | 0xF2, 0x6F6F6F}, // gray
		{0x10004000 | 0xF2, 0x6699CC}, // inverted
		{0x100000F3, 0},               // a color kells does not know
	} {
		if got := Color(tt.v, props, scheme); got != tt.want {
			t.Errorf("Color(%#x) = %06X, want %06X", tt.v, uint32(got), uint32(tt.want))
		}
	}
	// Changed, a color of the theme is linked to it no more.
	accent := (*model.Theme)(nil).At(model.Accent1)
	for v, want := range map[uint32]model.Color{0x100000F0: accent, 0x108001F0: 0x223962, 0x100080F0: 0x6D6D6D, 0x100040F0: 0xBB8D3B} {
		if got := Color(v, props, []model.Color{4: accent}); got != want {
			t.Errorf("Color(%#x) of the theme = %x, want %x", v, got, want)
		}
	}
	// A color that refers to itself ends.
	loop := simple(PropFillColor, 0x100000F0)
	if got := Color(0x100000F0, loop, scheme); got != 0 {
		t.Errorf("color of a loop %06X", uint32(got))
	}
	// The line color of a shape lined by default; the fill color of a
	// shape unfilled.
	if got := Color(0x100000F1, simple(PropLineColor, 0x00FF0000), nil); got != 0x0000FF {
		t.Errorf("line color %06X", uint32(got))
	}
	if got := Color(0x100000F7, simple(PropFillBools, Filled<<16, PropLineColor, 0x000000FF), nil); got != 0xFF0000 {
		t.Errorf("line color of an unfilled shape %06X", uint32(got))
	}
}

func TestPaint(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name          string
		props         map[uint16]Prop
		filled, lined bool
		want          model.Shape // of a line where it has arrowheads
	}{
		{"defaults of a drawn shape", nil, true, true,
			model.Shape{Filling: model.Filling{HasFill: true, Fill: 0xFFFFFF}, HasLine: true, Line: 0, LineWidth: 9525}},
		{"defaults of a text box", nil, false, false, model.Shape{}},
		{"set", simple(PropFillBools, Filled|Filled<<16, PropFillColor, 0x000000FF, PropLineBools, Lined|Lined<<16,
			PropLineColor, 0x08000006, PropLineWidth, 25400, PropLineStartArrowhead, 2, PropLineEndArrowhead, 7), false, false,
			model.Shape{Kind: model.LineShape, Filling: model.Filling{HasFill: true, Fill: 0xFF0000}, HasLine: true, Line: 0x0000FF, LineWidth: 25400,
				HeadEnd: model.StealthArrowhead, TailEnd: model.OpenArrowhead}},
		{"arrowheads of a shape but a line", simple(PropLineStartArrowhead, 2), false, true,
			model.Shape{Kind: model.DrawnShape, HasLine: true, LineWidth: 9525}},
		{"unset", simple(PropFillBools, Filled<<16, PropLineBools, Lined<<16), true, true, model.Shape{}},
		{"background", simple(PropFillType, fillBackground), true, false, model.Shape{}},
		{"outline of no width, unknown arrowhead", simple(PropLineWidth, 0, PropLineEndArrowhead, 99), false, true,
			model.Shape{HasLine: true, LineWidth: model.Pixel}},
		{"outline too wide", simple(PropLineWidth, 1<<31), false, true, model.Shape{HasLine: true, LineWidth: maxLineWidth}},
		{"dashes, joins, ends and arrowheads", simple(PropLineDashing, 8, PropLineJoinStyle, 0, PropLineEndCapStyle, 1,
			PropLineStartArrowhead, 1, PropLineEndArrowhead, 1, PropLineStartArrowSize, 2, PropLineStartArrowSize+1, 0, PropLineEndArrowSize, 0), false, true,
			model.Shape{Kind: model.LineShape, HasLine: true, LineWidth: 9525, Dash: model.DashDot, Join: model.BevelJoin, Cap: model.SquareCap,
				HeadEnd: model.TriangleArrowhead, TailEnd: model.TriangleArrowhead,
				HeadSize: model.ArrowSize{Width: model.LargeArrow, Length: model.SmallArrow}, TailSize: model.ArrowSize{Width: model.SmallArrow}}},
		{"sizes of no arrowheads, outline of no line", simple(PropLineDashing, 8, PropLineStartArrowSize, 2), false, false, model.Shape{}},
		{"transparent", simple(PropFillOpacity, 0x4000, PropLineOpacity, 0x8000), true, true,
			model.Shape{Filling: model.Filling{HasFill: true, Fill: 0xFFFFFF, FillTransparency: 0.75}, HasLine: true, LineWidth: 9525, LineTransparency: 0.5}},
		{"dashes and joins kells does not know", simple(PropLineDashing, 99, PropLineJoinStyle, 9, PropLineEndCapStyle, 9, PropLineEndArrowSize, 9),
			false, true, model.Shape{HasLine: true, LineWidth: 9525}},
	} {
		sh := model.Shape{Kind: tt.want.Kind}
		Paint(&sh, tt.props, scheme, nil, tt.filled, tt.lined)
		if !reflect.DeepEqual(sh, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, sh, tt.want)
		}
	}
}

func TestTurns(t *testing.T) {
	t.Parallel()

	minus := int32(-90)
	minus90 := uint32(minus << 16)
	r := model.Rect{X: 100, Y: 200, Width: 40, Height: 20}
	for _, tt := range []struct {
		props map[uint16]Prop
		turns int
		want  model.Rect
	}{
		{nil, 0, r},
		{simple(PropRotation, 30<<16), 0, r},
		{simple(PropRotation, 90<<16), 1, model.Rect{X: 110, Y: 190, Width: 20, Height: 40}},
		{simple(PropRotation, 180<<16), 2, r},
		{simple(PropRotation, minus90), 3, model.Rect{X: 110, Y: 190, Width: 20, Height: 40}},
		{map[uint16]Prop{PropRotation: {Complex: []byte{1}}}, 0, r},
	} {
		if got := QuarterTurns(tt.props); got != tt.turns {
			t.Errorf("QuarterTurns(%v) = %d, want %d", tt.props, got, tt.turns)
		}
		if got := Unturned(r, tt.props); got != tt.want {
			t.Errorf("Unturned(%v) = %+v, want %+v", tt.props, got, tt.want)
		}
	}
}

func TestShadow(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		props map[uint16]Prop
		want  model.Shadow
	}{
		{"none", simple(PropShadowColor, 0xFF), model.Shadow{}},
		{"default", simple(PropShadowBools, Shadowed|Shadowed<<16), model.Shadow{Kind: model.OuterShadow, Color: 0x808080,
			ScaleX: 1, ScaleY: 1, Distance: 35921, Angle: 45 * 60000}},
		{"set", simple(PropShadowBools, Shadowed, PropShadowColor, 0x0000C0, PropShadowOpacity, 0x8000,
			PropShadowOffsetX, uint32(0xFFFF9CC8), PropShadowOffsetX+1, 0), // 25400 EMU to the left
			model.Shadow{Kind: model.OuterShadow, Color: 0xC00000, Transparency: 0.5, ScaleX: 1, ScaleY: 1,
				Distance: 25400, Angle: 180 * 60000}},
	} {
		var sh model.Shape
		Paint(&sh, tt.props, nil, nil, true, true)
		if sh.Shadow != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, sh.Shadow, tt.want)
		}
	}
}

// TestThreeD reads the extrusion of a shape as a 3D look: the legacy
// oblique camera of the defaults of [MS-ODRAW] but parallel, turned, in
// metal, its sides of their own color.
func TestThreeD(t *testing.T) {
	t.Parallel()

	sh := model.Shape{Kind: model.DrawnShape}
	Paint(&sh, simple(prop3DBools, solid|metallic|ownColor, prop3DStyleBools, parallel, prop3DColor, 0x00A03070,
		prop3DBackward, 254000, prop3DSkewAngle, uint32(0xFF790000)), nil, nil, true, true) // -135 degrees
	want := model.ThreeD{Camera: "legacyObliqueTopRight", Material: "legacyMetal", Depth: 254000, DepthColor: model.Some[model.Color](0x7030A0)}
	got := sh.ThreeD
	got.LightRig, got.LightDirection = "", ""
	if got != want {
		t.Errorf("%+v, want %+v", sh.ThreeD, want)
	}
	flat := model.Shape{Kind: model.DrawnShape}
	Paint(&flat, simple(prop3DBackward, 254000), nil, nil, true, true)
	if flat.ThreeD != (model.ThreeD{}) {
		t.Errorf("a 3D look of no extrusion: %+v", flat.ThreeD)
	}
}
