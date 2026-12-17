package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// maxFormula is the longest formula of Excel, in characters.
const maxFormula = 8192

// checkFormula returns formula without the "=" it may start with, after
// checking that it is one Excel can read: not empty, of 8192 characters
// at most, its strings, quoted sheet names and brackets closed, and its
// parentheses and braces balanced.
func checkFormula(formula string) (string, error) {
	f := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(formula), "="))
	bad := func(why string) (string, error) { return "", fmt.Errorf("kells: formula %q: %s", formula, why) }
	switch {
	case f == "":
		return bad("empty")
	case utf16Len(f) > maxFormula:
		return bad(fmt.Sprintf("over the %d characters of Excel", maxFormula))
	}
	var open []byte // the parentheses, braces and brackets open
	for i := 0; i < len(f); i++ {
		switch c := f[i]; c {
		case '"', '\'':
			// A string, or a quoted sheet name: a doubled quote is one.
			j := i + 1
			for ; j < len(f); j++ {
				if f[j] == c {
					if j+1 < len(f) && f[j+1] == c {
						j++
						continue
					}
					break
				}
			}
			if j == len(f) {
				return bad("a quote left open")
			}
			i = j
		case '(', '{', '[':
			open = append(open, c)
		case ')', '}', ']':
			pair := map[byte]byte{')': '(', '}': '{', ']': '['}[c]
			if len(open) == 0 || open[len(open)-1] != pair {
				return bad(fmt.Sprintf("%c without its %c", c, pair))
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return bad(fmt.Sprintf("%c left open", open[len(open)-1]))
	}
	return f, nil
}

// SetCellFormula sets the cell at ref, such as "A4", to formula, in the
// syntax of Excel, with or without its "=": "SUM(A1:A3)", references in
// A1 notation, functions by their English names, arguments apart by
// commas. kells does not compute it: office suites do when they open the
// file. It fails for a formula Excel cannot read: empty, over 8192
// characters, or with quotes, parentheses, braces or brackets left open.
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
// another array formula, and for a formula SetCellFormula refuses.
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
	s.removeArray(a)
	for row := a.Top; row <= a.Bottom; row++ {
		for col := a.Left; col <= a.Right; col++ {
			if c := s.model.Cell(row, col); c != nil {
				*c = model.Cell{Col: col, Format: c.Format}
			}
		}
	}
	s.model.SetCell(a.Top, model.Cell{Col: a.Left, Type: model.FormulaCell, Text: f, Format: s.formatOf(a.Top, a.Left)})
	s.model.Arrays = append(s.model.Arrays, a)
	return nil
}

// formatOf returns the format of the cell at row and col.
func (s *Sheet) formatOf(row, col int) uint32 {
	if c := s.model.Cell(row, col); c != nil {
		return c.Format
	}
	return 0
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
	if c := s.model.Cell(a.Top, a.Left); c != nil && c.Type == model.FormulaCell {
		*c = model.Cell{Col: a.Left, Format: c.Format}
	}
}

// rangeRef returns the reference of a, such as "C1:C3", or "C1" for one
// cell.
func rangeRef(a model.CellRange) string {
	if a.Top == a.Bottom && a.Left == a.Right {
		return cellRef(a.Top, a.Left)
	}
	return cellRef(a.Top, a.Left) + ":" + cellRef(a.Bottom, a.Right)
}
