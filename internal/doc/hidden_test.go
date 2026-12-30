package doc

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadHidden checks the text, the marks of paragraphs, the breaks and the
// drawings that a format hides, or the style of the paragraph.
func TestReadHidden(t *testing.T) {
	t.Parallel()

	// A letter is a character of a format: h hidden, s shown, "." none. The
	// style of the second paragraph hides its text.
	const (
		picture = "\x13INCLUDEPICTURE \"a.png\" \\d\x14\x01\x15"
		chars   = "ab\rcd\re\x0cf\rg" + picture + "\r"
	)
	formats := ".hh" + ".s." + ".h.." + "." + strings.Repeat("h", len(picture)+1)
	picf := make([]byte, 68, 72)
	picf = append(picf, "\x05a.png"...)
	le.PutUint32(picf, uint32(len(picf)))
	le.PutUint16(picf[4:], 68)
	le.PutUint16(picf[6:], mmLinked)
	le.PutUint16(picf[28:], 1000)
	le.PutUint16(picf[30:], 500)

	rd := &reader{d: &model.Document{Styles: []*model.Style{{Name: "Secret", Kind: model.ParagraphStyle, Run: model.RunFormat{Hidden: model.Some(true)}}}},
		text: textOf(chars), data: picf}
	rd.styles = []style{{ok: true, kind: model.ParagraphStyle}, {ok: true, name: "Secret", kind: model.ParagraphStyle, chain: model.RunFormat{Hidden: model.Some(true)}}}
	rd.index = rd.d.IndexStyles()
	rd.text.pieces = []piece{{cpEnd: len(chars), compressed: true}}
	rd.papx = []fkpRange{{0, 3, []byte{0, 0}}, {3, 6, []byte{1, 0}}, {6, len(chars), []byte{0, 0}}}
	for cp, f := range formats {
		sprms := map[rune][]byte{'h': sprm(sprmCFVanish, 1), 's': sprm(sprmCFVanish, 0)}[f]
		if chars[cp] == '\x01' {
			sprms = grpprl(sprms, sprm(sprmCFSpec, 1), sprm(sprmCPicLocation, 0, 0, 0, 0))
		}
		rd.chpx = append(rd.chpx, fkpRange{cp, cp + 1, sprms})
	}

	got := ""
	for _, p := range blockParagraphs((&story{rd: rd}).blocks(0, len(chars))...) {
		if p.Format.BreakBefore.Value != model.NoBreak {
			got += "page: "
		}
		for _, r := range p.Runs {
			text, hidden := r.Text, r.Format.Hidden.Value
			if r.Shape != nil {
				text, hidden = "picture", r.Shape.Hidden
			}
			if hidden {
				text = "[" + text + "]"
			}
			got += text
		}
		if p.HiddenMark.Value {
			got += "|"
		}
		got += " "
	}
	if want := "a[b]| cd ef g[picture]| "; got != want {
		t.Errorf("read as %q, want %q", got, want)
	}
}
