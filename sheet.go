package kells

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// The limits of a sheet, those of Excel, which LibreOffice shares.
const (
	maxRows      = model.MaxRows
	maxCols      = model.MaxColumns
	maxCellText  = 32767 // characters of a cell, in UTF-16 units
	maxSheetName = 31    // characters of a sheet name, in UTF-16 units
)

// Sheet is a sheet of a workbook.
type Sheet struct {
	model *model.Sheet
	book  *model.Workbook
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
	return s.set(row, model.Cell{Col: col, Type: model.TextCell, Text: text})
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
	return s.set(row, model.Cell{Col: col, Type: model.NumberCell, Number: n})
}

// SetCellBool sets the cell at ref, such as "C3", to the boolean b, which
// office suites show as TRUE or FALSE.
func (s *Sheet) SetCellBool(ref string, b bool) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	return s.set(row, model.Cell{Col: col, Type: model.BoolCell, Bool: b})
}

// SetCellDate sets the cell at ref, such as "D4", to the date and time t,
// as its clock shows it: the time zone of t is not kept, as spreadsheets
// keep none. It is shown as 2026-12-17, or 2026-12-17 10:30:00 when it has
// a time. The date ranges from 1900-01-01, or from 1904-01-01 when the
// workbook counts dates from 1904, to 9999-12-31.
func (s *Sheet) SetCellDate(ref string, t time.Time) error {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return err
	}
	wall := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	first := firstDate(s.book.Date1904)
	if wall.Before(first) || wall.Year() > 9999 {
		return fmt.Errorf("kells: cell %s: date %s out of the range of %s to 9999-12-31", ref, wall.Format(time.DateTime), first.Format(time.DateOnly))
	}
	return s.set(row, model.Cell{Col: col, Type: model.DateCell, Time: wall})
}

// firstDate returns the first date of the date system of a workbook.
func firstDate(date1904 bool) time.Time {
	if date1904 {
		return time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
}

// SetCellLink sets the cell at ref, such as "E5", to text that is a
// hyperlink to target, a URL or a path relative to the file. Text holds
// 32767 characters at most.
func (s *Sheet) SetCellLink(ref, text, target string) error {
	if target == "" {
		return fmt.Errorf("kells: cell %s: hyperlink without a target", ref)
	}
	if err := s.SetCellText(ref, text); err != nil {
		return err
	}
	row, col, _ := parseCellRef(ref)
	s.model.Cell(row, col).Link = target
	return nil
}

// CellType is the type of the value of a cell.
type CellType int

// The types of cell values.
const (
	EmptyCell CellType = iota
	TextCell
	NumberCell
	BoolCell
	DateCell
	FormulaCell // a formula, which office suites compute
)

// String returns "empty", "text", "number", "bool", "date" or "formula".
func (t CellType) String() string {
	switch t {
	case EmptyCell:
		return "empty"
	case TextCell:
		return "text"
	case NumberCell:
		return "number"
	case BoolCell:
		return "bool"
	case DateCell:
		return "date"
	case FormulaCell:
		return "formula"
	}
	return "CellType(" + strconv.Itoa(int(t)) + ")"
}

// Cell is the value of a cell.
type Cell struct {
	Type   CellType
	Text   string    // the text of a TextCell
	Number float64   // the number of a NumberCell
	Bool   bool      // the boolean of a BoolCell
	Time   time.Time // the date of a DateCell, in UTC as its clock shows it
	Link   string    // the target of the hyperlink of a TextCell, "" for none
	// Formula is the formula of a FormulaCell, in the syntax of Excel,
	// without "=".
	Formula string
	// Result is the type of the value a formula gave when the file read was
	// saved, which Text, Number, Bool or Time holds: the formula of a
	// FormulaCell, or the array formula whose results an EmptyCell shows.
	// EmptyCell when there is none: kells does not compute formulas. A workbook
	// saved again keeps the results of its file as long as no cell, table or
	// sheet changes, but those a program that does not compute may have made up;
	// office suites compute the others.
	Result CellType
}

// Cell returns the value of the cell at ref, such as "A1": of type
// EmptyCell when the cell has none.
func (s *Sheet) Cell(ref string) (Cell, error) {
	row, col, err := parseCellRef(ref)
	if err != nil {
		return Cell{}, err
	}
	return cellOf(s.model.Cell(row, col)), nil
}

// cellOf returns the value of c, nil for a cell without one.
func cellOf(c *model.Cell) Cell {
	if c == nil {
		return Cell{Type: EmptyCell}
	}
	switch c.Type {
	case model.TextCell:
		return Cell{Type: TextCell, Text: c.Text, Link: c.Link}
	case model.NumberCell:
		return Cell{Type: NumberCell, Number: c.Number}
	case model.BoolCell:
		return Cell{Type: BoolCell, Bool: c.Bool}
	case model.DateCell:
		return Cell{Type: DateCell, Time: c.Time}
	}
	if c.Type == model.NoValue && c.Result == model.NoValue {
		return Cell{Type: EmptyCell}
	}
	// A formula, or a result of one.
	v := c.ResultValue()
	out := cellOf(&v)
	out.Type, out.Result = EmptyCell, out.Type
	if c.Type == model.FormulaCell {
		out.Type, out.Formula = FormulaCell, c.Text
	}
	return out
}

// CellText returns the text of the cell at ref, such as "A1": its text,
// its number written out, TRUE or FALSE, its date as 2026-12-17 or
// 2026-12-17 10:30:00, its formula after "=", which kells does not
// compute, or "" when it is empty.
func (s *Sheet) CellText(ref string) (string, error) {
	c, err := s.Cell(ref)
	switch c.Type {
	case NumberCell:
		return strconv.FormatFloat(c.Number, 'g', -1, 64), err
	case BoolCell:
		if c.Bool {
			return "TRUE", err
		}
		return "FALSE", err
	case DateCell:
		return formatDate(c.Time), err
	case FormulaCell:
		return "=" + c.Formula, err
	}
	return c.Text, err
}

// formatDate writes a date as kells shows dates: 2026-12-17, or
// 2026-12-17 10:30:00 when it has a time.
func formatDate(t time.Time) string {
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.DateTime)
}

// set sets the cell at row and column c.Col to the value of c, keeping the
// format the cell has, that of its row or of its column included.
func (s *Sheet) set(row int, c model.Cell) error {
	if a, ok := s.model.Array(row, c.Col); ok {
		if a.Top != row || a.Left != c.Col {
			return fmt.Errorf("kells: cell %s is a result of the array formula of %s", cellRef(row, c.Col), rangeRef(a))
		}
		s.removeArray(a) // a value in the place of the formula
	}
	titles := s.titles(model.CellRange{Top: row, Left: c.Col, Bottom: row, Right: c.Col})
	if len(titles) > 0 && c.Type == model.FormulaCell {
		return headerError(row, c.Col, titles[0])
	}
	c.Format = s.model.FormatAt(row, c.Col)
	s.change(func() { s.model.SetCell(row, c) }, titles...)
	return nil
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
