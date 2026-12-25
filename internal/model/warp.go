package model

import (
	"math"
	"slices"
)

// TextWarp bends the text of a shape to a preset shape: the WordArt of
// Office, the Fontwork of LibreOffice, of a preset of DrawingML
// (prstTxWarp), which the WordArt of the binary formats and the Fontwork
// of LibreOffice share.
type TextWarp struct {
	// Preset is the name of the preset in DrawingML, "textArchUp" and the
	// like; "" for none.
	Preset string
	// Adjust holds the adjustments of the preset, when set, in the units
	// of DrawingML: the guide adj, or adj1, then adj2; angles in 60,000ths
	// of a degree, lengths in 100,000ths of the size of the frame.
	Adjust [2]Opt[int64]
}

// Warps are the presets of text warps, in the order of the shape types of
// the WordArt of the binary formats, from 136, msosptTextPlainText, to
// 175, msosptTextCanDown.
var Warps = [...]string{
	"textPlain", "textStop", "textTriangle", "textTriangleInverted", "textChevron", "textChevronInverted",
	"textRingInside", "textRingOutside", "textArchUp", "textArchDown", "textCircle", "textButton",
	"textArchUpPour", "textArchDownPour", "textCirclePour", "textButtonPour", "textCurveUp", "textCurveDown",
	"textCascadeUp", "textCascadeDown", "textWave1", "textWave2", "textDoubleWave1", "textWave4",
	"textInflate", "textDeflate", "textInflateBottom", "textDeflateBottom", "textInflateTop", "textDeflateTop",
	"textDeflateInflate", "textDeflateInflateDeflate", "textFadeRight", "textFadeLeft", "textFadeUp",
	"textFadeDown", "textSlantUp", "textSlantDown", "textCanUp", "textCanDown",
}

// FirstWordArt is the shape type of the first WordArt of the binary
// formats, that of Warps[0].
const FirstWordArt = 136

// WarpOfShapeType returns the preset of the shape type t of the WordArt of
// the binary formats, "" for another type.
func WarpOfShapeType(t int) string {
	if t < FirstWordArt || t >= FirstWordArt+len(Warps) {
		return ""
	}
	return Warps[t-FirstWordArt]
}

// WarpIndex returns the index in Warps of the preset name, -1 for none.
func WarpIndex(name string) int { return slices.Index(Warps[:], name) }

// warpKind tells the presets whose first adjustment is an angle, and the
// presets of two adjustments: an angle and a thickness, or a height and
// a shift.
func warpKind(preset string) (curve, pour, wave bool) {
	switch preset {
	case "textArchUp", "textArchDown", "textCircle", "textButton":
		return true, false, false
	case "textArchUpPour", "textArchDownPour", "textCirclePour", "textButtonPour":
		return false, true, false
	case "textWave1", "textWave2", "textDoubleWave1", "textWave4":
		return false, false, true
	}
	return false, false, false
}

// WarpAdjusts returns how many adjustments the preset takes: 1, 2 for
// those of an angle and a thickness or of a height and a shift, 0 for
// none.
func WarpAdjusts(preset string) int {
	if WarpIndex(preset) < 0 {
		return 0
	}
	if _, pour, wave := warpKind(preset); pour || wave {
		return 2
	}
	return 1
}

// WarpGuide returns the name of the guide of DrawingML of adjustment i of
// the preset: adj for the presets of one, adj1 and adj2 for the others.
func WarpGuide(preset string, i int) string {
	if WarpAdjusts(preset) == 1 {
		return "adj"
	}
	return [...]string{"adj1", "adj2"}[i]
}

// The adjustments of the WordArt of the binary formats and of the
// Fontwork of LibreOffice are in other units: angles in degrees, lengths
// in 21600ths of the frame, the thickness of the pour presets in 10800ths,
// and the shift of the waves from the middle, 10800. LibreOffice converts
// the guides of DrawingML so.

// OfficeAdjust returns adjustment i of w in the units of the binary
// WordArt and of the Fontwork of LibreOffice.
func (w TextWarp) OfficeAdjust(i int) float64 {
	curve, pour, wave := warpKind(w.Preset)
	v := float64(w.Adjust[i].Value)
	switch {
	case i == 0 && (curve || pour):
		return v / 60000
	case i == 1 && pour:
		return v * 0.108
	case i == 1 && wave:
		return 10800 + v*0.216
	}
	return v * 0.216
}

// WarpFromOffice returns the warp of the preset with the adjustments
// values, in the units of the binary WordArt and of the Fontwork of
// LibreOffice.
func WarpFromOffice(preset string, values []float64) TextWarp {
	w := TextWarp{Preset: preset}
	curve, pour, wave := warpKind(preset)
	for i, v := range values {
		if i >= WarpAdjusts(preset) || math.IsNaN(v) || math.IsInf(v, 0) {
			break
		}
		switch {
		case i == 0 && (curve || pour):
			v = math.Mod(v, 360) * 60000
		case i == 1 && pour:
			v /= 0.108
		case i == 1 && wave:
			v = (v - 10800) / 0.216
		default:
			v /= 0.216
		}
		w.Adjust[i] = Some(int64(math.Round(v)))
	}
	SettleWarp(&w)
	return w
}

// SettleWarp makes w a warp the formats agree on: of a known preset, else
// none, without the adjustments it does not take, an angle within a turn,
// and the first adjustment set when the second is, as LibreOffice reads
// the guides in their order: 0 for an angle, else the middle.
func SettleWarp(w *TextWarp) {
	n := WarpAdjusts(w.Preset)
	if n == 0 {
		*w = TextWarp{}
		return
	}
	for i := n; i < 2; i++ {
		w.Adjust[i] = Opt[int64]{}
	}
	curve, pour, _ := warpKind(w.Preset)
	if w.Adjust[1].Set && !w.Adjust[0].Set {
		w.Adjust[0] = Some[int64](50000)
		if curve || pour {
			w.Adjust[0] = Some[int64](0)
		}
	}
	if (curve || pour) && w.Adjust[0].Set {
		w.Adjust[0].Value = int64(Turn(int32(w.Adjust[0].Value%FullTurn), 0))
	}
}

// WarpOfficeDefaults are the defaults of the adjustments of the presets of
// Warps in the units of the binary WordArt and of the Fontwork of
// LibreOffice, as LibreOffice writes them.
var WarpOfficeDefaults = [len(Warps)][]float64{
	{10800}, {2700}, {10800}, {10800}, {5400}, {16200}, {13500}, {13500},
	{180}, {0}, {-179}, {180}, {180, 5400}, {0, 5400}, {-179, 5400}, {180, 5400},
	{9900}, {9900}, {9600}, {9600}, {1400, 10800}, {1400, 10800}, {1400, 10800}, {1400, 10800},
	{2950}, {8100}, {14700}, {11500}, {6900}, {10100}, {6500}, {6050},
	{7200}, {7200}, {7200}, {7200}, {12000}, {12000}, {18500}, {3100},
}

// OfficeAdjusts returns the adjustments of w in the units of the binary
// WordArt and of the Fontwork of LibreOffice, the defaults for those it
// leaves unset; nil when it sets none.
func (w TextWarp) OfficeAdjusts() []float64 {
	i := WarpIndex(w.Preset)
	if i < 0 || !w.Adjust[0].Set && !w.Adjust[1].Set {
		return nil
	}
	out := append([]float64(nil), WarpOfficeDefaults[i]...)
	for k := range out {
		if w.Adjust[k].Set {
			out[k] = w.OfficeAdjust(k)
		}
	}
	return out
}

// WarpFromOfficeAdjusts returns the warp of the preset of the adjustments
// values in the units of the binary WordArt and of the Fontwork of
// LibreOffice: none set when they are the defaults, all when one is not.
func WarpFromOfficeAdjusts(preset string, values []float64) TextWarp {
	i := WarpIndex(preset)
	if i < 0 {
		return TextWarp{}
	}
	defaults := WarpOfficeDefaults[i]
	same := true
	for k, v := range values {
		if k < len(defaults) && math.Abs(v-defaults[k]) > 1e-6 {
			same = false
		}
	}
	if same {
		return TextWarp{Preset: preset}
	}
	full := append([]float64(nil), defaults...)
	copy(full, values)
	return WarpFromOffice(preset, full)
}
