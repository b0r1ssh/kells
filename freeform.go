package kells

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// PathOp is what a step of a Path does.
type PathOp int

// The steps of paths.
const (
	MoveTo    PathOp = iota // starts a figure at To
	LineTo                  // draws a straight line to To
	CurveTo                 // draws a cubic Bézier curve to To, by Control1 and Control2
	ClosePath               // draws a straight line back to the start of the figure
)

// PathStep is a step of a Path.
type PathStep struct {
	Op                     PathOp
	Control1, Control2, To Point
}

// Path is the outline of a freeform shape: figures of straight lines and
// curves, whose points are from the top left corner of the frame of the
// shape. MoveTo, LineTo, CurveTo and Close add to it.
type Path []PathStep

// MoveTo starts a figure at to.
func (p *Path) MoveTo(to Point) { *p = append(*p, PathStep{Op: MoveTo, To: to}) }

// LineTo draws a straight line to to.
func (p *Path) LineTo(to Point) { *p = append(*p, PathStep{Op: LineTo, To: to}) }

// CurveTo draws a cubic Bézier curve to to, which the control points c1
// and c2 bend.
func (p *Path) CurveTo(c1, c2, to Point) {
	*p = append(*p, PathStep{Op: CurveTo, Control1: c1, Control2: c2, To: to})
}

// Close draws a straight line back to the start of the figure, which it
// ends.
func (p *Path) Close() { *p = append(*p, PathStep{Op: ClosePath}) }

// errEmptyPath is the error of a freeform shape of no path.
var errEmptyPath = errors.New("kells: a path of no point")

// modelPath returns path in the space of a frame of size: of the size of
// the path, up to its farthest point, when size has neither width nor
// height. A figure starts where the path is when a step other than
// MoveTo starts it.
func modelPath(path Path, size Rect) (*model.Path, error) {
	sp := model.SubPath{Commands: make([]model.PathCommand, 0, len(path)+1)}
	pt := func(q Point) model.PathPoint { return model.PathPoint{X: float64(q.X), Y: float64(q.Y)} }
	var far Point
	open := false
	for _, s := range path {
		c := model.PathCommand{}
		switch s.Op {
		case MoveTo:
			c.Op, c.Pts[0] = model.MoveTo, pt(s.To)
		case LineTo:
			c.Op, c.Pts[0] = model.LineTo, pt(s.To)
		case CurveTo:
			c.Op, c.Pts = model.CubicTo, [3]model.PathPoint{pt(s.Control1), pt(s.Control2), pt(s.To)}
			far = Point{max(far.X, s.Control1.X, s.Control2.X), max(far.Y, s.Control1.Y, s.Control2.Y)}
		case ClosePath:
			if open {
				sp.Commands = append(sp.Commands, model.PathCommand{Op: model.ClosePath})
				open = false
			}
			continue
		default:
			return nil, fmt.Errorf("kells: a step of a path of operation %d", s.Op)
		}
		if !open && c.Op != model.MoveTo {
			start := model.PathCommand{Op: model.MoveTo}
			if n := len(sp.Commands); n > 0 {
				start.Pts[0] = lastPoint(sp.Commands)
			}
			sp.Commands = append(sp.Commands, start)
		}
		open = true
		far = Point{max(far.X, s.To.X), max(far.Y, s.To.Y)}
		sp.Commands = append(sp.Commands, c)
	}
	if len(sp.Commands) == 0 {
		return nil, errEmptyPath
	}
	w, h := float64(size.Width), float64(size.Height)
	if w <= 0 && h <= 0 {
		w, h = float64(far.X), float64(far.Y)
	}
	return &model.Path{Width: max(w, 1), Height: max(h, 1), SubPaths: []model.SubPath{sp}}, nil
}

// lastPoint returns the point the commands end at: where a figure closed
// went back to, where another ended.
func lastPoint(cmds []model.PathCommand) model.PathPoint {
	for i, c := range slices.Backward(cmds) {
		switch c.Op {
		case model.MoveTo, model.LineTo:
			return c.Pts[0]
		case model.CubicTo:
			return c.Pts[2]
		case model.ClosePath:
			for j := i - 1; j >= 0; j-- {
				if cmds[j].Op == model.MoveTo {
					return cmds[j].Pts[0]
				}
			}
		}
	}
	return model.PathPoint{}
}

// addedPath gives sh, a shape AddShape added, the path p: a line, a path
// of no closed figure, takes no fill, as PowerPoint draws it.
func addedPath(sh *Shape, p *model.Path) {
	sh.model.Geometry = model.Geometry{Path: p}
	for _, c := range p.SubPaths[0].Commands {
		if c.Op == model.ClosePath {
			return
		}
	}
	sh.RemoveFill()
}

// pathFrame returns frame, of the size of path when it has neither width
// nor height.
func pathFrame(frame Rect, path *model.Path) Rect {
	if frame.Width <= 0 && frame.Height <= 0 {
		frame.Width, frame.Height = Length(math.Round(path.Width)), Length(math.Round(path.Height))
	}
	return frame
}

// AddFreeform adds a freeform shape in frame, in front of the other
// shapes, of the outline path draws from its top left corner, filled and
// outlined as AddShape fills and outlines shapes, but for a path of no
// closed figure, a line, which takes no fill, as PowerPoint draws it. A
// frame of no width nor height takes the size of the path, up to its
// farthest point. It fails for a path of no point.
func (s *Slide) AddFreeform(frame Rect, path Path) (*Shape, error) {
	p, err := modelPath(path, frame)
	if err != nil {
		return nil, err
	}
	sh := s.AddShape(Rectangle, pathFrame(frame, p))
	addedPath(sh, p)
	return sh, nil
}

// AddFreeform adds a freeform shape at the end of the paragraph, as
// AddShape adds a shape, of the outline path draws from the top left corner
// of frame, without fill when it closes no figure, which takes the size of
// the path when it has neither width nor height. It fails for a path of no
// point, and where AddShape fails.
func (p *Paragraph) AddFreeform(frame Rect, path Path) (*Shape, error) {
	mp, err := modelPath(path, frame)
	if err != nil {
		return nil, err
	}
	sh, err := p.AddShape(Rectangle, pathFrame(frame, mp))
	if err != nil {
		return nil, err
	}
	addedPath(sh, mp)
	return sh, nil
}

// AddFreeform adds a freeform shape over the cells of rng, as AddShape adds
// a shape, of the outline path draws from the top left corner of the cells,
// without fill when it closes no figure. It fails for a path of no point,
// and where AddShape fails.
func (s *Sheet) AddFreeform(rng string, path Path) (*Shape, error) {
	if _, err := modelPath(path, Rect{}); err != nil {
		return nil, err
	}
	sh, err := s.AddShape(Rectangle, rng)
	if err != nil {
		return nil, err
	}
	if err := sh.SetPath(path); err != nil {
		return nil, err
	}
	addedPath(sh, sh.model.Geometry.Path)
	return sh, nil
}

// SetPath makes a shape of a preset geometry, a rectangle or another, a
// freeform shape of the outline path draws from the top left corner of
// its frame, its adjust values gone. It fails for a path of no point, and
// for a text box, a line, a picture, a table or a group.
func (sh *Shape) SetPath(path Path) error {
	if sh.model.Kind != model.DrawnShape {
		return fmt.Errorf("kells: a path for a %v, which takes none", sh.Kind())
	}
	f := sh.Frame()
	p, err := modelPath(path, Rect{Width: max(f.Width, 1), Height: max(f.Height, 1)})
	if err != nil {
		return err
	}
	sh.model.Geometry = model.Geometry{Path: p}
	return nil
}

// Path returns the outline of a freeform shape, its points from the top
// left corner of its frame, the figures of all its parts one after the
// other; none for another shape.
func (sh *Shape) Path() Path {
	if sh.model.Kind != model.DrawnShape || sh.model.Geometry.Path == nil {
		return nil
	}
	f := sh.Frame() // that of its cells on a sheet
	p := geom.Stretch(*sh.model.Geometry.Path, float64(f.Width), float64(f.Height))
	pt := func(q model.PathPoint) Point { return Point{Length(math.Round(q.X)), Length(math.Round(q.Y))} }
	var out Path
	for _, sp := range p.SubPaths {
		for _, c := range sp.Commands {
			switch c.Op {
			case model.MoveTo:
				out.MoveTo(pt(c.Pts[0]))
			case model.LineTo:
				out.LineTo(pt(c.Pts[0]))
			case model.CubicTo:
				out.CurveTo(pt(c.Pts[0]), pt(c.Pts[1]), pt(c.Pts[2]))
			case model.ClosePath:
				out.Close()
			}
		}
	}
	return out
}
