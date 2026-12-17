package odf

import "github.com/b0r1ssh/kells/internal/xmlx"

// WriteText writes text as the content of a text:p, a text:h or a
// text:span: tabs as text:tab, line breaks ("\n") as text:line-break, and
// the spaces that ODF would drop as text:s. ODF drops the spaces at the
// start of a paragraph and those that follow another: afterSpace tells
// whether text starts there, and WriteText returns whether what follows
// text would.
func WriteText(x *xmlx.Writer, text string, afterSpace bool) bool {
	for i := 0; i < len(text); {
		switch text[i] {
		case ' ':
			j := i
			for j < len(text) && text[j] == ' ' {
				j++
			}
			n := j - i
			// A single space between two words is kept as it is; any
			// other space is written as text:s, which ODF keeps
			// wherever it stands.
			if n == 1 && !afterSpace && j < len(text) && text[j] != '\t' && text[j] != '\n' {
				x.Text(" ")
			} else {
				x.Start("text:s")
				if n > 1 {
					x.AttrInt("text:c", int64(n))
				}
				x.End()
			}
			afterSpace = true
			i = j
		case '\t':
			x.Start("text:tab")
			x.End()
			afterSpace = true
			i++
		case '\n':
			x.Start("text:line-break")
			x.End()
			afterSpace = true
			i++
		default:
			j := i + 1
			for j < len(text) && text[j] != ' ' && text[j] != '\t' && text[j] != '\n' {
				j++
			}
			x.Text(text[i:j])
			afterSpace = false
			i = j
		}
	}
	return afterSpace
}
