package kells

import (
	"fmt"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xlsx"
)

// RemoveSheet removes the sheet called name, whatever the case, with its
// cells. Formulas that refer to it refer to #REF! in its place, as Excel
// makes them. When it was the active sheet, the next one shown becomes
// active, or else the one before. It fails when the workbook has no such
// sheet, and for the last sheet shown of a workbook that has hidden ones.
func (wb *Workbook) RemoveSheet(name string) error {
	m := &wb.model
	i := slices.IndexFunc(m.Sheets, func(s *model.Sheet) bool { return strings.EqualFold(s.Name, name) })
	if i < 0 {
		return fmt.Errorf("kells: no sheet %s", name)
	}
	sh := m.Sheets[i]
	rest := slices.Delete(slices.Clone(m.Sheets), i, i+1)
	shown := func(s *model.Sheet) bool { return !s.Hidden }
	if len(rest) > 0 && !slices.ContainsFunc(rest, shown) {
		return fmt.Errorf("kells: sheet %s is the last one shown", sh.Name)
	}
	m.Sheets = rest
	switch {
	case m.Active > i:
		m.Active--
	case m.Active == i:
		// The first one shown from its place on, or the last one before it.
		m.Active = 0
		if next := slices.IndexFunc(rest[i:], shown); next >= 0 {
			m.Active = i + next
		} else {
			for j, s := range rest[:i] {
				if shown(s) {
					m.Active = j
				}
			}
		}
	}

	for _, s := range rest {
		for r := range s.Rows {
			cells := s.Rows[r].Cells
			for c := range cells {
				if cells[c].Type != model.FormulaCell {
					continue
				}
				if f := formula.RemoveSheet(cells[c].Text, sh.Name); f != cells[c].Text {
					cells[c].Text = f
					cells[c].SetResult(model.Cell{}) // no longer its value
				}
			}
		}
	}
	m.Names = slices.DeleteFunc(m.Names, func(n model.Name) bool { return n.Sheet == sh })
	for j := range m.Names {
		m.Names[j].Formula = formula.RemoveSheet(m.Names[j].Formula, sh.Name)
	}
	xlsx.RemoveSheet(m, sh)
	return nil
}

// ClearCell removes the value of the cell at ref, such as "A1", its formula
// or its hyperlink, and keeps its format. It fails for a result of an array
// formula: clear its first cell, or its whole range with Range.Clear.
func (s *Sheet) ClearCell(ref string) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	if s.model.Cell(row, col) == nil {
		return nil
	}
	return s.set(row, model.Cell{Col: col})
}

// Clear removes the values of the cells of the range, their formulas and
// their hyperlinks, and keeps their formats. It fails, and clears nothing,
// when the range holds a part only of the results of an array formula.
func (r *Range) Clear() error {
	area := model.CellRange{Top: r.top, Left: r.left, Bottom: r.bottom, Right: r.right}
	sh := r.sheet.model
	arrays := make([]model.CellRange, 0, len(sh.Arrays))
	for _, a := range sh.Arrays {
		switch {
		case !a.Overlaps(area):
			arrays = append(arrays, a)
		case a.Top < area.Top || a.Left < area.Left || a.Bottom > area.Bottom || a.Right > area.Right:
			return fmt.Errorf("kells: range %s holds a part of the array formula of %s", r.Ref(), rangeRef(a))
		}
	}
	sh.Arrays = arrays
	sh.EachCell(area, func(_ int, c *model.Cell) { *c = model.Cell{Col: c.Col, Format: c.Format} })
	return nil
}

// ClearFormat gives the cells of the range the default format, and keeps
// their values.
func (r *Range) ClearFormat() {
	area := model.CellRange{Top: r.top, Left: r.left, Bottom: r.bottom, Right: r.right}
	sh := r.sheet.model
	// The cells that have the format of their row or of their column get one
	// of their own.
	var formatted []model.CellRange
	for _, c := range sh.Columns {
		if c.Format != 0 && c.Index >= r.left && c.Index <= r.right {
			formatted = append(formatted, model.CellRange{Top: r.top, Left: c.Index, Bottom: r.bottom, Right: c.Index})
		}
	}
	for _, row := range sh.Rows {
		if row.Format != 0 && row.Index >= r.top && row.Index <= r.bottom {
			formatted = append(formatted, model.CellRange{Top: row.Index, Left: r.left, Bottom: row.Index, Right: r.right})
		}
	}
	sh.TouchCells(formatted)
	sh.EachCell(area, func(_ int, c *model.Cell) { c.Format = 0 })
}

// RemoveColumnWidth gives columns, such as "B" or "B:D", the default width.
func (s *Sheet) RemoveColumnWidth(columns string) error {
	first, last, err := parseColumns(columns)
	if err != nil {
		return err
	}
	s.model.Columns = slices.DeleteFunc(s.model.Columns, func(c model.Column) bool {
		return c.Index >= first && c.Index <= last && !c.Hidden && c.Format == 0
	})
	for i := range s.model.Columns {
		if c := &s.model.Columns[i]; c.Index >= first && c.Index <= last {
			c.Width = 0
		}
	}
	return nil
}

// RemoveRowHeight gives row, from 1, the height of its content.
func (s *Sheet) RemoveRowHeight(row int) error {
	if _, err := checkRow(row); err != nil {
		return err
	}
	if r := s.row(row); r != nil {
		r.Height = 0
	}
	return nil
}
