package kells

import (
	"fmt"
	"math"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// turned fails for a table, which office suites do not turn.
func (sh *Shape) turned(what string) error {
	if sh.model.Kind == model.TableShape {
		return fmt.Errorf("kells: %s for a %v, which stays upright", what, sh.Kind())
	}
	return nil
}

// SetRotation turns the shape clockwise about the center of its frame by
// degrees, in place of the turn it had; a negative angle turns it the
// other way. A group keeps no turn of its own: SetRotation turns its
// shapes about its center by degrees, more than they were. It fails for a
// table, and for an angle that is no number.
func (sh *Shape) SetRotation(degrees float64) error {
	if math.IsNaN(degrees) || math.IsInf(degrees, 0) {
		return fmt.Errorf("kells: rotation of %g degrees", degrees)
	}
	if err := sh.turned("a rotation"); err != nil {
		return err
	}
	r := model.Turn(int32(math.Round(math.Mod(degrees, 360)*60000)), 0)
	if sh.model.Kind == model.GroupShape {
		model.TurnShapes(sh.model, r, false, false)
	} else {
		sh.model.Rotation = r
	}
	return nil
}

// Rotation returns the clockwise turn of the shape about the center of its
// frame, in degrees, from 0 to less than 360; 0 for a group.
func (sh *Shape) Rotation() float64 { return float64(sh.model.Rotation) / 60000 }

// SetFlipped mirrors the shape across, when horizontal, and down, when
// vertical, about the center of its frame, before its turn, or takes its
// mirroring away: a line then joins other corners of its frame, a picture
// shows reversed. A group keeps no mirroring of its own: SetFlipped
// mirrors its shapes about its center, each way set once more. It fails for a
// table.
func (sh *Shape) SetFlipped(horizontal, vertical bool) error {
	if err := sh.turned("a mirroring"); err != nil {
		return err
	}
	if sh.model.Kind == model.GroupShape {
		model.TurnShapes(sh.model, 0, horizontal, vertical)
	} else {
		sh.model.FlipH, sh.model.FlipV = horizontal, vertical
	}
	return nil
}

// Flipped reports whether the shape is mirrored across and down; neither
// for a group.
func (sh *Shape) Flipped() (horizontal, vertical bool) { return sh.model.FlipH, sh.model.FlipV }

// SetHidden hides the shape, a group with its shapes, or shows it: its file
// keeps it, and office suites list it without drawing it. In an odt file, a
// hidden picture leaves the place where it floats for the line of its text,
// the only one LibreOffice hides it in.
func (sh *Shape) SetHidden(hidden bool) { sh.model.Hidden = hidden }

// Hidden reports whether the shape is hidden, on its own: a group hides its
// shapes too.
func (sh *Shape) Hidden() bool { return sh.model.Hidden }

// BringToFront puts the shape in front of the others of its slide, its
// sheet or its group, or, for a floating drawing of a document, of the
// other floating drawings of the document.
func (sh *Shape) BringToFront() { sh.restack(func(i, n int) int { return n - 1 }) }

// SendToBack puts the shape behind the others, as BringToFront puts it
// in front.
func (sh *Shape) SendToBack() { sh.restack(func(i, n int) int { return 0 }) }

// BringForward puts the shape in front of the one just in front of it,
// among those BringToFront puts it in front of.
func (sh *Shape) BringForward() { sh.restack(func(i, n int) int { return min(i+1, n-1) }) }

// SendBackward puts the shape behind the one just behind it, among those
// BringToFront puts it in front of.
func (sh *Shape) SendBackward() { sh.restack(func(i, n int) int { return max(i-1, 0) }) }

// restack moves the shape from its place i among n shapes, from back to
// front, to the place to gives: in its list, or among the drawings of its
// document, which their Z then orders as they are.
func (sh *Shape) restack(to func(i, n int) int) {
	if sh.in != nil {
		in := *sh.in
		if i := slices.Index(in, sh.model); i >= 0 {
			in = slices.Delete(in, i, i+1)
			*sh.in = slices.Insert(in, to(i, len(in)+1), sh.model)
		}
		return
	}
	if sh.doc == nil {
		return
	}
	stack := sh.doc.Floating()
	i := slices.Index(stack, sh.model)
	if i < 0 {
		return
	}
	stack = slices.Insert(slices.Delete(stack, i, i+1), to(i, len(stack)), sh.model)
	for z, d := range stack {
		d.Z = z
	}
}

// FloatingShapes returns the floating drawings of the document, those of
// its headers and footers included, from back to front, as BringToFront
// and the like order them.
func (d *Document) FloatingShapes() []*Shape {
	stack := d.model.Floating()
	shapes := make([]*Shape, len(stack))
	for i, sh := range stack {
		shapes[i] = &Shape{themed: d.themed(), model: sh, doc: d.model}
	}
	return shapes
}
