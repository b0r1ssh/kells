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
		if rp.next != model.NoBreak {
			rd.breaker.Break(blocks, rp.next)
		}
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
	start := rd.breaker.Take(blocks)
	if t := rd.table(rows); t != nil {
		*blocks = append(*blocks, t)
		model.StartAt(blocks, len(*blocks)-1, start)
	} else {
		rd.breaker.Break(blocks, start)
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
	sides                  [4]model.Opt[model.Border] // top, left, bottom, right
	fill                   model.Opt[model.Color]
}

// tap is the format of a row.
type tap struct {
	centers []int // the edges of its cells, in twips
	tcs     []tc
	gapHalf int
	lines   [model.PartLines]model.Opt[model.Border] // those of the table
	header  bool                                     // it repeats on each page
	istd    int                                      // the style of the table
	look    model.TableLook
	props   int // where the Data stream keeps what the row sets itself, -1 for nowhere
}

// readTap reads the table sprms of grpprl.
func readTap(grpprl []byte) tap {
	t := tap{props: -1}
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
			// The edges of the cells, then a TC80 for each. A change
			// tracked defines the cells again up to the last it changes:
			// the others, and the fills, stay as they were.
			n := min(int(binx.U8(arg, 0)), maxColumns)
			if n != len(t.centers)-1 {
				t.tcs = nil
			}
			t.centers = t.centers[:0]
			for i := 0; i <= n; i++ {
				t.centers = append(t.centers, int(binx.I16(arg, 1+2*i)))
			}
			off := 1 + 2*(n+1)
			for i := range n {
				b := binx.Bytes(arg, off+20*i, 20)
				if len(b) < 20 {
					break
				}
				c, f := cell(i), binx.U16(b, 0)
				c.firstMerged, c.merged = f&1 != 0, f&2 != 0
				c.vertMerge, c.vertRestart = f&0x20 != 0, f&0x40 != 0
				for side := range 4 {
					c.sides[side] = brc80(b[4+4*side:])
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
		case sprmPTableProps:
			t.props = int(binx.U32(arg, 0))
		case sprmTIstd:
			t.istd = int(binx.U16(arg, 0))
		case sprmTTlp: // the index of a look of Word 97, then the parts that show
			t.look = model.TableLookOf(int64(binx.U16(arg, 2)))
		case sprmTTableHeader:
			t.header = binx.U8(arg, 0) != 0
		case sprmTTableBorders80, sprmTTableBorders:
			t.lines = tableLines(op, arg)
		case sprmTBrcTopCv, sprmTBrcTopCv + 1, sprmTBrcTopCv + 2, sprmTBrcRightCv:
			// The colors of a side of the cells, which a TC80 has as the
			// nearest of 16.
			for i := 0; i < len(t.tcs) && 4*i+4 <= len(arg); i++ {
				if side := &t.tcs[i].sides[op-sprmTBrcTopCv].Value; side.Style != model.NoBorder {
					side.Color = colorRef(arg, 4*i).Value
				}
			}
		case sprmTSetBrc80, sprmTSetBrc:
			b := brc(binx.Bytes(arg, 3, 8))
			if op == sprmTSetBrc80 {
				b = brc80(binx.Bytes(arg, 3, 4))
			}
			if !b.Set {
				return
			}
			sides := binx.U8(arg, 2)
			cells(arg, func(c *tc) {
				for side := range 4 {
					if sides&(1<<side) != 0 {
						c.sides[side] = b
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

// brc80 returns the border a Brc80 sets: 0 sets none, 0xFFFFFFFF no line, of
// brcType 0xFF. The automatic color is black.
func brc80(b []byte) model.Opt[model.Border] {
	if len(b) < 4 || binx.U32(b, 0) == 0 {
		return model.Opt[model.Border]{}
	}
	return line(b[1], b[0], ico(int(b[2])).Value)
}

// brc returns the border a Brc sets, as brc80 does.
func brc(b []byte) model.Opt[model.Border] {
	if len(b) < 8 || binx.U32(b, 4) == 0 {
		return model.Opt[model.Border]{}
	}
	return line(b[5], b[4], colorRef(b, 0).Value)
}

// line returns the border of the brcType typ, of width in eighths of a point
// and of color c, which one without a line has not.
func line(typ, width byte, c model.Color) model.Opt[model.Border] {
	style := borderStyle(typ, width)
	if style == model.NoBorder {
		c = 0
	}
	return model.Some(model.Border{Style: style, Color: c})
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
	header := 0
	for i, r := range rows {
		taps[i] = readTap(r.sprms)
		edges = append(edges, taps[i].centers...)
		if taps[i].header && header == i {
			header++
		}
	}
	slices.Sort(edges)
	edges = slices.Compact(edges)
	cols := min(max(len(edges)-1, 1), maxColumns)
	col := func(x int) int {
		i, _ := slices.BinarySearch(edges, x)
		return i
	}
	t := &model.Table{Cells: make([][]model.TableCell, len(rows)), HeaderRows: header}
	// The rows have the look of the style of the table drawn, for Word 97;
	// what the first one sets itself names the style.
	if own := readTap(rd.prcData(taps[0].props)); rd.tableStyle(own.istd) != nil {
		t.Style, t.Look = rd.tableStyle(own.istd).name, own.look
	}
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
				t.SetSides(ri, prev, last, sidesOf(t, ri, prev, last, &prevTC, tp), true)
				c0 = last + 1
				continue
			case f.vertMerge && !f.vertRestart && ok && t.Merges[mi].Right == last:
				// The cell continues the one above.
				t.Merges[mi].Bottom = ri
				below[c0] = mi
				t.SetSides(ri, c0, last, sidesOf(t, ri, c0, last, &f, tp), false)
				prev, prevMerge, prevTC = -1, -1, f
				c0 = last + 1
				continue
			}
			cell := &t.Cells[ri][c0]
			cell.Paragraphs, cell.Fill = rd.cellParagraphs(paras), model.FillOf(f.fill)
			t.SetSides(ri, c0, last, sidesOf(t, ri, c0, last, &f, tp), true)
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
	rd.tableStyles.SettleDrawn(t)
	return t
}

// sidesOf returns the sides that a cell of format f, of row ri of t, its
// columns from first to last, sets, those of the table tp where it sets
// none.
func sidesOf(t *model.Table, ri, first, last int, f *tc, tp *tap) [4]model.Opt[model.Border] {
	sides := f.sides
	for i, edge := range [4]bool{ri == 0, first == 0, ri == len(t.Cells)-1, last == len(t.Cells[ri])-1} {
		switch {
		case sides[i].Set:
		case edge:
			sides[i] = tp.lines[i]
		default:
			sides[i] = tp.lines[model.RowLine+i%2]
		}
	}
	return sides
}
