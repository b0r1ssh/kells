package formula

import (
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
)

// TableRef is a reference to the table of a sheet, as formulas have them
// ([ECMA-376] Part 1, 18.17.6.7): "Sales[Qty]", "Sales[[#This Row],[Qty]]",
// "Sales[[#Headers],[Qty]:[Price]]".
type TableRef struct {
	// Table is the name of the table, "" for that of the cell of the formula.
	Table string
	// Items are the parts of the table, among those of specials: its rows of
	// data when there are none.
	Items []string
	// First and Last are the columns, "" for all of them, the same one for
	// one alone.
	First, Last string
	// Bare is set for a name alone, "SUM(Sales)": the rows of data of the
	// table of that name, or else what another name stands for.
	Bare bool
}

// The parts of a table a reference may be to.
const (
	allRows     = "#All"
	dataRows    = "#Data"
	headerRow   = "#Headers"
	totalRow    = "#Totals"
	formulasRow = "#This Row"
)

// specials are these parts, by their names in lower case.
var specials = map[string]string{
	"#all": allRows, "#data": dataRows, "#headers": headerRow, "#totals": totalRow, "#this row": formulasRow,
}

// String returns r as xlsx files write it.
func (r TableRef) String() string {
	if r.Bare {
		return r.Table
	}
	var parts []string
	for _, item := range r.Items {
		parts = append(parts, "["+item+"]")
	}
	column := escapeColumn(r.First)
	switch {
	case r.First != r.Last:
		parts = append(parts, "["+column+"]:["+escapeColumn(r.Last)+"]")
	case r.First != "" && len(parts) == 0 && strings.Trim(r.First, " ") == r.First:
		return r.Table + "[" + column + "]"
	case r.First != "":
		parts = append(parts, "["+column+"]")
	}
	if len(parts) == 1 && r.First == "" {
		return r.Table + parts[0]
	}
	return r.Table + "[" + strings.Join(parts, ",") + "]"
}

// escapeColumn returns the name of a column as references write it: "'"
// before the characters that have a meaning between their brackets.
func escapeColumn(name string) string {
	var b strings.Builder
	for i := range len(name) {
		if strings.IndexByte("[]#'@", name[i]) >= 0 {
			b.WriteByte('\'')
		}
		b.WriteByte(name[i])
	}
	return b.String()
}

// unescapeColumn returns the name of a column that references write as s.
func unescapeColumn(s string) string {
	if !strings.Contains(s, "'") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parseTableRef returns the reference to table that brackets give, the outer
// ones included, and whether they give one.
func parseTableRef(table, brackets string) (TableRef, bool) {
	r := TableRef{Table: table}
	if len(brackets) < 2 || brackets[len(brackets)-1] != ']' {
		return r, false
	}
	inside := strings.TrimSpace(brackets[1 : len(brackets)-1])
	if rest, ok := strings.CutPrefix(inside, "@"); ok { // "[@Qty]", "[@[Unit price]]" or "[@]"
		r.Items = []string{formulasRow}
		if inside = strings.TrimSpace(rest); !strings.HasPrefix(inside, "[") {
			r.First = unescapeColumn(inside)
			r.Last = r.First
			return r, true
		}
	}
	if !strings.HasPrefix(inside, "[") {
		if s := specials[strings.ToLower(inside)]; s != "" {
			r.Items = []string{s}
		} else {
			// The column as it is, the spaces at its ends included.
			r.First = unescapeColumn(brackets[1 : len(brackets)-1])
			r.Last = r.First
		}
		return r, true
	}
	columns := 0
	for inside != "" {
		end := bracket(inside, 0)
		if inside[0] != '[' || inside[end-1] != ']' {
			return r, false
		}
		item := inside[1 : end-1]
		inside = strings.TrimLeft(inside[end:], " ")
		if s := specials[strings.ToLower(strings.TrimSpace(item))]; s != "" {
			r.Items = append(r.Items, s)
		} else {
			switch columns++; columns {
			case 1:
				r.First = unescapeColumn(item)
				r.Last = r.First
			case 2:
				r.Last = unescapeColumn(item)
			default:
				return r, false
			}
		}
		if inside != "" {
			if inside[0] != ',' && inside[0] != ':' {
				return r, false
			}
			inside = strings.TrimLeft(inside[1:], " ")
		}
	}
	return r, true
}

// MapTables returns formula f with each reference to a table replaced by what
// fn returns for it, when it returns true. Those to the tables of other
// workbooks stay as they are, as do the parameters of LET and LAMBDA called
// like a table.
func MapTables(f string, fn func(r TableRef) (string, bool)) string {
	params := lambdaParams(f)
	var b strings.Builder
	b.Grow(len(f) + 8)
	for i := 0; i < len(f); {
		j := i + 1
		switch c := f[i]; {
		case c == '"':
			j = quoted(f, i)
		case c == '\'':
			if j = quoted(f, i); j < len(f) && f[j] == '!' {
				j = onSheet(f, j+1)
			}
		case c == '[':
			j = bracket(f, i)
			if k := skipSheet(f, j); k > j { // another workbook
				j = onSheet(f, k)
			} else if r, ok := parseTableRef("", f[i:j]); ok {
				if s, ok := fn(r); ok {
					b.WriteString(s)
					i = j
					continue
				}
			}
		case c == '#':
			for j < len(f) && (isASCIIWord(f[j]) || f[j] == '/') {
				j++
			}
		case c >= '0' && c <= '9':
			j = max(number(f, i), j)
		case isWordStart(f, i):
			j = word(f, i)
			r := TableRef{Table: f[i:j], Bare: true}
			switch {
			case j < len(f) && f[j] == '!':
				j = onSheet(f, j+1)
				r = TableRef{}
			case j < len(f) && f[j] == ':' && sheetAt(f, j+1) > 0: // the first of several sheets
				j = onSheet(f, sheetAt(f, j+1))
				r = TableRef{}
			case j < len(f) && f[j] == '[':
				k := bracket(f, j)
				if ref, ok := parseTableRef(f[i:j], f[j:k]); ok {
					r = ref
				} else {
					r = TableRef{}
				}
				j = k
			case j < len(f) && f[j] == '(' || !ValidName(f[i:j]) || params[strings.ToUpper(f[i:j])] != "":
				r = TableRef{}
			default:
				if k, _, ok := ranged(f, i, j, 0, 0); ok { // columns, "A:C"
					j, r = k, TableRef{}
				}
			}
			if r.Table != "" {
				if s, ok := fn(r); ok {
					b.WriteString(s)
					i = j
					continue
				}
			}
		}
		b.WriteString(f[i:j])
		i = j
	}
	return b.String()
}

// onSheet returns the end of what f refers to at i on the sheet before it: a
// name with its brackets, or the first word of a range.
func onSheet(f string, i int) int {
	if i < len(f) && isWordStart(f, i) {
		if i = word(f, i); i < len(f) && f[i] == '[' {
			return bracket(f, i)
		}
	}
	return i
}

// SheetTable is a table that formulas may refer to: that of a sheet, with the
// names of its columns.
type SheetTable struct {
	*model.SheetTable
	Sheet  *model.Sheet
	Names  []string
	places map[string]int // the place of each column, by its name in lower case
}

// TableOf returns t, a table of sh, for formulas to refer to.
func TableOf(sh *model.Sheet, t *model.SheetTable) *SheetTable {
	st := &SheetTable{SheetTable: t, Sheet: sh, Names: sh.ColumnNames(t), places: map[string]int{}}
	for i, name := range st.Names {
		st.places[strings.ToLower(name)] = i
	}
	return st
}

// span returns the places in t of the columns r refers to, all of them when it
// names none, and whether t has them.
func (t *SheetTable) span(r TableRef) (first, last int, ok bool) {
	if r.First == "" {
		return 0, len(t.Names) - 1, true
	}
	a, ok := t.places[strings.ToLower(r.First)]
	b, ok2 := t.places[strings.ToLower(r.Last)]
	return min(a, b), max(a, b), ok && ok2
}

// cells returns the cells of t that r refers to, from a formula of row on
// sheet, nil for that of a name.
func (t *SheetTable) cells(r TableRef, sheet *model.Sheet, row int) string {
	first, last, ok := t.span(r)
	has := func(item string) bool { return slices.Contains(r.Items, item) }
	if !ok || has(headerRow) && !t.Look.HeaderRow || has(totalRow) && !t.Look.TotalRow {
		return RefError
	}
	data := t.Data()
	top, bottom, absolute := data.Top, data.Bottom, "$" // of the rows
	switch {
	case has(allRows):
		top, bottom = t.Range.Top, t.Range.Bottom
	case has(formulasRow):
		if sheet != t.Sheet || row < data.Top || row > data.Bottom {
			return "#VALUE!"
		}
		top, bottom, absolute = row, row, ""
	case has(headerRow) && !has(dataRows):
		top, bottom = t.Range.Top, t.Range.Top
	case has(totalRow) && !has(dataRows):
		top, bottom = t.Range.Bottom, t.Range.Bottom
	case has(headerRow):
		top = t.Range.Top
	case has(totalRow):
		bottom = t.Range.Bottom
	}
	cell := func(row, col int) string { return "$" + ColName(t.Range.Left+col) + absolute + strconv.Itoa(row+1) }
	ref := cell(top, first)
	if top != bottom || first != last {
		ref += ":" + cell(bottom, last)
	}
	if sheet != t.Sheet {
		ref = QuoteSheet(t.Sheet.Name) + "!" + ref
	}
	return ref
}

// Subtotal returns the number of the function that formula f, of a cell of the
// total row of t, gives SUBTOTAL to compute over the column at place col: 109
// for a sum. It returns 0 for any other formula.
func (t *SheetTable) Subtotal(f string, col int) int {
	const function = "SUBTOTAL("
	if len(f) < len(function) || !strings.EqualFold(f[:len(function)], function) || !strings.HasSuffix(f, ")") {
		return 0
	}
	number, ref, _ := strings.Cut(f[len(function):len(f)-1], ",")
	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil {
		return 0
	}
	ref = strings.TrimSpace(ref)
	relative := func(cells string) string { return strings.ReplaceAll(cells, "$", "") }
	if strings.EqualFold(relative(ref), relative(t.cells(TableRef{First: t.Names[col], Last: t.Names[col]}, t.Sheet, 0))) {
		return n
	}
	i := strings.IndexByte(ref, '[')
	if i < 0 || i > 0 && word(ref, 0) != i || bracket(ref, i) != len(ref) {
		return 0
	}
	r, ok := parseTableRef(ref[:i], ref[i:])
	if !ok || r.Table != "" && !strings.EqualFold(r.Table, t.Name) || len(r.Items) > 0 || r.First == "" {
		return 0
	}
	if first, last, ok := t.span(r); !ok || first != col || last != col {
		return 0
	}
	return n
}

// Tables are the tables of a workbook, by their names in capitals.
type Tables map[string]*SheetTable

// TablesOf returns the tables of sheets.
func TablesOf(sheets []*model.Sheet) Tables {
	ts := Tables{}
	for _, sh := range sheets {
		for _, t := range sh.Tables {
			ts[strings.ToUpper(t.Name)] = TableOf(sh, t)
		}
	}
	return ts
}

// of returns the table r refers to from a cell of the table own, nil for one
// of none, or when ts has not that table.
func (ts Tables) of(r TableRef, own *model.SheetTable) *SheetTable {
	if r.Table == "" && own != nil {
		r.Table = own.Name
	}
	return ts[strings.ToUpper(r.Table)]
}

// state reports whether refs, those of a formula, are to tables of ts and to
// columns they have. The one whose formula leaves its name out may be any.
func (ts Tables) state(refs []TableRef) bool {
	for _, r := range refs {
		if r.Table == "" && len(ts) > 0 {
			continue
		}
		t := ts.of(r, nil)
		if t == nil {
			return false
		}
		if _, _, ok := t.span(r); !ok {
			return false
		}
	}
	return true
}

// Resolve returns formula f, that of a cell of sheet at row, in the table own
// or nil, or, when sheet is nil, of a name, with its references to the tables of
// ts made to their cells: "Sales[Qty]" is "$C$2:$C$4". One to a part a table
// has not, or, out of the table, to the row of the formula, is an error, as in
// Excel.
func (ts Tables) Resolve(f string, sheet *model.Sheet, row int, own *model.SheetTable) string {
	if len(ts) == 0 {
		return f
	}
	return MapTables(f, func(r TableRef) (string, bool) {
		t := ts.of(r, own)
		if t == nil {
			return "", false
		}
		return t.cells(r, sheet, row), true
	})
}

// Removed returns formula f once the tables of ts are removed with their cells:
// its references to them made #REF!, as Excel makes them.
func (ts Tables) Removed(f string) string {
	if len(ts) == 0 {
		return f
	}
	return MapTables(f, func(r TableRef) (string, bool) { return RefError, ts.of(r, nil) != nil })
}

// Written returns formula f, that of a cell of the table own or nil, as the
// files of Excel have it: its references to tables whole, "Sales[]" for a table
// alone, whose name Excel does not find in a file otherwise, and those to tables
// or columns that ts has not made #REF!, as Excel makes them, which repairs a
// file that has others.
func (ts Tables) Written(f string, own *model.SheetTable) string {
	if len(ts) == 0 && !strings.Contains(f, "[") {
		return f
	}
	return MapTables(f, func(r TableRef) (string, bool) {
		t := ts.of(r, own)
		if t == nil {
			return RefError, !r.Bare // another name
		}
		if _, _, ok := t.span(r); !ok {
			return RefError, true
		}
		r.Table, r.Bare = t.Name, false
		return r.String(), true
	})
}

// Renamed returns formula f, that of at, once the table before is the one after,
// of another name, of other cells, or with other names for its columns: its
// references to the first one made to the second, or to the cells they were to,
// for a column it no longer has.
func Renamed(f string, before, after *SheetTable, at Place) string {
	return MapTables(f, func(r TableRef) (string, bool) {
		if !strings.EqualFold(r.Table, before.Name) && (r.Table != "" || at.Table != after.SheetTable) {
			return "", false
		}
		renamed := r
		if r.Table != "" {
			renamed.Table = after.Name
		}
		for _, name := range []*string{&renamed.First, &renamed.Last} {
			i, ok := before.places[strings.ToLower(*name)]
			if !ok {
				continue
			}
			if i += before.Range.Left - after.Range.Left; i < 0 || i >= len(after.Names) {
				return before.cells(r, at.Sheet, at.Row), true
			}
			*name = after.Names[i]
		}
		return renamed.String(), !slices.Equal([]string{r.Table, r.First, r.Last}, []string{renamed.Table, renamed.First, renamed.Last})
	})
}

// SettleTables ends the reading of the tables of wb: it leaves out those Excel
// takes for damaged, to whose cells formulas refer from then on, and gives the
// others names it takes, no two alike nor that of a name of the workbook,
// whatever the case. The formulas of their total rows that are but a value, as 42,
// become it: Excel holds no other value there than a text.
func SettleTables(wb *model.Workbook) {
	gone := Tables{}
	wb.SettleTables(func(sh *model.Sheet, t *model.SheetTable) { gone[strings.ToUpper(t.Name)] = TableOf(sh, t) })
	taken := map[string]bool{}
	for _, n := range wb.Names {
		taken[strings.ToUpper(n.Name)] = true
	}
	next := map[string]int{} // the number to try first after each name
	for _, sh := range wb.Sheets {
		for _, t := range sh.Tables {
			t.Name = validName(t.Name)
			name, n := t.Name, max(next[strings.ToUpper(t.Name)], 2)
			for ; taken[strings.ToUpper(t.Name)]; n++ {
				t.Name = name + "_" + strconv.Itoa(n)
			}
			next[strings.ToUpper(name)] = n
			taken[strings.ToUpper(t.Name)] = true
		}
	}
	maps.DeleteFunc(gone, func(name string, _ *SheetTable) bool { return taken[name] })
	if len(gone) > 0 {
		Edit(wb, true, func(f string, at Place) string { return gone.Resolve(f, at.Sheet, at.Row, at.Table) })
	}
	for _, sh := range wb.Sheets {
		for _, t := range sh.Tables {
			for col := t.Range.Left; t.Look.TotalRow && col <= t.Range.Right; col++ {
				c := sh.Cell(t.Range.Bottom, col)
				if _, array := sh.ArrayAt(t.Range.Bottom, col); c != nil && !array && isResult(c) {
					*c = c.ResultValue()
				}
			}
		}
	}
}

// isResult reports whether c holds a formula that is but its result, a number, a
// date or a boolean.
func isResult(c *model.Cell) bool {
	if c.Type != model.FormulaCell {
		return false
	}
	switch v := c.ResultValue(); v.Type {
	case model.BoolCell:
		return strings.EqualFold(c.Text, v.Written())
	case model.NumberCell, model.DateCell:
		n, err := strconv.ParseFloat(c.Text, 64)
		return err == nil && !math.IsInf(n, 0) && !math.IsNaN(n) // which would be names
	}
	return false
}

// validName returns name as Excel may take it for the name of a table: "_" in
// the place of the characters it refuses.
func validName(name string) string {
	if name == "" {
		return "Table"
	}
	name = strings.Map(func(r rune) rune {
		if s := string(r); r != '$' && word(s, 0) > 0 {
			return r
		}
		return '_'
	}, name)
	for length(name) > 250 { // with room for a number after it
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	if !ValidName(name) {
		return "_" + name
	}
	return name
}
