package kells

import (
	"fmt"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// members returns the shapes of the list in, in its order, back to front,
// and their places in it. It fails for fewer than two shapes, for a shape
// that is not in the list and for a placeholder.
func members(in []*model.Shape, shapes []*Shape) ([]*model.Shape, []int, error) {
	if len(shapes) < 2 {
		return nil, nil, fmt.Errorf("kells: a group of %d shapes, which needs two at least", len(shapes))
	}
	var places []int
	for _, sh := range shapes {
		i := -1
		if sh != nil && sh.group == nil {
			i = slices.Index(in, sh.model)
		}
		if i < 0 {
			return nil, nil, fmt.Errorf("kells: a shape to group that is not one of those it is grouped with")
		}
		if sh.model.Placeholder != model.NoPlaceholder {
			return nil, nil, fmt.Errorf("kells: a %v to group, a placeholder", sh.Placeholder())
		}
		if !slices.Contains(places, i) {
			places = append(places, i)
		}
	}
	slices.Sort(places)
	ms := make([]*model.Shape, len(places))
	for k, i := range places {
		ms[k] = in[i]
	}
	return ms, places, nil
}

// newGroup returns the group of the shapes ms, whose frames are frames:
// over the rectangle they span, their frames from its top left corner.
func newGroup(ms []*model.Shape, frames []model.Rect) *model.Shape {
	for i, sh := range ms {
		sh.Frame = frames[i]
	}
	return model.GroupOf(ms)
}

// regroup puts g in the list in in place of the shapes at places, sorted:
// where the frontmost of them was.
func regroup(in *[]*model.Shape, places []int, g *model.Shape) {
	front := places[len(places)-1]
	for _, i := range slices.Backward(places) {
		*in = slices.Delete(*in, i, i+1)
	}
	at := front - (len(places) - 1)
	*in = slices.Insert(*in, at, g)
}

// GroupShapes groups shapes of the slide, of the layout or of the master, two at
// least, which then move as one: the group goes where the frontmost of them was, over
// the rectangle they span, and they keep their order. It fails for fewer than two
// shapes, for a shape that is not one of those Shapes returns, and for a placeholder,
// which PowerPoint keeps out of groups.
func (pg page) GroupShapes(shapes ...*Shape) (*Shape, error) {
	ms, places, err := members(*pg.shapes(), shapes)
	if err != nil {
		return nil, err
	}
	frames := make([]model.Rect, len(ms))
	for i, sh := range ms {
		frames[i] = sh.Frame
	}
	g := newGroup(ms, frames)
	regroup(pg.shapes(), places, g)
	return pg.shape(g), nil
}

// GroupShapes groups drawings of the sheet, two at least, as
// Slide.GroupShapes does: the group moves and resizes with the cells under
// the rectangle they span.
func (s *Sheet) GroupShapes(shapes ...*Shape) (*Shape, error) {
	ms, places, err := members(s.model.Drawings, shapes)
	if err != nil {
		return nil, err
	}
	frames := make([]model.Rect, len(ms))
	for i, sh := range ms {
		frames[i] = sheetFrame(s.model, sh)
	}
	g := newGroup(ms, frames)
	for _, sh := range ms {
		sh.Cells = model.CellAnchor{}
	}
	g.Cells = model.CellAnchor{
		From: s.model.PointAt(g.Frame.X, g.Frame.Y, model.ExcelColumnWidth, model.ExcelRowHeight),
		To:   s.model.PointAt(g.Frame.X+g.Frame.Width, g.Frame.Y+g.Frame.Height, model.ExcelColumnWidth, model.ExcelRowHeight),
	}
	regroup(&s.model.Drawings, places, g)
	return s.shape(g), nil
}

// GroupShapes groups floating drawings of the paragraph, two at least,
// placed from the same anchor, as Slide.GroupShapes does: the group takes
// the place in the text, the wrap and the order among the drawings of the
// first of them. It fails for fewer than two drawings, for a drawing that
// is not one of the paragraph or is in the line of its text, and for
// drawings placed from different anchors.
func (p *Paragraph) GroupShapes(shapes ...*Shape) (*Shape, error) {
	var runs []*model.Shape
	for _, r := range p.model.Runs {
		if r.Shape != nil {
			runs = append(runs, r.Shape)
		}
	}
	ms, _, err := members(runs, shapes)
	if err != nil {
		return nil, err
	}
	frames := make([]model.Rect, len(ms))
	for i, sh := range ms {
		if sh.Wrap == model.WrapInline {
			return nil, fmt.Errorf("kells: a %v in the line of the text to group: float it with SetWrap", (&Shape{model: sh}).Kind())
		}
		if sh.Across.From != ms[0].Across.From || sh.Down.From != ms[0].Down.From {
			return nil, fmt.Errorf("kells: drawings to group placed from different anchors")
		}
		frames[i] = sh.Frame
	}
	first := *ms[0]
	g := newGroup(ms, frames)
	g.Wrap, g.Across, g.Down, g.Z = first.Wrap, model.Placement{From: first.Across.From}, model.Placement{From: first.Down.From}, first.Z
	kept := false // the run of the first drawing, which the group takes
	p.model.Runs = slices.DeleteFunc(p.model.Runs, func(r *model.Run) bool {
		if r.Shape == nil || !slices.Contains(ms, r.Shape) {
			return false
		}
		if !kept {
			kept = true
			return false
		}
		return true
	})
	for i, r := range p.model.Runs {
		if r.Shape == ms[0] {
			p.model.Runs[i].Shape = g
		}
	}
	return p.drawing(g), nil
}

// Shapes returns the shapes of a group, from back to front, their frames
// from the top left corner of the frame of the group; nil for the other
// shapes.
func (sh *Shape) Shapes() []*Shape {
	if sh.model.Kind != model.GroupShape {
		return nil
	}
	shapes := make([]*Shape, len(sh.model.Shapes))
	for i, m := range sh.model.Shapes {
		shapes[i] = &Shape{themed: sh.themed, model: m, doc: sh.doc, sheet: sh.sheet, in: &sh.model.Shapes, group: sh.model, pres: sh.pres}
	}
	return shapes
}

// Ungroup undoes a group: its shapes take its place, where it is, in its
// order, and in the text of a document its wrap. It returns them. It fails
// for a shape that is no group, or no longer where it was.
func (sh *Shape) Ungroup() ([]*Shape, error) {
	g := sh.model
	if g.Kind != model.GroupShape {
		return nil, fmt.Errorf("kells: ungrouping a %v", sh.Kind())
	}
	origin := g.Frame
	if sh.sheet != nil && sh.group == nil {
		origin = sheetFrame(sh.sheet, g)
	}
	ms := g.Shapes
	shapes := make([]*Shape, len(ms))
	for i, m := range ms {
		m.Frame.X += origin.X
		m.Frame.Y += origin.Y
		shapes[i] = &Shape{themed: sh.themed, model: m, doc: sh.doc, sheet: sh.sheet, in: sh.in, group: sh.group, pres: sh.pres}
	}
	undo := func() {
		for _, m := range ms {
			m.Frame.X -= origin.X
			m.Frame.Y -= origin.Y
		}
	}
	if sh.in == nil {
		if !sh.ungroupText(ms) {
			undo()
			return nil, fmt.Errorf("kells: ungrouping a group that is no longer in the document")
		}
		return shapes, nil
	}
	i := slices.Index(*sh.in, g)
	if i < 0 {
		undo()
		return nil, fmt.Errorf("kells: ungrouping a group that is no longer where it was")
	}
	if sh.sheet != nil && sh.group == nil {
		for _, m := range ms {
			f := m.Frame
			m.Cells = model.CellAnchor{
				From: sh.sheet.PointAt(f.X, f.Y, model.ExcelColumnWidth, model.ExcelRowHeight),
				To:   sh.sheet.PointAt(f.X+f.Width, f.Y+f.Height, model.ExcelColumnWidth, model.ExcelRowHeight),
				Move: g.Cells.Move,
			}
		}
	}
	*sh.in = slices.Insert(slices.Delete(*sh.in, i, i+1), i, ms...)
	g.Shapes = nil
	return shapes, nil
}

// ungroupText puts the shapes ms of the group, a drawing of the text of a
// document, in its run, each a run of its own of its wrap, its anchor and
// its order. It reports whether it found the group.
func (sh *Shape) ungroupText(ms []*model.Shape) bool {
	g := sh.model
	found := false
	for _, blocks := range sh.doc.Texts() {
		model.BlockParagraphs(blocks, func(p *model.Paragraph) {
			for i, r := range p.Runs {
				if found || r.Shape != g {
					continue
				}
				runs := make([]*model.Run, len(ms))
				for k, m := range ms {
					m.Wrap, m.Across, m.Down, m.Z = g.Wrap, g.Across, g.Down, g.Z
					runs[k] = &model.Run{Shape: m}
				}
				p.Runs = slices.Insert(slices.Delete(p.Runs, i, i+1), i, runs...)
				found = true
				return
			}
		})
	}
	if found {
		g.Shapes = nil
	}
	return found
}
