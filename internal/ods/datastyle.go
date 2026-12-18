package ods

import (
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/lcid"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// dataStyles writes number formats of Excel as the data styles of
// OpenDocument ([ODF] 1.3 Part 3, 16.29). It comes from kells-bk.
type dataStyles struct {
	prefix string
	names  map[string]string // the style of each format
	b      strings.Builder   // the XML of the styles
}

func newDataStyles(prefix string) *dataStyles {
	return &dataStyles{prefix: prefix, names: map[string]string{}}
}

// name returns the name of the data style of number format code, ""
// for the general format, which needs none.
func (d *dataStyles) name(code string) string {
	if isGeneral(code) {
		return ""
	}
	if n, ok := d.names[code]; ok {
		return n
	}
	n := d.prefix + strconv.Itoa(len(d.names)+1)
	d.names[code] = n
	d.write(n, code)
	return n
}

func isGeneral(code string) bool {
	return code == "" || strings.EqualFold(code, "General")
}

// section is a section of a number format, cut into tokens.
type nfSection struct {
	toks  []nfToken
	color string // "#FF0000"
	cond  string // ">=100"
	// lang and country are those of the locale the section states.
	lang, country string
	elapsed       bool
}

// nfToken is a token of a number format.
type nfToken struct {
	kind byte // 'l' literal, 'c' code character, 'f' fill, 'b' blank as wide as text, '$' currency
	text string
	// lang and country of a currency symbol.
	lang, country string
}

// splitFormat cuts a number format into its sections.
func splitFormat(code string) []string {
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

var colorNames = map[string]string{
	"black": "#000000", "blue": "#0000FF", "cyan": "#00FFFF", "green": "#00FF00",
	"magenta": "#FF00FF", "red": "#FF0000", "white": "#FFFFFF", "yellow": "#FFFF00",
}

// parseSection cuts a section of a number format into tokens.
func parseSection(s string) nfSection {
	var sec nfSection
	rs := []rune(s)
	lit := func(t string) {
		if t == "" {
			return
		}
		if k := len(sec.toks); k > 0 && sec.toks[k-1].kind == 'l' {
			sec.toks[k-1].text += t
			return
		}
		sec.toks = append(sec.toks, nfToken{kind: 'l', text: t})
	}
	code := func(t string) { sec.toks = append(sec.toks, nfToken{kind: 'c', text: t}) }
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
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
		case c == '_':
			// A blank as wide as a character, as LibreOffice writes those of
			// parentheses and hyphens; it misreads the others, which become
			// spaces as wide: one for a narrow character, two for a wide one
			// such as a digit or a currency sign.
			if i+1 < len(rs) {
				switch x := rs[i+1]; {
				case strings.ContainsRune("()-", x):
					sec.toks = append(sec.toks, nfToken{kind: 'b', text: string(x)})
				case strings.ContainsRune(".,;:!'|ijl ", x):
					lit(" ")
				default:
					lit("  ")
				}
			}
			i++
		case c == '*':
			if i+1 < len(rs) {
				sec.toks = append(sec.toks, nfToken{kind: 'f', text: string(rs[i+1])})
				i++
			}
		case c == '[':
			j := i + 1
			for j < len(rs) && rs[j] != ']' {
				j++
			}
			in := string(rs[i+1 : min(j, len(rs))])
			low := strings.ToLower(in)
			switch {
			case colorNames[low] != "":
				sec.color = colorNames[low]
			case strings.HasPrefix(in, "$"):
				sym, loc, _ := strings.Cut(in[1:], "-")
				lang, country := localeOf(loc)
				if sym != "" {
					sec.toks = append(sec.toks, nfToken{kind: '$', text: sym, lang: lang, country: country})
				} else if sec.lang == "" {
					sec.lang, sec.country = lang, country
				}
			case strings.ContainsAny(in[:min(1, len(in))], "<>="):
				sec.cond = strings.ReplaceAll(in, " ", "")
			case low != "" && strings.Trim(low, "hms") == "":
				sec.elapsed = true
				code(low)
			}
			i = j
		case c == 'A' || c == 'a':
			rest := strings.ToLower(string(rs[i:]))
			switch {
			case strings.HasPrefix(rest, "am/pm"):
				code("am/pm")
				i += 4
			case strings.HasPrefix(rest, "a/p"):
				code("am/pm")
				i += 2
			default:
				lit(string(c))
			}
		case c == 'G' || c == 'g':
			if strings.HasPrefix(strings.ToLower(string(rs[i:])), "general") {
				code("general")
				i += 6
			} else {
				code("g")
			}
		case c == 'E' || c == 'e':
			if i+1 < len(rs) && (rs[i+1] == '+' || rs[i+1] == '-') {
				code("e" + string(rs[i+1]))
				i++
			} else {
				code("y") // the year of the era
			}
		case c == '/':
			code("/")
			// A denominator of digits, "?/16".
			if i+1 < len(rs) && rs[i+1] >= '1' && rs[i+1] <= '9' {
				j := i + 1
				for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
					j++
				}
				sec.toks = append(sec.toks, nfToken{kind: 'd', text: string(rs[i+1 : j])})
				i = j - 1
			}
		case strings.ContainsRune("0#?.,%@", c):
			code(string(c))
		case strings.ContainsRune("yYmMdDhHsSbB", c):
			code(strings.ToLower(string(c)))
		default:
			lit(string(c))
		}
	}
	return sec
}

// localeOf returns the language and the country of an LCID of a number
// format, in hexadecimal.
func localeOf(hex string) (lang, country string) {
	id, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || id == 0 {
		return "", ""
	}
	tag := lcid.Tag(uint16(id & 0xFFFF))
	lang, country, _ = strings.Cut(tag, "-")
	return lang, country
}

// kind returns what a section formats: "date", "time", "percentage",
// "currency", "text", "scientific", "fraction" or "number".
func (s nfSection) kind() string {
	date, time, num := false, false, false
	pct, cur, text, exp, frac := false, false, false, false, false
	for i, t := range s.toks {
		switch t.kind {
		case '$':
			cur = true
		case 'c':
			if t.text == "general" {
				num = true
				continue
			}
			switch t.text[0] {
			case 'y', 'b', 'd', 'g':
				date = true
			case 'm':
				if s.minutes(i) {
					time = true
				} else {
					date = true
				}
			case 'h', 's', 'a':
				time = true
			case '0', '#', '?':
				num = true
			case '%':
				pct = true
			case '@':
				text = true
			case 'e':
				exp = true
			case '/':
				frac = true
			}
		}
	}
	switch {
	case date:
		return "date"
	case time:
		return "time"
	case text && !num:
		return "text"
	case pct:
		return "percentage"
	case exp && num:
		return "scientific"
	case frac && num:
		return "fraction"
	case cur:
		return "currency"
	}
	return "number"
}

// minutes reports whether the "m" of token i stands for minutes: right
// after hours, or right before seconds.
func (s nfSection) minutes(i int) bool {
	for j := i - 1; j >= 0; j-- {
		if t := s.toks[j]; t.kind == 'c' && t.text != "m" {
			if t.text[0] == 'h' || t.text == "[h]" {
				return true
			}
			break
		}
	}
	for j := i + 1; j < len(s.toks); j++ {
		if t := s.toks[j]; t.kind == 'c' && t.text != "m" {
			return t.text[0] == 's'
		}
	}
	return false
}

// valueType returns the value type of OpenDocument of the cells of format
// code: "date", "time", "percentage" or "float".
func valueType(code string) string {
	if isGeneral(code) {
		return "float"
	}
	switch parseSection(splitFormat(code)[0]).kind() {
	case "date":
		return "date"
	case "time":
		return "time"
	case "percentage":
		return "percentage"
	}
	return "float"
}

// write writes the data style called name of format code, the styles of
// its sections first.
func (d *dataStyles) write(name, code string) {
	secs := splitFormat(code)
	if len(secs) > 4 {
		secs = secs[:4]
	}
	if strings.HasPrefix(strings.ToUpper(code), "[$-F800]") {
		// The long date of the system of the reader.
		d.b.WriteString(`<number:date-style style:name="` + name + `" number:format-source="language"><number:day-of-week number:style="long"/>` +
			`<number:text>, </number:text><number:month number:style="long" number:textual="true"/><number:text> </number:text>` +
			`<number:day number:style="long"/><number:text>, </number:text><number:year number:style="long"/></number:date-style>`)
		return
	}
	if code == numfmt.ShortDate || code == numfmt.ShortDateTime {
		// The short date of the language of the reader, which orders its
		// parts.
		d.b.WriteString(`<number:date-style style:name="` + name + `" number:automatic-order="true" number:format-source="language"><number:month/>` +
			`<number:text>/</number:text><number:day/><number:text>/</number:text><number:year/>`)
		if code == numfmt.ShortDateTime {
			d.b.WriteString(`<number:text> </number:text><number:hours/><number:text>:</number:text><number:minutes number:style="long"/>`)
		}
		d.b.WriteString(`</number:date-style>`)
		return
	}
	parsed := make([]nfSection, len(secs))
	for i, s := range secs {
		parsed[i] = parseSection(s)
	}
	// The language of a section, "[$-40C]", is that of the whole format.
	if k := slices.IndexFunc(parsed, func(s nfSection) bool { return s.lang != "" }); k >= 0 {
		for i := range parsed {
			if parsed[i].lang == "" {
				parsed[i].lang, parsed[i].country = parsed[k].lang, parsed[k].country
			}
		}
	}
	type mapped struct {
		cond, style string
	}
	var maps []mapped
	own := parsed[len(parsed)-1]
	conds := parsed[0].cond != "" || len(parsed) > 1 && parsed[1].cond != ""
	sub := func(i int, cond string) {
		n := name + "P" + strconv.Itoa(i)
		d.sectionStyle(n, parsed[i])
		maps = append(maps, mapped{cond, n})
	}
	switch {
	case conds:
		for i := 0; i < len(parsed)-1; i++ {
			c := parsed[i].cond
			if c == "" {
				c = [...]string{">0", "<0", "=0"}[min(i, 2)]
			}
			sub(i, c)
		}
		if own.cond != "" && len(parsed) > 1 {
			sub(len(parsed)-1, own.cond)
			own = parseSection("General")
		}
	case len(parsed) == 2:
		sub(0, ">=0")
	case len(parsed) == 3:
		sub(0, ">0")
		sub(1, "<0")
	case len(parsed) == 4:
		sub(0, ">0")
		sub(1, "<0")
		sub(2, "=0")
	}
	if len(maps) == 0 {
		d.sectionStyle(name, own)
		return
	}
	d.open(name, own)
	d.body(own)
	for _, m := range maps {
		d.b.WriteString(`<style:map style:condition="value()` + xmlx.Escape(m.cond) + `" style:apply-style-name="` + m.style + `"/>`)
	}
	d.close(own)
}

// element returns the element of the data style of a section.
func element(s nfSection) string {
	switch s.kind() {
	case "date":
		return "number:date-style"
	case "time":
		return "number:time-style"
	case "percentage":
		return "number:percentage-style"
	case "currency":
		return "number:currency-style"
	case "text":
		return "number:text-style"
	}
	return "number:number-style"
}

// section writes the data style of one section.
func (d *dataStyles) sectionStyle(name string, s nfSection) {
	d.open(name, s)
	d.body(s)
	d.close(s)
}

func (d *dataStyles) open(name string, s nfSection) {
	b := &d.b
	b.WriteString("<" + element(s) + ` style:name="` + name + `"`)
	if s.lang == "" && slices.ContainsFunc(s.toks, func(t nfToken) bool { return t.kind == 'c' && t.text == "b" }) {
		// Years of the Buddhist era: readers count them in the calendars
		// of a language that has it.
		s.lang, s.country = "th", "TH"
	}
	if s.lang != "" {
		b.WriteString(` number:language="` + s.lang + `"`)
		if s.country != "" {
			b.WriteString(` number:country="` + s.country + `"`)
		}
	}
	if s.elapsed {
		b.WriteString(` number:truncate-on-overflow="false"`)
	}
	b.WriteString(">")
	if s.color != "" {
		b.WriteString(`<style:text-properties fo:color="` + s.color + `"/>`)
	}
}

func (d *dataStyles) close(s nfSection) { d.b.WriteString("</" + element(s) + ">") }

// body writes the elements of a section.
func (d *dataStyles) body(s nfSection) {
	b := &d.b
	text := func(t string) {
		if t != "" {
			b.WriteString("<number:text>" + xmlx.Escape(t) + "</number:text>")
		}
	}
	switch s.kind() {
	case "date", "time":
		d.dateBody(s)
		return
	case "text":
		for _, t := range s.toks {
			switch {
			case t.kind == 'c' && t.text == "@":
				b.WriteString("<number:text-content/>")
			case t.kind == 'f':
				b.WriteString("<number:fill-character>" + xmlx.Escape(t.text) + "</number:fill-character>")
			case t.kind == 'b':
				b.WriteString(`<number:text loext:blank-width-char="` + xmlx.Escape(t.text) + `"> </number:text>`)
			case t.kind == 'c' && t.text == "general":
			default: // a code character of numbers is a literal among text: "/@"
				text(t.text)
			}
		}
		return
	}
	// The digits, between the first and the last placeholder.
	first, last := -1, -1
	for i, t := range s.toks {
		if t.kind == 'c' && strings.Contains("0#?.,eE/", t.text[:1]) || t.kind == 'c' && t.text == "general" || t.kind == 'd' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	for i, t := range s.toks {
		if first >= 0 && i == first {
			d.digits(s.toks[first : last+1])
		}
		if first >= 0 && i >= first && i <= last {
			continue
		}
		switch t.kind {
		case 'l':
			text(t.text)
		case 'f':
			b.WriteString("<number:fill-character>" + xmlx.Escape(t.text) + "</number:fill-character>")
		case 'b':
			b.WriteString(`<number:text loext:blank-width-char="` + xmlx.Escape(t.text) + `"> </number:text>`)
		case '$':
			b.WriteString("<number:currency-symbol")
			if t.lang != "" {
				b.WriteString(` number:language="` + t.lang + `"`)
				if t.country != "" {
					b.WriteString(` number:country="` + t.country + `"`)
				}
			}
			b.WriteString(">" + xmlx.Escape(t.text) + "</number:currency-symbol>")
		case 'c':
			if t.text == "%" {
				text("%")
			}
		}
	}
}

func hasSlash(toks []nfToken) bool {
	for _, t := range toks {
		if t.kind == 'c' && t.text == "/" {
			return true
		}
	}
	return false
}

// digits writes the number, scientific number or fraction of the tokens
// of a section from its first placeholder to its last.
func (d *dataStyles) digits(toks []nfToken) {
	b := &d.b
	if len(toks) == 1 && toks[0].text == "general" {
		b.WriteString(`<number:number number:min-integer-digits="1"/>`)
		return
	}
	placeholder := func(t nfToken) bool { return t.kind == 'c' && (t.text == "0" || t.text == "#" || t.text == "?") }
	if hasSlash(toks) {
		// "# ?/?", "?/8": the integer part, the numerator, the
		// denominator.
		slash := 0
		for i, t := range toks {
			if t.kind == 'c' && t.text == "/" {
				slash = i
			}
		}
		numStart := slash
		for numStart > 0 && placeholder(toks[numStart-1]) {
			numStart--
		}
		ints := 0
		hasInt := false
		for _, t := range toks[:numStart] {
			if placeholder(t) {
				hasInt = true
				if t.text == "0" {
					ints++
				}
			}
		}
		b.WriteString("<number:fraction")
		if hasInt {
			b.WriteString(` number:min-integer-digits="` + strconv.Itoa(ints) + `"`)
		}
		// The digits that "?" and "0" pad are the least shown; those of
		// "#" too bound the denominator.
		padded := func(ts []nfToken) int {
			n := 0
			for _, t := range ts {
				if t.kind == 'c' && (t.text == "?" || t.text == "0") {
					n++
				}
			}
			return n
		}
		b.WriteString(` number:min-numerator-digits="` + strconv.Itoa(max(1, padded(toks[numStart:slash]))) + `"`)
		den := 0
		for _, t := range toks[slash+1:] {
			if t.kind == 'd' {
				b.WriteString(` number:denominator-value="` + t.text + `"`)
				den = -1
				break
			}
			if placeholder(t) {
				den++
			}
		}
		if den >= 0 {
			pad := max(1, padded(toks[slash+1:]))
			b.WriteString(` number:min-denominator-digits="` + strconv.Itoa(pad) + `"`)
			if den > pad {
				b.WriteString(` number:max-denominator-value="` + strings.Repeat("9", min(den, 9)) + `"`)
			}
		}
		b.WriteString("/>")
		return
	}
	ints, zeros, decs, minDecs, expDigits := 0, 0, 0, 0, 0
	grouping, inDecs, inExp, expMinus := false, false, false, false
	scale := 1.0
	lastInt := -1
	type embed struct {
		text  string
		after int // the integer placeholders before it
	}
	var embeds []embed
	for i, t := range toks {
		switch {
		case inExp:
			if placeholder(t) {
				expDigits++
			}
		case t.kind == 'c' && (t.text == "e+" || t.text == "e-"):
			inExp, expMinus = true, t.text == "e-"
		case t.kind == 'c' && t.text == ".":
			inDecs = true
		case inDecs && t.kind == 'c' && t.text == ",":
			scale *= 1000
		case inDecs:
			if placeholder(t) {
				decs++
				if t.text == "0" && minDecs == decs-1 {
					minDecs++
				}
			}
		case placeholder(t):
			ints++
			if t.text == "0" {
				zeros++
			}
			lastInt = i
		case t.kind == 'c' && t.text == ",":
			// Grouping between placeholders, scaling after the last.
			more := false
			for _, u := range toks[i+1:] {
				if u.kind == 'c' && (u.text == "." || u.text == "e+" || u.text == "e-") {
					break
				}
				if placeholder(u) {
					more = true
					break
				}
			}
			if more {
				grouping = true
			} else {
				scale *= 1000
			}
		case t.kind == 'l':
			embeds = append(embeds, embed{t.text, ints})
		}
	}
	_ = lastInt
	if inExp {
		b.WriteString(`<number:scientific-number number:decimal-places="` + strconv.Itoa(decs) + `"`)
		if minDecs != decs {
			b.WriteString(` number:min-decimal-places="` + strconv.Itoa(minDecs) + `"`)
		}
		b.WriteString(` number:min-integer-digits="` + strconv.Itoa(zeros) + `"`)
		if ints > 1 && ints > zeros {
			b.WriteString(` number:exponent-interval="` + strconv.Itoa(ints) + `"`)
		}
		b.WriteString(` number:min-exponent-digits="` + strconv.Itoa(max(1, expDigits)) + `"`)
		if expMinus {
			b.WriteString(` number:forced-exponent-sign="false"`)
		}
		b.WriteString("/>")
		return
	}
	b.WriteString(`<number:number number:decimal-places="` + strconv.Itoa(decs) + `" number:min-decimal-places="` + strconv.Itoa(minDecs) + `"`)
	b.WriteString(` number:min-integer-digits="` + strconv.Itoa(zeros) + `"`)
	if grouping {
		b.WriteString(` number:grouping="true"`)
	}
	if scale > 1 {
		b.WriteString(` number:display-factor="` + strconv.FormatFloat(scale, 'f', -1, 64) + `"`)
	}
	if len(embeds) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteString(">")
	for _, e := range embeds {
		b.WriteString(`<number:embedded-text number:position="` + strconv.Itoa(ints-e.after) + `">` + xmlx.Escape(e.text) + `</number:embedded-text>`)
	}
	b.WriteString("</number:number>")
}

// dateBody writes the elements of a date or a time section.
func (d *dataStyles) dateBody(s nfSection) {
	b := &d.b
	elapsed := s.elapsed
	toks := s.toks
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.kind != 'c' {
			if t.kind == 'l' || t.kind == '$' {
				b.WriteString("<number:text>" + xmlx.Escape(t.text) + "</number:text>")
			}
			continue
		}
		// A run of the same letter.
		n := 1
		for i+n < len(toks) && toks[i+n].kind == 'c' && toks[i+n].text == t.text && len(t.text) == 1 {
			n++
		}
		long := n >= 2
		style := ""
		if long {
			style = ` number:style="long"`
		}
		switch c := t.text; {
		case c == "y":
			b.WriteString(`<number:year` + longStyle(n >= 3) + `/>`)
		case c == "b": // the year of the Buddhist era
			b.WriteString(`<number:year` + longStyle(n >= 3) + ` number:calendar="buddhist"/>`)
		case c == "m" && s.minutes(i):
			b.WriteString(`<number:minutes` + style + `/>`)
		case c == "m":
			textual := ""
			if n >= 3 {
				textual = ` number:textual="true"`
			}
			b.WriteString(`<number:month` + longStyle(n == 2 || n == 4) + textual + `/>`)
		case c == "d" && n >= 3:
			b.WriteString(`<number:day-of-week` + longStyle(n >= 4) + `/>`)
		case c == "d":
			b.WriteString(`<number:day` + style + `/>`)
		case c == "g":
			b.WriteString(`<number:era` + longStyle(n >= 3) + `/>`)
		case c == "h" || c == "hh":
			b.WriteString(`<number:hours` + longStyle(long || c == "hh") + `/>`)
		case len(c) > 1 && strings.Trim(c, "hms") == "":
			// An elapsed time, "[h]".
			el := map[byte]string{'h': "hours", 'm': "minutes", 's': "seconds"}[c[0]]
			b.WriteString(`<number:` + el + longStyle(len(c) >= 2) + `/>`)
		case c == "s":
			decs := 0
			if i+n+1 < len(toks) && toks[i+n].kind == 'c' && toks[i+n].text == "." {
				for k := i + n + 1; k < len(toks) && toks[k].kind == 'c' && toks[k].text == "0"; k++ {
					decs++
				}
			}
			b.WriteString(`<number:seconds` + style)
			if decs > 0 {
				b.WriteString(` number:decimal-places="` + strconv.Itoa(decs) + `"`)
			}
			b.WriteString(`/>`)
			if decs > 0 {
				n += 1 + decs
			}
		case c == "am/pm":
			b.WriteString(`<number:am-pm/>`)
		case c == "." || c == "," || c == "/":
			b.WriteString("<number:text>" + c + "</number:text>")
		case c == "0" || c == "#":
			// Digits in a date: none of OpenDocument.
		}
		i += n - 1
	}
	_ = elapsed
}

// longStyle returns the attribute of the long style of a part of a date, when
// on.
func longStyle(on bool) string {
	if on {
		return ` number:style="long"`
	}
	return ""
}
