package kells

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// The limits of a sheet, those of Excel, which LibreOffice shares.
const (
	maxRows      = 1 << 20 // 1048576
	maxCols      = 1 << 14 // 16384, column XFD
	maxCellText  = 32767   // characters of a cell, in UTF-16 units
	maxSheetName = 31      // characters of a sheet name, in UTF-16 units
)

// Sheet is a sheet of a workbook.
type Sheet struct {
	model *model.Sheet
}

// Name returns the name of the sheet.
func (s *Sheet) Name() string { return s.model.Name }

// SetCellText sets the cell at ref, such as "A1", to text, in which "\n",
// "\r\n" or "\r" is a line break. Text holds 32767 characters at most.
func (s *Sheet) SetCellText(ref, text string) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	text = normalizeNewlines(text)
	if n := utf16Len(text); n > maxCellText {
		return fmt.Errorf("kells: cell %s: text of %d characters, over the %d a cell holds", ref, n, maxCellText)
	}
	s.model.SetCell(row, model.Cell{Col: col, Type: model.TextCell, Text: text})
	return nil
}

// SetCellNumber sets the cell at ref, such as "B2", to the number n, which
// is finite.
func (s *Sheet) SetCellNumber(ref string, n float64) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fmt.Errorf("kells: cell %s: %v is not a finite number", ref, n)
	}
	s.model.SetCell(row, model.Cell{Col: col, Type: model.NumberCell, Number: n})
	return nil
}

// CellType is the type of the value of a cell.
type CellType int

// The types of cell values.
const (
	EmptyCell CellType = iota
	TextCell
	NumberCell
)

// String returns "empty", "text" or "number".
func (t CellType) String() string {
	switch t {
	case EmptyCell:
		return "empty"
	case TextCell:
		return "text"
	case NumberCell:
		return "number"
	}
	return "CellType(" + strconv.Itoa(int(t)) + ")"
}

// Cell is the value of a cell.
type Cell struct {
	Type   CellType
	Text   string  // the text of a TextCell
	Number float64 // the number of a NumberCell
}

// Cell returns the value of the cell at ref, such as "A1": of type
// EmptyCell when the cell has none.
func (s *Sheet) Cell(ref string) (Cell, error) {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return Cell{}, err
	}
	c := s.model.Cell(row, col)
	switch {
	case c == nil:
		return Cell{Type: EmptyCell}, nil
	case c.Type == model.NumberCell:
		return Cell{Type: NumberCell, Number: c.Number}, nil
	}
	return Cell{Type: TextCell, Text: c.Text}, nil
}

// CellText returns the text of the cell at ref, such as "A1": its text, its
// number written out, or "" when it is empty.
func (s *Sheet) CellText(ref string) (string, error) {
	c, err := s.Cell(ref)
	if c.Type == NumberCell {
		return strconv.FormatFloat(c.Number, 'g', -1, 64), err
	}
	return c.Text, err
}

// parseCellRef returns the row and the column, from 0, of a cell reference
// such as "A1" or "xfd1048576".
func parseCellRef(ref string) (row, col int, err error) {
	bad := func(why string) (int, int, error) {
		return 0, 0, fmt.Errorf("kells: cell reference %q: %s", ref, why)
	}
	i := 0
	for i < len(ref) && i < 4 {
		c := ref[i] | 0x20 // lower case
		if c < 'a' || c > 'z' {
			break
		}
		col = col*26 + int(c-'a'+1)
		i++
	}
	switch {
	case i == 0:
		return bad("no column letters, such as the A of A1")
	case i == len(ref):
		return bad("no row number, such as the 1 of A1")
	case ref[i] == '0':
		return bad("a row number starts at 1, without leading zero")
	}
	for _, c := range ref[i:] {
		if c < '0' || c > '9' {
			return bad("letters then digits only, such as A1")
		}
		row = row*10 + int(c-'0')
		if row > maxRows {
			return bad(fmt.Sprintf("past row %d", maxRows))
		}
	}
	if col > maxCols {
		return bad("past column XFD")
	}
	return row - 1, col - 1, nil
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// checkSheetName checks that name is a sheet name Excel takes, that none
// of sheets has.
func checkSheetName(name string, sheets []*model.Sheet) error {
	bad := func(why string) error { return fmt.Errorf("kells: sheet name %q: %s", name, why) }
	switch {
	case strings.TrimSpace(name) == "":
		return bad("empty")
	case utf16Len(name) > maxSheetName:
		return bad(fmt.Sprintf("over %d characters", maxSheetName))
	case strings.ContainsAny(name, `:\/?*[]`):
		return bad(`holds one of : \ / ? * [ ]`)
	case strings.HasPrefix(name, "'") || strings.HasSuffix(name, "'"):
		return bad("starts or ends with an apostrophe")
	case strings.EqualFold(name, "History"):
		return bad("reserved by Excel")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7F {
			return bad("holds a control character")
		}
	}
	for _, sh := range sheets {
		if strings.EqualFold(sh.Name, name) {
			return bad("taken by another sheet, whatever the case")
		}
	}
	return nil
}
