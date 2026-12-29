package msbin

import (
	"math"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// Turns returns the rotation, PropRotation, and the flips of the shape of props, whose FSP
// has the flags flags, as those of the model: Office mirrors it once turned.
func Turns(props map[uint16]Prop, flags uint32) (rotation int32, flipH, flipV bool) {
	flipH, flipV = flags&FSPFlipH != 0, flags&FSPFlipV != 0
	p, ok := props[PropRotation]
	if !ok || p.Complex != nil {
		return 0, flipH, flipV
	}
	deg := math.Mod(float64(int32(p.Value))/65536, 360)
	return model.MirroredTurn(model.Turn(int32(math.Round(deg*60000)), 0), flipH, flipV), flipH, flipV
}

// Group returns the group of the SpgrContainer g, whose frame, which its
// anchor in the file gives, is frame: its shapes, from the top left corner
// of that frame, placed by their child anchors in the space its FSPGR
// gives, and its groups, turned and flipped as it is. shape is called on
// each SpContainer of g in order, those of its groups and the groups
// themselves included, first among their own, which self says, those of
// the groups it leaves out too; it returns the shape of a shape, turned
// and flipped as it is, nil for one the model leaves out. Group returns nil for a group of no shape, or
// nested deeper than model.MaxGroupDepth.
func Group(g Record, frame model.Rect, shape func(sp Record, self bool) *model.Shape) *model.Shape {
	return group(g, frame, shape, 0)
}

func group(g Record, frame model.Rect, shape func(sp Record, self bool) *model.Shape, depth int) *model.Shape {
	kids := g.Children()
	if depth > model.MaxGroupDepth || len(kids) == 0 || kids[0].Type != RecSpContainer {
		visit(g, shape, depth)
		return nil
	}
	self := kids[0]
	shape(self, true)
	_, flags, _ := ShapeType(self)
	props := ShapeProps(self)
	// The space of its shapes, left, top, right and bottom, mapped to its
	// frame from its top left corner.
	sx, sy, l, t := 1.0, 1.0, 0.0, 0.0
	if r, ok := self.Child(RecFSPGR); ok && len(r.Data) >= 16 {
		l, t = float64(binx.I32(r.Data, 0)), float64(binx.I32(r.Data, 4))
		if w := float64(binx.I32(r.Data, 8)) - l; w > 0 {
			sx = float64(frame.Width) / w
		}
		if h := float64(binx.I32(r.Data, 12)) - t; h > 0 {
			sy = float64(frame.Height) / h
		}
	}
	place := func(sp Record) (model.Rect, bool) {
		a, ok := sp.Child(RecChildAnchor)
		if !ok || len(a.Data) < 16 {
			return model.Rect{}, false
		}
		x0, y0 := (float64(binx.I32(a.Data, 0))-l)*sx, (float64(binx.I32(a.Data, 4))-t)*sy
		x1, y1 := (float64(binx.I32(a.Data, 8))-l)*sx, (float64(binx.I32(a.Data, 12))-t)*sy
		r := func(v float64) int64 { return int64(math.Round(v)) }
		return model.Rect{X: r(min(x0, x1)), Y: r(min(y0, y1)), Width: r(math.Abs(x1 - x0)), Height: r(math.Abs(y1 - y0))}, true
	}
	out := &model.Shape{Kind: model.GroupShape, Frame: frame, Alt: props[PropDescription].Text()}
	for _, c := range kids[1:] {
		switch c.Type {
		case RecSpContainer:
			sh := shape(c, false)
			f, ok := place(c)
			if sh == nil || !ok {
				continue
			}
			sh.Frame = Unturned(f, ShapeProps(c))
			SetGeometry(sh, c)
			out.Shapes = append(out.Shapes, sh)
		case RecSpgrContainer:
			inner := c.Children()
			if len(inner) == 0 {
				continue
			}
			f, ok := place(inner[0])
			if !ok {
				visit(c, shape, depth)
				continue
			}
			if sh := group(c, Unturned(f, ShapeProps(inner[0])), shape, depth+1); sh != nil {
				out.Shapes = append(out.Shapes, sh)
			}
		}
	}
	if len(out.Shapes) == 0 {
		return nil
	}
	rotation, flipH, flipV := Turns(props, flags)
	model.TurnShapes(out, rotation, flipH, flipV)
	return out
}

// visit calls shape on the SpContainers of the group g, those of its
// groups included, whose shapes Group leaves out.
func visit(g Record, shape func(sp Record, self bool) *model.Shape, depth int) {
	if depth > 4*model.MaxGroupDepth {
		return
	}
	for i, c := range g.Children() {
		switch c.Type {
		case RecSpContainer:
			shape(c, i == 0)
		case RecSpgrContainer:
			visit(c, shape, depth+1)
		}
	}
}
