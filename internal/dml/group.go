package dml

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Rotation returns the rotation of an a:xfrm se, its attribute rot, in
// the units of the model.
func Rotation(se xml.StartElement) int32 {
	r := number(se, "rot") % model.FullTurn
	return model.Turn(int32(r), 0)
}

// WriteGroupProperties writes the group properties of the group g,
// element, p:grpSpPr or another: its frame, the space of its shapes that
// of its frame from its top left corner, as their frames are.
func WriteGroupProperties(x *xmlx.Writer, element string, g *model.Shape) {
	f := g.Frame
	x.Start(element)
	x.Start("a:xfrm")
	x.Start("a:off")
	x.AttrInt("x", f.X)
	x.AttrInt("y", f.Y)
	x.End()
	x.Start("a:ext")
	x.AttrInt("cx", f.Width)
	x.AttrInt("cy", f.Height)
	x.End()
	x.Raw(`<a:chOff x="0" y="0"/>`)
	x.Start("a:chExt")
	x.AttrInt("cx", f.Width)
	x.AttrInt("cy", f.Height)
	x.End()
	x.End()
	x.End()
}

// GroupSpace is what the group properties of a group give: its frame,
// its rotation and its flips, the space of its shapes, which its frame
// maps, and its effects.
type GroupSpace struct {
	Frame        model.Rect
	Rotation     int32
	FlipH, FlipV bool
	child        model.Rect
	effects      model.Effects
}

// ReadGroupProperties reads the group properties of a group, p:grpSpPr or
// another: the frame, the space of its shapes and the effects, their
// colors from t.
func ReadGroupProperties(x *xmlx.Reader, t *Theme) (GroupSpace, error) {
	var gs GroupSpace
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("effectLst"):
			threeD := gs.effects.ThreeD
			gs.effects = t.readEffects(x).resolve(0, gs.Rotation)
			gs.effects.ThreeD = threeD
			return nil
		case an("scene3d"), an("sp3d"):
			t.Read3D(x, se, &gs.effects.ThreeD)
			return nil
		}
		if se.Name != an("xfrm") {
			return nil
		}
		gs.Rotation, gs.FlipH, gs.FlipV = Rotation(se), on(attr(se, "flipH")), on(attr(se, "flipV"))
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case an("off"):
				gs.Frame.X, gs.Frame.Y = number(se, "x"), number(se, "y")
			case an("ext"):
				gs.Frame.Width, gs.Frame.Height = max(number(se, "cx"), 0), max(number(se, "cy"), 0)
			case an("chOff"):
				gs.child.X, gs.child.Y = number(se, "x"), number(se, "y")
			case an("chExt"):
				gs.child.Width, gs.child.Height = max(number(se, "cx"), 0), max(number(se, "cy"), 0)
			}
			return nil
		})
	})
	return gs, err
}

// Settle gives the group g, its shapes read, the frame of gs, their
// frames from its top left corner, mapped from their space, then its
// rotation and its flips, which its shapes take, and its effects, which
// those that draw none of their own take: a group draws none of its own.
func (gs GroupSpace) Settle(g *model.Shape) {
	g.Kind = model.GroupShape
	if gs.effects != (model.Effects{}) {
		effectShapes(g, gs.effects, 0)
	}
	for _, sh := range g.Shapes {
		sh.Frame.X -= gs.child.X
		sh.Frame.Y -= gs.child.Y
	}
	g.Frame = gs.child
	g.SetFrame(gs.Frame)
	model.TurnShapes(g, gs.Rotation, gs.FlipH, gs.FlipV)
}

// effectShapes gives the shapes of the group g, and of its groups, each of
// the effects e they draw none of, but tables, which draw none.
func effectShapes(g *model.Shape, e model.Effects, depth int) {
	if depth > model.MaxGroupDepth {
		return
	}
	for _, sh := range g.Shapes {
		switch {
		case sh.Kind == model.GroupShape:
			effectShapes(sh, e, depth+1)
		case sh.Kind != model.TableShape:
			own := &sh.Effects
			if own.Shadow.Kind == model.NoShadow {
				own.Shadow = e.Shadow
			}
			if own.Glow.Radius == 0 {
				own.Glow = e.Glow
			}
			if own.SoftEdges == 0 {
				own.SoftEdges = e.SoftEdges
			}
			if own.Reflection.Size == 0 {
				own.Reflection = e.Reflection
			}
			if own.ThreeD == (model.ThreeD{}) {
				own.ThreeD = e.ThreeD
			}
		}
	}
}
