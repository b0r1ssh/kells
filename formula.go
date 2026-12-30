package kells

import (
	"fmt"
	"slices"
	"sort"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
)

// checkFormula returns formula without the "=" it may start with, after
// checking that it is one Excel can read: see formula.Check.
func checkFormula(f string) (string, error) {
	checked, err := formula.Check(f)
	if err != nil {
		return "", fmt.Errorf("kells: formula %q: %w", f, err)
	}
	return checked, nil
}

// SetCellFormula sets the cell at ref, such as "A4", to formula, in the
// syntax of Excel, with or without its "=": "SUM(A1:A3)", references in
// A1 notation, functions by their English names, arguments apart by
// commas. kells does not compute it: office suites do when they open the
// file. It fails for a formula Excel cannot read: empty, over 8192
// characters, or with quotes, parentheses, braces or brackets left open; and
// for a cell that names a column of a table.
func (s *Sheet) SetCellFormula(ref, formula string) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	f, err := checkFormula(formula)
	if err != nil {
		return err
	}
	return s.set(row, model.Cell{Col: col, Type: model.FormulaCell, Text: f})
}

// CellFormula returns the formula of the cell at ref, without its "=",
// and whether it holds one; an array formula is that of the first cell of
// its range.
func (s *Sheet) CellFormula(ref string) (string, bool) {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return "", false
	}
	if c := s.model.Cell(row, col); c != nil && c.Type == model.FormulaCell {
		return c.Text, true
	}
	return "", false
}

// SetArrayFormula sets the cells of ref, such as "C1:C3", to the results
// of one array formula, in the syntax of Excel, such as "A1:A3*B1:B3":
// its first cell holds the formula, the others its results, whose values
// it clears, keeping their formats. It fails for a range that overlaps
// another array formula, or a table, whose array formulas have one cell, and
// for a formula SetCellFormula refuses.
func (s *Sheet) SetArrayFormula(ref, formula string) error {
	r, err := s.Range(ref)
	if err != nil {
		return err
	}
	f, err := checkFormula(formula)
	if err != nil {
		return err
	}
	a := model.CellRange{Top: r.top, Left: r.left, Bottom: r.bottom, Right: r.right}
	for _, o := range s.model.Arrays {
		if o.Overlaps(a) && o != a {
			return fmt.Errorf("kells: range %s overlaps the array formula of %s", r.Ref(), rangeRef(o))
		}
	}
	for _, t := range s.model.Tables {
		if t.Range.Overlaps(a) && (a.Top != a.Bottom || a.Left != a.Right) {
			return fmt.Errorf("kells: range %s overlaps the table %s, whose array formulas have one cell", r.Ref(), t.Name)
		}
	}
	if titles := s.titles(a); len(titles) > 0 {
		return headerError(a.Top, a.Left, titles[0])
	}
	s.book.Calculated = false
	s.removeArray(a)
	for row := a.Top; row <= a.Bottom; row++ {
		for col := a.Left; col <= a.Right; col++ {
			if c := s.model.Cell(row, col); c != nil {
				*c = model.Cell{Col: col, Format: c.Format}
			}
		}
	}
	s.model.SetCell(a.Top, model.Cell{Col: a.Left, Type: model.FormulaCell, Text: f, Format: s.model.FormatAt(a.Top, a.Left)})
	i := sort.Search(len(s.model.Arrays), func(i int) bool { return a.Before(s.model.Arrays[i]) })
	s.model.Arrays = slices.Insert(s.model.Arrays, i, a)
	return nil
}

// ArrayFormula returns the range, such as "C1:C3", and the formula of the
// array formula whose results the cell at ref shows, and whether one does.
func (s *Sheet) ArrayFormula(ref string) (rng, formula string, ok bool) {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return "", "", false
	}
	a, ok := s.model.Array(row, col)
	if !ok {
		return "", "", false
	}
	if c := s.model.Cell(a.Top, a.Left); c != nil {
		formula = c.Text
	}
	return rangeRef(a), formula, true
}

// removeArray removes the array formula of range a, the formula of its
// first cell included.
func (s *Sheet) removeArray(a model.CellRange) {
	arrays := s.model.Arrays[:0]
	for _, o := range s.model.Arrays {
		if o != a {
			arrays = append(arrays, o)
		}
	}
	s.model.Arrays = arrays
	s.model.EachCell(a, func(_ int, c *model.Cell) {
		if c.Type == model.FormulaCell || c.Type == model.NoValue {
			*c = model.Cell{Col: c.Col, Format: c.Format}
		}
	})
}

// rangeRef returns the reference of a, such as "C1:C3", or "C1" for one
// cell.
func rangeRef(a model.CellRange) string {
	if a.Top == a.Bottom && a.Left == a.Right {
		return cellRef(a.Top, a.Left)
	}
	return cellRef(a.Top, a.Left) + ":" + cellRef(a.Bottom, a.Right)
}
