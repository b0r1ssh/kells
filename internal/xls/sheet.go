package xls

import (
	"math"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
)

// The kinds of substreams of a BOF record read.
const bofChart = 0x0020

// sheetReader reads the substream of a sheet.
type sheetReader struct {
	*reader
	sh *model.Sheet
	// rows gives the place of each row read in sh.Rows, by its index.
	rows map[int]int
	// str is the place of the cell whose formula gives the string of the
	// STRING record that follows it, row -1 for none.
	str struct{ row, i int }
}

// readSheet reads the substream of the sheet sh at pos. It returns where
// the substream ends, and whether it is that of a chart sheet. The
// substreams in it, those of charts, are skipped.
func (rd *reader) readSheet(sh *model.Sheet, pos int) (int, bool) {
	sr := &sheetReader{reader: rd, sh: sh, rows: map[int]int{}}
	sr.str.row = -1
	depth, chart := 0, false
	first := true
	end := records(rd.b, pos, func(r *record) bool {
		switch {
		case r.typ == recBOF:
			if first {
				chart = u16(r.data, 2) == bofChart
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
	return end + 4 + u16(rd.b, end+2), chart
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
	d := r.data
	row, col, xf := u16(d, 0), u16(d, 2), u16(d, 4)
	switch r.typ {
	case recNumber:
		if len(d) >= 14 {
			sr.put(row, col, sr.number(f64(d, 6), xf), xf)
		}
	case recRK:
		sr.put(row, col, sr.number(rk(u32(d, 6)), xf), xf)
	case recMulRK:
		// The XF and RK value of each cell, then the last column.
		for p := 4; p+6 <= len(d)-2; p += 6 {
			sr.put(row, col, sr.number(rk(u32(d, p+2)), u16(d, p)), u16(d, p))
			col++
		}
	case recBlank:
		sr.blank(row, col, xf)
	case recMulBlank:
		// The XF of each cell, then the last column.
		for p := 4; p+2 <= len(d)-2; p += 2 {
			sr.blank(row, col, u16(d, p))
			col++
		}
	case recLabelSST:
		if i := int(u32(d, 6)); i < len(sr.strings) {
			sr.put(row, col, text(sr.strings[i]), xf)
		}
	case recLabel, recRString:
		sr.put(row, col, text(sr.string16(newCursor(r, 6))), xf)
	case recBoolErr:
		sr.put(row, col, boolErr(u8(d, 6), u8(d, 7) != 0), xf)
	case recFormula:
		sr.formula(d, row, col, xf)
	case recString:
		if sr.str.row >= 0 {
			c := &sr.sh.Rows[sr.str.row].Cells[sr.str.i]
			c.Type, c.Text = model.TextCell, sr.string16(newCursor(r, 0))
		}
		sr.str.row = -1
	}
}

// formula reads the FORMULA record d of the cell at row and col: the value
// its formula gave when the file was saved, a string in the STRING record
// that follows it.
func (sr *sheetReader) formula(d []byte, row, col, xf int) {
	sr.str.row = -1
	if len(d) < 20 {
		return
	}
	var c model.Cell
	if u16(d, 12) == 0xFFFF {
		switch u8(d, 6) {
		case 1:
			c = boolErr(u8(d, 8), false)
		case 2:
			c = boolErr(u8(d, 8), true)
		}
	} else {
		c = sr.number(f64(d, 6), xf)
	}
	i, j := sr.put(row, col, c, xf)
	if i >= 0 && u16(d, 12) == 0xFFFF && u8(d, 6) == 0 {
		sr.str.row, sr.str.i = i, j
	}
}

// finish puts the rows of the sheet in order, and the cells of each, the
// last of the cells of a place the one kept.
func (sr *sheetReader) finish() {
	sh := sr.sh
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
}
