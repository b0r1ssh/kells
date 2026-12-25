package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// SetTextWarp bends the text of the shape to the preset shape of WordArt
// named as DrawingML names it: "textPlain", "textArchUp", "textWave1",
// "textInflate", "textCanUp", "textChevron" and the like; "" leaves it
// straight. The adjustments come in the order and the units of the
// preset, those of the guide adj, or adj1 and adj2: angles in 60,000ths of
// a degree, lengths in 100,000ths of the size of the frame; those it
// leaves out keep their defaults. ODF draws it as Fontwork, its letters of
// the color of the first run that sets one. It fails for a preset kells
// does not know, more adjustments than it takes, and a shape of no text
// frame: a line, a picture, a group or a table.
func (sh *Shape) SetTextWarp(preset string, adjust ...int) error {
	if sh.model.Kind != model.TextBoxShape && sh.model.Kind != model.DrawnShape {
		return fmt.Errorf("kells: a text warp for a %v, which has no text frame", sh.Kind())
	}
	if preset == "" {
		sh.model.Text.Warp = model.TextWarp{}
		return nil
	}
	n := model.WarpAdjusts(preset)
	if n == 0 {
		return fmt.Errorf("kells: unknown text warp %q", preset)
	}
	if len(adjust) > n {
		return fmt.Errorf("kells: %d adjustments for the text warp %q, which takes %d", len(adjust), preset, n)
	}
	w := model.TextWarp{Preset: preset}
	for i, v := range adjust {
		w.Adjust[i] = model.Some(int64(v))
	}
	model.SettleWarp(&w)
	sh.model.Text.Warp = w
	return nil
}

// TextWarp returns the preset shape of WordArt the text of the shape is
// bent to, "" for none, and the adjustments it sets, as SetTextWarp takes
// them; nil for none.
func (sh *Shape) TextWarp() (preset string, adjust []int) {
	w := sh.model.Text.Warp
	for i := range model.WarpAdjusts(w.Preset) {
		if w.Adjust[i].Set {
			adjust = append(adjust, int(w.Adjust[i].Value))
		}
	}
	return w.Preset, adjust
}
