// Package formula handles the formulas of spreadsheets, in the A1
// notation of Excel that .xlsx files hold: without their "=", functions
// by their English names, "," between arguments.
package formula

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
)

// RefError is the reference that points out of the sheet.
const RefError = "#REF!"

// Shift returns formula f moved by dr rows and dc columns, as Excel moves
// a formula it copies, or shares among cells: its relative references
// move, "A1+$B2" one row down and one column right is "B2+$B3"; absolute
// ones stay. A reference moved out of the sheet becomes #REF!. Strings,
// names, functions and the references of tables stay as they are.
func Shift(f string, dr, dc int) string {
	if dr == 0 && dc == 0 {
		return f
	}
	var b strings.Builder
	b.Grow(len(f) + 8)
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"' || c == '\'':
			j := quoted(f, i)
			b.WriteString(f[i:j])
			i = j
		case c == '[':
			j := bracket(f, i)
			b.WriteString(f[i:j])
			i = j
		case c == '#':
			// An error, such as #DIV/0! or #N/A.
			j := i + 1
			for j < len(f) && (isASCIIWord(f[j]) || f[j] == '/') {
				j++
			}
			if j < len(f) && (f[j] == '!' || f[j] == '?') {
				j++
			}
			b.WriteString(f[i:j])
			i = j
		case c >= '0' && c <= '9':
			j := number(f, i)
			if k, s, ok := rowRange(f, i, j, dr); ok {
				b.WriteString(s)
				i = k
				continue
			}
			b.WriteString(f[i:j])
			i = j
		case isWordStart(f, i):
			j := word(f, i)
			tok := f[i:j]
			next := byte(0)
			if j < len(f) {
				next = f[j]
			}
			if next == '(' || next == '!' || next == '[' {
				b.WriteString(tok) // a function, a sheet, a table
				i = j
				continue
			}
			if k, s, ok := ranged(f, i, j, dr, dc); ok {
				b.WriteString(s)
				i = k
				continue
			}
			if r, ok := parseRef(tok); ok {
				b.WriteString(r.shift(dr, dc))
			} else {
				b.WriteString(tok)
			}
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// quoted returns the end of the string or the quoted sheet name that
// starts at i, its quotes doubled inside.
func quoted(f string, i int) int {
	q := f[i]
	for j := i + 1; j < len(f); j++ {
		if f[j] == q {
			if j+1 < len(f) && f[j+1] == q {
				j++
				continue
			}
			return j + 1
		}
	}
	return len(f)
}

// bracket returns the end of the brackets that open at i, nested ones
// included: the reference of a table, or an external workbook.
func bracket(f string, i int) int {
	depth := 0
	for j := i; j < len(f); j++ {
		switch f[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j + 1
			}
		case '\'':
			j++ // an escaped character of a table
		}
	}
	return len(f)
}

// number returns the end of the number that starts at i.
func number(f string, i int) int {
	j := i
	for j < len(f) && (f[j] >= '0' && f[j] <= '9' || f[j] == '.') {
		j++
	}
	if j < len(f) && (f[j] == 'e' || f[j] == 'E') {
		k := j + 1
		if k < len(f) && (f[k] == '+' || f[k] == '-') {
			k++
		}
		if k < len(f) && f[k] >= '0' && f[k] <= '9' {
			for k < len(f) && f[k] >= '0' && f[k] <= '9' {
				k++
			}
			j = k
		}
	}
	return j
}

func isASCIIWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// isWordStart reports whether a name or a reference starts at i.
func isWordStart(f string, i int) bool {
	c := f[i]
	if c == '$' || c == '_' || c == '\\' || isASCIIWord(c) && (c < '0' || c > '9') {
		return true
	}
	if c < utf8.RuneSelf {
		return false
	}
	r, _ := utf8.DecodeRuneInString(f[i:])
	return unicode.IsLetter(r)
}

// word returns the end of the name or reference that starts at i.
func word(f string, i int) int {
	j := i
	for j < len(f) {
		c := f[j]
		if isASCIIWord(c) || c == '$' || c == '.' || c == '\\' || c == '?' {
			j++
			continue
		}
		if c < utf8.RuneSelf {
			break
		}
		r, n := utf8.DecodeRuneInString(f[j:])
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		j += n
	}
	return j
}

// ref is a reference to a cell, a column or a row.
type ref struct {
	row, col       int
	absRow, absCol bool
	hasRow, hasCol bool
}

// parseRef parses a reference to a cell, "$A1".
func parseRef(s string) (ref, bool) {
	var r ref
	rest, ok := parseColPart(s, &r)
	if !ok || !parseRowPart(rest, &r) {
		return ref{}, false
	}
	return r, true
}

// Cell returns the row and the column, from 0, of a reference to a cell,
// "$B$5", and whether it is one.
func Cell(s string) (row, col int, ok bool) {
	r, ok := parseRef(s)
	return r.row, r.col, ok
}

// parseColPart parses the column of a reference and returns what follows.
func parseColPart(s string, r *ref) (string, bool) {
	if strings.HasPrefix(s, "$") {
		r.absCol, s = true, s[1:]
	}
	i := 0
	for i < len(s) && (s[i]|0x20 >= 'a' && s[i]|0x20 <= 'z') {
		i++
	}
	c, ok := parseCol(s[:i])
	if !ok {
		return "", false
	}
	r.col, r.hasCol = c, true
	return s[i:], true
}

// parseRowPart parses the row of a reference, which must be all of s.
func parseRowPart(s string, r *ref) bool {
	if strings.HasPrefix(s, "$") {
		r.absRow, s = true, s[1:]
	}
	if s == "" || len(s) > 7 || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	n, _ := strconv.Atoi(s)
	if n > maxRows {
		return false
	}
	r.row, r.hasRow = n-1, true
	return true
}

// shift returns the reference moved, or #REF! when it leaves the sheet.
func (r ref) shift(dr, dc int) string {
	if r.hasRow && !r.absRow {
		r.row += dr
	}
	if r.hasCol && !r.absCol {
		r.col += dc
	}
	if r.hasRow && (r.row < 0 || r.row >= maxRows) || r.hasCol && (r.col < 0 || r.col >= maxCols) {
		return RefError
	}
	var b strings.Builder
	if r.hasCol {
		if r.absCol {
			b.WriteByte('$')
		}
		b.WriteString(colName(r.col))
	}
	if r.hasRow {
		if r.absRow {
			b.WriteByte('$')
		}
		b.WriteString(strconv.Itoa(r.row + 1))
	}
	return b.String()
}

// ranged returns the range of cells or of columns whose first reference
// is f[i:j], moved, and its end; false when f[i:j] starts none.
func ranged(f string, i, j, dr, dc int) (int, string, bool) {
	if j >= len(f) || f[j] != ':' || j+1 >= len(f) || !isWordStart(f, j+1) {
		return 0, "", false
	}
	k := word(f, j+1)
	if k < len(f) && (f[k] == '(' || f[k] == '!') {
		return 0, "", false
	}
	a, b := f[i:j], f[j+1:k]
	if ra, ok := parseRef(a); ok {
		if rb, ok := parseRef(b); ok {
			return k, join(ra.shift(dr, dc), rb.shift(dr, dc)), true
		}
		return 0, "", false
	}
	var ca, cb ref
	if rest, ok := parseColPart(a, &ca); ok && rest == "" {
		if rest, ok := parseColPart(b, &cb); ok && rest == "" {
			return k, join(ca.shift(dr, dc), cb.shift(dr, dc)), true
		}
	}
	// A range of rows whose first is absolute: "$1:$3".
	if strings.HasPrefix(a, "$") && parseRowPart(a, &ca) && parseRowPart(b, &cb) {
		return k, join(ca.shift(dr, dc), cb.shift(dr, dc)), true
	}
	return 0, "", false
}

// rowRange returns the range of rows whose first row is the number
// f[i:j], moved, and its end; false when f[i:j] starts none.
func rowRange(f string, i, j, dr int) (int, string, bool) {
	if j >= len(f) || f[j] != ':' || j+1 >= len(f) {
		return 0, "", false
	}
	k := j + 1
	if f[k] == '$' {
		k++
	}
	for k < len(f) && f[k] >= '0' && f[k] <= '9' {
		k++
	}
	if k < len(f) && (isASCIIWord(f[k]) || f[k] == '.') {
		return 0, "", false
	}
	var a, b ref
	if !parseRowPart(f[i:j], &a) || !parseRowPart(f[j+1:k], &b) {
		return 0, "", false
	}
	return k, join(a.shift(dr, 0), b.shift(dr, 0)), true
}

// join joins the ends of a range, which is #REF! when one of them is.
func join(a, b string) string {
	if a == RefError || b == RefError {
		return RefError
	}
	return a + ":" + b
}

// The limits of a sheet, those of Excel.
const (
	maxRows = model.MaxRows
	maxCols = model.MaxColumns
)

// parseCol returns the column, from 0, of its letters, such as "B".
func parseCol(s string) (int, bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	c := 0
	for i := 0; i < len(s); i++ {
		ch := s[i] | 0x20
		if ch < 'a' || ch > 'z' {
			return 0, false
		}
		c = c*26 + int(ch-'a') + 1
	}
	if c > maxCols {
		return 0, false
	}
	return c - 1, true
}
