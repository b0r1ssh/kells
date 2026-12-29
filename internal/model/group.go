package model

import (
	"cmp"
	"math"
	"slices"
)

// Bounds returns the rectangle the frames of shapes span, empty for no
// shape.
func Bounds(shapes []*Shape) Rect {
	if len(shapes) == 0 {
		return Rect{}
	}
	x0, y0 := int64(math.MaxInt64), int64(math.MaxInt64)
	x1, y1 := int64(math.MinInt64), int64(math.MinInt64)
	for _, sh := range shapes {
		f := sh.Frame
		x0, y0 = min(x0, f.X), min(y0, f.Y)
		x1, y1 = max(x1, f.X+f.Width), max(y1, f.Y+f.Height)
	}
	return Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

// GroupOf returns the group of shapes, over the rectangle their frames
// span: their frames become frames from its top left corner.
func GroupOf(shapes []*Shape) *Shape { return GroupAt(Bounds(shapes), shapes) }

// GroupAt returns the group of shapes of the frame f: their frames, from
// where f is from, become frames from its top left corner.
func GroupAt(f Rect, shapes []*Shape) *Shape {
	for _, sh := range shapes {
		sh.Frame.X -= f.X
		sh.Frame.Y -= f.Y
	}
	return &Shape{Kind: GroupShape, Frame: f, Shapes: shapes}
}

// Turn returns the rotation r turned by more, from 0 to less than a full
// turn.
func Turn(r, more int32) int32 {
	t := (int64(r) + int64(more)) % FullTurn
	if t < 0 {
		t += FullTurn
	}
	return int32(t)
}

// MirroredTurn returns the rotation r of a shape that is mirrored by flipH and flipV once
// turned, as ODF, VML and the binary formats draw one, as that of the model, which mirrors
// it first, and the other way around: mirrored along one axis, it turns the other way.
func MirroredTurn(r int32, flipH, flipV bool) int32 {
	if flipH != flipV {
		return Turn(0, -r)
	}
	return r
}

// TurnsBox reports whether a drawing of the rotation, a quarter turn give
// or take an eighth either way, covers the box of its frame turned: its
// width and its height swapped, which a spreadsheet anchors it by.
func TurnsBox(rotation int32) bool {
	r := Turn(rotation, 0) % (FullTurn / 2)
	return r >= FullTurn/8 && r < 3*FullTurn/8
}

// SwapBox returns the frame f turned a quarter turn about its center: its
// width and its height swapped.
func SwapBox(f Rect) Rect {
	cx, cy := f.X+f.Width/2, f.Y+f.Height/2
	return Rect{X: cx - f.Height/2, Y: cy - f.Width/2, Width: f.Height, Height: f.Width}
}

// TurnShapes mirrors the shapes of the group g across, when flipH, and
// down, when flipV, then turns them by rotation, about the center of the
// group: each moves and takes the flips and the rotation, a group passing
// them to its own shapes, as ODF, whose groups have neither, draws a group
// turned or mirrored, and as turning a group of a model turns its shapes.
func TurnShapes(g *Shape, rotation int32, flipH, flipV bool) {
	turnShapes(g, rotation, flipH, flipV, 0)
}

func turnShapes(g *Shape, rotation int32, flipH, flipV bool, depth int) {
	if rotation%FullTurn == 0 && !flipH && !flipV || depth > MaxGroupDepth {
		return
	}
	cx, cy := float64(g.Frame.Width)/2, float64(g.Frame.Height)/2
	sin, cos := math.Sincos(float64(rotation) / 60000 * math.Pi / 180)
	for _, sh := range g.Shapes {
		f := &sh.Frame
		dx := float64(f.X) + float64(f.Width)/2 - cx
		dy := float64(f.Y) + float64(f.Height)/2 - cy
		if flipH {
			dx = -dx
		}
		if flipV {
			dy = -dy
		}
		dx, dy = dx*cos-dy*sin, dx*sin+dy*cos // clockwise, y going down
		if sh.Kind == GroupShape {
			turnShapes(sh, rotation, flipH, flipV, depth+1)
		} else {
			if flipH {
				sh.FlipH, sh.Rotation = !sh.FlipH, Turn(0, -sh.Rotation)
			}
			if flipV {
				sh.FlipV, sh.Rotation = !sh.FlipV, Turn(0, -sh.Rotation)
			}
			sh.Rotation = Turn(sh.Rotation, rotation)
		}
		f.X = int64(math.Round(cx + dx - float64(f.Width)/2))
		f.Y = int64(math.Round(cy + dy - float64(f.Height)/2))
	}
}

// Stacked returns the floating drawings of a document, shapes, in the
// order of its text, from back to front: by their Z, then in that order.
func Stacked(shapes []*Shape) []*Shape {
	s := slices.Clone(shapes)
	slices.SortStableFunc(s, func(a, b *Shape) int { return cmp.Compare(a.Z, b.Z) })
	return s
}
