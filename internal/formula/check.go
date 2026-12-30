package formula

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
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

// IsError reports whether text, the result of a formula, is an error of Excel.
func IsError(text string) bool {
	switch text {
	case "#NULL!", "#DIV/0!", "#VALUE!", "#REF!", "#NAME?", "#NUM!", "#N/A", "#GETTING_DATA":
		return true
	}
	return false
}

// length returns the characters of f as Excel counts them.
func length(f string) int {
	n := 0
	for _, r := range f {
		n += utf16.RuneLen(r)
	}
	return n
}
