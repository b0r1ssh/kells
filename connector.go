package kells

import (
	"errors"
	"fmt"
	"math"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// The presets of the connectors AddConnector and AddShape add.
const (
	elbowPreset  = "bentConnector3"
	curvedPreset = "curvedConnector3"
)

// connectorKind returns the kind of a line of the geometry g: an elbow or
// a curved connector, or a straight line.
func connectorKind(g model.Geometry) ShapeKind {
	switch {
	case len(g.Preset) > 4 && g.Preset[:4] == "bent":
		return ElbowConnector
	case len(g.Preset) > 6 && g.Preset[:6] == "curved":
		return CurvedConnector
	}
	return Line
}

// AddConnector adds a connector of kind, Line, ElbowConnector or
// CurvedConnector, from the shape from to the shape to, in front of the
// other shapes, in blue as PowerPoint draws lines: between the two
// connection sites of the shapes nearest each other, which office suites
// keep it on as they move the shapes. It fails for another kind, and for
// shapes it cannot join: SetConnections says which.
func (s *Slide) AddConnector(kind ShapeKind, from, to *Shape) (*Shape, error) {
	if kind != Line && kind != ElbowConnector && kind != CurvedConnector {
		return nil, fmt.Errorf("kells: a connector of kind %v", kind)
	}
	sh := &Shape{model: newShape(kind, Rect{}), in: &s.model.Shapes, pres: s.pres}
	if err := sh.SetConnections(from, to); err != nil {
		return nil, err
	}
	s.model.Shapes = append(s.model.Shapes, sh.model)
	return sh, nil
}

// AddConnector adds a connector of kind, Line, ElbowConnector or
// CurvedConnector, from the shape from to the shape to, in front of the
// other drawings of the sheet, as Slide.AddConnector adds one, over the
// cells under it.
func (s *Sheet) AddConnector(kind ShapeKind, from, to *Shape) (*Shape, error) {
	if kind != Line && kind != ElbowConnector && kind != CurvedConnector {
		return nil, fmt.Errorf("kells: a connector of kind %v", kind)
	}
	sh := &Shape{model: newShape(kind, Rect{}), sheet: s.model, in: &s.model.Drawings}
	if err := sh.SetConnections(from, to); err != nil {
		return nil, err
	}
	s.model.Drawings = append(s.model.Drawings, sh.model)
	return sh, nil
}

// errNotConnector is the error of joining a shape that is no line.
var errNotConnector = errors.New("kells: only a line or a connector joins shapes")

// SetConnections joins a line or a connector to the shape start at its
// start and the shape end at its end, between the connection sites of the
// two nearest each other, from which it then runs; nil leaves an end free,
// where it is. It fails for another shape, and for a shape it cannot
// join: a line, a group or a table, one in a group, or one of another
// slide or sheet.
func (sh *Shape) SetConnections(start, end *Shape) error {
	if sh.model.Kind != model.LineShape {
		return errNotConnector
	}
	for _, t := range []*Shape{start, end} {
		if t == nil {
			continue
		}
		switch {
		case t.model.Kind == model.LineShape || t.model.Kind == model.GroupShape || t.model.Kind == model.TableShape:
			return fmt.Errorf("kells: a connector joins no %v", t.Kind())
		case t.group != nil || t.in == nil || t.in != sh.in:
			return errors.New("kells: a connector joins the shapes of its slide or its sheet, out of groups")
		}
	}
	a, b := sh.Endpoints()
	sa, sb := sitesOf(start), sitesOf(end)
	ia, ib := -1, -1
	// The sites nearest each other, or each nearest the free end.
	best := math.Inf(1)
	for i, p := range sa {
		for j, q := range sb {
			if d := math.Hypot(p.At.X-q.At.X, p.At.Y-q.At.Y); d < best {
				best, ia, ib = d, i, j
			}
		}
	}
	if start != nil && end == nil {
		ia = geom.NearestSite(sa, model.PathPoint{X: float64(b.X), Y: float64(b.Y)})
	}
	if end != nil && start == nil {
		ib = geom.NearestSite(sb, model.PathPoint{X: float64(a.X), Y: float64(a.Y)})
	}
	sh.model.Start, sh.model.End = model.Connection{}, model.Connection{}
	vertical := false
	if ia >= 0 {
		sh.model.Start = model.Connection{Shape: start.model, Site: ia}
		a = Point{Length(math.Round(sa[ia].At.X)), Length(math.Round(sa[ia].At.Y))}
		vertical = math.Mod(math.Abs(sa[ia].Angle), 180) == 90
	}
	if ib >= 0 {
		sh.model.End = model.Connection{Shape: end.model, Site: ib}
		b = Point{Length(math.Round(sb[ib].At.X)), Length(math.Round(sb[ib].At.Y))}
	}
	sh.route(a, b, vertical)
	return nil
}

// sitesOf returns the connection sites of sh where they are on its slide
// or its sheet, and the angles at which connectors leave them; none for
// nil.
func sitesOf(sh *Shape) []geom.Site {
	if sh == nil {
		return nil
	}
	return geom.PlacedSites(sh.model, modelRect(sh.Frame()))
}

// route makes the connector sh run from a to b: across its frame, or, for
// a connector that leaves a site up or down, vertical, across its frame
// turned a quarter turn, as PowerPoint draws it.
func (sh *Shape) route(a, b Point, vertical bool) {
	sh.model.Rotation = 0
	if !vertical || sh.model.Geometry.Preset == "" {
		sh.setEndpoints(a, b)
		return
	}
	abs := func(v Length) Length { return max(v, -v) }
	cx, cy := (a.X+b.X)/2, (a.Y+b.Y)/2
	w, h := abs(b.Y-a.Y), abs(b.X-a.X)
	sh.SetFrame(Rect{X: cx - w/2, Y: cy - h/2, Width: w, Height: h})
	// The start of the frame, its top left corner, turned clockwise about
	// its center, lands at its top right: mirrored to land at a.
	sh.model.FlipH, sh.model.FlipV = a.Y > cy, a.X < cx
	sh.model.Rotation = model.FullTurn / 4
}

// Connections returns the shapes a line joins at its start and at its
// end, a connector: nil for a free end, and for another shape.
func (sh *Shape) Connections() (start, end *Shape) {
	return sh.joined(sh.model.Start), sh.joined(sh.model.End)
}

// joined returns the shape the connection c of sh joins, nil for none.
func (sh *Shape) joined(c model.Connection) *Shape {
	if c.Shape == nil {
		return nil
	}
	root := sh.root()
	if root == nil {
		return nil
	}
	in, group := holder(root, c.Shape, nil, 0)
	if in == nil {
		return nil
	}
	return &Shape{model: c.Shape, doc: sh.doc, sheet: sh.sheet, in: in, group: group, pres: sh.pres}
}

// root returns the list of the shapes of the slide or the sheet of sh.
func (sh *Shape) root() *[]*model.Shape {
	switch {
	case sh.sheet != nil:
		return &sh.sheet.Drawings
	case sh.group == nil && sh.pres != nil:
		return sh.in
	case sh.pres != nil:
		for _, s := range sh.pres.Slides {
			for m := range model.AllShapes(s.Shapes) {
				if m == sh.model {
					return &s.Shapes
				}
			}
		}
	}
	return nil
}

// holder returns the list of shapes that holds sh, among those of list and
// their groups, and the group it is of, nil for list itself.
func holder(list *[]*model.Shape, sh, group *model.Shape, depth int) (*[]*model.Shape, *model.Shape) {
	for _, m := range *list {
		if m == sh {
			return list, group
		}
		if m.Kind == model.GroupShape && depth < model.MaxGroupDepth {
			if in, g := holder(&m.Shapes, sh, m, depth+1); in != nil {
				return in, g
			}
		}
	}
	return nil, nil
}
