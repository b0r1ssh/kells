package formula

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// MaxLength is the longest formula of Excel, in characters, those out of
// the Basic Multilingual Plane counting two.
const MaxLength = 8192

// Check returns formula f without the "=" it may start with, after
// checking that it is one Excel can read: not empty, of MaxLength
// characters at most, its strings, quoted sheet names and brackets closed,
// and its parentheses and braces balanced.
func Check(f string) (string, error) {
	f = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(f), "="))
	switch {
	case f == "":
		return "", errors.New("empty")
	case f[0] == '=':
		return "", errors.New("= with nothing before it to compare")
	case length(f) > MaxLength:
		return "", fmt.Errorf("over the %d characters of Excel", MaxLength)
	}
	var open []byte // the parentheses, braces and brackets open
	for i := 0; i < len(f); i++ {
		switch c := f[i]; c {
		case '"', '\'':
			if c == '\'' && len(open) > 0 && open[len(open)-1] == '[' {
				i++ // a character escaped in the name of a column of a table
				continue
			}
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
			if j >= len(f) {
				return "", errors.New("a quote left open")
			}
			i = j
		case '(', '{', '[':
			open = append(open, c)
		case ')', '}', ']':
			pair := map[byte]byte{')': '(', '}': '{', ']': '['}[c]
			if len(open) == 0 || open[len(open)-1] != pair {
				return "", fmt.Errorf("%c without its %c", c, pair)
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return "", fmt.Errorf("%c left open", open[len(open)-1])
	}
	return f, nil
}

// length returns the characters of f as Excel counts them.
func length(f string) int {
	n := 0
	for _, r := range f {
		n += utf16.RuneLen(r)
	}
	return n
}

// Linked reports whether formula f refers to what its workbook states apart
// from its cells: a name, "Sales*2", a table, "Table1[Col]", or another
// workbook, "[1]Sheet1!A1". Without them, office suites show an error for
// the first, and Excel repairs the file for the others.
func Linked(f string) bool {
	params := lambdaParams(f)
	for i := 0; i < len(f); {
		switch c := f[i]; {
		case c == '"':
			i = quoted(f, i)
		case c == '[':
			return true
		case c == '\'':
			j := quoted(f, i)
			if strings.IndexByte(f[i:j], '[') >= 0 || j == len(f) || f[j] != '!' {
				return true // another workbook, or the label of a column
			}
			i = j + 1
		case c == '#':
			// An error, such as #N/A, or the cells a formula spills on.
			for i++; i < len(f) && (isASCIIWord(f[i]) || f[i] == '/'); i++ {
			}
		case c >= '0' && c <= '9':
			j := number(f, i)
			if k, _, ok := rowRange(f, i, j, 0); ok {
				j = k
			}
			i = max(j, i+1)
		case isWordStart(f, i):
			j := word(f, i)
			next := strings.TrimLeft(f[j:], " ")
			up := strings.ToUpper(f[i:j])
			_, isCell := parseRef(f[i:j])
			switch k, _, ok := ranged(f, i, j, 0, 0); {
			case strings.HasPrefix(next, "("), strings.HasPrefix(next, "!"):
				i = j + 1 // a function, or a sheet
			case j < len(f) && f[j] == ':' && sheetAt(f, j+1) > 0:
				i = sheetAt(f, j+1) // the first of several sheets
			case ok:
				i = k
			case isCell, up == "TRUE", up == "FALSE", params[up]:
				i = j
			default:
				return true
			}
		default:
			i++
		}
	}
	return false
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

// Stated returns the cell a file states for c: c itself, or, for a formula
// read that refers to a name, a table or another workbook, none of which
// kells writes, the value it had when its file was saved.
func Stated(c *model.Cell) *model.Cell {
	if c.Type != model.FormulaCell || c.Result == model.NoValue || !Linked(c.Text) {
		return c
	}
	v := c.ResultValue()
	return &v
}
