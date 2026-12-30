package kells

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xlsx"
)

// SheetTable is a table of a sheet, as Excel makes one with Format as Table:
// cells of a name, which have a header row that names their columns, a total row
// or neither, and the look of a table style. Formulas refer to its columns by
// their names, "SUM(Sales[Qty])". A cell shows the format it has itself, then
// that of the style. LibreOffice, for which a table is a database range, has no
// style for it: saved as ods, its cells have the look of the style themselves.
type SheetTable struct {
	tableParts
	model *model.SheetTable
	sheet *Sheet
}

// wrapSheetTable returns t, a table of s.
func (s *Sheet) wrapSheetTable(t *model.SheetTable) *SheetTable {
	return &SheetTable{tableParts: tableParts{&t.Style, &t.Look}, model: t, sheet: s}
}

// AddTable makes the cells of ref, such as "A1:C10", a table called name, as
// Excel does: their first row is its header row, and it has the style
// StyleTableMedium2, banded rows and the buttons of a filter. Name is that of no
// other table of the workbook, starts with a letter or "_", and has but letters,
// digits, "_" and "."; "" stands for Table1, or the first such name none has. It
// fails for cells without a row under the first one, for those of another table,
// merged, or of an array formula of several cells, and for a formula in the
// header row, whose cells are texts.
func (s *Sheet) AddTable(ref, name string) (*SheetTable, error) {
	at, err := parseRange(ref)
	if err != nil {
		return nil, err
	}
	for n := 1; name == ""; n++ {
		if free := "Table" + strconv.Itoa(n); checkTableName(s.book, free, nil) == nil {
			name = free
		}
	}
	if err := checkTableName(s.book, name, nil); err != nil {
		return nil, err
	}
	m := &model.SheetTable{Name: name, Range: at, Look: model.TableLook{HeaderRow: true, BandedRows: true}, Filter: true}
	if err := s.checkTable(m); err != nil {
		return nil, err
	}
	m.Columns = make([]model.SheetColumn, at.Right-at.Left+1)
	s.model.Tables = append(s.model.Tables, m)
	s.sortTables()
	s.book.Calculated = false
	t := s.wrapSheetTable(m)
	return t, t.SetStyle(StyleTableMedium2)
}

func (s *Sheet) sortTables() {
	sort.Slice(s.model.Tables, func(i, j int) bool { return s.model.Tables[i].Range.Before(s.model.Tables[j].Range) })
}

// checkTableName checks that Excel takes name for t, a table of wb, or for a new
// one when t is nil.
func checkTableName(wb *model.Workbook, name string, t *model.SheetTable) error {
	if !formula.ValidName(name) {
		return fmt.Errorf("kells: table name %q: a letter or _, then letters, digits, _ and . only, 255 at most, and no cell reference", name)
	}
	for _, n := range wb.Names {
		if strings.EqualFold(n.Name, name) {
			return fmt.Errorf("kells: table name %q: taken by a name of the workbook", name)
		}
	}
	for _, sh := range wb.Sheets {
		for _, o := range sh.Tables {
			if o != t && strings.EqualFold(o.Name, name) {
				return fmt.Errorf("kells: table name %q: taken by the table of %s of sheet %s", name, rangeRef(o.Range), sh.Name)
			}
		}
	}
	return nil
}

// checkTable checks that Excel takes the cells of t for a table of s, of which
// it has the place among the others when it is not new.
func (s *Sheet) checkTable(t *model.SheetTable) error {
	at, ref := t.Range, rangeRef(t.Range)
	if data := t.Data(); data.Bottom < data.Top {
		return fmt.Errorf("kells: table of %s: no row of data beside its header and total rows", ref)
	}
	for _, o := range s.model.Tables {
		if !strings.EqualFold(o.Name, t.Name) && o.Range.Overlaps(at) {
			return fmt.Errorf("kells: range %s overlaps the table %s", ref, o.Name)
		}
	}
	for _, m := range s.model.Merges {
		if m.Overlaps(at) {
			return fmt.Errorf("kells: range %s overlaps the merged cells %s, which a table has not", ref, rangeRef(m))
		}
	}
	for _, a := range s.model.Arrays {
		if a.Overlaps(at) && (a.Top != a.Bottom || a.Left != a.Right) {
			return fmt.Errorf("kells: range %s overlaps the array formula of %s, which a table has not", ref, rangeRef(a))
		}
	}
	if !t.Look.HeaderRow {
		return nil
	}
	for col := at.Left; col <= at.Right; col++ {
		if c := s.model.Cell(at.Top, col); c != nil && c.Type == model.FormulaCell {
			return headerError(at.Top, col, t)
		}
	}
	return nil
}

// headerError returns the error for a formula in the cell at row and col, of the
// header row of t.
func headerError(row, col int, t *model.SheetTable) error {
	return fmt.Errorf("kells: cell %s names a column of the table %s: a text, no formula", cellRef(row, col), t.Name)
}

// Tables returns the tables of the sheet, from top to bottom, then left to
// right.
func (s *Sheet) Tables() []*SheetTable {
	tables := make([]*SheetTable, len(s.model.Tables))
	for i, t := range s.model.Tables {
		tables[i] = s.wrapSheetTable(t)
	}
	return tables
}

// Table returns the table of the sheet called name, whatever the case, and
// whether it has one.
func (s *Sheet) Table(name string) (*SheetTable, bool) {
	for _, t := range s.model.Tables {
		if strings.EqualFold(t.Name, name) {
			return s.wrapSheetTable(t), true
		}
	}
	return nil, false
}

// RemoveTable makes the table t cells like the others, as Convert to Range does
// in Excel: they keep their values and the look the style of the table gave
// them, and formulas refer to them by their references. It fails for a table of
// another sheet, and for one with slicers, which kells keeps as they are.
func (s *Sheet) RemoveTable(t *SheetTable) error {
	i := -1
	if t != nil {
		i = slices.Index(s.model.Tables, t.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: not a table of sheet %q", s.model.Name)
	}
	if err := checkSlicers(s.book, t.model); err != nil {
		return err
	}
	s.book.DrawTable(s.model, t.model)
	tables := formula.Tables{strings.ToUpper(t.model.Name): formula.TableOf(s.model, t.model)}
	formula.Edit(s.book, true, func(f string, at formula.Place) string { return tables.Resolve(f, at.Sheet, at.Row, at.Table) })
	s.model.Tables = slices.Delete(s.model.Tables, i, i+1)
	return nil
}

// checkSlicers checks that no slicer of the file wb was read from filters t.
func checkSlicers(wb *model.Workbook, t *model.SheetTable) error {
	if len(xlsx.Sliced(wb, t)) > 0 {
		return fmt.Errorf("kells: the table %s has slicers, which need it", t.Name)
	}
	return nil
}

// change makes fn change tables, of s, or the cells that name their columns,
// then gives the formulas of the workbook the names they have since.
func (s *Sheet) change(fn func(), tables ...*model.SheetTable) {
	s.book.Calculated = false
	type versions struct{ before, after *formula.SheetTable }
	vs := make([]versions, len(tables))
	for i, t := range tables {
		old := *t
		vs[i].before = formula.TableOf(s.model, &old)
	}
	fn()
	for i, t := range tables {
		vs[i].after = formula.TableOf(s.model, t)
	}
	vs = slices.DeleteFunc(vs, func(v versions) bool {
		return v.before.Name == v.after.Name && v.before.Range.Left == v.after.Range.Left && slices.Equal(v.before.Names, v.after.Names)
	})
	if len(vs) == 0 {
		return
	}
	formula.Edit(s.book, true, func(f string, at formula.Place) string {
		for _, v := range vs {
			f = formula.Renamed(f, v.before, v.after, at)
		}
		return f
	})
}

// titles returns the tables of s whose header rows have cells of area.
func (s *Sheet) titles(area model.CellRange) []*model.SheetTable {
	var tables []*model.SheetTable
	for _, t := range s.model.Tables {
		if header := t.Range; t.Look.HeaderRow {
			if header.Bottom = header.Top; header.Overlaps(area) {
				tables = append(tables, t)
			}
		}
	}
	return tables
}

// Name returns the name of the table.
func (t *SheetTable) Name() string { return t.model.Name }

// SetName renames the table, in the formulas that refer to it too. It fails for
// a name AddTable refuses.
func (t *SheetTable) SetName(name string) error {
	if err := checkTableName(t.sheet.book, name, t.model); err != nil {
		return err
	}
	old := t.model.Name
	t.sheet.change(func() { t.model.Name = name }, t.model)
	xlsx.RenameTable(t.sheet.book, old, name)
	return nil
}

// Ref returns the cells of the table, such as "A1:C10", those of its header and
// total rows included.
func (t *SheetTable) Ref() string { return rangeRef(t.model.Range) }

// SetRef gives the table the cells of ref, more rows for instance: the first row
// of ref is its header row and the last one its total row, when it has them. The
// cells stay where they are. It fails for cells AddTable refuses, and for those
// without a column that a slicer filters.
func (t *SheetTable) SetRef(ref string) error {
	at, err := parseRange(ref)
	if err != nil {
		return err
	}
	changed := *t.model
	changed.Range = at
	if err := t.sheet.checkTable(&changed); err != nil {
		return err
	}
	for _, i := range xlsx.Sliced(t.sheet.book, t.model) {
		if col := t.model.Range.Left + i; col < at.Left || col > at.Right {
			return fmt.Errorf("kells: range %s has not the column %q of the table %s, which a slicer needs", ref, t.ColumnNames()[i], t.Name())
		}
	}
	changed.Columns = make([]model.SheetColumn, at.Right-at.Left+1)
	for i := range changed.Columns {
		if j := i + at.Left - t.model.Range.Left; j >= 0 && j < len(t.model.Columns) {
			changed.Columns[i] = t.model.Columns[j]
		}
	}
	t.sheet.change(func() { *t.model = changed }, t.model)
	t.sheet.sortTables()
	return nil
}

// SetHeaderRow makes the first row of the table its header row, whose cells name
// its columns, or a row of data like the others: the columns keep their names,
// which no cell shows. It fails for a table that would have no row of data left,
// and for a formula in the first row.
func (t *SheetTable) SetHeaderRow(on bool) error {
	changed := *t.model
	changed.Look.HeaderRow = on
	if err := t.sheet.checkTable(&changed); err != nil {
		return err
	}
	if t.model.Look.HeaderRow && !on {
		changed.Columns = slices.Clone(t.model.Columns)
		for i, name := range t.ColumnNames() {
			changed.Columns[i].Name = name
		}
	}
	t.sheet.change(func() { *t.model = changed }, t.model)
	return nil
}

// SetTotalRow makes the last row of the table its total row, or a row of data
// like the others. Its cells hold texts, or totals, for instance the formula
// "SUBTOTAL(109,Sales[Qty])" for the sum of the rows a filter shows; a number, a
// date or a boolean is a formula in an xlsx file, "42", as Excel takes nothing
// else. It fails for a table that would have no row of data left.
func (t *SheetTable) SetTotalRow(on bool) error {
	changed := *t.model
	changed.Look.TotalRow = on
	if err := t.sheet.checkTable(&changed); err != nil {
		return err
	}
	t.model.Look.TotalRow = on
	t.sheet.book.Calculated = false
	return nil
}

// ColumnNames returns the names of the columns of the table, those formulas
// refer to them by: the texts of the cells of its header row. A saved file has
// "Column1" for the first one without text, and "Qty2" for a second "Qty", as
// Excel, which refuses two columns of a name.
func (t *SheetTable) ColumnNames() []string { return t.sheet.model.ColumnNames(t.model) }

// SetFilterButtons shows the buttons that filter and sort the rows of the table,
// in its header row, or hides them.
func (t *SheetTable) SetFilterButtons(on bool) { t.model.Filter = on }

// FilterButtons returns whether the header row of the table has the buttons that
// filter its rows.
func (t *SheetTable) FilterButtons() bool { return t.model.Filter }

// SetStyle gives the table the look of the table style called name: one of the
// workbook, or a ready-made one, such as StyleTableMedium2, which is added to it.
// The cells keep the formats they have, which show over those of the style.
// "" takes the style off. It fails when there is no such style.
func (t *SheetTable) SetStyle(name StyleName) error {
	name, err := tableStyleOf(t.sheet.book, name)
	if err == nil {
		t.model.Style = string(name)
	}
	return err
}
