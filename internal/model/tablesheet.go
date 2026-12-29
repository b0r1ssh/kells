package model

import (
	"cmp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SheetTable is a table of a sheet, as Excel makes of the cells it formats as a
// table: a name for them all, one for each of their columns, and a style.
type SheetTable struct {
	// Name is that of no other table of the workbook, nor of its names, whatever
	// the case.
	Name string
	// Range are its cells, those of its header and total rows included, the
	// first and the last ones, when Look has them. One of its rows at least is
	// neither.
	Range CellRange
	Style string // the name of one of the table styles of its file, "" for none
	Look  TableLook
	// Columns are its columns, from left to right.
	Columns []SheetColumn
	// Filter shows the buttons that filter its rows, in its header row.
	Filter bool
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// SheetColumn is a column of the table of a sheet.
type SheetColumn struct {
	// Name is that of the column in a table without header row; the cells of a
	// header row are the names of its columns: see Sheet.ColumnNames.
	Name string
	// Formula is the one Excel gives the new cells of the column, "" for none.
	Formula  string
	Original *Original
}

// Data returns the rows of data of t, those but its header and total rows.
func (t *SheetTable) Data() CellRange {
	r := t.Range
	if t.Look.HeaderRow {
		r.Top++
	}
	if t.Look.TotalRow {
		r.Bottom--
	}
	return r
}

// TableAt returns the table of sh that holds the cell at row and col, nil for
// none.
func (sh *Sheet) TableAt(row, col int) *SheetTable {
	at := CellRange{Top: row, Left: col, Bottom: row, Right: col}
	for _, t := range sh.Tables {
		if t.Range.Overlaps(at) {
			return t
		}
	}
	return nil
}

// TablesAcross returns TableAt for the cells of sh asked for row by row, from
// top to bottom, however many tables it has.
func (sh *Sheet) TablesAcross() func(row, col int) *SheetTable {
	next, end := 0, MaxRows  // the table to come, and the first row one of across ends on
	var across []*SheetTable // those that reach the row, from left to right
	return func(row, col int) *SheetTable {
		if row > end {
			across = slices.DeleteFunc(across, func(t *SheetTable) bool { return t.Range.Bottom < row })
			end = MaxRows
			for _, t := range across {
				end = min(end, t.Range.Bottom)
			}
		}
		for ; next < len(sh.Tables) && sh.Tables[next].Range.Top <= row; next++ {
			if t := sh.Tables[next]; t.Range.Bottom >= row {
				i := sort.Search(len(across), func(i int) bool { return across[i].Range.Left > t.Range.Left })
				across, end = slices.Insert(across, i, t), min(end, t.Range.Bottom)
			}
		}
		i := sort.Search(len(across), func(i int) bool { return across[i].Range.Right >= col })
		if i < len(across) && across[i].Range.Left <= col {
			return across[i]
		}
		return nil
	}
}

// The bounds of the tables of a workbook read, for a small file to take neither
// much memory nor much time: the columns of them all, the merged cells and the
// array formulas they are compared with, and the styles of tables it defines, of
// which Excel makes bands of nine rows or columns at most.
const (
	maxTableColumns = 1 << 20
	maxTableChecks  = 1 << 26
	MaxSheetStyles  = 1 << 12
	MaxSheetBand    = 9
)

// SettleTables puts the tables a reader gathered in wb in the order of the
// model, but those Excel takes for damaged: out of the sheet, without row of
// data, or over another one, merged cells or an array formula of several cells.
// LibreOffice allows the latter: leftOut is called with each of them. It gives
// each table as many columns as it has cells across, and leaves without a style
// those of one neither wb nor Excel has.
func (wb *Workbook) SettleTables(leftOut func(*Sheet, *SheetTable)) {
	left, checks := maxTableColumns, maxTableChecks
	styles := wb.TableStyles.Index().styles
	over := func(t *SheetTable, ranges []CellRange) bool {
		n := sort.Search(len(ranges), func(i int) bool { return ranges[i].Top > t.Range.Bottom })
		checks -= n
		return checks < 0 || slices.ContainsFunc(ranges[:n], t.Range.Overlaps)
	}
	for _, sh := range wb.Sheets {
		tables := slices.DeleteFunc(sh.Tables, func(t *SheetTable) bool {
			r, data := t.Range, t.Data()
			return r.Top < 0 || r.Left < 0 || r.Right < r.Left || r.Bottom >= MaxRows || r.Right >= MaxColumns || data.Bottom < data.Top
		})
		if sh.Tables = nil; len(tables) == 0 {
			continue
		}
		arrays := slices.DeleteFunc(slices.Clone(sh.Arrays), func(a CellRange) bool { return a.Top == a.Bottom && a.Left == a.Right })
		sort.SliceStable(tables, func(i, j int) bool { return tables[i].Range.Before(tables[j].Range) })
		apart := disjoint(slices.Clone(tables), func(t *SheetTable) CellRange { return t.Range })
		for _, t := range tables {
			n := t.Range.Right - t.Range.Left + 1
			if left -= n; left < 0 {
				break
			}
			t.Columns = append(t.Columns, make([]SheetColumn, max(n-len(t.Columns), 0))...)[:n]
			alone := len(apart) > 0 && apart[0] == t
			if alone {
				apart = apart[1:]
			}
			if !alone || over(t, sh.Merges) || over(t, arrays) {
				leftOut(sh, t)
				continue
			}
			key := strings.ToLower(t.Style)
			if styles[key] == nil {
				if s := ExcelTableStyle(t.Style, wb.Theme); s != nil {
					styles[key], wb.TableStyles = s, append(wb.TableStyles, s)
				}
			}
			if t.Style = ""; styles[key] != nil {
				t.Style = styles[key].Name
			}
			sh.Tables = append(sh.Tables, t)
		}
	}
}

// RemoveTableStyle removes s, a table style of wb, as that of a document; its
// tables keep their header and total rows.
func (wb *Workbook) RemoveTableStyle(s *TableStyle) {
	wb.removeTableStyle(s)
	for _, sh := range wb.Sheets {
		for _, t := range sh.Tables {
			if t.Style == s.Name {
				t.Style = ""
			}
		}
	}
}

// maxColumnName is the most characters of the name of a column, as Excel counts
// them: UTF-16 units.
const maxColumnName = 255

// ColumnNames returns the names of the columns of t, a table of sh: the values
// of the cells of its header row, or, without one, the names it keeps. No two are
// alike, whatever the case, nor empty: Excel names them "Column1", or "Total2"
// for a second Total.
func (sh *Sheet) ColumnNames(t *SheetTable) []string {
	names := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = c.Name
		if t.Look.HeaderRow {
			names[i] = sh.Cell(t.Range.Top, t.Range.Left+i).Written()
		}
		names[i] = cutUTF16(names[i], maxColumnName)
	}
	taken := make(map[string]bool, len(names))
	var others []int // those to name otherwise
	for i, name := range names {
		if key := strings.ToLower(name); key == "" || taken[key] {
			others = append(others, i)
		} else {
			taken[key] = true
		}
	}
	next := map[string]int{} // the number to try first after each name
	for _, i := range others {
		name, key := names[i], strings.ToLower(names[i])
		n := cmp.Or(next[key], 2)
		if name == "" {
			name, n = "Column", cmp.Or(next[key], 1)
		}
		for ; ; n++ {
			number := strconv.Itoa(n)
			names[i] = cutUTF16(name, maxColumnName-len(number)) + number
			if !taken[strings.ToLower(names[i])] {
				break
			}
		}
		next[key] = n + 1
		taken[strings.ToLower(names[i])] = true
	}
	return names
}

// cutUTF16 returns the first characters of s, n UTF-16 units of them at most.
func cutUTF16(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for i, r := range s {
		if n--; r > 0xFFFF {
			n--
		}
		if n < 0 {
			return s[:i]
		}
	}
	return s
}

// Titled returns sh with the names of the columns of its tables in the cells of
// their header rows, as text, which Excel repairs a file without: sh itself when
// they are, or else a copy that shares its other rows.
func (sh *Sheet) Titled() *Sheet {
	out := sh
	for _, t := range sh.Tables {
		if !t.Look.HeaderRow {
			continue
		}
		row, copied := t.Range.Top, false
		for i, name := range sh.ColumnNames(t) {
			col := t.Range.Left + i
			if c := sh.Cell(row, col); c != nil && c.Type == TextCell && c.Text == name {
				continue
			}
			if out == sh {
				c := *sh
				c.Rows, c.Arrays = slices.Clone(sh.Rows), slices.Clone(sh.Arrays)
				out = &c
			}
			if r := out.TouchRow(row); !copied {
				r.Cells, copied = slices.Clone(r.Cells), true
			}
			out.SetCell(row, Cell{Col: col, Type: TextCell, Text: name, Format: sh.FormatAt(row, col)})
			out.Arrays = slices.DeleteFunc(out.Arrays, func(a CellRange) bool { return a.Top == row && a.Left == col })
		}
	}
	return out
}

// Written returns the value of c, nil for no cell, as text: a number written
// out, TRUE or FALSE, a date as 2026-12-17 or 2026-12-17 10:30:00, the result of
// a formula, "" for none.
func (c *Cell) Written() string {
	if c == nil {
		return ""
	}
	switch c.Type {
	case TextCell:
		return c.Text
	case NumberCell:
		return strconv.FormatFloat(c.Number, 'g', -1, 64)
	case BoolCell:
		return strings.ToUpper(strconv.FormatBool(c.Bool))
	case DateCell:
		if c.ISOCode() == DateCode {
			return c.Time.Format(time.DateOnly)
		}
		return c.Time.Format(time.DateTime)
	}
	if c.Result == NoValue {
		return ""
	}
	v := c.ResultValue()
	return v.Written()
}
