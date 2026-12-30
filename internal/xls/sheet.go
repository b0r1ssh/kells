package xls

import (
	"math"
	"slices"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
)

// The kinds of substreams of a BOF record read.
const bofChart = 0x0020

// at is the place of a cell in a sheet.
type at struct{ row, col int }

// cellAt is the place of a cell in sh.Rows while the sheet is read: its
// row there and its index among the cells of the row, which stay as cells
// are added.
type cellAt struct{ row, i int }

// expCell is a cell whose formula is that of another cell, the base its
// ptgExp token names, and the XF of its format.
type expCell struct {
	cellAt
	base at
	xf   int
}

// shared is a formula cells share, an array formula or a table of data:
// the range it covers and, but for tables, its parsed formula.
type shared struct {
	kind  uint16 // recShrFmla, recArray or recTable
	rng   model.CellRange
	rgce  []byte
	extra []byte
}

// link is a hyperlink of a range of cells, which the cell at its top left
// takes.
type link struct {
	at
	target string
}

// sheetReader reads the substream of a sheet.
type sheetReader struct {
	*reader
	sh    *model.Sheet
	index int // of the BOUNDSHEET record of the sheet
	// rows gives the place of each row read in sh.Rows, by its index.
	rows map[int]int
	// str is the place of the cell whose formula gives the string of the
	// STRING record that follows it, row -1 for none.
	str cellAt
	// exp are the cells whose formula is that of another cell, shared the
	// formulas cells share by the cells they start at and by the cell of
	// the FORMULA record before them, the last one read.
	exp         []expCell
	shared      map[at]*shared
	lastFormula at
	links       []link
	// The layout: the rows of a layout of their own, the width of the
	// columns that state none and the height of the rows, 0 for those of
	// Excel, whether a STANDARDWIDTH record gave the width, the next
	// column COLINFO records may give, and the frozen panes.
	rowLayout     map[int]model.Row
	width, height int64
	stdWidth      bool
	nextColumn    int
	frozen        bool
	pane          [2]int
	// The drawings: the OfficeArt of the sheet, then the types of the
	// objects of its shapes and the texts of their text boxes, in order.
	art   []byte
	objs  []uint16
	texts []txoBox
	// table is the last table read, which the records after it tell more of:
	// nil for one kells leaves out.
	table *model.SheetTable
}

// readSheet reads the substream of the sheet sh at pos, of the BOUNDSHEET
// record index. It returns where the substream ends, and whether it is
// that of a chart sheet. The substreams in it, those of charts, are
// skipped.
func (rd *reader) readSheet(sh *model.Sheet, index, pos int) (int, bool) {
	sr := &sheetReader{reader: rd, sh: sh, index: index, rows: map[int]int{}, shared: map[at]*shared{}, rowLayout: map[int]model.Row{},
		lastFormula: at{-1, -1}}
	sr.str.row = -1
	depth, chart := 0, false
	first := true
	end := records(rd.b, pos, func(r *record) bool {
		switch {
		case r.typ == recBOF:
			if first {
				chart = int(binx.U16(r.data, 2)) == bofChart
			} else {
				depth++
			}
			first = false
			return true
		case r.typ == recEOF:
			if depth == 0 {
				return false
			}
			depth--
			return true
		case depth > 0 || chart:
			return true
		}
		sr.record(r)
		return true
	})
	sr.finish()
	return end + 4 + int(binx.U16(rd.b, end+2)), chart
}

// put adds the cell c at row and col, of the format of the XF xf, and
// returns its place; row -1 for a place out of the sheet.
func (sr *sheetReader) put(row, col int, c model.Cell, xf int) (int, int) {
	if row < 0 || row >= model.MaxRows || col < 0 || col >= model.MaxColumns {
		return -1, 0
	}
	c.Col = col
	c.Format = sr.format(xf, &c)
	i, ok := sr.rows[row]
	if !ok {
		i = len(sr.sh.Rows)
		sr.rows[row] = i
		sr.sh.Rows = append(sr.sh.Rows, model.Row{Index: row})
	}
	sr.sh.Rows[i].Cells = append(sr.sh.Rows[i].Cells, c)
	return i, len(sr.sh.Rows[i].Cells) - 1
}

// blank adds the cell at row and col of no value, but of the format of the
// XF xf: none for the default format, which a cell of none has.
func (sr *sheetReader) blank(row, col, xf int) {
	var c model.Cell
	if sr.format(xf, &c) != 0 {
		sr.put(row, col, c, xf)
	}
}

// number returns the cell of the number v in a cell of the XF xf: a date,
// when its number format is one of dates and v is one.
func (sr *sheetReader) number(v float64, xf int) model.Cell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return model.Cell{}
	}
	if sr.isDate(xf) {
		if t, ok := numfmt.Time(v, sr.wb.Date1904); ok {
			return model.Cell{Type: model.DateCell, Time: t}
		}
	}
	return model.Cell{Type: model.NumberCell, Number: v}
}

// text returns the cell of the text s.
func text(s string) model.Cell { return model.Cell{Type: model.TextCell, Text: s} }

// boolErr returns the cell of a value of BOOLERR or of the result of a
// formula: a boolean, or an error, which cells hold as its text.
func boolErr(v int, isErr bool) model.Cell {
	if !isErr {
		return model.Cell{Type: model.BoolCell, Bool: v != 0}
	}
	if s, ok := errorTexts[byte(v)]; ok {
		return text(s)
	}
	return text("#VALUE!")
}

// record reads a record of the substream of a sheet.
func (sr *sheetReader) record(r *record) {
	if sr.layout(r) || sr.drawing(r) {
		return
	}
	d := r.data
	row, col, xf := int(binx.U16(d, 0)), int(binx.U16(d, 2)), int(binx.U16(d, 4))
	switch r.typ {
	case recNumber:
		if len(d) >= 14 {
			sr.put(row, col, sr.number(binx.F64(d, 6), xf), xf)
		}
	case recRK:
		sr.put(row, col, sr.number(rk(binx.U32(d, 6)), xf), xf)
	case recMulRK:
		// The XF and RK value of each cell, then the last column.
		for p := 4; p+6 <= len(d)-2; p += 6 {
			sr.put(row, col, sr.number(rk(binx.U32(d, p+2)), int(binx.U16(d, p))), int(binx.U16(d, p)))
			col++
		}
	case recBlank:
		sr.blank(row, col, xf)
	case recMulBlank:
		// The XF of each cell, then the last column.
		for p := 4; p+2 <= len(d)-2; p += 2 {
			sr.blank(row, col, int(binx.U16(d, p)))
			col++
		}
	case recLabelSST:
		if i := int(binx.U32(d, 6)); i < len(sr.strings) {
			sr.put(row, col, text(sr.strings[i]), xf)
		}
	case recLabel, recRString:
		sr.put(row, col, text(sr.string16(newCursor(r, 6))), xf)
	case recBoolErr:
		sr.put(row, col, boolErr(int(binx.U8(d, 6)), int(binx.U8(d, 7)) != 0), xf)
	case recFormula, recFormula4:
		sr.formula(d, row, col, xf)
	case recString:
		if sr.str.row >= 0 {
			c := &sr.sh.Rows[sr.str.row].Cells[sr.str.i]
			s := sr.string16(newCursor(r, 0))
			if c.Type == model.FormulaCell {
				c.Result, c.Link = model.TextCell, s
			} else {
				c.Type, c.Text = model.TextCell, s
			}
		}
		sr.str.row = -1
	case recShrFmla:
		sr.addShared(r.typ, d, 10, int(binx.U16(d, 8)))
	case recArray:
		sr.addShared(r.typ, d, 14, int(binx.U16(d, 12)))
	case recTable:
		sr.addShared(r.typ, d, len(d), 0)
	case recTable11, recTable12:
		sr.readTable(r)
	case recTableInfo:
		sr.readTableInfo(d)
	case recIteration, recCalcCount, recDelta:
		sr.calculation(r)
	case recHLink:
		if target, ok := sr.parseLink(r); ok {
			sr.links = append(sr.links, link{at{int(binx.U16(d, 0)), int(binx.U16(d, 4))}, target})
		}
	}
}

// calculation reads a record of how formulas are computed, which every sheet
// of the workbook repeats.
func (sr *sheetReader) calculation(r *record) {
	c := &sr.wb.Calculation
	switch r.typ {
	case recIteration:
		c.Iterate = binx.U16(r.data, 0) != 0
	case recCalcCount:
		// Excel writes the usual count and change too, 100 and 0.001.
		if n := int(binx.U16(r.data, 0)); n > 0 && n != 100 {
			c.MaxIterations = model.Some(n)
		}
	case recDelta:
		if v := binx.F64(r.data, 0); len(r.data) >= 8 && v >= 0 && v != 0.001 && !math.IsInf(v, 1) {
			c.MaxChange = model.Some(v)
		}
	}
}

// addShared records a shared formula, an array formula or a table of data
// of the record d: its range, and its parsed formula of cce bytes at off.
func (sr *sheetReader) addShared(typ uint16, d []byte, off, cce int) {
	if len(d) < 6 {
		return
	}
	s := &shared{kind: typ, rng: model.CellRange{Top: int(binx.U16(d, 0)), Bottom: int(binx.U16(d, 2)), Left: int(binx.U8(d, 4)), Right: int(binx.U8(d, 5))}}
	if off <= len(d) {
		rest := d[off:]
		cce = min(cce, len(rest))
		s.rgce, s.extra = rest[:cce], rest[cce:]
	}
	sr.shared[at{s.rng.Top, s.rng.Left}] = s
	if sr.lastFormula.row >= 0 {
		sr.shared[sr.lastFormula] = s
	}
}

// sharedAt returns the shared formula, array formula or table whose base
// is base: its first cell, or another of its range in files of other
// programs; nil for none.
func (sr *sheetReader) sharedAt(base at) *shared {
	if s, ok := sr.shared[base]; ok {
		return s
	}
	if len(sr.shared) > 64 {
		return nil // too many to search
	}
	for _, s := range sr.shared {
		if s.rng.Top <= base.row && base.row <= s.rng.Bottom && s.rng.Left <= base.col && base.col <= s.rng.Right {
			return s
		}
	}
	return nil
}

// toFormula makes c, a cell of the value the formula f gave when the file
// was saved, hold f, with the value as its result.
func toFormula(c *model.Cell, f string) {
	v := *c
	*c = model.Cell{Col: c.Col, Format: c.Format, Type: model.FormulaCell, Text: f}
	c.SetResult(v)
}

// formula reads the FORMULA record d of the cell at row and col: its
// formula, and the value it gave when the file was saved, a string in the
// STRING record that follows it. A formula that is that of another cell,
// which the records after it give, is read once the sheet is.
func (sr *sheetReader) formula(d []byte, row, col, xf int) {
	sr.str.row = -1
	sr.lastFormula = at{row, col}
	if len(d) < 20 {
		return
	}
	if int(binx.U16(d, 14))&2 != 0 { // to compute on load: its value may be 0 alone
		sr.wb.Calculated = false
	}
	var c model.Cell
	if int(binx.U16(d, 12)) == 0xFFFF {
		switch int(binx.U8(d, 6)) {
		case 1:
			c = boolErr(int(binx.U8(d, 8)), false)
		case 2:
			c = boolErr(int(binx.U8(d, 8)), true)
		}
	} else {
		c = sr.number(binx.F64(d, 6), xf)
	}
	rest := d[min(22, len(d)):]
	cce := min(int(binx.U16(d, 20)), len(rest))
	rgce, extra := rest[:cce], rest[cce:]
	exp := len(rgce) >= 5 && (rgce[0] == ptgExp || rgce[0] == ptgTbl)
	if !exp {
		if f, ok := sr.reader.formula(rgce, extra, sr.index, row, col, false); ok {
			toFormula(&c, f)
		}
	}
	i, j := sr.put(row, col, c, xf)
	if i < 0 {
		return
	}
	if exp {
		sr.exp = append(sr.exp, expCell{cellAt{i, j}, at{int(binx.U16(rgce, 1)), int(binx.U16(rgce, 3))}, xf})
	}
	if int(binx.U16(d, 12)) == 0xFFFF && int(binx.U8(d, 6)) == 0 {
		sr.str.row, sr.str.i = i, j
	}
}

// expand gives the cells whose formula is that of another cell their
// formula: that of a shared formula, its relative references moved, or of
// an array formula for its first cell, whose range the sheet keeps; the
// other cells of an array, and those of a table of data, keep their
// values. The text of shared formulas written out is bounded, as in xlsx.
func (sr *sheetReader) expand() {
	for _, e := range sr.exp {
		s := sr.sharedAt(e.base)
		if s == nil {
			continue
		}
		r := &sr.sh.Rows[e.row]
		c := &r.Cells[e.i]
		row, col := r.Index, c.Col
		switch {
		case s.kind == recShrFmla && sr.budget > 0:
			if f, ok := sr.reader.formula(s.rgce, s.extra, sr.index, row, col, true); ok {
				sr.budget -= len(f)
				toFormula(c, f)
				c.Format = sr.format(e.xf, c)
			}
		case s.kind == recArray && row == s.rng.Top && col == s.rng.Left:
			if f, ok := sr.reader.formula(s.rgce, s.extra, sr.index, row, col, false); ok {
				toFormula(c, f)
				c.Format = sr.format(e.xf, c)
				sr.sh.Arrays = append(sr.sh.Arrays, s.rng)
			}
		}
	}
}

// finish ends the reading of the sheet: the formulas cells share, the rows
// of a layout of their own, the rows in order, and the cells of each, the
// last of the cells of a place the one kept, then their hyperlinks and the
// layout.
func (sr *sheetReader) finish() {
	sh := sr.sh
	sr.expand()
	for _, l := range sr.rowLayout {
		i, ok := sr.rows[l.Index]
		if !ok {
			i = len(sh.Rows)
			sr.rows[l.Index] = i
			sh.Rows = append(sh.Rows, model.Row{Index: l.Index})
		}
		sh.Rows[i].Height, sh.Rows[i].Hidden, sh.Rows[i].Format = l.Height, l.Hidden, l.Format
	}
	slices.SortFunc(sh.Rows, func(a, b model.Row) int { return a.Index - b.Index })
	for i := range sh.Rows {
		cells := sh.Rows[i].Cells
		slices.SortStableFunc(cells, func(a, b model.Cell) int { return a.Col - b.Col })
		out := cells[:0]
		for _, c := range cells {
			if n := len(out); n > 0 && out[n-1].Col == c.Col {
				out[n-1] = c
				continue
			}
			out = append(out, c)
		}
		sh.Rows[i].Cells = out
	}
	for _, l := range sr.links {
		if c := sh.Cell(l.row, l.col); c != nil && c.Type == model.TextCell {
			c.Link = l.target
		}
	}
	sr.settleLayout()
	sr.settleDrawings()
	sh.SettleSizes(sr.width, &sr.columns)
}
