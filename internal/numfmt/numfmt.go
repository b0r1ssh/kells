// Package numfmt renders numbers in the number formats of spreadsheets
// ("0.0%", "#,##0", "yyyy-mm-dd"), as charts and spreadsheets of OOXML
// files store them. It covers what tables and charts commonly use: general
// numbers, fixed decimals, thousands separators, percentages, scientific
// notation, currencies and other literals, sections for negative numbers
// and zero, conditions, fractions, dates and times. Locales are not
// interpreted: dates and numbers are written the English way.
package numfmt

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ShortDate and ShortDateTime are the formats of the short date of the
// language of the reader, without and with the time: built-in formats 14
// and 22, by the codes [ECMA-376] gives them. Office suites show each in
// their language; kells renders them the ISO way.
const (
	ShortDate     = "mm-dd-yy"
	ShortDateTime = "m/d/yy h:mm"
)

// Literal returns the code of a format that a file states itself: one that
// reads as ShortDate or ShortDateTime, but means no other order, with its
// separators as literals.
func Literal(code string) string {
	switch code {
	case ShortDate:
		return `mm\-dd\-yy`
	case ShortDateTime:
		return `m\/d\/yy h:mm`
	}
	return code
}

// ID returns the id of the built-in format of code, the same in every
// file, and whether there is one.
func ID(code string) (int, bool) {
	id, ok := ids[code]
	return id, ok
}

// ids are the ids of the built-in formats, by code: those the files of all
// languages share.
var ids = func() map[string]int {
	m := make(map[string]int, len(builtin))
	for id, code := range builtin {
		if id == 0 || id >= 5 && id <= 8 || id >= 27 && id <= 36 || id >= 41 && id <= 44 || id >= 50 {
			continue
		}
		if old, ok := m[code]; !ok || id < old {
			m[code] = id
		}
	}
	return m
}()

// builtin holds the number formats of SpreadsheetML that a file names by
// id only. The dates of East Asian languages (27 to 31, 36, 50 to 58) are
// rendered the ISO way; their times (32 to 35) take hours and minutes, and
// seconds. The currencies are those of the United States.
var builtin = map[int]string{
	27: "yyyy-mm-dd", 28: "yyyy-mm-dd", 29: "yyyy-mm-dd", 30: "yyyy-mm-dd", 31: "yyyy-mm-dd",
	32: "h:mm", 33: "h:mm:ss", 34: "h:mm", 35: "h:mm:ss", 36: "yyyy-mm-dd",
	50: "yyyy-mm-dd", 51: "yyyy-mm-dd", 52: "yyyy-mm-dd", 53: "yyyy-mm-dd", 54: "yyyy-mm-dd",
	55: "yyyy-mm-dd", 56: "yyyy-mm-dd", 57: "yyyy-mm-dd", 58: "yyyy-mm-dd",
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00",
	9: "0%", 10: "0.00%", 11: "0.00E+00", 12: "# ?/?", 13: "# ??/??",
	14: ShortDate, 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy",
	18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: ShortDateTime,
	5: `"$"#,##0_);\("$"#,##0\)`, 6: `"$"#,##0_);[Red]\("$"#,##0\)`, 7: `"$"#,##0.00_);\("$"#,##0.00\)`, 8: `"$"#,##0.00_);[Red]\("$"#,##0.00\)`,
	41: `_(* #,##0_);_(* \(#,##0\);_(* "-"_);_(@_)`, 42: `_("$"* #,##0_);_("$"* \(#,##0\);_("$"* "-"_);_(@_)`,
	43: `_(* #,##0.00_);_(* \(#,##0.00\);_(* "-"??_);_(@_)`, 44: `_("$"* #,##0.00_);_("$"* \(#,##0.00\);_("$"* "-"??_);_(@_)`,
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00;(#,##0.00)", 40: "#,##0.00;[Red](#,##0.00)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mm:ss.0", 48: "##0.0E+0", 49: "@",
}

// Builtin returns the format a SpreadsheetML file means by the id of a
// built-in format, or "General".
func Builtin(id int) string {
	if f, ok := builtin[id]; ok {
		return f
	}
	return "General"
}

// IsDate reports whether a format renders dates or times.
func IsDate(code string) bool { return isDate(tokenize(Split(code)[0])) }

// Format renders v in the number format code. Dates count days from 1900,
// or from 1904 when date1904 is set, as in the workbook.
func Format(v float64, code string, date1904 bool) string {
	switch code {
	case ShortDate:
		code = "yyyy-mm-dd"
	case ShortDateTime:
		code = "yyyy-mm-dd h:mm"
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || code == "General" || code == "" {
		return General(v)
	}
	sections := Split(code)
	sec, signed := section(sections, v)
	if !signed {
		v = -v
	}
	if len(sections) > 1 && strings.TrimSpace(sec) == "" {
		return "" // an empty section hides its numbers: ";;;" hides all
	}
	sec = system(sec)
	toks := tokenize(sec)
	switch {
	case len(toks) > 0 && codeOf(toks) == "":
		before, _ := literals(toks, len(toks), len(toks))
		return before // a section of text only, such as "-" for zero
	case isGeneral(toks):
		first, end := len(toks), len(toks)
		for i, t := range toks {
			if !t.lit {
				first, end = min(first, i), i+1
			}
		}
		before, after := literals(toks, first, end)
		return before + General(v) + after
	case isDate(toks):
		return formatDate(v, toks, date1904)
	}
	if s, ok := formatNumber(v, toks, signed); ok {
		return s
	}
	return General(v)
}

// section returns the section of sections that formats v, and whether it
// shows the sign of v: the section of negative numbers shows it itself.
func section(sections []string, v float64) (sec string, signed bool) {
	sec = sections[0]
	if c0, ok := condition(sections[0]); ok {
		// Conditions choose the section, which shows the sign of the
		// number: "[>=1000]0.0,\"K\";0".
		switch c1, ok1 := condition(at(sections, 1)); {
		case c0(v):
		case len(sections) > 1 && (!ok1 || c1(v)):
			sec = sections[1]
		case len(sections) > 2:
			sec = sections[2]
		}
		return sec, true
	}
	switch {
	case v < 0 && len(sections) > 1:
		return sections[1], false
	case v == 0 && len(sections) > 2:
		return sections[2], true
	}
	return sec, true
}

// colorNames are the colors a section names in brackets, as 0xRRGGBB, by
// their names in lower case.
var colorNames = map[string]uint32{
	"black": 0x000000, "blue": 0x0000FF, "cyan": 0x00FFFF, "green": 0x00FF00,
	"magenta": 0xFF00FF, "red": 0xFF0000, "white": 0xFFFFFF, "yellow": 0xFFFF00,
}

// ColorName returns the name of the color c, 0xRRGGBB, in number formats,
// such as "Red", or "Color10" for a color of the palette, "" when it has
// none.
func ColorName(c uint32) string {
	for name, named := range colorNames {
		if named == c {
			return strings.ToUpper(name[:1]) + name[1:]
		}
	}
	if i := slices.Index(Palette[:], c); i >= 0 {
		return "Color" + strconv.Itoa(i+1)
	}
	return ""
}

// NamedColor returns the color, as 0xRRGGBB, that name stands for in the
// brackets of a number format: one of the eight names, or ColorN, N from 1
// to 56, a color of the palette; false for none.
func NamedColor(name string) (uint32, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if c, ok := colorNames[name]; ok {
		return c, true
	}
	if n, ok := strings.CutPrefix(name, "color"); ok {
		if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil && i >= 1 && i <= len(Palette) {
			return Palette[i-1], true
		}
	}
	return 0, false
}

// sectionColor returns the color the brackets that start the section sec
// name, false for none.
func sectionColor(sec string) (uint32, bool) {
	for rest := strings.TrimSpace(sec); strings.HasPrefix(rest, "["); {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			return 0, false
		}
		if c, ok := NamedColor(rest[1:end]); ok {
			return c, true
		}
		rest = strings.TrimSpace(rest[end+1:])
	}
	return 0, false
}

// Color returns the color the section of the number format code that
// formats v gives it, as 0xRRGGBB: "[Red]" in "0;[Red]-0" for a negative
// number. False when the section names none.
func Color(v float64, code string) (uint32, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || code == "" || code == "General" {
		return 0, false
	}
	sec, _ := section(Split(code), v)
	return sectionColor(sec)
}

// TextColor returns the color the text section of the number format code
// gives a text: its fourth section, or its only one when that holds "@".
func TextColor(code string) (uint32, bool) {
	sections := Split(code)
	switch {
	case len(sections) >= 4:
		return sectionColor(sections[3])
	case len(sections) == 1 && strings.Contains(sections[0], "@"):
		return sectionColor(sections[0])
	}
	return 0, false
}

// system returns the format a section in the long date or the time format
// of the system stands for, as Windows writes them in English: the codes
// that follow "[$-F800]" or "[$-F400]" are those of the author's system.
func system(sec string) string {
	up := strings.ToUpper(sec)
	switch {
	case strings.Contains(up, "[$-F800]"):
		return "dddd, mmmm d, yyyy"
	case strings.Contains(up, "[$-F400]"):
		return "h:mm:ss AM/PM"
	}
	return sec
}

// at returns sections[i], "" past their end.
func at(sections []string, i int) string {
	if i < len(sections) {
		return sections[i]
	}
	return ""
}

// condition returns the test of the condition in brackets that starts a
// section, such as "[>=100]"; false when it has none.
func condition(sec string) (func(float64) bool, bool) {
	for rest := strings.TrimSpace(sec); strings.HasPrefix(rest, "["); {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			return nil, false
		}
		in := strings.TrimSpace(rest[1:end])
		rest = rest[end+1:]
		var op string
		for _, o := range []string{"<=", ">=", "<>", "<", ">", "="} {
			if strings.HasPrefix(in, o) {
				op = o
				break
			}
		}
		if op == "" {
			continue // a color or a locale
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(in[len(op):]), 64)
		if err != nil {
			return nil, false
		}
		return func(v float64) bool {
			switch op {
			case "<=":
				return v <= x
			case ">=":
				return v >= x
			case "<>":
				return v != x
			case "<":
				return v < x
			case ">":
				return v > x
			}
			return v == x
		}, true
	}
	return nil, false
}

// FormatText renders the text s in the number format code. The text
// section of a format, its fourth, or its only section when that holds
// "@", shows its literals and s in place of each "@"; other formats show
// the text as it is.
func FormatText(s, code string) string {
	if !strings.ContainsAny(code, ";@") {
		return s
	}
	sections := Split(code)
	var toks []token
	switch {
	case len(sections) >= 4:
		toks = tokenize(sections[3])
	case len(sections) == 1:
		toks = tokenize(sections[0])
		if !slices.ContainsFunc(toks, func(t token) bool { return !t.lit && t.text == "@" }) {
			return s
		}
	default:
		return s
	}
	var b strings.Builder
	for _, t := range toks {
		switch {
		case t.lit:
			b.WriteString(t.text)
		case t.text == "@":
			b.WriteString(s)
		}
	}
	return b.String()
}

// General renders v the way the general format of spreadsheets does: in
// at most eleven characters, in scientific notation when the number is too
// large or too small for that.
func General(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "∞"
	case math.IsInf(v, -1):
		return "-∞"
	case v == 0:
		return "0" // and not "-0"
	}
	sign := ""
	if v < 0 {
		sign = "-"
	}
	a := math.Abs(v)
	if a >= 1e11 || a < 1e-9 {
		mant, exp, _ := strings.Cut(strconv.FormatFloat(a, 'E', 5, 64), "E")
		mant = strings.TrimRight(strings.TrimRight(mant, "0"), ".")
		return sign + mant + "E" + exp
	}
	digits := len(strconv.FormatFloat(math.Trunc(a), 'f', 0, 64))
	in, frac := round(a, max(0, 10-digits))
	frac = strings.TrimRight(frac, "0")
	if frac != "" {
		in += "." + frac
	}
	if in == "0" {
		return "0"
	}
	return sign + in
}

// Split cuts a format into its sections: positive; negative; zero; text.
func Split(code string) []string {
	var out []string
	start, quoted := 0, false
	for i := 0; i < len(code); i++ {
		switch c := code[i]; {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '\\':
			i++
		case c == ';':
			out = append(out, code[start:i])
			start = i + 1
		}
	}
	return append(out, code[start:])
}

// token is a piece of a format section: a literal, or a code character in
// lower case.
type token struct {
	lit     bool
	text    string
	elapsed bool // "[h]": hours past a day
}

// tokens caches the tokens of the sections formatted, which a sheet
// formats again for each of its cells, up to maxCached sections.
var (
	tokens    sync.Map // string → []token
	cached    atomic.Int32
	maxCached = int32(4096)
)

// tokenize returns the tokens of a section, which callers do not change.
func tokenize(sec string) []token {
	if t, ok := tokens.Load(sec); ok {
		return t.([]token)
	}
	toks := scan(sec)
	if cached.Load() < maxCached {
		cached.Add(1)
		tokens.Store(sec, toks)
	}
	return toks
}

// scan cuts a section into literals and code characters. Colors,
// conditions and locales in brackets are dropped, except the currency of a
// locale ("[$€-40C]") and the elapsed time of "[h]"; spacing ("_)") and
// fill ("*-") characters are dropped too.
func scan(sec string) []token {
	var toks []token
	lit := func(s string) {
		if s != "" {
			toks = append(toks, token{lit: true, text: s})
		}
	}
	rs := []rune(sec)
	for i := 0; i < len(rs); i++ {
		switch c := rs[i]; {
		case c == '"':
			j := i + 1
			for j < len(rs) && rs[j] != '"' {
				j++
			}
			lit(string(rs[i+1 : min(j, len(rs))]))
			i = j
		case c == '\\':
			if i+1 < len(rs) {
				lit(string(rs[i+1]))
				i++
			}
		case c == '_' || c == '*':
			i++
		case c == 'a' || c == 'A':
			// "AM/PM" and "A/P" choose a 12-hour clock.
			rest := strings.ToLower(string(rs[i:]))
			switch {
			case strings.HasPrefix(rest, "am/pm"):
				toks = append(toks, token{text: "am/pm"})
				i += 4
			case strings.HasPrefix(rest, "a/p"):
				toks = append(toks, token{text: "a/p"})
				i += 2
			default:
				toks = append(toks, token{text: "a"})
			}
		case c == '[':
			j := i + 1
			for j < len(rs) && rs[j] != ']' {
				j++
			}
			in := strings.ToLower(string(rs[i+1 : min(j, len(rs))]))
			switch {
			case strings.HasPrefix(in, "$"):
				cur, _, _ := strings.Cut(string(rs[i+2:min(j, len(rs))]), "-")
				lit(cur)
			case in != "" && strings.Trim(in, "hms") == "":
				for _, r := range in {
					toks = append(toks, token{text: string(r), elapsed: true})
				}
			}
			i = j
		case c > 127 || strings.ContainsRune(`$-+():^'{}<>= /~!&`, c):
			lit(string(c)) // €, £, ¥, letters of other scripts, punctuation
		default:
			toks = append(toks, token{text: strings.ToLower(string(c))})
		}
	}
	return toks
}

// codeOf returns the code characters of a section, without its literals.
func codeOf(toks []token) string {
	var b strings.Builder
	for _, t := range toks {
		if !t.lit {
			b.WriteString(t.text)
		}
	}
	return b.String()
}

// isGeneral reports whether a section is the general format, maybe with
// literals around it. Files of German Excel say "Standard".
func isGeneral(toks []token) bool {
	switch codeOf(toks) {
	case "", "general", "standard", "@":
		return true
	}
	return false
}

func isDate(toks []token) bool {
	for _, t := range toks {
		if t.lit {
			continue
		}
		switch t.text {
		case "y", "b", "m", "d", "h", "s":
			return true
		case "0", "#", "?":
			return false
		}
	}
	return false
}

// literals returns the literals of a section before the token first and
// from the token end on, with its percent signs.
func literals(toks []token, first, end int) (before, after string) {
	var b, a strings.Builder
	for i, t := range toks {
		if i >= first && i < end || !t.lit && t.text != "%" {
			continue
		}
		if i < first {
			b.WriteString(t.text)
		} else {
			a.WriteString(t.text)
		}
	}
	return b.String(), a.String()
}

var (
	monthNames = []string{"January", "February", "March", "April", "May", "June", "July",
		"August", "September", "October", "November", "December"}
	dayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
)

// field is a run of the same code letter of a date format ("yyyy", "mm"),
// or a literal.
type field struct {
	lit     bool
	text    string
	elapsed bool
}

func fields(toks []token) []field {
	var fs []field
	for _, t := range toks {
		if n := len(fs); n > 0 && !t.lit && !fs[n-1].lit && len(t.text) == 1 && fs[n-1].text[0] == t.text[0] && strings.Contains("ybmdhs0", t.text) {
			fs[n-1].text += t.text
			continue
		}
		fs = append(fs, field(t))
	}
	return fs
}

// formatDate renders the serial date v.
func formatDate(v float64, toks []token, date1904 bool) string {
	if v < 0 || v > 2958466 { // past 9999-12-31
		return General(v)
	}
	var base time.Time
	switch {
	case date1904:
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	case v < 60:
		// Day 60 is February 29, 1900, which did not exist: Lotus 1-2-3
		// counted it and Excel kept the mistake.
		base = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
	default:
		base = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	}
	fs := fields(toks)
	// The time is rounded to the fraction of a second shown, at most
	// thousandths.
	decimals := 0
	for i, f := range fs {
		if i > 0 && !f.lit && f.text[0] == '0' && fs[i-1].text == "." {
			decimals = max(decimals, min(len(f.text), 3))
		}
	}
	scale := int64(1)
	for range decimals {
		scale *= 10
	}
	days := math.Floor(v)
	ticks := int64(math.Round((v - days) * 86400 * float64(scale)))
	secs, frac := ticks/scale, ticks%scale
	t := base.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second)

	twelve := false
	for _, f := range fs {
		if f.text == "am/pm" || f.text == "a/p" {
			twelve = true
		}
	}
	var b strings.Builder
	for i, f := range fs {
		if f.lit {
			b.WriteString(f.text)
			continue
		}
		n := len(f.text)
		switch c := f.text[0]; {
		case f.text == "am/pm", f.text == "a/p":
			s := "AM"
			if t.Hour() >= 12 {
				s = "PM"
			}
			b.WriteString(s[:len(f.text)/2])
		case f.elapsed:
			total := int64(days)*86400 + secs
			switch c {
			case 'h':
				b.WriteString(pad(int(total/3600), n))
			case 'm':
				b.WriteString(pad(int(total/60), n))
			default:
				b.WriteString(pad(int(total), n))
			}
		case c == 'y' && n <= 2:
			b.WriteString(pad(t.Year()%100, 2))
		case c == 'y':
			b.WriteString(pad(t.Year(), 4))
		case c == 'b' && n <= 2: // the year of the Buddhist era
			b.WriteString(pad((t.Year()+543)%100, 2))
		case c == 'b':
			b.WriteString(pad(t.Year()+543, 4))
		case c == 'm' && n <= 2 && minutes(fs, i):
			b.WriteString(pad(t.Minute(), n))
		case c == 'm' && n <= 2:
			b.WriteString(pad(int(t.Month()), n))
		case c == 'm' && n == 3:
			b.WriteString(monthNames[t.Month()-1][:3])
		case c == 'm' && n == 5:
			b.WriteString(monthNames[t.Month()-1][:1])
		case c == 'm':
			b.WriteString(monthNames[t.Month()-1])
		case c == 'd' && n <= 2:
			b.WriteString(pad(t.Day(), n))
		case c == 'd' && n == 3:
			b.WriteString(dayNames[t.Weekday()][:3])
		case c == 'd':
			b.WriteString(dayNames[t.Weekday()])
		case c == 'h':
			h := t.Hour()
			if twelve {
				if h %= 12; h == 0 {
					h = 12
				}
			}
			b.WriteString(pad(h, n))
		case c == 's':
			b.WriteString(pad(t.Second(), n))
		case c == '.' && i+1 < len(fs) && !fs[i+1].lit && fs[i+1].text[0] == '0' && decimals > 0:
			b.WriteByte('.')
		case c == '0' && i > 0 && fs[i-1].text == "." && decimals > 0:
			b.WriteString(pad(int(frac), decimals)[:min(n, decimals)])
		case c == '.', c == '0':
		default:
			b.WriteString(f.text)
		}
	}
	return b.String()
}

// minutes reports whether the "m" field at i means minutes: right after
// hours or right before seconds.
func minutes(fs []field, i int) bool {
	for j := i - 1; j >= 0; j-- {
		if !fs[j].lit {
			if fs[j].text[0] == 'h' {
				return true
			}
			break
		}
	}
	for j := i + 1; j < len(fs); j++ {
		if !fs[j].lit {
			return fs[j].text[0] == 's'
		}
	}
	return false
}

func pad(n, width int) string {
	s := strconv.Itoa(n)
	for len(s) < width {
		s = "0" + s
	}
	return s
}

func placeholder(t token) bool { return !t.lit && (t.text == "0" || t.text == "#" || t.text == "?") }

// formatNumber renders v in a section made of number placeholders.
func formatNumber(v float64, toks []token, signed bool) (string, bool) {
	first, last := -1, -1
	for i, t := range toks {
		if placeholder(t) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return "", false
	}
	for i := first + 1; i < len(toks); i++ {
		if toks[i].lit && toks[i].text == "/" && placeholder(toks[i-1]) {
			return formatFraction(v, toks, first, signed)
		}
	}
	// The number spans its placeholders and what is between them, and the
	// commas right after them, which scale it down by a thousand each.
	end, scale := last+1, 0
	for end < len(toks) && !toks[end].lit && toks[end].text == "," {
		scale++
		end++
	}
	var intPat, fracPat, expPat strings.Builder
	var intToks []token // the integer part, literals between its digits included
	part := &intPat
	for _, t := range toks[first : last+1] {
		if part == &intPat && t.text != "." && t.text != "e" {
			intToks = append(intToks, t)
		}
		switch {
		case t.lit && part == &expPat:
			part.WriteString(t.text) // the sign of the exponent
		case t.lit:
		case t.text == ".":
			part = &fracPat
		case t.text == "e":
			part = &expPat
		default:
			part.WriteString(t.text)
		}
	}
	percent := 0
	for i, t := range toks {
		if (i < first || i >= end) && !t.lit && t.text == "%" {
			percent++
		}
	}
	before, after := literals(toks, first, end)

	x := math.Abs(v) * math.Pow(100, float64(percent)) / math.Pow(1000, float64(scale))
	ip, fp, ep := intPat.String(), fracPat.String(), expPat.String()
	decimals := len(fp) - strings.Count(fp, ",")
	minDecimals := strings.Count(fp, "0")
	minInt := strings.Count(ip, "0")

	var num string
	if ep != "" {
		mant, exp, _ := strings.Cut(strconv.FormatFloat(x, 'E', decimals, 64), "E")
		e, _ := strconv.Atoi(exp)
		sign := ""
		switch {
		case e < 0:
			sign, e = "-", -e
		case strings.HasPrefix(ep, "+"):
			sign = "+"
		}
		num = mant + "E" + sign + pad(e, strings.Count(ep, "0"))
	} else {
		in, frac := round(x, decimals)
		for len(frac) > minDecimals && strings.HasSuffix(frac, "0") {
			frac = frac[:len(frac)-1]
		}
		if in == "0" && minInt == 0 {
			in = ""
		}
		for len(in) < minInt {
			in = "0" + in
		}
		if strings.Contains(ip, ",") {
			in = groupThousands(in)
		}
		if slices.ContainsFunc(intToks, func(t token) bool { return t.lit }) {
			in = layout(in, intToks)
		}
		num = in
		if frac != "" {
			num += "." + frac
		}
		if num == "" {
			num = "0"
		}
	}
	if v < 0 && signed && strings.Trim(num, "0.,E+-") != "" {
		num = "-" + num
	}
	return before + num + after, true
}

// layout places the digits of an integer in the placeholders of toks,
// from the right, among the literals between them: "###-####" shows
// 5551234 as "555-1234". The digits the placeholders leave go before the
// first one.
func layout(digits string, toks []token) string {
	firstPh := slices.IndexFunc(toks, placeholder)
	var parts []string
	i := len(digits)
	for j, t := range slices.Backward(toks) {
		switch {
		case t.lit:
			parts = append(parts, t.text)
		case placeholder(t):
			switch {
			case i > 0:
				parts = append(parts, digits[i-1:i])
				i--
			case t.text == "0":
				parts = append(parts, "0")
			}
			if j == firstPh && i > 0 {
				parts = append(parts, digits[:i])
				i = 0
			}
		}
	}
	slices.Reverse(parts)
	return strings.Join(parts, "")
}

// formatFraction renders v in a section of fractions, whose first number
// placeholder is toks[first]: "# ?/?" shows 42.25 as "42 1/4", "?/?" as
// "169/4", "# ?/8" in eighths. Placeholders "?" do not pad with spaces.
func formatFraction(v float64, toks []token, first int, signed bool) (string, bool) {
	slash := -1
	for i := first; i < len(toks); i++ {
		if toks[i].lit && toks[i].text == "/" {
			slash = i
			break
		}
	}
	// The denominator: placeholders, or the digits of a fixed one.
	var den strings.Builder
	end := slash + 1
	for end < len(toks) && !toks[end].lit && len(toks[end].text) == 1 && strings.Contains("0123456789?#", toks[end].text) {
		den.WriteString(toks[end].text)
		end++
	}
	// The numerator: the placeholders right before the slash.
	num := slash
	for num > first && placeholder(toks[num-1]) {
		num--
	}
	if den.Len() == 0 || num == slash {
		return "", false
	}
	numPat := codeOf(toks[num:slash])
	intPat := texts(toks[first:num], placeholder)
	x := math.Abs(v)
	whole := 0.0
	if intPat != "" {
		whole = math.Floor(x)
	}
	rest := x - whole
	var n, d int64
	if fixed, err := strconv.ParseInt(den.String(), 10, 64); err == nil && den.String()[0] != '0' && fixed > 0 {
		d = fixed
		n = int64(math.Round(rest * float64(d)))
	} else {
		n, d = approximate(rest, int64(math.Pow(10, float64(len(den.String()))))-1)
	}
	if intPat != "" && n == d {
		whole, n = whole+1, 0
	}
	if intPat == "" {
		n += int64(whole) * d
	}
	before, _ := literals(toks, first, len(toks))
	mid := texts(toks[first:num], func(t token) bool { return t.lit })
	after := texts(toks[end:], func(t token) bool { return t.lit || t.text == "%" })
	var b strings.Builder
	b.WriteString(before)
	sign := v < 0 && signed && (whole != 0 || n != 0)
	if sign {
		b.WriteByte('-')
	}
	switch {
	case intPat != "" && n == 0:
		// A whole number: its fraction shows as nothing.
		b.WriteString(strconv.FormatFloat(whole, 'f', 0, 64))
		return strings.TrimRight(b.String(), " ") + after, true
	case intPat != "" && (whole != 0 || strings.Contains(intPat, "0")):
		b.WriteString(strconv.FormatFloat(whole, 'f', 0, 64))
		b.WriteString(mid)
	}
	ns := strconv.FormatInt(n, 10)
	for len(ns) < strings.Count(numPat, "0") {
		ns = "0" + ns
	}
	b.WriteString(ns + "/" + strconv.FormatInt(d, 10))
	return b.String() + after, true
}

// texts returns the text of the tokens that keep keeps, one after the other.
func texts(toks []token, keep func(token) bool) string {
	var b strings.Builder
	for _, t := range toks {
		if keep(t) {
			b.WriteString(t.text)
		}
	}
	return b.String()
}

// approximate returns the fraction n/d closest to x, from 0 to 1, whose
// denominator is at most maxDen, by the best rational approximations of
// continued fractions.
func approximate(x float64, maxDen int64) (n, d int64) {
	if maxDen < 1 {
		maxDen = 1
	}
	bestN, bestD := int64(math.Round(x)), int64(1)
	// The convergents h/k of the continued fraction of x, and the
	// semiconvergents between them.
	h0, k0, h1, k1 := int64(0), int64(1), int64(1), int64(0)
	y := x
	for range 64 {
		a := int64(math.Floor(y))
		for _, m := range []int64{a, (a + 1) / 2} {
			if m <= 0 {
				continue
			}
			h, k := m*h1+h0, m*k1+k0
			if k > maxDen || k <= 0 {
				continue
			}
			if math.Abs(x-float64(h)/float64(k)) < math.Abs(x-float64(bestN)/float64(bestD)) {
				bestN, bestD = h, k
			}
		}
		h, k := a*h1+h0, a*k1+k0
		if k > maxDen || k <= 0 {
			// The largest semiconvergent within the bound.
			if m := (maxDen - k0) / k1; k1 > 0 && m > 0 {
				hs, ks := m*h1+h0, m*k1+k0
				if math.Abs(x-float64(hs)/float64(ks)) < math.Abs(x-float64(bestN)/float64(bestD)) {
					bestN, bestD = hs, ks
				}
			}
			break
		}
		h0, k0, h1, k1 = h1, k1, h, k
		frac := y - float64(a)
		if frac < 1e-12 {
			break
		}
		y = 1 / frac
	}
	return bestN, bestD
}

// round returns the digits of x ≥ 0 rounded to decimals places, half away
// from zero, as spreadsheets do. It rounds the shortest decimal form of x,
// so that 1.005 is 1.01 as it reads, and not 1.00 as it is stored.
func round(x float64, decimals int) (in, frac string) {
	in, frac, _ = strings.Cut(strconv.FormatFloat(x, 'f', -1, 64), ".")
	if len(frac) <= decimals {
		return in, frac + strings.Repeat("0", decimals-len(frac))
	}
	up := frac[decimals] >= '5'
	digits := []byte(in + frac[:decimals])
	for i := len(digits) - 1; up && i >= 0; i-- {
		if digits[i] == '9' {
			digits[i] = '0'
			continue
		}
		digits[i]++
		up = false
	}
	s := string(digits)
	if up {
		s = "1" + s
	}
	return s[:len(s)-decimals], s[len(s)-decimals:]
}

func groupThousands(s string) string {
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	b.WriteString(s[:head])
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// Palette holds the colors that number formats name by index, [Color1] to
// [Color56]: the palette of Excel, as 0xRRGGBB ([ECMA-376] Part 1,
// 18.8.27).
var Palette = [56]uint32{
	0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
	0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xC0C0C0, 0x808080,
	0x9999FF, 0x993366, 0xFFFFCC, 0xCCFFFF, 0x660066, 0xFF8080, 0x0066CC, 0xCCCCFF,
	0x000080, 0xFF00FF, 0xFFFF00, 0x00FFFF, 0x800080, 0x800000, 0x008080, 0x0000FF,
	0x00CCFF, 0xCCFFFF, 0xCCFFCC, 0xFFFF99, 0x99CCFF, 0xFF99CC, 0xCC99FF, 0xFFCC99,
	0x3366FF, 0x33CCCC, 0x99CC00, 0xFFCC00, 0xFF9900, 0xFF6600, 0x666699, 0x969696,
	0x003366, 0x339966, 0x003300, 0x333300, 0x993300, 0x993366, 0x333399, 0x333333,
}

// Time returns the date and time of serial, as Excel counts dates: the
// inverse of Serial, to the millisecond, which is as far as Excel keeps
// times; ok is false for a serial out of the years 0001 to 9999, and for
// the 29 February 1900 that never was.
func Time(serial float64, date1904 bool) (t time.Time, ok bool) {
	if math.IsNaN(serial) || serial < -693593 || serial > 2958466 || !date1904 && math.Floor(serial) == 60 {
		return time.Time{}, false
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	switch {
	case date1904:
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	case serial < 61:
		epoch = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
	}
	days := math.Floor(serial)
	ms := math.Round((serial - days) * 86400000)
	return epoch.AddDate(0, 0, int(days)).Add(time.Duration(ms) * time.Millisecond), true
}

// Serial returns t as Excel counts dates: days, and fractions of a day,
// since 1904-01-01, or since 1899-12-30 in the 1900 system, which holds a
// 29 February 1900 that never was: the dates before it count from
// 1899-12-31.
func Serial(t time.Time, date1904 bool) float64 {
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	switch {
	case date1904:
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	case t.Before(time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)):
		epoch = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
	}
	// Days in seconds of Unix time, which a time.Duration, of 292 years at
	// most, could not hold; then the time of the day.
	midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	days := (midnight.Unix() - epoch.Unix()) / 86400
	return float64(days) + float64(t.Sub(midnight))/float64(24*time.Hour)
}
