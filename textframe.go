package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// AutoFit is what happens when the text of a shape overflows it.
type AutoFit int

// The fits of the text of shapes.
const (
	NoAutoFit            AutoFit = iota // the text overflows the shape
	ShrinkTextOnOverflow                // the text shrinks to fit the shape
	ResizeShapeToFitText                // the shape grows to fit the text
)

// TextDirection is the way the lines of the text of a shape run.
type TextDirection int

// The directions of the text of shapes.
const (
	HorizontalText  TextDirection = iota
	VerticalText                  // from top to bottom, turned a quarter turn clockwise
	VerticalText270               // from bottom to top, turned a quarter turn counterclockwise
)

// holdsText fails for a shape that holds no text: a line, a picture, a
// table, whose text is in its cells, or a group.
func (sh *Shape) holdsText(what string) error {
	switch sh.model.Kind {
	case model.TextBoxShape, model.DrawnShape:
		return nil
	}
	return fmt.Errorf("kells: %s for a %v, which holds no text of its own", what, sh.Kind())
}

// SetTextInsets sets the margins between the edges of the shape and its
// text, in place of those office suites give: a tenth of an inch at the
// sides, half that above and below. It fails for a negative margin and
// for a shape that holds no text: a line, a picture, a table or a group.
func (sh *Shape) SetTextInsets(left, top, right, bottom Length) error {
	if err := sh.holdsText("text insets"); err != nil {
		return err
	}
	if left < 0 || top < 0 || right < 0 || bottom < 0 {
		return fmt.Errorf("kells: negative text insets %v, %v, %v, %v", left, top, right, bottom)
	}
	sh.model.Text.Insets = model.Some(model.Insets{Left: int64(left), Top: int64(top), Right: int64(right), Bottom: int64(bottom)})
	return nil
}

// TextInsets returns the margins between the edges of the shape and its
// text, and false when it sets none and takes those of office suites.
func (sh *Shape) TextInsets() (left, top, right, bottom Length, set bool) {
	i := sh.shown().Text.Insets
	in := model.DefaultInsets
	if i.Set {
		in = i.Value
	}
	return Length(in.Left), Length(in.Top), Length(in.Right), Length(in.Bottom), i.Set
}

// SetVerticalAlignment sets where the text of the shape sits from top to
// bottom, as it does for the text of cells. It fails for an alignment
// kells does not know and for a shape that holds no text.
func (sh *Shape) SetVerticalAlignment(v VerticalAlignment) error {
	if err := sh.holdsText("a vertical alignment"); err != nil {
		return err
	}
	if v < AlignTop || v > AlignBottom {
		return fmt.Errorf("kells: unknown vertical alignment %d", v)
	}
	sh.model.Text.Anchor = model.Some(model.VAlign(v))
	return nil
}

// VerticalAlignment returns where the text of the shape sits from top to
// bottom, and false when it sets none: then a text box from its top, the
// other shapes in their middle.
func (sh *Shape) VerticalAlignment() (VerticalAlignment, bool) {
	m := sh.shown()
	_, a := model.TextLayout(m)
	return VerticalAlignment(a), m.Text.Anchor.Set
}

// SetTextWrap sets whether the lines of the text of the shape wrap at its
// sides, as they do unless told otherwise. It fails for a shape that holds
// no text.
func (sh *Shape) SetTextWrap(wrap bool) error {
	if err := sh.holdsText("a text wrap"); err != nil {
		return err
	}
	sh.restyle(model.ClearsNoWrap, func(m *model.Shape) { m.Text.NoWrap = !wrap })
	return nil
}

// TextWraps reports whether the lines of the text of the shape wrap at its
// sides.
func (sh *Shape) TextWraps() bool { return !sh.shown().Text.NoWrap }

// SetAutoFit sets what happens when the text of the shape overflows it.
// LibreOffice shrinks the text at once; PowerPoint, which reckons how much
// itself, once the text is edited there, as kells cannot measure it. It
// fails for a fit kells does not know and for a shape that holds no text.
func (sh *Shape) SetAutoFit(f AutoFit) error {
	if err := sh.holdsText("an auto fit"); err != nil {
		return err
	}
	if f < NoAutoFit || f > ResizeShapeToFitText {
		return fmt.Errorf("kells: unknown auto fit %d", f)
	}
	sh.restyle(model.ClearsAutoFit, func(m *model.Shape) { m.Text.AutoFit = model.AutoFit(f) })
	return nil
}

// AutoFit returns what happens when the text of the shape overflows it.
func (sh *Shape) AutoFit() AutoFit { return AutoFit(sh.shown().Text.AutoFit) }

// SetTextDirection sets the way the lines of the text of the shape run.
// It fails for a direction kells does not know and for a shape that holds
// no text.
func (sh *Shape) SetTextDirection(d TextDirection) error {
	if err := sh.holdsText("a text direction"); err != nil {
		return err
	}
	if d < HorizontalText || d > VerticalText270 {
		return fmt.Errorf("kells: unknown text direction %d", d)
	}
	sh.restyle(model.ClearsDirection, func(m *model.Shape) { m.Text.Direction = model.TextDirection(d) })
	return nil
}

// TextDirection returns the way the lines of the text of the shape run.
func (sh *Shape) TextDirection() TextDirection { return TextDirection(sh.shown().Text.Direction) }
