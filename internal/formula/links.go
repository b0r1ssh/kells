package formula

import (
	"cmp"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Links are what a formula refers to that its workbook states apart from
// its cells.
type Links struct {
	Names  []string   // the names, in capitals, those of a sheet without it
	Scoped bool       // the name of a sheet, with it, "Sheet2!Rate"
	Tables []TableRef // the tables, "Table1[Col]", but those by their name alone
	Books  bool       // another workbook, by its number, "[1]Sheet1!A1"
	Self   bool       // the workbook itself as another one, "[0]!Rate"
	// Bare is set for cells without their sheet, "A1", which the name of a
	// workbook may not refer to in Excel.
	Bare bool
	// Files is set for another workbook by its path, as FromODF gives those
	// of ods files, for the label of a column or a row, "'Sales' 'May'", and
	// for a cell of the sheet shown, "!A1": Excel takes none of them in the
	// formula of a cell.
	Files bool
}

// LinksOf returns what formula f refers to.
func LinksOf(f string) Links {
	var l Links
	params := lambdaParams(f)
	afterSheet := false // what follows is on the sheet just named
	for i := 0; i < len(f); {
		sheet := afterSheet
		afterSheet = false
		switch c := f[i]; {
		case c == '"':
			i = quoted(f, i)
		case c == '[':
			j := bracket(f, i)
			if n := strings.Trim(f[i:j], "[]"); j < len(f) && n != "" && strings.Trim(n, "0123456789") == "" && (i == 0 || !endsWithName(f[:i])) {
				if strings.Trim(n, "0") == "" {
					l.Self = true
				} else {
					l.Books = true
				}
				i = skipSheet(f, j)
				afterSheet = f[j] != '!' // "[0]!Rate" is of no sheet
				if k := onSheet(f, i); k > i && f[k-1] == ']' {
					i, afterSheet = k, false // a table of that workbook
				}
				continue
			}
			l.addTable("", f[i:j])
			i = j
		case c == '\'':
			j := quoted(f, i)
			if j == len(f) || f[j] != '!' {
				l.Files = true // a label
				i = j
				continue
			}
			if book, _, ok := strings.Cut(strings.TrimPrefix(f[i:j], "'["), "]"); ok && strings.HasPrefix(f[i:], "'[") {
				if book == "" || strings.Trim(book, "0123456789") != "" {
					l.Files = true
				} else {
					l.Books = true
				}
			}
			i, afterSheet = j+1, true
		case c == '!':
			l.Files = true
			i++
		case c == '#':
			// An error, such as #N/A, or the cells a formula spills on.
			for i++; i < len(f) && (isASCIIWord(f[i]) || f[i] == '/'); i++ {
			}
			if i < len(f) && (f[i] == '!' || f[i] == '?') {
				i++
			}
		case c >= '0' && c <= '9':
			j := number(f, i)
			if k, _, ok := rowRange(f, i, j, 0); ok {
				j = k
				l.Bare = l.Bare || !sheet
			}
			i = max(j, i+1)
		case isWordStart(f, i):
			j := word(f, i)
			next := strings.TrimLeft(f[j:], " ")
			up := strings.ToUpper(f[i:j])
			_, isCell := parseRef(f[i:j])
			k, _, isRange := ranged(f, i, j, 0, 0)
			switch {
			case strings.HasPrefix(next, "("):
				i = j
			case strings.HasPrefix(f[j:], "!"):
				i, afterSheet = j+1, true
			case strings.HasPrefix(f[j:], "["):
				k := bracket(f, j)
				l.addTable(f[i:j], f[j:k])
				i = k
			case j < len(f) && f[j] == ':' && sheetAt(f, j+1) > 0:
				i, afterSheet = sheetAt(f, j+1), true // the first of several sheets
			case isRange:
				i, l.Bare = k, l.Bare || !sheet
			case isCell:
				i, l.Bare = j, l.Bare || !sheet
			case !sheet && (up == "TRUE" || up == "FALSE" || params[up] != ""):
				i = j
			default:
				l.Names, l.Scoped = append(l.Names, up), l.Scoped || sheet
				i = j
			}
		default:
			i++
		}
	}
	return l
}

// addTable adds the reference to the table called table, "" for that of the
// cell, that brackets give, damaged ones included, which no table states.
func (l *Links) addTable(table, brackets string) {
	r, ok := parseTableRef(table, brackets)
	if !ok {
		r.First, r.Last = brackets, brackets
	}
	l.Tables = append(l.Tables, r)
}

// skipSheet returns the place after the sheet f names at i and its "!", i
// when it names none.
func skipSheet(f string, i int) int {
	if i < len(f) && f[i] == '!' {
		return i + 1 // the workbook itself: "[1]!Name"
	}
	if j := sheetAt(f, i); j > 0 {
		return j
	}
	return i
}

// sheetAt returns the place after the "!" of the sheet that f names at i,
// 0 when it names none.
func sheetAt(f string, i int) int {
	if i < len(f) && isWordStart(f, i) {
		if j := word(f, i); j < len(f) && f[j] == '!' {
			return j + 1
		}
	}
	return 0
}

// Known is what a file states of what its formulas refer to.
type Known struct {
	Names   map[string]bool // the names, in capitals
	AnyName bool            // the names not among Names too: their formulas show an error, as before
	Tables  Tables
	// Cells are the tables that formulas refer to by their cells instead.
	Cells               Tables
	Books, Self, Scoped bool
}

// States reports whether the formulas of the file may be f.
func (k Known) States(f string) bool {
	l := LinksOf(f)
	if l.Files || !k.Tables.state(l.Tables) || l.Books && !k.Books || l.Self && !k.Self || l.Scoped && !k.Scoped {
		return false
	}
	for _, n := range l.Names {
		if _, isTable := k.Tables[n]; !isTable && !k.AnyName && !k.Names[n] {
			return false
		}
	}
	return true
}

// Stated returns sh as a file that states known may hold it: sh itself, or a
// copy in which the formulas read that refer to anything else give way to
// the value they had when their file was saved, the results of array
// formulas included. A formula without value stays. The references to tables
// are as the file may have them: see Tables.Written.
func Stated(sh *model.Sheet, known Known) *model.Sheet {
	var out *model.Sheet
	lost := map[model.CellRange]bool{}
	value := func(i, j int, v model.Cell) {
		if out == nil {
			c := *sh
			out = &c
			out.Rows = append([]model.Row(nil), sh.Rows...)
		}
		if &out.Rows[i].Cells[0] == &sh.Rows[i].Cells[0] {
			out.Rows[i].Cells = append([]model.Cell(nil), sh.Rows[i].Cells...)
		}
		out.Rows[i].Cells[j] = v
	}
	tableAt := sh.TablesAcross()
	for i := range sh.Rows {
		row := sh.Rows[i].Index
		for j := range sh.Rows[i].Cells {
			c := &sh.Rows[i].Cells[j]
			if c.Type != model.FormulaCell {
				continue
			}
			var own *model.SheetTable
			if strings.Contains(c.Text, "[") {
				own = tableAt(row, c.Col)
			}
			f := known.Cells.Resolve(c.Text, sh, row, own)
			if c.Result != model.NoValue && !known.States(f) {
				value(i, j, c.ResultValue())
				if a, ok := sh.ArrayAt(row, c.Col); ok {
					lost[a] = true
				}
				continue
			}
			if f = known.Tables.Written(f, own); f != c.Text {
				v := *c
				v.Text = f
				value(i, j, v)
			}
		}
	}
	if len(lost) == 0 {
		if out == nil {
			return sh
		}
		return out
	}
	out.Arrays = nil
	for _, a := range sh.Arrays {
		if !lost[a] {
			out.Arrays = append(out.Arrays, a)
			continue
		}
		sh.EachPlace(a, func(i, j int) {
			if c := &sh.Rows[i].Cells[j]; c.Type == model.NoValue && c.Result != model.NoValue {
				value(i, j, c.ResultValue())
			}
		})
	}
	return out
}

// RemoveSheet returns formula f once the sheet called sheet is removed from
// its workbook: the references to it, or to a range of sheets it ends,
// become #REF!, as Excel makes them.
func RemoveSheet(f, sheet string) string {
	names := func(s string) bool {
		first, last, _ := strings.Cut(s, ":")
		return strings.EqualFold(first, sheet) || strings.EqualFold(last, sheet)
	}
	var b strings.Builder
	// lost writes #REF! in the place of the reference whose cells start at i,
	// and returns its end.
	lost := func(i int) int {
		b.WriteString(RefError)
		if end, _, _, ok := address(f, i); ok {
			return end
		}
		if strings.HasPrefix(f[i:], RefError) {
			return i + len(RefError)
		}
		if i < len(f) && isWordStart(f, i) {
			return word(f, i) // a name of the sheet
		}
		return i
	}
	for i := 0; i < len(f); {
		j := i + 1
		switch c := f[i]; {
		case c == '"':
			j = quoted(f, i)
		case c == '[':
			j = bracket(f, i)
			if j == len(f) || f[j] != '\'' {
				j = skipSheet(f, j) // a sheet of another workbook
			}
		case c == '\'':
			if j = quoted(f, i); j < len(f) && f[j] == '!' {
				j++
				if names(unquote(f[i : j-1])) {
					i = lost(j)
					continue
				}
			}
		case isWordStart(f, i):
			j = word(f, i)
			end := j
			if j < len(f) && f[j] == ':' && sheetAt(f, j+1) > 0 {
				end = sheetAt(f, j+1) - 1
			}
			if end < len(f) && f[end] == '!' {
				j = end + 1
				if names(f[i:end]) {
					i = lost(j)
					continue
				}
			}
		}
		b.WriteString(f[i:j])
		i = j
	}
	return b.String()
}

// ValidName reports whether Excel takes name as the name of cells or of a
// formula: a letter, "_" or "\\" first, then letters, digits, ".", "_",
// "?" and "\\", 255 characters at most, and no reference to a cell.
func ValidName(name string) bool {
	return name != "" && length(name) <= 255 && isWordStart(name, 0) && word(name, 0) == len(name) && !strings.Contains(name, "$") && !isReference(name)
}

// isReference reports whether Excel reads name as a reference, such as "TAX2010",
// a cell of its 16384 columns, or "R1C1".
func isReference(name string) bool {
	_, isCell := parseRef(name)
	return isCell || isRowCol(name)
}

// FreeNames gives the names of wb, those of its tables included, that Excel
// reads as references, such as "TAX2010", a cell of its 16384 columns, the ones
// it gives them when it converts a file of fewer columns: "_TAX2010", in the
// formulas too.
func FreeNames(wb *model.Workbook) {
	names := make([]*string, 0, len(wb.Names))
	for i := range wb.Names {
		names = append(names, &wb.Names[i].Name)
	}
	for _, sh := range wb.Sheets {
		for _, t := range sh.Tables {
			names = append(names, &t.Name)
		}
	}
	if !slices.ContainsFunc(names, func(name *string) bool { return isReference(*name) }) {
		return
	}
	taken := map[string]bool{}
	for _, name := range names {
		taken[strings.ToUpper(*name)] = true
	}
	free := map[string]string{} // the new names, by the old ones in capitals
	for _, name := range names {
		up := strings.ToUpper(*name)
		if isReference(up) && free[up] == "" {
			free[up] = "_" + *name
			for taken[strings.ToUpper(free[up])] {
				free[up] = "_" + free[up]
			}
		}
		*name = cmp.Or(free[up], *name)
	}
	Edit(wb, true, func(f string, _ Place) string {
		return mapWords(f, func(word string, next byte) string {
			if next == '(' || next == '!' {
				return word
			}
			return cmp.Or(free[strings.ToUpper(word)], word)
		})
	})
}
