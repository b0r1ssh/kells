package ppt

import (
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The properties of tables and of the lines of their borders read.
const (
	propTableProperties = 0x039F // of a group: bit 0 makes it a table
	propLineStyle       = 0x01CD // a line simple, double or triple
	propLineDashing     = 0x01CE // a line solid, dashed or dotted
)

// The bounds of a table read, those of PowerPoint.
const (
	maxColumns = 75
	maxCells   = 10000
)

// tableCell is a cell of a table as its group holds it: a rectangle, its
// anchor in the space of the group, its paragraphs and its fill.
type tableCell struct {
	a     [4]int32
	paras []*model.Paragraph
	fill  model.Opt[model.CellFill]
}

// rule is a line of the group of a table: a border of the cells along it.
type rule struct {
	a      [4]int32
	border model.Border
}

// table returns the table of the group of shape self, of children kids,
// placed at frame, its shapes in the space m: PowerPoint stores a table
// as a group of a rectangle per cell, whose edges give the grid, and of
// lines for the borders. It returns nil for a group that makes no table.
func (sc *scope) table(self *sp, kids []record, frame model.Rect, m space) *model.Shape {
	var cells, odd []tableCell
	var rules []rule
	for _, k := range kids {
		if k.Type != msbin.RecSpContainer {
			continue
		}
		s := parseSp(k)
		if !s.hasChild || s.flags&fspDeleted != 0 {
			continue
		}
		if s.typ == sptLine {
			if b, ok := sc.border(s); ok {
				rules = append(rules, rule{s.child, b})
			}
			continue
		}
		var look model.Shape
		msbin.Paint(&look, s.props, sc.scheme, nil, true, false)
		c := tableCell{a: s.child}
		if g := sc.textOf(s); g != nil {
			c.paras = sc.paragraphs(g)
			sc.settle(c.paras, g.typ, sc.shapeText(model.TableShape))
		}
		if look.HasFill {
			c.fill = model.Some(look.OfCell())
		}
		if self.hasGroup && !within(c.a, self.group) {
			// Some files hold a cell whose anchor is off the table: it may
			// not add rows, and takes a free place below.
			odd = append(odd, c)
			continue
		}
		cells = append(cells, c)
	}
	if len(cells) == 0 {
		cells, odd = odd, nil
	}
	if len(cells) == 0 {
		return nil
	}
	xv, yv := make([]int32, 0, 2*len(cells)), make([]int32, 0, 2*len(cells))
	for _, c := range cells {
		xv = append(xv, c.a[0], c.a[2])
		yv = append(yv, c.a[1], c.a[3])
	}
	xs, ys := edges(xv), edges(yv)
	rows, cols := len(ys)-1, len(xs)-1
	if rows < 1 || cols < 1 || cols > maxColumns || rows*cols > maxCells {
		return nil
	}
	t := &model.Table{Cells: make([][]model.TableCell, rows)}
	for i := range t.Cells {
		t.Cells[i] = make([]model.TableCell, cols)
	}
	used := make([]bool, rows*cols)
	free := func(r0, r1, c0, c1 int) bool {
		for r := r0; r < r1; r++ {
			for k := c0; k < c1; k++ {
				if used[r*cols+k] {
					return false
				}
			}
		}
		return true
	}
	put := func(c tableCell, r0, r1, c0, c1 int) {
		for r := r0; r < r1; r++ {
			for k := c0; k < c1; k++ {
				used[r*cols+k] = true
			}
		}
		if r1-r0 > 1 || c1-c0 > 1 {
			t.Merges = append(t.Merges, model.CellRange{Top: r0, Left: c0, Bottom: r1 - 1, Right: c1 - 1})
		}
		t.Cells[r0][c0].Paragraphs, t.Cells[r0][c0].Fill = c.paras, c.fill
	}
	for _, c := range cells {
		r0, r1 := snap(ys, c.a[1]), snap(ys, c.a[3])
		c0, c1 := snap(xs, c.a[0]), snap(xs, c.a[2])
		switch {
		case c1 <= c0:
		case r1 <= r0 || !free(r0, r1, c0, c1):
			odd = append(odd, c)
		default:
			put(c, r0, r1, c0, c1)
		}
	}
	// A cell that its anchor does not place takes the first free row of
	// its columns: the cells of a table tile it, so that row is the only
	// one it can be of.
	for _, c := range odd {
		c0, c1 := snap(xs, c.a[0]), snap(xs, c.a[2])
		if c1 <= c0 {
			continue
		}
		for r := range rows {
			if free(r, r+1, c0, c1) {
				put(c, r, r+1, c0, c1)
				break
			}
		}
	}
	borders(t, rules, xs, ys)
	widths := make([]int64, cols)
	alike := true
	for i := range widths {
		widths[i] = round(m.ax * float64(xs[i+1]-xs[i]))
		alike = alike && abs(widths[i]-frame.Width/int64(cols)) <= int64(cols)
	}
	if !alike {
		t.ColumnWidths = widths
	}
	return &model.Shape{Kind: model.TableShape, Frame: frame, Table: sc.styleTable(t, self), Alt: self.props[msbin.PropDescription].Text()}
}

// borders gives the cells of t the borders of the lines rules along the
// edges xs and ys of its grid: those of the cells on either side.
func borders(t *model.Table, rules []rule, xs, ys []int32) {
	rows, cols := len(ys)-1, len(xs)-1
	// The tolerance of the lines along the edges, a thousandth of the
	// table, as rounding moves them.
	tolX := (int64(xs[cols]) - int64(xs[0])) / 1000
	tolY := (int64(ys[rows]) - int64(ys[0])) / 1000
	near := func(a, b int32, tol int64) bool { return abs(int64(a)-int64(b)) <= tol }
	for _, r := range rules {
		x0, x1 := min(r.a[0], r.a[2]), max(r.a[0], r.a[2])
		y0, y1 := min(r.a[1], r.a[3]), max(r.a[1], r.a[3])
		switch {
		case near(y0, y1, tolY): // across: the bottom of the cells above, the top of those below
			i := snap(ys, y0)
			if !near(ys[i], y0, tolY) {
				continue
			}
			for k := range cols {
				if int64(xs[k]) < int64(x0)-tolX || int64(xs[k+1]) > int64(x1)+tolX {
					continue
				}
				if i < rows {
					t.Cells[i][k].Top = model.Some(r.border)
				}
				if i > 0 {
					t.Cells[i-1][k].Bottom = model.Some(r.border)
				}
			}
		case near(x0, x1, tolX): // down: the right of the cells left of it, the left of those right of it
			k := snap(xs, x0)
			if !near(xs[k], x0, tolX) {
				continue
			}
			for i := range rows {
				if int64(ys[i]) < int64(y0)-tolY || int64(ys[i+1]) > int64(y1)+tolY {
					continue
				}
				if k < cols {
					t.Cells[i][k].Left = model.Some(r.border)
				}
				if k > 0 {
					t.Cells[i][k-1].Right = model.Some(r.border)
				}
			}
		}
	}
}

// border returns the border the line s draws, and false for a line not
// drawn.
func (sc *scope) border(s *sp) (model.Border, bool) {
	var look model.Shape
	msbin.Paint(&look, s.props, sc.scheme, nil, false, true)
	if !look.HasLine {
		return model.Border{}, false
	}
	b := model.Border{Style: model.BorderThick, Color: look.Line}
	switch {
	case look.LineWidth <= model.Point:
		b.Style = model.BorderThin
	case look.LineWidth <= 2*model.Point:
		b.Style = model.BorderMedium
	}
	val := func(id uint16) uint32 {
		if p, ok := s.props[id]; ok && p.Complex == nil {
			return p.Value
		}
		return 0
	}
	switch d := val(propLineDashing); {
	case val(propLineStyle) != 0: // double, thick and thin, triple
		b.Style = model.BorderDouble
	case d == 2 || d == 5: // dots of the system, or round dots
		b.Style = model.BorderDotted
	case d != 0:
		b.Style = model.BorderDashed
	}
	return b, true
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// within reports whether the anchor a lies in the space g, give or take a
// hundredth of its size.
func within(a, g [4]int32) bool {
	tx := (int64(g[2]) - int64(g[0])) / 100
	ty := (int64(g[3]) - int64(g[1])) / 100
	return int64(a[0]) >= int64(g[0])-tx && int64(a[2]) <= int64(g[2])+tx &&
		int64(a[1]) >= int64(g[1])-ty && int64(a[3]) <= int64(g[3])+ty
}

// edges returns the distinct values of v, sorted: the edges of a grid,
// each exactly where the anchors give it, as LibreOffice reads them, since
// rows PowerPoint sizes to their text may be a master unit high.
func edges(v []int32) []int32 {
	slices.Sort(v)
	return slices.Compact(v)
}

// snap returns the index of the edge of edges nearest x.
func snap(edges []int32, x int32) int {
	i, _ := slices.BinarySearch(edges, x)
	best := min(i, len(edges)-1)
	if i > 0 && (i == len(edges) || int64(x)-int64(edges[i-1]) < int64(edges[i])-int64(x)) {
		best = i - 1
	}
	return best
}
