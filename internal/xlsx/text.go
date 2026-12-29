package xlsx

import (
	"fmt"
	"strconv"
	"strings"
)

// unescape returns the text that a string of SpreadsheetML holds as s: it has
// the characters XML cannot hold, or changes, as _x000D_ ([ECMA-376] Part 1,
// 22.9.2.19).
func unescape(s string) string {
	if !strings.Contains(s, "_x") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if r, ok := escaped(s[i:]); ok {
			b.WriteRune(r)
			i += len("_x000D_")
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// escaped returns the character that s starts with as _x000D_, and whether it
// starts with one.
func escaped(s string) (rune, bool) {
	if len(s) < len("_x000D_") || s[:2] != "_x" || s[6] != '_' {
		return 0, false
	}
	n, err := strconv.ParseUint(s[2:6], 16, 16)
	return rune(n), err == nil
}

// escape returns s as a string of SpreadsheetML holds it, "_" itself written so
// before what would read as a character: see unescape. The lines of a text
// break as they are, those of a name, a value of an attribute, as _x000a_.
func escape(s string, name bool) string {
	code := "_x%04X_"
	if name {
		code = "_x%04x_" // as Excel
	}
	coded := func(c byte) bool { return c < 0x20 && (name || c != '\n' && c != '\t') }
	var b strings.Builder
	last := 0
	for i := range len(s) {
		switch c := s[i]; {
		case c == '_':
			end := i + len("_x000D") // of what the "_" after it, or that of a code, ends
			if end >= len(s) || s[end] != '_' && !coded(s[end]) {
				continue
			}
			if _, ok := escaped(s[i:end] + "_"); !ok {
				continue
			}
		case !coded(c):
			continue
		}
		b.WriteString(s[last:i])
		fmt.Fprintf(&b, code, s[i])
		last = i + 1
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}
