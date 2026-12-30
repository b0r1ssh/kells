package formula

import (
	"strings"
	"unicode"
)

// ToODF returns formula f, in the A1 notation of Excel and without its
// "=", as the table:formula of a cell of an OpenDocument spreadsheet
// holds it, in OpenFormula ([ODF] 1.3 Part 4): "SUM(A1:B2,Sheet2!C3)" is
// "of:=SUM([.A1:.B2];[$Sheet2.C3])". It undoes FromODF: references go in
// brackets, arguments are separated by ";", the rows of inline arrays by
// "|", unions are "~" and intersections "!", and the functions of Excel
// that OpenFormula names otherwise take its names. The parameters of LET
// and LAMBDA have the prefix "_xlpm.", as LibreOffice writes them, which
// takes one called like a table for the table without it.
//
// A formula with references that OpenFormula cannot state, those of a table
// ("Table1[Col]") or of a workbook that Excel numbers ("[1]Sheet1!A1"), is
// kept in the syntax of Excel, in the "msoxl:" namespace.
func ToODF(f string) string {
	body, ok := a1ToODF(f)
	if !ok {
		return "msoxl:=" + f
	}
	return "of:=" + body
}

// a1ToODF translates a formula of Excel into the body of an OpenFormula
// one, and reports whether OpenFormula can state it.
func a1ToODF(f string) (string, bool) {
	ok := true
	params := lambdaParams(f)
	var b strings.Builder
	b.Grow(len(f) + 16)
	type frame struct{ call, array bool }
	var stack []frame
	// operand is set after an operand, where a space is the intersection
	// operator.
	operand := false
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"':
			j := quoted(f, i)
			b.WriteString(f[i:j])
			i, operand = j, true
		case c == '\'' || isWordStart(f, i) || c >= '0' && c <= '9':
			if j, ref, ok := reference(f, i); ok {
				b.WriteString(ref)
				i, operand = j, true
				continue
			}
			// A cell deleted of a sheet, "Sheet1!#REF!".
			if c == '\'' || isWordStart(f, i) {
				j := word(f, i)
				if c == '\'' {
					j = quoted(f, i)
				}
				if strings.HasPrefix(f[j:], "!"+RefError) {
					b.WriteString("[$" + f[i:j] + "." + RefError + "]")
					i, operand = j+1+len(RefError), true
					continue
				}
			}
			if c == '\'' {
				j := quoted(f, i)
				b.WriteString(f[i:j])
				i, operand = j, true
				continue
			}
			if c >= '0' && c <= '9' {
				j := number(f, i)
				if j == i {
					j++
				}
				b.WriteString(f[i:j])
				i, operand = j, true
				continue
			}
			j := word(f, i)
			k := j
			for k < len(f) && f[k] == ' ' {
				k++
			}
			name := f[i:j]
			switch {
			case k < len(f) && f[k] == '(':
				b.WriteString(FunctionToODF(name))
				i, operand = j, false
				continue
			case (strings.EqualFold(name, "TRUE") || strings.EqualFold(name, "FALSE")) && (len(stack) == 0 || !stack[len(stack)-1].array):
				// Logical constants are functions in OpenFormula, but in
				// inline arrays.
				b.WriteString(strings.ToUpper(name) + "()")
			case params[strings.ToUpper(name)] != "":
				b.WriteString("_xlpm." + name)
			default:
				b.WriteString(name)
			}
			i, operand = j, true
		case c == '[':
			// The reference of a table, or of another workbook.
			j := bracket(f, i)
			if j < len(f) && isWordStart(f, j) {
				j = word(f, j)
				if j < len(f) && f[j] == '!' {
					if e, _, _, found := address(f, j+1); found {
						j = e
					}
				}
			}
			b.WriteString(f[i:j])
			i, operand, ok = j, true, false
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
			i, operand = j, true
		case c == '(':
			call := b.Len() > 0 && !operand && endsWithName(b.String())
			stack = append(stack, frame{call: call})
			b.WriteByte('(')
			i, operand = i+1, false
		case c == ')':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			b.WriteByte(')')
			i, operand = i+1, true
		case c == '{':
			stack = append(stack, frame{array: true})
			b.WriteByte('{')
			i, operand = i+1, false
		case c == '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			b.WriteByte('}')
			i, operand = i+1, true
		case c == ',':
			if len(stack) > 0 && (stack[len(stack)-1].call || stack[len(stack)-1].array) {
				b.WriteByte(';')
			} else {
				b.WriteByte('~') // the union of references
			}
			i, operand = i+1, false
		case c == ';':
			b.WriteByte('|') // the rows of an inline array
			i, operand = i+1, false
		case c == ' ':
			j := i
			for j < len(f) && f[j] == ' ' {
				j++
			}
			if operand && j < len(f) && (f[j] == '\'' || f[j] == '(' || f[j] == '$' || isWordStart(f, j)) {
				b.WriteByte('!') // the intersection of references
			} else {
				b.WriteString(f[i:j])
			}
			i = j
		default:
			b.WriteByte(c)
			i, operand = i+1, false
		}
	}
	return b.String(), ok
}

// reference returns the reference of Excel at i in OpenFormula, in
// brackets, and its end: a cell, a range of cells, columns or rows, on
// its sheet or on a range of sheets. False when no reference starts at
// i.
func reference(f string, i int) (int, string, bool) {
	sheet, last := "", ""
	hasSheet := false
	p := i
	switch {
	case f[i] == '\'':
		j := quoted(f, i)
		if j >= len(f) || f[j] != '!' {
			return 0, "", false
		}
		inner := unquote(f[i:j])
		if rest, ok := strings.CutPrefix(inner, "["); ok {
			// A sheet of another workbook, "'[file.xls]Sheet1'!A1": the
			// file in quotes before "#".
			file, sheet, ok := strings.Cut(rest, "]")
			if !ok || sheet == "" {
				return 0, "", false
			}
			end, a, b, ok := address(f, j+1)
			if !ok {
				return 0, "", false
			}
			out := "['" + strings.ReplaceAll(file, "'", "''") + "'#" + ODFSheet(sheet) + "." + a
			if b != "" {
				out += ":." + b
			}
			return end, out + "]", true
		}
		sheet, last, _ = strings.Cut(inner, ":")
		hasSheet, p = true, j+1
	case isWordStart(f, i):
		j := word(f, i)
		if j < len(f) && f[j] == '!' {
			sheet, hasSheet, p = f[i:j], true, j+1
		} else if j+1 < len(f) && f[j] == ':' && isWordStart(f, j+1) {
			if k := word(f, j+1); k < len(f) && f[k] == '!' {
				sheet, last, hasSheet, p = f[i:j], f[j+1:k], true, k+1
			}
		}
	}
	end, a, b, ok := address(f, p)
	if !ok {
		return 0, "", false
	}
	var out strings.Builder
	out.WriteByte('[')
	if hasSheet {
		out.WriteString(ODFSheet(sheet))
	}
	out.WriteString("." + a)
	if b != "" || last != "" {
		if b == "" {
			b = a
		}
		out.WriteByte(':')
		if last != "" {
			out.WriteString(ODFSheet(last))
		}
		out.WriteString("." + b)
	}
	out.WriteByte(']')
	return end, out.String(), true
}

// address reads the cell, or the range of cells, columns or rows, at p:
// its ends, the second "" for a cell, and its end. A column or a row
// alone is no address.
func address(f string, p int) (end int, a, b string, ok bool) {
	if p >= len(f) || !isWordStart(f, p) && (f[p] < '0' || f[p] > '9') {
		return 0, "", "", false
	}
	j := p
	if f[p] >= '0' && f[p] <= '9' {
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			j++
		}
	} else {
		j = word(f, p)
	}
	first := f[p:j]
	if k := j; k < len(f) && f[k] == '(' {
		return 0, "", "", false // a function
	}
	_, cell := parseRef(first)
	var r ref
	rest, isCol := parseColPart(first, &r)
	isCol = isCol && rest == ""
	isRow := parseRowPart(first, &ref{})
	if j+1 < len(f) && f[j] == ':' {
		k := j + 1
		if k < len(f) && (f[k] >= '0' && f[k] <= '9' || f[k] == '$' || isWordStart(f, k)) {
			e := k
			if f[k] >= '0' && f[k] <= '9' {
				for e < len(f) && f[e] >= '0' && f[e] <= '9' {
					e++
				}
			} else {
				e = word(f, k)
			}
			second := f[k:e]
			if e >= len(f) || f[e] != '(' && f[e] != '!' {
				_, cell2 := parseRef(second)
				var r2 ref
				rest2, isCol2 := parseColPart(second, &r2)
				isCol2 = isCol2 && rest2 == ""
				isRow2 := parseRowPart(second, &ref{})
				if cell && cell2 || isCol && isCol2 || isRow && isRow2 {
					return e, first, second, true
				}
			}
		}
	}
	if !cell {
		return 0, "", "", false
	}
	return j, first, "", true
}

// ODFSheet returns the name of a sheet as the absolute references of
// OpenFormula and of cell range addresses write it: "$Sheet1", or
// "$'My sheet'" when it holds other characters than letters, digits and
// "_".
func ODFSheet(name string) string {
	plain := name != ""
	for i, r := range name {
		if r != '_' && !unicode.IsLetter(r) && (!unicode.IsDigit(r) || i == 0) {
			plain = false
			break
		}
	}
	if plain {
		return "$" + name
	}
	return "$'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// ToODFAddress returns a reference of Excel, "Sheet1!$A$1:$B$2", as a
// cell range address of OpenDocument, "$Sheet1.$A$1:.$B$2"; a list of
// them, separated by commas, as a list separated by spaces. False when
// it is no reference.
func ToODFAddress(r string) (string, bool) {
	var parts []string
	for len(r) > 0 {
		end, ref, ok := reference(r, 0)
		if !ok {
			return "", false
		}
		parts = append(parts, strings.TrimSuffix(strings.TrimPrefix(ref, "["), "]"))
		r = strings.TrimSpace(r[end:])
		if r == "" {
			break
		}
		if r[0] != ',' {
			return "", false
		}
		r = strings.TrimSpace(r[1:])
	}
	return strings.Join(parts, " "), len(parts) > 0
}

// ToODFTarget returns the location of a link inside the workbook,
// "Sheet1!A1" or a name, as the target LibreOffice writes after "#":
// "Sheet1.A1", the sheet neither quoted nor absolute.
func ToODFTarget(loc string) string {
	end, ref, ok := reference(loc, 0)
	if !ok || end != len(loc) {
		return loc
	}
	ref = strings.TrimSuffix(strings.TrimPrefix(ref, "["), "]")
	ref = strings.TrimPrefix(ref, "$")
	dot := strings.IndexByte(ref, '.')
	if strings.HasPrefix(ref, "'") {
		dot = quoted(ref, 0)
	}
	if dot < 0 || dot >= len(ref) {
		return loc
	}
	sheet := ref[:dot]
	if strings.HasPrefix(sheet, "'") {
		sheet = unquote(sheet)
	}
	return sheet + ref[dot:]
}

// FunctionToODF returns the name OpenFormula gives the function of Excel
// called name: the functions OpenFormula does not define, or defines
// otherwise, take the prefixes LibreOffice gives them.
func FunctionToODF(name string) string {
	up := strings.ToUpper(name)
	if n, ok := functionsToODF[up]; ok {
		return n
	}
	return name
}

// functionsToODF are the functions of Excel that OpenFormula names
// otherwise, as LibreOffice names them: those of Excel that OpenFormula
// does not define take the prefix COM.MICROSOFT., those it defines
// otherwise LEGACY.
var functionsToODF = func() map[string]string {
	m := map[string]string{
		"FORMULATEXT": "FORMULA",
		"F.DIST":      "FDIST",
		"F.INV":       "FINV",
		"SKEW.P":      "SKEWP",
	}
	for f := range strings.FieldsSeq(`CHIDIST CHIINV CHITEST FDIST FINV NORMSDIST NORMSINV TDIST`) {
		m[f] = "LEGACY." + f
	}
	for f := range strings.FieldsSeq(`AGGREGATE ARRAYTOTEXT BAHTTEXT BETA.DIST BETA.INV BINOM.DIST BINOM.INV
		BYCOL BYROW CEILING CEILING.MATH CEILING.PRECISE CHISQ.DIST CHISQ.DIST.RT CHISQ.INV
		CHISQ.INV.RT CHISQ.TEST CHOOSECOLS CHOOSEROWS CONCAT CONFIDENCE.NORM CONFIDENCE.T
		COVARIANCE.P COVARIANCE.S DROP ENCODEURL ERF.PRECISE ERFC.PRECISE EXPAND EXPON.DIST
		F.DIST.RT FILTER FILTERXML F.INV.RT FLOOR FLOOR.MATH FLOOR.PRECISE FORECAST.ETS
		FORECAST.ETS.CONFINT FORECAST.ETS.SEASONALITY FORECAST.ETS.STAT FORECAST.LINEAR F.TEST
		GAMMA.DIST GAMMA.INV GAMMALN.PRECISE GROUPBY HSTACK HYPGEOM.DIST IFS IMAGE ISO.CEILING
		ISOMITTED LAMBDA LET LOGNORM.DIST LOGNORM.INV MAKEARRAY MAP MAXIFS MINIFS MODE.MULT
		MODE.SNGL NEGBINOM.DIST NETWORKDAYS.INTL NORM.DIST NORM.INV NORM.S.DIST NORM.S.INV
		PERCENTILE.EXC PERCENTILE.INC PERCENTOF PERCENTRANK.EXC PERCENTRANK.INC PIVOTBY
		POISSON.DIST QUARTILE.EXC QUARTILE.INC RANDARRAY RANK.AVG RANK.EQ REDUCE REGEXEXTRACT
		REGEXREPLACE REGEXTEST SCAN SEQUENCE SINGLE SORT SORTBY STDEV.P STDEV.S STOCKHISTORY
		SWITCH TAKE T.DIST T.DIST.2T T.DIST.RT TEXTAFTER TEXTBEFORE TEXTJOIN TEXTSPLIT T.INV
		T.INV.2T TOCOL TOROW TRIMRANGE T.TEST UNIQUE VALUETOTEXT VAR.P VAR.S VSTACK WEBSERVICE
		WEIBULL.DIST WORKDAY.INTL WRAPCOLS WRAPROWS XLOOKUP XMATCH Z.TEST`) {
		m[f] = "COM.MICROSOFT." + f
	}
	return m
}()
