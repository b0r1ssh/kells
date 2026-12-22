package xls

import (
	"math"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// colWidth returns the width of a column of w characters, as the xlsx
// reader reads it: rounded up, 0 for none.
func colWidth(w float64) int64 {
	if !(w > 0) {
		return 0
	}
	return int64(math.Ceil(min(w*model.DigitWidth, model.MaxColumnWidth)))
}

// isDefaultWidth reports whether w is the width Excel gives the columns that
// state none: 64 pixels, more or less 2 for other fonts.
func isDefaultWidth(w int64) bool { return w >= 62*model.Pixel && w <= 66*model.Pixel }

// lastColumn is the last column of the grid of a .xls file, IV.
const lastColumn = 255

// twips returns the length of n twentieths of a point, bounded by the
// height of a row of Excel.
func twips(n int) int64 { return min(int64(n)*model.Twip, model.MaxRowHeight) }

// layout reads a record of the layout of a sheet: the sizes of its rows
// and columns, their formats and which are hidden, its merged cells, its
// frozen panes and the color of its tab. It reports whether r is one.
func (sr *sheetReader) layout(r *record) bool {
	d := r.data
	switch r.typ {
	case recRow:
		sr.readRow(d)
	case recColInfo:
		sr.readColumn(d)
	case recDefColW:
		// Eight characters is the width of the columns of Excel; a
		// STANDARDWIDTH record says it more closely.
		if base := int(binx.U16(d, 0)); base > 0 && base < 256 && !sr.stdWidth {
			px := math.Ceil((float64(base)*7+5)/8) * 8
			if w := int64(px) * model.Pixel; !isDefaultWidth(w) {
				sr.width = w
			}
		}
	case recStdWidth:
		// Of the characters Excel shows, without the margins of 5 pixels
		// the widths of columns count: 8.43 is 64 pixels.
		sr.stdWidth, sr.width = true, 0
		if w := colWidth(float64(int(binx.U16(d, 0)))/256 + 5.0/7); !isDefaultWidth(w) {
			sr.width = w
		}
	case recDefRowH:
		// The height of rows follows their content unless it is custom.
		if h := int(binx.U16(d, 2)); int(binx.U16(d, 0))&0x01 != 0 && h > 0 && h < 8192 {
			sr.height = twips(h)
		}
	case recMerge:
		n := int(binx.U16(d, 0))
		for k, p := 0, 2; k < n && p+8 <= len(d); k, p = k+1, p+8 {
			m := model.CellRange{Top: int(binx.U16(d, p)), Bottom: int(binx.U16(d, p+2)), Left: int(binx.U16(d, p+4)), Right: int(binx.U16(d, p+6))}
			if m.Top <= m.Bottom && m.Left <= m.Right && (m.Top != m.Bottom || m.Left != m.Right) &&
				m.Bottom < model.MaxRows && m.Right < model.MaxColumns {
				sr.sh.Merges = append(sr.sh.Merges, m)
			}
		}
	case recWindow2:
		sr.frozen = int(binx.U16(d, 0))&0x0008 != 0
	case recPane:
		sr.pane = [2]int{int(binx.U16(d, 0)), int(binx.U16(d, 2))}
	case recSheetExt:
		sr.readSheetExt(d)
	default:
		return false
	}
	return true
}

// readRow reads a ROW record ([MS-XLS] 2.4.221): its height, when it is
// its own rather than that of its content, its format, and whether it is
// hidden.
func (sr *sheetReader) readRow(d []byte) {
	if len(d) < 16 {
		return
	}
	row := int(binx.U16(d, 0))
	flags := int(binx.U16(d, 12))
	h := sr.height
	if flags&0x40 != 0 { // fUnsynced: a custom height
		h = twips(int(binx.U16(d, 6)) & 0x7FFF)
	}
	hidden := flags&0x20 != 0
	format := uint32(0)
	if flags&0x80 != 0 { // fGhostDirty: a format of its own
		format = sr.format(int(binx.U16(d, 14))&0x0FFF, &model.Cell{})
	}
	if h > 0 || hidden || format != 0 {
		sr.rowLayout[row] = model.Row{Index: row, Height: h, Hidden: hidden, Format: format}
	}
}

// readColumn reads a COLINFO record ([MS-XLS] 2.4.53): the width and the
// format of its columns, and whether they are hidden. The width of a
// column that was never changed is that of Excel.
func (sr *sheetReader) readColumn(d []byte) {
	if len(d) < 10 {
		return
	}
	// Excel writes the last column of the grid, IV, as 256.
	first, last := int(binx.U16(d, 0)), min(int(binx.U16(d, 2)), lastColumn)
	flags := int(binx.U16(d, 8))
	c := model.Column{Width: colWidth(float64(int(binx.U16(d, 4))) / 256), Format: sr.format(int(binx.U16(d, 6)), &model.Cell{}), Hidden: flags&0x01 != 0}
	if flags&0x02 == 0 && isDefaultWidth(c.Width) { // not fUserSet
		c.Width = 0
	}
	if c.Width == 0 && !c.Hidden && c.Format == 0 {
		return
	}
	if last == lastColumn && !c.Hidden && c.Format == 0 {
		// The width of the columns to the last one, which LibreOffice
		// writes as that of the columns that state none: the default
		// width of the sheet, which the columns that hold cells take.
		sr.width = c.Width
		return
	}
	// The columns are in order, none twice, and as many as xlsx reads in a
	// workbook at most.
	for i := max(first, sr.nextColumn); i <= last && sr.columns > 0; i++ {
		c.Index = i
		sr.sh.Columns = append(sr.sh.Columns, c)
		sr.nextColumn = i + 1
		sr.columns--
	}
}

// readSheetExt reads the color of the tab of the sheet ([MS-XLS] 2.4.264):
// of Excel 2007 when it states one, else of the palette.
func (sr *sheetReader) readSheetExt(d []byte) {
	if cb := binx.U32(d, 12); cb >= 0x28 && len(d) >= 40 {
		if c, ok := sr.extColor(extColor{kind: int(binx.U32(d, 24)), value: binx.U32(d, 28), tint: binx.F64(d, 32)}); ok {
			sr.sh.TabColor = model.Some(c)
			return
		}
	}
	if c, ok := sr.color(int(binx.U32(d, 16) & 0x7F)); ok {
		sr.sh.TabColor = model.Some(c)
	}
}

// settleLayout ends the layout of the sheet: the frozen panes, the ranges
// in order, and the default width of the sheet given to the columns that
// hold cells, as xlsx reads them.
func (sr *sheetReader) settleLayout() {
	sh := sr.sh
	if sr.frozen {
		sh.FrozenCols, sh.FrozenRows = min(sr.pane[0], model.MaxColumns-1), min(sr.pane[1], model.MaxRows-1)
	}
	sh.Settle()
	if sr.width == 0 {
		return
	}
	used := 0
	for _, row := range sh.Rows {
		if n := len(row.Cells); n > 0 {
			used = max(used, row.Cells[n-1].Col+1)
		}
	}
	for _, m := range sh.Merges {
		used = max(used, m.Right+1)
	}
	stated := sh.Columns
	columns := make([]model.Column, 0, max(used, len(stated)))
	for i := 0; i < used || len(stated) > 0; i++ {
		c := model.Column{Index: i}
		switch {
		case len(stated) > 0 && stated[0].Index == i:
			c, stated = stated[0], stated[1:]
		case i >= used || sr.columns == 0:
			continue
		default:
			sr.columns--
		}
		if c.Width == 0 {
			c.Width = sr.width
		}
		columns = append(columns, c)
	}
	sh.Columns = columns
}
