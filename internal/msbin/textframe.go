package msbin

import "github.com/b0r1ssh/kells/internal/model"

// The properties of the text of a shape ([MS-ODRAW] 2.3.21).
const (
	PropTextLeft   = 0x0081 // the insets of the text, in EMU
	PropTextTop    = 0x0082
	PropTextRight  = 0x0083
	PropTextBottom = 0x0084
	PropWrapText   = 0x0085 // how the text wraps, 2 for not at all
	PropAnchorText = 0x0087 // where the text sits from top to bottom
	PropTextFlow   = 0x0088 // the way its lines run
	PropTextBools  = 0x00BF // the booleans of the text, FitShapeToText among them
)

// FitShapeToText is the boolean of PropTextBools of a shape that grows to
// fit its text.
const FitShapeToText = 1 << 1

// textAnchors are the anchors of PropAnchorText, by its value: top,
// middle and bottom, then the same centered across, then those of the
// baseline.
var textAnchors = [...]model.VAlign{model.VAlignTop, model.VAlignMiddle, model.VAlignBottom,
	model.VAlignTop, model.VAlignMiddle, model.VAlignBottom, model.VAlignTop, model.VAlignBottom, model.VAlignTop, model.VAlignBottom}

// TextFrame returns how the text of the shape of props sits in its frame:
// its insets, where from top to bottom, whether it wraps, the way its lines
// run and whether the shape grows to fit it, the fields props does not
// set unset.
func TextFrame(props map[uint16]Prop) model.TextFrame {
	var f model.TextFrame
	simple := func(id uint16) (uint32, bool) {
		p, ok := props[id]
		return p.Value, ok && p.Complex == nil
	}
	in, set := model.DefaultInsets, false
	for _, side := range []struct {
		id uint16
		v  *int64
	}{{PropTextLeft, &in.Left}, {PropTextTop, &in.Top}, {PropTextRight, &in.Right}, {PropTextBottom, &in.Bottom}} {
		if v, ok := simple(side.id); ok {
			*side.v, set = int64(max(int32(v), 0)), true
		}
	}
	if set {
		f.Insets = model.Some(in)
	}
	if v, ok := simple(PropAnchorText); ok && int(v) < len(textAnchors) {
		f.Anchor = model.Some(textAnchors[v])
	}
	if v, ok := simple(PropWrapText); ok && v == 2 {
		f.NoWrap = true
	}
	if v, ok := simple(PropTextFlow); ok {
		switch v {
		case 1, 5: // top to bottom, turned or not
			f.Direction = model.Vertical
		case 2:
			f.Direction = model.Vertical270
		}
	}
	if on, set := props[PropTextBools].Bool(FitShapeToText); on && set {
		f.AutoFit = model.GrowShape
	}
	return f
}
