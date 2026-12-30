package formula

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FromODF returns the formula of a cell of an OpenDocument spreadsheet,
// the value of a table:formula, in the A1 notation of Excel, without its
// "=": "of:=SUM([.A1:.B2];[Sheet2.C3])" is "SUM(A1:B2,Sheet2!C3)".
//
// Formulas in OpenFormula ([ODF] 1.3 Part 4), the "of:" namespace, and in
// the older syntax of OpenOffice ("oooc:"), which shares its references,
// are translated: references, separators, inline arrays, the union and
// intersection operators, and the names functions have only in
// OpenDocument, such as COM.MICROSOFT.CONCAT or LEGACY.CHIDIST. The
// parameters of LET and LAMBDA lose the prefix LibreOffice gives them.
// Formulas that Excel wrote in its own syntax ("msoxl:") need no
// translation.
func FromODF(f string) string {
	ns, body, ok := strings.Cut(f, ":")
	if !ok || strings.ContainsAny(ns, "=\"'[(") {
		ns, body = "of", f
	}
	body = strings.TrimSpace(body)
	body = strings.TrimPrefix(body, "=")
	if strings.EqualFold(ns, "msoxl") {
		return Unprefix(body)
	}
	return odfToA1(body)
}

// odfToA1 translates the body of an OpenFormula formula.
func odfToA1(f string) string {
	var b strings.Builder
	b.Grow(len(f))
	// A frame is a pair of parentheses or braces: an argument of a
	// function that holds a union must be put in parentheses of its own,
	// as Excel reads a "," there as the end of the argument.
	type frame struct {
		call     bool // the parentheses of a function call
		array    bool // the braces of an inline array
		argStart int  // where the current argument starts in b
		union    bool // the current argument holds a union
	}
	var stack []frame
	endArg := func() {
		if len(stack) == 0 {
			return
		}
		fr := &stack[len(stack)-1]
		if fr.call && fr.union {
			s := b.String()
			arg := s[fr.argStart:]
			b.Reset()
			b.WriteString(s[:fr.argStart])
			b.WriteString("(" + strings.TrimSpace(arg) + ")")
		}
		fr.union = false
	}
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"':
			j := quoted(f, i)
			b.WriteString(f[i:j])
			i = j
		case c == '[':
			j := odfBracket(f, i)
			b.WriteString(odfRef(f[i+1 : max(i+1, j-1)]))
			i = j
		case c == '{':
			stack = append(stack, frame{array: true})
			b.WriteByte('{')
			i++
		case c == '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			b.WriteByte('}')
			i++
		case c == '(':
			call := b.Len() > 0 && endsWithName(b.String())
			b.WriteByte('(')
			stack = append(stack, frame{call: call, argStart: b.Len()})
			i++
		case c == ')':
			endArg()
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			b.WriteByte(')')
			i++
		case c == ';':
			if len(stack) > 0 && stack[len(stack)-1].array {
				b.WriteByte(',')
			} else {
				endArg()
				b.WriteByte(',')
				if len(stack) > 0 {
					stack[len(stack)-1].argStart = b.Len()
				}
			}
			i++
		case c == '|':
			b.WriteByte(';') // the rows of an inline array
			i++
		case c == '~':
			if len(stack) > 0 {
				stack[len(stack)-1].union = true
			}
			b.WriteByte(',')
			i++
		case c == '!':
			b.WriteByte(' ') // the intersection of references
			i++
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
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(f) && f[i+1] >= '0' && f[i+1] <= '9':
			j := number(f, i)
			if j == i {
				j++
			}
			b.WriteString(f[i:j])
			i = j
		case isWordStart(f, i):
			j := word(f, i)
			k := j
			for k < len(f) && f[k] == ' ' {
				k++
			}
			name := Unprefix(f[i:j])
			if k < len(f) && f[k] == '(' {
				name = FunctionFromODF(name)
			}
			b.WriteString(name)
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// endsWithName reports whether s ends with the name of a function.
func endsWithName(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// odfBracket returns the end of the reference in brackets that opens at
// i, quoted sheet names and nested brackets included.
func odfBracket(f string, i int) int {
	depth := 0
	for j := i; j < len(f); j++ {
		switch f[j] {
		case '\'', '"':
			j = quoted(f, j) - 1
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return len(f)
}

// functionRenames are the functions OpenDocument names otherwise than
// Excel, but for the prefixes FunctionFromODF takes off.
var functionRenames = map[string]string{
	"FORMULA": "FORMULATEXT",
	"B":       "BINOM.DIST.RANGE",
	// Those of Excel of these names round negative numbers another way, and
	// need a second argument: they are COM.MICROSOFT.CEILING and FLOOR.
	"CEILING": "CEILING.MATH",
	"FLOOR":   "FLOOR.MATH",
	// The functions of OpenFormula of these names are the newer ones of
	// Excel; the older ones of Excel are LEGACY.FDIST and LEGACY.FINV.
	"FDIST": "F.DIST",
	"FINV":  "F.INV",
	"SKEWP": "SKEW.P",
}

// FunctionFromODF returns the name Excel gives the function that
// OpenFormula calls name: without the prefixes of the functions of Excel
// that OpenDocument does not define (COM.MICROSOFT.) and of those it
// defines otherwise (LEGACY.). Functions of LibreOffice alone keep their
// name.
func FunctionFromODF(name string) string {
	up := strings.ToUpper(name)
	for _, p := range []string{"COM.MICROSOFT.", "LEGACY.", "_XLFN."} {
		if strings.HasPrefix(up, p) {
			return up[len(p):]
		}
	}
	if r, ok := functionRenames[up]; ok {
		return r
	}
	return name
}

// odfRef translates the reference in brackets r, without them, such as
// ".A1:.B2", "$Sheet2.$C$3" or "'My sheet'.A:A".
func odfRef(r string) string {
	r = strings.TrimSpace(r)
	if r == "" {
		return RefError
	}
	src := ""
	// A reference to another file: 'file:///x.ods'#$Sheet1.A1.
	if r[0] == '\'' || r[0] == '"' {
		j := quoted(r, 0)
		if j < len(r) && r[j] == '#' {
			src, r = unquote(r[:j]), r[j+1:]
		}
	}
	first, second, isRange := splitRange(r)
	s1, a, ok1 := odfCellAddress(first)
	if !ok1 {
		if sheet, ok := errorSheet(first); ok && !isRange && src == "" {
			return QuoteSheet(sheet) + "!" + RefError // a cell deleted
		}
		return RefError
	}
	if !isRange {
		return withSheet(src, s1, "", a)
	}
	s2, b, ok2 := odfCellAddress(second)
	if !ok2 {
		return RefError
	}
	if s2 == s1 {
		s2 = ""
	}
	if s2 != "" && a == b {
		return withSheet(src, s1, s2, a) // a cell of each sheet
	}
	return withSheet(src, s1, s2, a+":"+b)
}

// withSheet returns the reference ref on the sheet, or the range of sheets
// from sheet to last, of the file src; ref alone when there is no sheet.
func withSheet(src, sheet, last, ref string) string {
	if sheet == "" && src == "" {
		return ref
	}
	name := sheet
	if last != "" {
		name += ":" + last
	}
	if src != "" {
		// The file whole: the reader numbers the files, as Excel does.
		name = "[" + src + "]" + name
		return "'" + strings.ReplaceAll(name, "'", "''") + "'!" + ref
	}
	if last != "" {
		if needsQuotes(sheet) || needsQuotes(last) {
			return "'" + strings.ReplaceAll(name, "'", "''") + "'!" + ref
		}
		return name + "!" + ref
	}
	return QuoteSheet(sheet) + "!" + ref
}

// splitRange splits a reference at the ":" of a range, outside quotes.
func splitRange(r string) (first, second string, ok bool) {
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\'', '"':
			i = quoted(r, i) - 1
		case ':':
			return r[:i], r[i+1:], true
		}
	}
	return r, "", false
}

// odfCellAddress reads one end of a reference, "$Sheet1.$A$1", ".A1",
// ".A" or ".$3": its sheet, "" for the sheet of the formula, and the
// address in A1 notation.
func odfCellAddress(s string) (sheet, addr string, ok bool) {
	s = strings.TrimSpace(s)
	dot := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"':
			i = quoted(s, i) - 1
		case '.':
			dot = i
		}
		if dot >= 0 {
			break
		}
	}
	cell := s
	if dot >= 0 {
		sheet = strings.TrimPrefix(s[:dot], "$")
		if len(sheet) > 0 && (sheet[0] == '\'' || sheet[0] == '"') {
			sheet = unquote(sheet)
		}
		cell = s[dot+1:]
	}
	if strings.Contains(sheet, "#REF!") || strings.Contains(cell, "#REF!") || cell == "" {
		return "", "", false
	}
	var r ref
	if rest, ok := parseColPart(cell, &r); ok && rest == "" {
		return sheet, cell, true // a whole column
	}
	if parseRowPart(cell, &ref{}) {
		return sheet, cell, true // a whole row
	}
	if _, ok := parseRef(cell); !ok {
		return "", "", false
	}
	return sheet, cell, true
}

// errorSheet returns the sheet of the reference s to a cell deleted,
// "$Sheet1.#REF!".
func errorSheet(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"':
			i = quoted(s, i) - 1
		case '.':
			sheet := strings.TrimPrefix(s[:i], "$")
			if len(sheet) > 0 && (sheet[0] == '\'' || sheet[0] == '"') {
				sheet = unquote(sheet)
			}
			if s[i+1:] != RefError || sheet == "" || strings.Contains(sheet, RefError) {
				return "", false
			}
			return sheet, true
		}
	}
	return "", false
}

// unquote returns a quoted name without its quotes, those doubled inside
// made single.
func unquote(s string) string {
	if len(s) < 2 {
		return s
	}
	q := s[0]
	if s[len(s)-1] == q {
		s = s[1 : len(s)-1]
	} else {
		s = s[1:]
	}
	return strings.ReplaceAll(s, string([]byte{q, q}), string(q))
}

// ODFAddress returns a cell range address of OpenDocument, as attributes
// such as table:cell-range-address and table:print-ranges hold them,
// "$Sheet1.$A$1:.$B$2", in A1 notation: "Sheet1!$A$1:$B$2". A list of
// addresses, separated by spaces, gives a list separated by commas.
func ODFAddress(s string) string {
	addrs := splitSpaces(s)
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		parts = append(parts, odfRef(a))
	}
	return strings.Join(parts, ",")
}

// ODFTarget translates the target of a link inside the document, the cell
// or range after "#": LibreOffice writes it with neither brackets nor
// quotes, "#Sheet 1.A1".
func ODFTarget(s string) string { return odfRef(s) }

// ODFAddressAbs is ODFAddress with absolute references, as Excel writes
// the ranges of its names: "Sheet1.A1:Sheet1.C10" is "Sheet1!$A$1:$C$10".
func ODFAddressAbs(s string) string {
	addrs := splitSpaces(s)
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		parts = append(parts, absolute(odfRef(a)))
	}
	return strings.Join(parts, ",")
}

// absolute returns a reference, "Sheet1!A1:B2", with its cells absolute.
func absolute(r string) string {
	sheet, cells := "", r
	if i := strings.LastIndexByte(r, '!'); i >= 0 {
		sheet, cells = r[:i+1], r[i+1:]
	}
	a, b, isRange := strings.Cut(cells, ":")
	out := absRef(a)
	if isRange {
		out += ":" + absRef(b)
	}
	return sheet + out
}

// absRef returns a cell, a column or a row made absolute.
func absRef(s string) string {
	var r ref
	if rest, ok := parseColPart(s, &r); ok && rest == "" {
		return "$" + ColName(r.col)
	}
	if parseRowPart(s, &r) {
		return "$" + strconv.Itoa(r.row+1)
	}
	if r, ok := parseRef(s); ok {
		r.absRow, r.absCol = true, true
		return r.shift(0, 0)
	}
	return s
}

// splitSpaces splits s at its spaces, outside quotes.
func splitSpaces(s string) []string {
	var out []string
	start := -1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'', '"':
			if start < 0 {
				start = i
			}
			i = quoted(s, i) - 1
		case ' ':
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// QuoteSheet returns the name of a sheet as formulas write it: in single
// quotes, those it holds doubled, when it holds other characters than
// letters, digits, "_" and ".", starts with a digit, or could be read as a
// reference, such as "A1" or "R1C1".
func QuoteSheet(name string) string {
	if !needsQuotes(name) {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func needsQuotes(name string) bool {
	if name == "" {
		return true
	}
	for i, r := range name {
		if r == '_' || r == '.' || unicode.IsLetter(r) || i > 0 && unicode.IsDigit(r) {
			continue
		}
		return true
	}
	return isReference(name)
}

// isRowCol reports whether name reads as a reference of the R1C1 notation,
// such as "R1C1", "R2" or "C3".
func isRowCol(name string) bool {
	u := strings.ToUpper(name)
	i := 0
	digits := func() {
		for i < len(u) && u[i] >= '0' && u[i] <= '9' {
			i++
		}
	}
	if i < len(u) && u[i] == 'R' {
		i++
		digits()
	}
	if i < len(u) && u[i] == 'C' {
		i++
		digits()
	}
	return i == len(u) && i > 0
}

// logicalFunctions are the functions whose result is TRUE or FALSE.
var logicalFunctions = map[string]bool{
	"TRUE": true, "FALSE": true, "AND": true, "OR": true, "NOT": true, "XOR": true,
	"ISBLANK": true, "ISERR": true, "ISERROR": true, "ISEVEN": true, "ISODD": true,
	"ISLOGICAL": true, "ISNA": true, "ISNONTEXT": true, "ISNUMBER": true, "ISREF": true,
	"ISTEXT": true, "ISFORMULA": true, "EXACT": true,
}

// IsLogical reports whether formula f gives TRUE or FALSE: a comparison,
// or a call of a logical function such as AND or ISBLANK.
func IsLogical(f string) bool {
	f = strings.TrimSpace(f)
	depth := 0
	for i := 0; i < len(f); i++ {
		switch c := f[i]; c {
		case '"', '\'':
			i = quoted(f, i) - 1
		case '[':
			i = bracket(f, i) - 1
		case '(', '{':
			depth++
		case ')', '}':
			depth--
		case '=', '<', '>':
			if depth == 0 {
				return true
			}
		}
	}
	if !isWordStart(f, 0) {
		return false
	}
	j := word(f, 0)
	if j >= len(f) || f[j] != '(' || bracket(strings.ReplaceAll(strings.ReplaceAll(f[j:], "(", "["), ")", "]"), 0) != len(f)-j {
		return false
	}
	return logicalFunctions[strings.ToUpper(f[:j])]
}

// ColName returns the letters of column c, from 0: A for 0, AA for 26.
func ColName(c int) string {
	if c < 0 {
		return ""
	}
	var b [8]byte
	i := len(b)
	for c >= 0 && i > 0 {
		i--
		b[i] = byte('A' + c%26)
		c = c/26 - 1
	}
	return string(b[i:])
}
