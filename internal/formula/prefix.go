package formula

import "strings"

// The prefixes .xlsx files give the names of functions newer than Excel
// 2007 ("_xlfn."), of the functions of worksheets that macro sheets call
// ("_xlws.") and of the parameters of LAMBDA and LET ("_xlpm."), which
// Excel does not show ([MS-XLSX] 2.2.2).
var storagePrefixes = []string{"_xlfn.", "_xlws.", "_xlpm."}

// Unprefix returns formula f as Excel shows it: without the prefixes that
// .xlsx files give the names of newer functions, "_xlfn.CONCAT(A1,B1)" is
// "CONCAT(A1,B1)". Strings and quoted sheet names stay as they are, as does the
// prefix of a function kells does not know, which Prefix could not put back.
func Unprefix(f string) string {
	if !strings.Contains(f, "_xl") {
		return f
	}
	return mapWords(f, func(word string, next byte) string {
		name, isFunction := word, false
		for again := true; again; {
			again = false
			for _, p := range storagePrefixes {
				if len(name) > len(p) && strings.EqualFold(name[:len(p)], p) {
					name, again = name[len(p):], true
					isFunction = isFunction || p == "_xlfn."
				}
			}
		}
		if up := strings.ToUpper(name); isFunction && next == '(' && !foreign(up) {
			if _, known := newer[up]; !known {
				return word
			}
		}
		return name
	})
}

// mapWords returns formula f with each of its words, the names, the functions
// and the references, replaced by what fn returns for it and for the character
// after it, 0 at the end. Strings, quoted names and brackets stay as they are.
func mapWords(f string, fn func(word string, next byte) string) string {
	var b strings.Builder
	b.Grow(len(f) + 8)
	for i := 0; i < len(f); {
		j := i + 1
		switch c := f[i]; {
		case c == '"' || c == '\'':
			j = quoted(f, i)
		case c == '[':
			j = bracket(f, i)
		case isWordStart(f, i):
			j = word(f, i)
			next := byte(0)
			if j < len(f) {
				next = f[j]
			}
			b.WriteString(fn(f[i:j], next))
			i = j
			continue
		}
		b.WriteString(f[i:j])
		i = j
	}
	return b.String()
}

// newer are the functions newer than the .xls format, by the prefix .xlsx files
// give their names ([MS-XLSX] 2.2.2): "_xlfn." for most of those Excel added
// after Excel 2007, none for the others.
var newer = func() map[string]string {
	m := map[string]string{}
	for f := range strings.FieldsSeq(`ACOT ACOTH AGGREGATE ARABIC ARRAYTOTEXT BASE BETA.DIST BETA.INV
		BINOM.DIST BINOM.DIST.RANGE BINOM.INV BITAND BITLSHIFT BITOR BITRSHIFT BITXOR BYCOL
		BYROW CEILING.MATH CEILING.PRECISE CHISQ.DIST CHISQ.DIST.RT CHISQ.INV CHISQ.INV.RT
		CHISQ.TEST CHOOSECOLS CHOOSEROWS COMBINA CONCAT CONFIDENCE.NORM CONFIDENCE.T COT COTH
		COVARIANCE.P COVARIANCE.S CSC CSCH DAYS DECIMAL DETECTLANGUAGE DROP ENCODEURL
		ERF.PRECISE ERFC.PRECISE EXPAND EXPON.DIST F.DIST F.DIST.RT F.INV F.INV.RT F.TEST
		FIELDVALUE FILTERXML FLOOR.MATH FLOOR.PRECISE FORECAST.ETS FORECAST.ETS.CONFINT
		FORECAST.ETS.SEASONALITY FORECAST.ETS.STAT FORECAST.LINEAR FORMULATEXT GAMMA GAMMA.DIST
		GAMMA.INV GAMMALN.PRECISE GAUSS GROUPBY HSTACK HYPGEOM.DIST IFNA IFS IMAGE IMCOSH IMCOT
		IMCSC IMCSCH IMPORTCSV IMPORTTEXT IMSEC IMSECH IMSINH IMTAN ISFORMULA ISOMITTED
		ISOWEEKNUM LAMBDA LET LOGNORM.DIST LOGNORM.INV MAKEARRAY MAP MAXIFS MINIFS MODE.MULT
		MODE.SNGL MUNIT NEGBINOM.DIST NORM.DIST NORM.INV NORM.S.DIST NORM.S.INV NUMBERVALUE
		PDURATION PERCENTILE.EXC PERCENTILE.INC PERCENTOF PERCENTRANK.EXC PERCENTRANK.INC
		PERMUTATIONA PHI PIVOTBY POISSON.DIST PQSOURCE PYTHON_STR PYTHON_TYPE PYTHON_TYPENAME
		QUARTILE.EXC QUARTILE.INC QUERYSTRING RANDARRAY RANK.AVG RANK.EQ REDUCE REGEXEXTRACT
		REGEXREPLACE REGEXTEST RRI SCAN SEC SECH SEQUENCE SHEET SHEETS SINGLE SKEW.P SORTBY
		STDEV.P STDEV.S STOCKHISTORY SWITCH T.DIST T.DIST.2T T.DIST.RT T.INV T.INV.2T T.TEST
		TAKE TEXTAFTER TEXTBEFORE TEXTJOIN TEXTSPLIT TOCOL TOROW TRANSLATE TRIMRANGE UNICHAR
		UNICODE UNIQUE VALUETOTEXT VAR.P VAR.S VSTACK WEBSERVICE WEIBULL.DIST WRAPCOLS WRAPROWS
		XLOOKUP XMATCH XOR Z.TEST ANCHORARRAY`) {
		m[f] = "_xlfn."
	}
	for _, f := range []string{"FILTER", "PY", "SORT"} {
		m[f] = "_xlfn._xlws."
	}
	for f := range strings.FieldsSeq(`AVERAGEIF AVERAGEIFS COUNTIFS CUBEKPIMEMBER CUBEMEMBER
		CUBEMEMBERPROPERTY CUBERANKEDMEMBER CUBESET CUBESETCOUNT CUBEVALUE ECMA.CEILING IFERROR
		ISO.CEILING NETWORKDAYS.INTL SUMIFS WORKDAY.INTL`) {
		m[f] = ""
	}
	return m
}()

// Prefix returns formula f as .xlsx files store it: the names of the
// functions newer than Excel 2007 with the prefix "_xlfn.", and the
// parameters of LET and LAMBDA with "_xlpm.". It undoes Unprefix.
func Prefix(f string) string {
	params := lambdaParams(f)
	return mapWords(f, func(word string, next byte) string {
		up := strings.ToUpper(word)
		switch param := params[up]; {
		case next == '(' && newer[up] != "":
			return newer[up] + word
		case next == '(' && foreign(up):
			return "_xlfn." + word
		// A parameter called as a function is written as it is declared, and
		// a function of Excel of the same name in capitals.
		case next == '(' && word == param, next != '(' && next != '!' && param != "":
			return "_xlpm." + word
		}
		return word
	})
}

// foreign reports whether the function called name, in capitals, is one
// of another application that Excel does not know, such as
// ORG.LIBREOFFICE.FOURIER, which .xlsx files name with the prefix of
// newer functions.
func foreign(name string) bool {
	for _, p := range []string{"ORG.LIBREOFFICE.", "ORG.OPENOFFICE.", "COM.MICROSOFT.", "COM.SUN."} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// lambdaParams returns the names that LET and LAMBDA calls of f declare, by
// these names in capitals: the arguments of LAMBDA but its last, every other
// argument of LET from the first but its last. An optional argument of LAMBDA
// keeps the prefix "_xlop." that .xlsx files give it there alone.
func lambdaParams(f string) map[string]string {
	up := strings.ToUpper(f)
	if !strings.Contains(up, "LET(") && !strings.Contains(up, "LAMBDA(") {
		return nil
	}
	params := map[string]string{}
	for i := 0; i < len(f); {
		c := f[i]
		switch {
		case c == '"' || c == '\'':
			i = quoted(f, i)
		case c == '[':
			i = bracket(f, i)
		case isWordStart(f, i):
			j := word(f, i)
			name := strings.ToUpper(f[i:j])
			if j < len(f) && f[j] == '(' && (name == "LET" || name == "LAMBDA") {
				args := topArgs(f, j)
				for k, a := range args {
					if k == len(args)-1 || name == "LET" && k%2 == 1 {
						continue
					}
					if a = strings.TrimPrefix(strings.TrimSpace(a), "_xlop."); a != "" && isWordStart(a, 0) && word(a, 0) == len(a) {
						params[strings.ToUpper(a)] = a
					}
				}
			}
			i = j
		default:
			i++
		}
	}
	return params
}

// topArgs returns the arguments of the call whose "(" is at open.
func topArgs(f string, open int) []string {
	var args []string
	depth, start := 0, open+1
	for i := open; i < len(f); {
		c := f[i]
		switch {
		case c == '"' || c == '\'':
			i = quoted(f, i)
			continue
		case c == '[':
			i = bracket(f, i)
			continue
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
			if depth == 0 {
				return append(args, f[start:i])
			}
		case c == ',' && depth == 1:
			args = append(args, f[start:i])
			start = i + 1
		}
		i++
	}
	return append(args, f[start:])
}
