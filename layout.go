package kells

import (
	"fmt"
	"sort"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// The limits of the sizes of columns and rows, those of Excel.
const (
	maxColumnWidth = Length(model.MaxColumnWidth)
	maxRowHeight   = Length(model.MaxRowHeight)
)

// parseColumns returns the first and the last column, from 0, of columns:
// one column, such as "B", or a span of them, such as "B:D".
func parseColumns(columns string) (first, last int, err error) {
	a, b, span := strings.Cut(columns, ":")
	if first, err = parseColumn(a); err != nil {
		return 0, 0, err
	}
	last = first
	if span {
		if last, err = parseColumn(b); err != nil {
			return 0, 0, err
		}
	}
	return min(first, last), max(first, last), nil
}

// parseColumn returns the column, from 0, of its letters, such as "B".
func parseColumn(letters string) (int, error) {
	col := 0
	for i, c := range []byte(letters) {
		c |= 0x20 // lower case
		if c < 'a' || c > 'z' || i == 3 {
			return 0, fmt.Errorf("kells: column %q: letters from A to XFD only", letters)
		}
		col = col*26 + int(c-'a'+1)
	}
	if col == 0 || col > maxCols {
		return 0, fmt.Errorf("kells: column %q: letters from A to XFD only", letters)
	}
	return col - 1, nil
}

// checkRow returns the index, from 0, of row, from 1.
func checkRow(row int) (int, error) {
	if row < 1 || row > maxRows {
		return 0, fmt.Errorf("kells: row %d out of the range of 1 to %d", row, maxRows)
	}
	return row - 1, nil
}

// SetColumnWidth sets the width of columns: one column, such as "B", or a
// span of them, such as "B:D"; from above 0 to 255 characters of 7 pixels.
// xlsx keeps widths to the 256th of a character.
func (s *Sheet) SetColumnWidth(columns string, width Length) error {
	first, last, err := parseColumns(columns)
	if err != nil {
		return err
	}
	if width <= 0 || width > maxColumnWidth {
		return fmt.Errorf("kells: column width %v out of the range above 0 to 255 characters", width)
	}
	for col := first; col <= last; col++ {
		s.model.TouchColumn(col).Width = int64(width)
	}
	return nil
}

// ColumnWidth returns the width of column, such as "B", and whether it has
// one of its own.
func (s *Sheet) ColumnWidth(column string) (Length, bool) {
	col, err := parseColumn(column)
	if err != nil {
		return 0, false
	}
	if c := s.model.Column(col); c != nil && c.Width > 0 {
		return Length(c.Width), true
	}
	return 0, false
}

// SetColumnHidden hides columns, such as "B" or "B:D", or shows them.
func (s *Sheet) SetColumnHidden(columns string, hidden bool) error {
	first, last, err := parseColumns(columns)
	if err != nil {
		return err
	}
	for col := first; col <= last; col++ {
		if hidden || s.model.Column(col) != nil {
			s.model.TouchColumn(col).Hidden = hidden
		}
	}
	return nil
}

// ColumnHidden reports whether column, such as "B", is hidden.
func (s *Sheet) ColumnHidden(column string) bool {
	col, err := parseColumn(column)
	if err != nil {
		return false
	}
	c := s.model.Column(col)
	return c != nil && c.Hidden
}

// SetRowHeight sets the height of row, from 1, from above 0 to 409 points.
func (s *Sheet) SetRowHeight(row int, height Length) error {
	i, err := checkRow(row)
	if err != nil {
		return err
	}
	if height <= 0 || height > maxRowHeight {
		return fmt.Errorf("kells: row height %v out of the range above 0 to 409 points", height)
	}
	s.model.TouchRow(i).Height = int64(height)
	return nil
}

// RowHeight returns the height of row, from 1, and whether it has one of
// its own.
func (s *Sheet) RowHeight(row int) (Length, bool) {
	if r := s.row(row); r != nil && r.Height > 0 {
		return Length(r.Height), true
	}
	return 0, false
}

// SetRowHidden hides row, from 1, or shows it.
func (s *Sheet) SetRowHidden(row int, hidden bool) error {
	i, err := checkRow(row)
	if err != nil {
		return err
	}
	if hidden != s.RowHidden(row) {
		s.model.TouchRow(i).Hidden = hidden
		s.book.Calculated = false // SUBTOTAL may leave out the rows hidden
	}
	return nil
}

// RowHidden reports whether row, from 1, is hidden.
func (s *Sheet) RowHidden(row int) bool {
	r := s.row(row)
	return r != nil && r.Hidden
}

// row returns the entry of row, from 1, nil when it has none.
func (s *Sheet) row(row int) *model.Row {
	i, err := checkRow(row)
	if err != nil {
		return nil
	}
	return s.model.Row(i)
}

// SetFrozenPanes keeps rows at the top and columns at the left of the
// sheet in view when the rest scrolls; 0 and 0 unfreeze them.
func (s *Sheet) SetFrozenPanes(rows, columns int) error {
	if rows < 0 || rows >= maxRows || columns < 0 || columns >= maxCols {
		return fmt.Errorf("kells: %d frozen rows and %d frozen columns, out of the sheet", rows, columns)
	}
	s.model.FrozenRows, s.model.FrozenCols = rows, columns
	return nil
}

// FrozenPanes returns the rows at the top and the columns at the left that
// stay in view, 0 and 0 when none do.
func (s *Sheet) FrozenPanes() (rows, columns int) {
	return s.model.FrozenRows, s.model.FrozenCols
}

// SetTabColor colors the tab of the sheet with c.
func (s *Sheet) SetTabColor(c Color) { s.model.TabColor = model.Some(s.themed().own(c)) }

// RemoveTabColor gives the tab of the sheet the color of the others.
func (s *Sheet) RemoveTabColor() { s.model.TabColor = model.Opt[model.Color]{} }

// TabColor returns the color of the tab of the sheet, and whether it has
// one.
func (s *Sheet) TabColor() (Color, bool) { return color(s.model.TabColor) }

// SetHidden hides the sheet, or shows it. A workbook shows one sheet at
// least: hiding the last one shown fails. Hiding the active sheet makes the
// first sheet shown active.
func (s *Sheet) SetHidden(hidden bool) error {
	if !hidden {
		s.model.Hidden = false
		return nil
	}
	sheets := s.book.Sheets
	shown := -1
	for i, sh := range sheets {
		if sh != s.model && !sh.Hidden {
			shown = i
			break
		}
	}
	if shown < 0 {
		return fmt.Errorf("kells: sheet %s is the last one shown", s.model.Name)
	}
	s.model.Hidden = true
	if s.book.Active < len(sheets) && sheets[s.book.Active] == s.model {
		s.book.Active = shown
	}
	return nil
}

// Hidden reports whether the sheet is hidden.
func (s *Sheet) Hidden() bool { return s.model.Hidden }

// Merge merges the cells of the range into one, which shows the value and
// the format of its first cell, at its top left; the others keep theirs,
// hidden. It fails for a range of one cell, or one that overlaps cells
// merged already or a table, which has none.
func (r *Range) Merge() error {
	m := model.CellRange{Top: r.top, Left: r.left, Bottom: r.bottom, Right: r.right}
	if r.top == r.bottom && r.left == r.right {
		return fmt.Errorf("kells: range %s: one cell to merge", r.Ref())
	}
	sh := r.sheet.model
	for _, o := range sh.Merges {
		if o.Overlaps(m) {
			return fmt.Errorf("kells: range %s overlaps cells merged already", r.Ref())
		}
	}
	for _, t := range sh.Tables {
		if t.Range.Overlaps(m) {
			return fmt.Errorf("kells: range %s overlaps the table %s, which has no merged cells", r.Ref(), t.Name)
		}
	}
	i := sort.Search(len(sh.Merges), func(i int) bool {
		o := sh.Merges[i]
		return o.Top > m.Top || o.Top == m.Top && o.Left > m.Left
	})
	sh.Merges = append(sh.Merges, model.CellRange{})
	copy(sh.Merges[i+1:], sh.Merges[i:])
	sh.Merges[i] = m
	return nil
}

// Unmerge splits the merged cells the range overlaps back into cells.
func (r *Range) Unmerge() {
	m := model.CellRange{Top: r.top, Left: r.left, Bottom: r.bottom, Right: r.right}
	sh := r.sheet.model
	merges := sh.Merges[:0]
	for _, o := range sh.Merges {
		if !o.Overlaps(m) {
			merges = append(merges, o)
		}
	}
	sh.Merges = merges
}

// MergedCells returns the ranges of merged cells of the sheet, such as
// "A1:C1", from top to bottom, then left to right.
func (s *Sheet) MergedCells() []string {
	refs := make([]string, len(s.model.Merges))
	for i, m := range s.model.Merges {
		refs[i] = cellRef(m.Top, m.Left) + ":" + cellRef(m.Bottom, m.Right)
	}
	return refs
}

// SetActiveSheet makes s the sheet shown when the workbook opens. It fails
// for a sheet of another workbook, or a hidden one.
func (wb *Workbook) SetActiveSheet(s *Sheet) error {
	for i, sh := range wb.model.Sheets {
		if s != nil && sh == s.model {
			if sh.Hidden {
				return fmt.Errorf("kells: sheet %s is hidden", sh.Name)
			}
			wb.model.Active = i
			return nil
		}
	}
	return fmt.Errorf("kells: a sheet of another workbook")
}

// ActiveSheet returns the sheet shown when the workbook opens: the first
// one, unless SetActiveSheet chose another; nil for a workbook without
// sheets.
func (wb *Workbook) ActiveSheet() *Sheet {
	if wb.model.Active >= len(wb.model.Sheets) {
		return nil
	}
	return &Sheet{model: wb.model.Sheets[wb.model.Active], book: wb.model}
}
