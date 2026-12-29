package model

// PathPoint is a point of a Path.
type PathPoint struct{ X, Y float64 }

// PathOp is the operation of a PathCommand.
type PathOp uint8

// The operations of paths. Curves are cubic Bézier curves: arcs and
// quadratic curves become them.
const (
	MoveTo    PathOp = iota // starts a figure at Pts[0]
	LineTo                  // draws a straight line to Pts[0]
	CubicTo                 // draws a curve to Pts[2], by the control points Pts[0] and Pts[1]
	ClosePath               // draws a straight line back to the start of the figure
)

// PathCommand is one step of a SubPath.
type PathCommand struct {
	Op  PathOp
	Pts [3]PathPoint
}

// Points returns the points that c has.
func (c *PathCommand) Points() []PathPoint {
	switch c.Op {
	case ClosePath:
		return nil
	case CubicTo:
		return c.Pts[:]
	}
	return c.Pts[:1]
}

// PathFill is how a SubPath is filled.
type PathFill uint8

// The fills of subpaths. The shaded ones darken or lighten the fill of the
// shape, as the faces of a cube.
const (
	NormalFill PathFill = iota
	NoPathFill
	Lighten
	LightenLess
	Darken
	DarkenLess
)

// SubPath is a part of a Path filled and stroked on its own: figures of
// straight lines and curves.
type SubPath struct {
	Commands []PathCommand
	Fill     PathFill
	NoStroke bool
}

// Path is the outline of a freeform shape, in a space of Width × Height
// stretched over its frame.
type Path struct {
	Width, Height float64
	SubPaths      []SubPath
	// TextArea is where the text of the shape goes: left, top, right and
	// bottom. All zero is the whole space.
	TextArea [4]float64
}

// Clone returns a copy of p that shares nothing with it.
func (p *Path) Clone() *Path {
	if p == nil {
		return nil
	}
	c := *p
	c.SubPaths = make([]SubPath, len(p.SubPaths))
	for i, sp := range p.SubPaths {
		c.SubPaths[i] = sp
		c.SubPaths[i].Commands = append([]PathCommand(nil), sp.Commands...)
	}
	return &c
}
