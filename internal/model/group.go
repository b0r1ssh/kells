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

// SetFrame gives s the frame f. A group of another size scales its shapes,
// which are at their frames from its top left corner.
func (s *Shape) SetFrame(f Rect) {
	if s.Kind == GroupShape {
		s.scale(ratio(f.Width, s.Frame.Width), ratio(f.Height, s.Frame.Height), 0)
	}
	s.Frame = f
}

// ratio returns what a length scales by to go from one to another: 1, which
// leaves the shapes of a group the size they have, where either is none, or
// where files round one to the other, less than a tenth of a pixel and a
// hundredth of it apart.
func ratio(to, from int64) float64 {
	d := max(to-from, from-to)
	if to <= 0 || from <= 0 || d < Pixel/10 && d < from/100 {
		return 1
	}
	return float64(to) / float64(from)
}

// scale scales the frames of the shapes of the group s, at depth among
// groups, by sx across and sy down, those of its groups too.
func (s *Shape) scale(sx, sy float64, depth int) {
	if depth > MaxGroupDepth || sx == 1 && sy == 1 {
		return
	}
	scaled := func(v int64, by float64) int64 { return int64(math.Round(float64(v) * by)) }
	for _, sh := range s.Shapes {
		f := &sh.Frame
		*f = Rect{X: scaled(f.X, sx), Y: scaled(f.Y, sy), Width: scaled(f.Width, sx), Height: scaled(f.Height, sy)}
		if sh.Kind == GroupShape {
			sh.scale(sx, sy, depth+1)
		}
	}
}

// At returns a copy of s at the frame f, as SetFrame gives it: a group of
// another size holds copies of its shapes. copied is called with each shape
// copied and its copy.
func (s *Shape) At(f Rect, copied func(from, to *Shape)) *Shape {
	at := *s
	copied(s, &at)
	if s.Kind == GroupShape && (f.Width != s.Frame.Width || f.Height != s.Frame.Height) {
		at.copyShapes(copied, 0)
	}
	at.SetFrame(f)
	return &at
}

// copyShapes gives s, at depth among groups, copies of the shapes it has.
func (s *Shape) copyShapes(copied func(from, to *Shape), depth int) {
	shapes := make([]*Shape, len(s.Shapes))
	for i, sh := range s.Shapes {
		to := *sh
		copied(sh, &to)
		if to.Kind == GroupShape && depth < MaxGroupDepth {
			to.copyShapes(copied, depth+1)
		}
		shapes[i] = &to
	}
	s.Shapes = shapes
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
