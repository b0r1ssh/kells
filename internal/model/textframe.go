package model

// TextFrame is how the text of a shape, a text box, a rectangle or an
// ellipse, sits in its frame. What it leaves unset takes what office
// suites give the kind of shape, which TextLayout gives.
type TextFrame struct {
	// Insets are the margins between the frame and its text, left, top,
	// right and bottom, in EMU.
	Insets Opt[Insets]
	// Anchor is where the text sits from top to bottom.
	Anchor Opt[VAlign]
	// NoWrap keeps the lines of the text from wrapping at the sides.
	NoWrap bool
	// AutoFit is what happens when the text overflows its frame.
	AutoFit AutoFit
	// Direction is the way the lines of the text run.
	Direction TextDirection
	// Warp bends the text to a preset shape: WordArt.
	Warp TextWarp
}

// Insets are the margins of a text frame, in EMU.
type Insets struct{ Left, Top, Right, Bottom int64 }

// DefaultInsets are those of a frame that sets none, in every office
// suite: a tenth of an inch at the sides, half that above and below.
var DefaultInsets = Insets{Left: 91440, Top: 45720, Right: 91440, Bottom: 45720}

// AutoFit is what happens when the text of a frame overflows it.
type AutoFit uint8

// The fits of text.
const (
	NoAutoFit  AutoFit = iota // the text overflows the frame
	ShrinkText                // the text shrinks to fit the frame
	GrowShape                 // the frame grows to fit the text
)

// TextDirection is the way the lines of a text run.
type TextDirection uint8

// The directions of text.
const (
	Horizontal  TextDirection = iota
	Vertical                  // from top to bottom, turned a quarter turn clockwise
	Vertical270               // from bottom to top, turned a quarter turn counterclockwise
)

// TextLayout returns the insets and the anchor of the text of sh, those it
// leaves unset as office suites give its kind: the default insets, a text
// box from its top, the other shapes in their middle.
func TextLayout(sh *Shape) (Insets, VAlign) {
	insets := DefaultInsets
	if sh.Text.Insets.Set {
		insets = sh.Text.Insets.Value
	}
	anchor := VAlignMiddle
	if sh.Kind == TextBoxShape {
		anchor = VAlignTop
	}
	if sh.Text.Anchor.Set {
		anchor = sh.Text.Anchor.Value
	}
	return insets, anchor
}

// SettleText leaves unset the insets and the anchor of the text of sh read
// that are those of its kind, which writers write when unset: a shape
// written and read again is the same. A text files give no anchor sits at
// the top of its shape, in every format.
func SettleText(sh *Shape) {
	// Insets within 36 EMU, the hundredth of a millimetre ODF keeps, of
	// the default ones, as PowerPoint writes some, are those.
	near := func(a, b int64) bool { return a-b <= 36 && b-a <= 36 }
	if i, d := sh.Text.Insets.Value, DefaultInsets; sh.Text.Insets.Set &&
		near(i.Left, d.Left) && near(i.Top, d.Top) && near(i.Right, d.Right) && near(i.Bottom, d.Bottom) {
		sh.Text.Insets = Opt[Insets]{}
	}
	if a := sh.Text.Anchor; a.Set || sh.Kind == DrawnShape && len(sh.Paragraphs) > 0 {
		sh.Text.Anchor = Opt[VAlign]{}
		if _, def := TextLayout(sh); def != a.Value {
			sh.Text.Anchor = Some(a.Value)
		}
	}
	SettleWarp(&sh.Text.Warp)
}
