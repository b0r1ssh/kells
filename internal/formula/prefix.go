package formula

import "strings"

// The prefixes .xlsx files give the names of functions newer than Excel
// 2007 ("_xlfn."), of the functions of worksheets that macro sheets call
// ("_xlws.") and of the parameters of LAMBDA and LET ("_xlpm."), which
// Excel does not show ([MS-XLSX] 2.2.2).
var storagePrefixes = []string{"_xlfn.", "_xlws.", "_xlpm."}

// Unprefix returns formula f as Excel shows it: without the prefixes that
// .xlsx files give the names of newer functions, "_xlfn.CONCAT(A1,B1)" is
// "CONCAT(A1,B1)". Strings and quoted sheet names stay as they are.
func Unprefix(f string) string {
	if !strings.Contains(f, "_xl") {
		return f
	}
	var b strings.Builder
	b.Grow(len(f))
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
		case isWordStart(f, i):
			j := word(f, i)
			tok := f[i:j]
			for again := true; again; {
				again = false
				for _, p := range storagePrefixes {
					if len(tok) > len(p) && strings.EqualFold(tok[:len(p)], p) {
						tok, again = tok[len(p):], true
					}
				}
			}
			b.WriteString(tok)
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// newer are the functions Excel added after Excel 2007, which .xlsx files
// name with the prefix "_xlfn." ([MS-XLSX] 2.2.2); those whose value is
// "_xlws." take that prefix too.
var newer = func() map[string]string {
	m := map[string]string{}
	for _, f := range strings.Fields(`ACOT ACOTH AGGREGATE ARABIC ARRAYTOTEXT BASE BETA.DIST
		BETA.INV BINOM.DIST BINOM.DIST.RANGE BINOM.INV BITAND BITLSHIFT BITOR BITRSHIFT
		BITXOR BYCOL BYROW CEILING.MATH CEILING.PRECISE CHISQ.DIST CHISQ.DIST.RT CHISQ.INV
		CHISQ.INV.RT CHISQ.TEST CHOOSECOLS CHOOSEROWS COMBINA CONCAT CONFIDENCE.NORM
		CONFIDENCE.T COT COTH COVARIANCE.P COVARIANCE.S CSC CSCH DAYS DECIMAL DROP
		ECMA.CEILING ERF.PRECISE ERFC.PRECISE EXPAND EXPON.DIST F.DIST F.DIST.RT F.INV
		F.INV.RT F.TEST FIELDVALUE FILTERXML FLOOR.MATH FLOOR.PRECISE FORECAST.ETS
		FORECAST.ETS.CONFINT FORECAST.ETS.SEASONALITY FORECAST.ETS.STAT FORECAST.LINEAR
		FORMULATEXT GAMMA GAMMA.DIST GAMMA.INV GAMMALN.PRECISE GAUSS GROUPBY HSTACK
		HYPGEOM.DIST IFNA IFS IMAGE IMCOSH IMCOT IMCSC IMCSCH IMSEC IMSECH IMSINH IMTAN
		ISFORMULA ISO.CEILING ISOMITTED ISOWEEKNUM LAMBDA LET LOGNORM.DIST LOGNORM.INV
		MAKEARRAY MAP MAXIFS MINIFS MODE.MULT MODE.SNGL MUNIT NEGBINOM.DIST
		NETWORKDAYS.INTL NORM.DIST NORM.INV NORM.S.DIST NORM.S.INV NUMBERVALUE PDURATION
		PERCENTILE.EXC PERCENTILE.INC PERCENTOF PERCENTRANK.EXC PERCENTRANK.INC
		PERMUTATIONA PHI PIVOTBY POISSON.DIST QUARTILE.EXC QUARTILE.INC RANDARRAY RANK.AVG
		RANK.EQ REDUCE REGEXEXTRACT REGEXREPLACE REGEXTEST RRI SCAN SEC SECH SEQUENCE SHEET
		SHEETS SINGLE SKEW.P STDEV.P STDEV.S STOCKHISTORY SWITCH T.DIST T.DIST.2T T.DIST.RT
		T.INV T.INV.2T T.TEST TAKE TEXTAFTER TEXTBEFORE TEXTJOIN TEXTSPLIT TOCOL TOROW
		TRIMRANGE UNICHAR UNICODE UNIQUE VALUETOTEXT VAR.P VAR.S VSTACK WEBSERVICE
		WEIBULL.DIST WORKDAY.INTL WRAPCOLS WRAPROWS XLOOKUP XMATCH XOR Z.TEST ANCHORARRAY`) {
		m[f] = "_xlfn."
	}
	for _, f := range []string{"FILTER", "SORT", "SORTBY"} {
		m[f] = "_xlfn._xlws."
	}
	return m
}()

// Prefix returns formula f as .xlsx files store it: the names of the
// functions newer than Excel 2007 with the prefix "_xlfn.", and the
// parameters of LET and LAMBDA with "_xlpm.". It undoes Unprefix.
func Prefix(f string) string {
	params := lambdaParams(f)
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
		case isWordStart(f, i):
			j := word(f, i)
			tok := f[i:j]
			call := j < len(f) && f[j] == '('
			sheet := j < len(f) && f[j] == '!'
			switch up := strings.ToUpper(tok); {
			case call && newer[up] != "":
				b.WriteString(newer[up])
			case call && foreign(up):
				b.WriteString("_xlfn.")
			case !call && !sheet && params[up]:
				b.WriteString("_xlpm.")
			}
			b.WriteString(tok)
			i = j
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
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

// lambdaParams returns the names, in capitals, that LET and LAMBDA calls
// of f declare: the arguments of LAMBDA but its last, every other
// argument of LET from the first but its last.
func lambdaParams(f string) map[string]bool {
	up := strings.ToUpper(f)
	if !strings.Contains(up, "LET(") && !strings.Contains(up, "LAMBDA(") {
		return nil
	}
	params := map[string]bool{}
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
					if a = strings.TrimSpace(a); a != "" && isWordStart(a, 0) && word(a, 0) == len(a) {
						params[strings.ToUpper(a)] = true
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
