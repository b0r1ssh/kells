package ods

import (
	"encoding/xml"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/lcid"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// node is an element of a data style, read whole: data styles are small.
type node struct {
	name xml.Name
	attr []xml.Attr
	text string // the character data right inside it
	kids []*node
}

// maxNodeDepth is the depth of the elements of data styles the reader
// keeps: a style, its parts, the text embedded in a number.
const maxNodeDepth = 3

// readNode reads se, at depth, and what it holds.
func readNode(x *xmlx.Reader, se xml.StartElement, depth int) (*node, error) {
	n := &node{name: se.Name, attr: se.Attr}
	var b strings.Builder
	err := x.Mixed(func(se xml.StartElement) error {
		if depth >= maxNodeDepth {
			return nil
		}
		kid, err := readNode(x, se, depth+1)
		n.kids = append(n.kids, kid)
		return err
	}, func(s string) {
		if b.Len() < 1<<10 {
			b.WriteString(s)
		}
	})
	n.text = b.String()
	return n, err
}

// get returns the value of the attribute of n of namespace space and name
// local, and whether n has it.
func (n *node) get(space, local string) (string, bool) {
	for _, a := range n.attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

func (n *node) value(space, local string) string {
	v, _ := n.get(space, local)
	return strings.TrimSpace(v)
}

func (n *node) is(space, local string) bool { return n.name == xml.Name{Space: space, Local: local} }

// child returns the first child of n of namespace space and name local.
func (n *node) child(space, local string) *node {
	for _, k := range n.kids {
		if k.is(space, local) {
			return k
		}
	}
	return nil
}

// numberCode returns the number format of Excel that the data style called
// name stands for ([ODF] 1.3 Part 3, 16.29), among the data styles of a
// file by their names: "#,##0.00", "dd/mm/yyyy", "0.0%;[Red]-0.0%". ""
// for an unknown style, for the general format, and for the format of
// booleans, which their cells show alike.
func numberCode(styles map[string]*node, name string) string {
	code := codeOf(styles, name, 0)
	if strings.EqualFold(code, "General") {
		return ""
	}
	return code
}

// codeOf returns the format of the data style called name, its conditions
// included; depth stops styles that map to each other.
func codeOf(styles map[string]*node, name string, depth int) string {
	el := styles[name]
	if el == nil || depth > 4 {
		return ""
	}
	own := section(el)
	type mapped struct{ cond, code string }
	var maps []mapped
	for _, m := range el.kids {
		if !m.is(odf.NSStyle, "map") {
			continue
		}
		cond := strings.TrimSpace(strings.TrimPrefix(m.value(odf.NSStyle, "condition"), "value()"))
		apply := m.value(odf.NSStyle, "apply-style-name")
		code := codeOf(styles, apply, depth+1)
		if sub := styles[apply]; sub != nil && blankStyle(sub) {
			code = "" // a section that shows nothing
		} else if code == "" {
			continue
		}
		if cond == "" {
			continue
		}
		// A style mapped to has one section: its own.
		if i := strings.IndexByte(code, ';'); i >= 0 && !strings.Contains(code, `"`) {
			code = code[:i]
		}
		maps = append(maps, mapped{strings.ReplaceAll(cond, " ", ""), code})
	}
	if len(maps) == 0 {
		return own
	}
	if !hasParts(el) {
		own = ""
	}
	conds := make([]string, len(maps))
	for i, m := range maps {
		conds[i] = m.cond
	}
	// The conditions of the sections of Excel are implied: the positive
	// numbers, the negative ones, zero, then text.
	secs := make([]string, 0, len(maps)+1)
	switch strings.Join(conds, " ") {
	case ">=0", ">0 <0", ">0 <0 =0":
		for _, m := range maps {
			secs = append(secs, m.code)
		}
	default:
		for _, m := range maps {
			secs = append(secs, "["+m.cond+"]"+m.code)
		}
	}
	return strings.Join(append(secs, own), ";")
}

// blankStyle reports whether a data style shows nothing: it has no part
// and maps to no other.
func blankStyle(el *node) bool { return !hasParts(el) && el.child(odf.NSStyle, "map") == nil }

// hasParts reports whether a data style shows anything of its own.
func hasParts(el *node) bool {
	for _, c := range el.kids {
		if c.name.Space == nsNumber {
			return true
		}
	}
	return false
}

// section returns the format of one data style, without its conditions.
func section(el *node) string {
	if el.name.Local == "date-style" && el.value(nsNumber, "format-source") == "language" {
		// A date of the language of the reader: the long one when the month is
		// a name, or else the short one, with the time when it has hours.
		m := el.child(nsNumber, "month")
		switch {
		case m == nil:
		case m.value(nsNumber, "textual") == "true":
			return "[$-F800]dddd, mmmm dd, yyyy"
		case el.child(nsNumber, "hours") != nil:
			return numfmt.ShortDateTime
		default:
			return numfmt.ShortDate
		}
	}
	var b strings.Builder
	if tp := el.child(odf.NSStyle, "text-properties"); tp != nil {
		if c := colorName(tp.value(odf.NSFO, "color")); c != "" {
			b.WriteString("[" + c + "]")
		}
	}
	switch el.name.Local {
	case "number-style", "percentage-style", "text-style", "boolean-style":
	default:
		if loc := locale(el, false); loc != "" {
			b.WriteString("[$-" + loc + "]")
		}
	}
	elapsed := el.value(nsNumber, "truncate-on-overflow") == "false"
	// elapse puts the first unit of a time that runs past its bounds in
	// brackets: [h]:mm.
	elapse := func(s string) string {
		if elapsed {
			elapsed = false
			return "[" + s + "]"
		}
		return s
	}
	for _, c := range el.kids {
		if c.name.Space != nsNumber {
			continue
		}
		long := c.value(nsNumber, "style") == "long"
		switch c.name.Local {
		case "number":
			b.WriteString(numberPart(c))
		case "scientific-number":
			b.WriteString(scientific(c))
		case "fraction":
			b.WriteString(fraction(c))
		case "currency-symbol":
			sym := strings.TrimSpace(c.text)
			if loc := locale(c, true); loc != "" {
				b.WriteString("[$" + sym + "-" + loc + "]")
			} else if sym != "" {
				b.WriteString("[$" + sym + "]")
			}
		case "text":
			b.WriteString(textPart(el, c))
		case "text-content":
			b.WriteString("@")
		case "fill-character":
			if r, _ := utf8.DecodeRuneInString(c.text); c.text != "" {
				b.WriteString("*" + string(r))
			}
		case "boolean":
			return "General"
		case "day":
			b.WriteString(pick(long, "dd", "d"))
		case "month":
			if c.value(nsNumber, "textual") == "true" {
				b.WriteString(pick(long, "mmmm", "mmm"))
			} else {
				b.WriteString(pick(long, "mm", "m"))
			}
		case "year":
			if c.value(nsNumber, "calendar") == "buddhist" {
				b.WriteString(pick(long, "bbbb", "bb"))
			} else {
				b.WriteString(pick(long, "yyyy", "yy"))
			}
		case "day-of-week":
			b.WriteString(pick(long, "dddd", "ddd"))
		case "era":
			b.WriteString(pick(long, "gggg", "g"))
		case "hours":
			b.WriteString(elapse(pick(long, "hh", "h")))
		case "minutes":
			b.WriteString(elapse(pick(long, "mm", "m")))
		case "seconds":
			s := elapse(pick(long, "ss", "s"))
			if n := integer(c.value(nsNumber, "decimal-places"), 0); n > 0 {
				s += "." + strings.Repeat("0", min(n, 9))
			}
			b.WriteString(s)
		case "am-pm":
			b.WriteString("AM/PM")
		}
	}
	code := b.String()
	switch {
	case code == "":
		return "General"
	case el.name.Local == "percentage-style" && !strings.Contains(code, "%"):
		code += "%"
	}
	return code
}

// textPart returns a number:text c of the data style el as a literal:
// a blank as wide as a character in it, the percent sign of a percentage
// as the sign.
func textPart(el, c *node) string {
	t := c.text
	number := el.name.Local == "number-style" || el.name.Local == "currency-style" || el.name.Local == "percentage-style"
	if w, _ := c.get(nsLoext, "blank-width-char"); w != "" { // a blank as wide as a space included
		// A blank as wide as a character, at the place in the text that
		// follows the character, 0 for none: ")1" in "- " is "-_)".
		r, size := utf8.DecodeRuneInString(w)
		at, err := strconv.Atoi(w[size:])
		if w[size:] == "" {
			at, err = 0, nil
		}
		if u := []rune(t); err == nil && at >= 0 && at < len(u) {
			return literal(string(u[:at]), number) + "_" + string(r) + literal(string(u[at+1:]), number)
		}
	}
	if el.name.Local != "percentage-style" {
		return literal(t, number)
	}
	parts := strings.Split(t, "%")
	for i, p := range parts {
		parts[i] = literal(p, number)
	}
	return strings.Join(parts, "%")
}

func pick(long bool, a, b string) string {
	if long {
		return a
	}
	return b
}

// integer returns the integer of v, def when it is none.
func integer(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// numberPart returns the digits of a number:number.
func numberPart(c *node) string {
	_, hasDecimals := c.get(nsNumber, "decimal-places")
	grouping := c.value(nsNumber, "grouping") == "true"
	if !hasDecimals && c.child(nsNumber, "embedded-text") == nil &&
		integer(c.value(nsNumber, "min-integer-digits"), 1) <= 1 && c.value(nsNumber, "display-factor") == "" {
		// Decimals as many as the number needs: the general format, with
		// the thousands grouped or not.
		if grouping {
			return "#,##0.##########"
		}
		return "General"
	}
	ints := clamp(integer(c.value(nsNumber, "min-integer-digits"), 0), 0, 30)
	decs := clamp(integer(c.value(nsNumber, "decimal-places"), 0), 0, 30)
	minDecs := decs
	if v, ok := c.get(nsNumber, "min-decimal-places"); ok {
		minDecs = integer(v, decs)
	} else if v, ok := c.get(nsLoext, "min-decimal-places"); ok {
		minDecs = integer(v, decs)
	}
	minDecs = min(clamp(minDecs, 0, 30), decs)
	digits := strings.Repeat("0", ints)
	if digits == "" {
		digits = "#"
	}
	if grouping {
		digits = strings.Repeat("#", max(0, 4-len(digits))) + digits
		digits = digits[:len(digits)-3] + "," + digits[len(digits)-3:]
	}
	// Text embedded among the digits, at a number of digits from the
	// decimal point.
	placeholder := func(c byte) bool { return c == '0' || c == '#' || c == '?' }
	for _, et := range c.kids {
		if !et.is(nsNumber, "embedded-text") {
			continue
		}
		pos := clamp(integer(et.value(nsNumber, "position"), 0), -1, 30)
		lit := literal(et.text, true)
		if pos < 0 || lit == "" {
			continue
		}
		if pos == 0 {
			digits += lit // right before the decimal point
			continue
		}
		n := 0
		for i := 0; i < len(digits); i++ {
			if placeholder(digits[i]) {
				n++
			}
		}
		for ; n < pos; n++ {
			digits = "#" + digits
		}
		at := len(digits)
		for k := 0; at > 0 && k < pos; {
			at--
			if placeholder(digits[at]) {
				k++
			}
		}
		digits = digits[:at] + lit + digits[at:]
	}
	if decs > 0 {
		digits += "." + strings.Repeat("0", minDecs) + strings.Repeat("#", decs-minDecs)
	}
	if f, err := strconv.ParseFloat(c.value(nsNumber, "display-factor"), 64); err == nil {
		for f >= 1000 && len(digits) < 64 {
			digits += ","
			f /= 1000
		}
	}
	return digits
}

// scientific returns the digits of a number:scientific-number.
func scientific(c *node) string {
	ints := clamp(integer(c.value(nsNumber, "min-integer-digits"), 1), 0, 30)
	decs := clamp(integer(c.value(nsNumber, "decimal-places"), 0), 0, 30)
	minDecs := decs
	if v, ok := c.get(nsNumber, "min-decimal-places"); ok {
		minDecs = min(clamp(integer(v, decs), 0, 30), decs)
	}
	exp := clamp(integer(c.value(nsNumber, "min-exponent-digits"), 2), 1, 10)
	digits := strings.Repeat("0", ints)
	if iv := clamp(integer(c.value(nsNumber, "exponent-interval"), 1), 1, 30); iv > len(digits) {
		digits = strings.Repeat("#", iv-len(digits)) + digits
	}
	if digits == "" {
		digits = "#"
	}
	if decs > 0 {
		digits += "." + strings.Repeat("0", minDecs) + strings.Repeat("#", decs-minDecs)
	}
	sign := "+"
	if c.value(nsNumber, "forced-exponent-sign") == "false" {
		sign = "-"
	}
	return digits + "E" + sign + strings.Repeat("0", exp)
}

// fraction returns the digits of a number:fraction.
func fraction(c *node) string {
	var b strings.Builder
	if v, ok := c.get(nsNumber, "min-integer-digits"); ok {
		if n := clamp(integer(v, 0), 0, 30); n == 0 {
			b.WriteString("# ")
		} else {
			b.WriteString(strings.Repeat("0", n) + " ")
		}
	}
	num := clamp(integer(c.value(nsNumber, "min-numerator-digits"), 1), 1, 10)
	b.WriteString(strings.Repeat("?", num) + "/")
	if n := integer(c.value(nsNumber, "denominator-value"), 0); n > 0 {
		b.WriteString(strconv.Itoa(n))
		return b.String()
	}
	// "?" pads the digits the denominator shows at least; its greatest
	// value gives the most.
	pad := clamp(integer(c.value(nsNumber, "min-denominator-digits"), 1), 1, 10)
	den := pad
	if v := integer(c.value(nsNumber, "max-denominator-value"), 0); v > 0 {
		den = clamp(len(strconv.Itoa(v)), pad, 10)
	}
	b.WriteString(strings.Repeat("#", den-pad) + strings.Repeat("?", pad))
	return b.String()
}

// literal returns text as a literal of a number format: as it is when its
// characters need no quotes, in quotes otherwise; a slash among the digits
// of a number, which would make a fraction, in quotes.
func literal(s string, number bool) string {
	if s == "" {
		return ""
	}
	plain := true
	for _, r := range s {
		if !strings.ContainsRune(" $-+():!^&'~{}<>=,", r) && (r != '/' || number) {
			plain = false
			break
		}
	}
	switch {
	case plain:
		return s
	case s == `"`:
		return `\"`
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// locale returns the LCID, in hexadecimal, of the language and country of
// a data style or, when currency, of a currency symbol; "" for none, and
// for the English of the United States of a data style, the default.
func locale(el *node, currency bool) string {
	lang := el.value(nsNumber, "language")
	if lang == "" {
		return ""
	}
	tag := lang
	if c := el.value(nsNumber, "country"); c != "" {
		tag += "-" + c
	}
	if tag == "en-US" && !currency {
		return ""
	}
	id := lcid.ID(tag)
	if id == 0 {
		return ""
	}
	return strings.ToUpper(strconv.FormatUint(uint64(id), 16))
}

// numberColors are the colors number formats name.
var numberColors = map[uint32]string{
	0x000000: "Black", 0xFF0000: "Red", 0x00FF00: "Green", 0x0000FF: "Blue",
	0xFFFF00: "Yellow", 0xFF00FF: "Magenta", 0x00FFFF: "Cyan", 0xFFFFFF: "White",
}

// colorName returns the name of a color in number formats, "" for a color
// that has none.
func colorName(v string) string {
	c, ok := odf.ParseColor(v)
	if !ok {
		return ""
	}
	return numberColors[uint32(c)]
}
