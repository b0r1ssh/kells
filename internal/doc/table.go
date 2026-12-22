package doc

import (
	"slices"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// maxColumns is the most columns a table read keeps, as Word allows.
const maxColumns = 63

// build returns the blocks of the paragraphs read: those in tables make
// tables, those out of them are added split at their breaks.
func (rd *reader) build(paras []*rawPara) []model.Block {
	var blocks []model.Block
	for i := 0; i < len(paras); {
		if paras[i].x.depth() == 0 {
			rd.add(&blocks, paras[i])
			i++
			continue
		}
		j := i
		for j < len(paras) && paras[j].x.depth() > 0 {
			j++
		}
		rd.tables(&blocks, paras[i:j])
		i = j
	}
	rd.breaker.End(&blocks)
	return blocks
}

// add adds the paragraph rp to blocks, split at its breaks; not the mark
// of the end of a row, which holds no text, nor a paragraph skipped.
func (rd *reader) add(blocks *[]model.Block, rp *rawPara) {
	if !rp.x.ttp && !rp.x.innerTtp && !rp.skip {
		rd.breaker.Add(blocks, rp.p, rp.breaks)
	}
}

// rawRow is a row of a table read: the paragraphs of its cells, and the
// sprms of the mark that ends it, which format it.
type rawRow struct {
	cells [][]*rawPara
	sprms []byte
}

// tables adds to blocks the table of paras, paragraphs in tables: those of
// a cell end with a cell mark, the rows with the mark of the end of a row.
// The paragraphs of a nested table are those of the cell that holds it, as
// the docx reader reads them; those of a row no mark ends follow the table
// as they are, as LibreOffice reads them.
func (rd *reader) tables(blocks *[]model.Block, paras []*rawPara) {
	var rows []rawRow
	var row rawRow
	var cell []*rawPara
	for _, rp := range paras {
		outer := rp.x.depth() == 1
		if outer && rp.x.ttp {
			if len(cell) > 0 {
				row.cells = append(row.cells, cell)
				cell = nil
			}
			row.sprms = rp.sprms
			rows = append(rows, row)
			row = rawRow{}
			continue
		}
		cell = append(cell, rp)
		if outer && rp.mark == cellMark {
			row.cells = append(row.cells, cell)
			cell = nil
		}
	}
	if t := rd.table(rows); t != nil {
		rd.breaker.End(blocks)
		*blocks = append(*blocks, t)
	}
	for _, c := range append(row.cells, cell) {
		for _, rp := range c {
			rd.add(blocks, rp)
		}
	}
}

// cellParagraphs returns the paragraphs of a cell, split at their breaks.
func (rd *reader) cellParagraphs(paras []*rawPara) []*model.Paragraph {
	var blocks []model.Block
	for _, rp := range paras {
		rd.add(&blocks, rp)
	}
	rd.breaker.End(&blocks)
	ps := make([]*model.Paragraph, 0, len(blocks))
	for _, b := range blocks {
		ps = append(ps, b.(*model.Paragraph))
	}
	return ps
}

// tc is the format of a cell its row gives.
type tc struct {
	firstMerged, merged    bool // of a legacy horizontal merge
	vertMerge, vertRestart bool
	borders                [4]model.Border // top, left, bottom, right
	hasBorder              [4]bool
	fill                   model.Opt[model.Color]
}

// tap is the format of a row.
type tap struct {
	centers []int // the edges of its cells, in twips
	tcs     []tc
	gapHalf int
	// borders are those of the table: top, left, bottom, right, between
	// the rows and between the columns.
	borders [6]model.Border
}

// readTap reads the table sprms of grpprl.
func readTap(grpprl []byte) tap {
	var t tap
	cell := func(i int) *tc {
		if i < 0 || i >= maxColumns {
			return nil
		}
		for len(t.tcs) <= i {
			t.tcs = append(t.tcs, tc{})
		}
		return &t.tcs[i]
	}
	// cells calls fn on the cells from the first byte of arg to the
	// second, excluded.
	cells := func(arg []byte, fn func(c *tc)) {
		for i := int(binx.U8(arg, 0)); i < min(int(binx.U8(arg, 1)), maxColumns); i++ {
			fn(cell(i))
		}
	}
	eachSprm(grpprl, func(op uint16, arg []byte) {
		switch op {
		case sprmTDefTable:
			// The edges of the cells, then a TC80 for each.
			n := min(int(binx.U8(arg, 0)), maxColumns)
			t.centers, t.tcs = t.centers[:0], nil
			for i := 0; i <= n; i++ {
				t.centers = append(t.centers, int(binx.I16(arg, 1+2*i)))
			}
			off := 1 + 2*(n+1)
			for i := range n {
				c, b := cell(i), binx.Bytes(arg, off+20*i, 20)
				if len(b) < 20 {
					continue
				}
				f := binx.U16(b, 0)
				c.firstMerged, c.merged = f&1 != 0, f&2 != 0
				c.vertMerge, c.vertRestart = f&0x20 != 0, f&0x40 != 0
				for side := range 4 {
					c.borders[side], c.hasBorder[side] = brc80(b[4+4*side:])
				}
			}
		case sprmTDxaLeft:
			if len(t.centers) > 0 {
				shift := int(binx.I16(arg, 0)) - (t.centers[0] + t.gapHalf)
				for i := range t.centers {
					t.centers[i] += shift
				}
			}
		case sprmTDxaGapHalf:
			v := int(binx.I16(arg, 0))
			if len(t.centers) > 0 {
				t.centers[0] += t.gapHalf - v
			}
			t.gapHalf = v
		case sprmTTableBorders80:
			for i := range 6 {
				t.borders[i], _ = brc80(binx.Bytes(arg, 4*i, 4))
			}
		case sprmTTableBorders:
			for i := range 6 {
				t.borders[i], _ = brc(binx.Bytes(arg, 8*i, 8))
			}
		case sprmTSetBrc80, sprmTSetBrc:
			var b model.Border
			var ok bool
			if op == sprmTSetBrc80 {
				b, ok = brc80(binx.Bytes(arg, 3, 4))
			} else {
				b, ok = brc(binx.Bytes(arg, 3, 8))
			}
			if !ok {
				return
			}
			sides := binx.U8(arg, 2)
			cells(arg, func(c *tc) {
				for side := range 4 {
					if sides&(1<<side) != 0 {
						c.borders[side], c.hasBorder[side] = b, true
					}
				}
			})
		case sprmTDefTableShd80:
			for i := 0; 2*i+2 <= len(arg); i++ {
				if c := cell(i); c != nil {
					c.fill = shd80(binx.U16(arg, 2*i))
				}
			}
		case sprmTDefTableShd, sprmTDefTableShd2nd, sprmTDefTableShd3rd:
			first := map[uint16]int{sprmTDefTableShd: 0, sprmTDefTableShd2nd: 22, sprmTDefTableShd3rd: 44}[op]
			for i := 0; 10*i+10 <= len(arg); i++ {
				if c := cell(first + i); c != nil {
					c.fill = shd(arg[10*i : 10*i+10])
				}
			}
		case sprmTSetShd:
			fill := shd(binx.Bytes(arg, 2, 10))
			cells(arg, func(c *tc) { c.fill = fill })
		case sprmTVertMerge:
			if c := cell(int(binx.U8(arg, 0))); c != nil {
				v := binx.U8(arg, 1)
				c.vertMerge, c.vertRestart = v != 0, v == 3
			}
		}
	})
	return t
}

// borderStyle returns the border style of the brcType typ, of width in
// eighths of a point, as the docx reader reads the lines of Word: the
// nearest for the lines kells has not.
func borderStyle(typ, width byte) model.BorderStyle {
	switch typ {
	case 0, 0xFF:
		return model.NoBorder
	case 3, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 21:
		return model.BorderDouble
	case 6:
		return model.BorderDotted
	case 7, 8, 9, 22, 23:
		return model.BorderDashed
	}
	switch {
	case width <= 8:
		return model.BorderThin
	case width <= 14:
		return model.BorderMedium
	}
	return model.BorderThick
}

// brc80 returns the border of a Brc80, and whether it sets one: 0, and
// 0xFFFFFFFF, set none. The automatic color is black.
func brc80(b []byte) (model.Border, bool) {
	if len(b) < 4 || binx.U32(b, 0) == 0 || binx.U32(b, 0) == 0xFFFFFFFF {
		return model.Border{}, false
	}
	return model.Border{Style: borderStyle(b[1], b[0]), Color: ico(int(b[2])).Value}, true
}

// brc returns the border of a Brc, and whether it sets one.
func brc(b []byte) (model.Border, bool) {
	if len(b) < 8 || binx.U32(b, 4) == 0 || binx.U32(b, 0) == 0xFFFFFFFF && binx.U32(b, 4) == 0xFFFFFFFF {
		return model.Border{}, false
	}
	return model.Border{Style: borderStyle(b[5], b[4]), Color: colorRef(b, 0).Value}, true
}

// table returns the table of rows, nil for none. Its grid holds the edges
// of the cells of all its rows; a cell spans the columns between its
// edges, and the rows of the cells under it that continue it.
func (rd *reader) table(rows []rawRow) *model.Table {
	if len(rows) == 0 {
		return nil
	}
	taps := make([]tap, len(rows))
	var edges []int
	for i, r := range rows {
		taps[i] = readTap(r.sprms)
		edges = append(edges, taps[i].centers...)
	}
	slices.Sort(edges)
	edges = slices.Compact(edges)
	cols := min(max(len(edges)-1, 1), maxColumns)
	col := func(x int) int {
		i, _ := slices.BinarySearch(edges, x)
		return i
	}
	t := &model.Table{Cells: make([][]model.TableCell, len(rows))}
	if len(edges) == cols+1 {
		for i := 1; i < len(edges); i++ {
			t.ColumnWidths = append(t.ColumnWidths, int64(max(edges[i]-edges[i-1], 0))*model.Twip)
		}
	}
	// open is the merged range each cell above continues down: its index
	// in t.Merges, by column, of the row above.
	open := map[int]int{}
	for ri, r := range rows {
		t.Cells[ri] = make([]model.TableCell, cols)
		tp := &taps[ri]
		c0, below := 0, map[int]int{}
		if len(tp.centers) > 0 {
			c0 = col(tp.centers[0])
		}
		// prev is the column of the cell before, -1 for none, prevMerge
		// the range it starts, -1 for none, and prevTC its format.
		prev, prevMerge, prevTC := -1, -1, tc{}
		for k, paras := range r.cells {
			var f tc
			if k < len(tp.tcs) {
				f = tp.tcs[k]
			}
			span := 1
			if k+1 < len(tp.centers) {
				span = col(tp.centers[k+1]) - col(tp.centers[k])
			}
			if span <= 0 || c0 >= cols {
				continue // a cell of no width, or out of the grid
			}
			last := min(c0+span, cols) - 1
			switch mi, ok := open[c0]; {
			case f.merged && !f.firstMerged && prev >= 0:
				// A legacy horizontal merge: the cell continues the one
				// before it.
				if prevMerge < 0 {
					t.Merges = append(t.Merges, model.CellRange{Top: ri, Left: prev, Bottom: ri, Right: last})
					prevMerge = len(t.Merges) - 1
				}
				t.Merges[prevMerge].Right = last
				rd.cellBorders(t, ri, prev, last, prevTC, tp, true)
				c0 = last + 1
				continue
			case f.vertMerge && !f.vertRestart && ok && t.Merges[mi].Right == last:
				// The cell continues the one above.
				t.Merges[mi].Bottom = ri
				below[c0] = mi
				rd.cellBorders(t, ri, c0, last, f, tp, false)
				prev, prevMerge, prevTC = -1, -1, f
				c0 = last + 1
				continue
			}
			cell := &t.Cells[ri][c0]
			cell.Paragraphs, cell.Fill = rd.cellParagraphs(paras), f.fill
			rd.cellBorders(t, ri, c0, last, f, tp, true)
			prev, prevMerge, prevTC = c0, -1, f
			if last > c0 || f.vertRestart {
				t.Merges = append(t.Merges, model.CellRange{Top: ri, Left: c0, Bottom: ri, Right: last})
				prevMerge = len(t.Merges) - 1
				if f.vertRestart {
					below[c0] = prevMerge
				}
			}
			c0 = last + 1
		}
		open = below
	}
	// A range that merges one cell is none.
	t.Merges = slices.DeleteFunc(t.Merges, func(m model.CellRange) bool { return m.Bottom == m.Top && m.Right == m.Left })
	if len(t.Merges) == 0 {
		t.Merges = nil
	}
	return t
}

// cellBorders gives the cells of row ri from column first to last, those
// of a cell of format f, their borders: the left of the first, the right
// of the last, the top and the bottom of each; those of the table tp where
// the cell sets none. top tells the first row of a merged range, which
// has a top; the row above another has no bottom inside the range.
func (rd *reader) cellBorders(t *model.Table, ri, first, last int, f tc, tp *tap, top bool) {
	rows, cols := len(t.Cells), len(t.Cells[ri])
	side := func(i, c int) model.Border {
		if f.hasBorder[i] {
			return f.borders[i]
		}
		switch {
		case i == 0 && ri == 0, i == 2 && ri == rows-1, i == 1 && c == 0, i == 3 && c == cols-1:
			return tp.borders[i]
		case i == 0 || i == 2:
			return tp.borders[4]
		}
		return tp.borders[5]
	}
	row := t.Cells[ri]
	row[first].Left, row[last].Right = side(1, first), side(3, last)
	for c := first; c <= last; c++ {
		if top {
			row[c].Top = side(0, c)
		}
		row[c].Bottom = side(2, c)
		if !top && ri > 0 {
			t.Cells[ri-1][c].Bottom = model.Border{}
		}
	}
}
