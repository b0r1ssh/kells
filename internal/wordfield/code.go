package wordfield

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Kind returns the field of kells of code, the instruction of a field of
// Word, as " PAGE \* MERGEFORMAT ", NoField for the others, whose results
// are read as text.
func Kind(code string) model.Field {
	switch name, _ := split(code); name {
	case "PAGE":
		return model.PageNumber
	case "NUMPAGES":
		return model.PageCount
	}
	return model.NoField
}

// Link returns the target of code, the instruction of a HYPERLINK field:
// its URL, after which "#" and the bookmark of its \l switch; "" for the
// other fields.
func Link(code string) string {
	name, args := split(code)
	if name != "HYPERLINK" {
		return ""
	}
	var url, anchor string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case strings.EqualFold(a, `\l`) && i+1 < len(args):
			anchor = args[i+1]
			i++
		case strings.HasPrefix(a, `\`):
			if (strings.EqualFold(a, `\o`) || strings.EqualFold(a, `\t`)) && i+1 < len(args) {
				i++ // a switch of an argument
			}
		case url == "":
			url = a
		}
	}
	if anchor != "" {
		return url + "#" + anchor
	}
	return url
}

// Picture returns the picture that code, the instruction of an
// INCLUDEPICTURE field, links to, "" for the other fields.
func Picture(code string) string {
	name, args := split(code)
	if name != "INCLUDEPICTURE" {
		return ""
	}
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case strings.EqualFold(a, `\c`) && i+1 < len(args):
			i++ // a converter
		case !strings.HasPrefix(a, `\`):
			return a
		}
	}
	return ""
}

// split returns the name of the field of the instruction s, in capitals,
// "" for none, and its arguments: its words, those in quotes one each,
// where a backslash writes a quote or a backslash.
func split(s string) (name string, args []string) {
	var cur strings.Builder
	quoted, in := false, false
	push := func() {
		args = append(args, cur.String())
		cur.Reset()
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quoted && r == '\\' && i+1 < len(rs) && (rs[i+1] == '\\' || rs[i+1] == '"'):
			i++
			cur.WriteRune(rs[i])
		case r == '"':
			if in {
				push()
			}
			quoted, in = !quoted, !quoted
		case !quoted && (r == ' ' || r == '\t' || r == '\u00a0'):
			if in {
				push()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if in {
		push()
	}
	if len(args) == 0 {
		return "", nil
	}
	return strings.ToUpper(args[0]), args[1:]
}
