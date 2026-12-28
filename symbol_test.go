package kells

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestSymbolFonts checks that the bullets of Word, characters of fonts of
// symbols, and the symbols of its text keep their fonts, read, written and
// converted to odt.
func TestSymbolFonts(t *testing.T) {
	t.Parallel()

	level := func(i int, text, fonts string) string {
		return fmt.Sprintf(`<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:rPr>%s</w:rPr></w:lvl>`, i, text, fonts)
	}
	numbering := `<w:abstractNum w:abstractNumId="0">` + level(0, "\uF0B7", `<w:rFonts w:ascii="Symbol" w:hAnsi="Symbol" w:hint="default"/>`) +
		level(1, "o", `<w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/><w:b/>`) + level(2, "–", `<w:rFonts w:hint="default"/>`) +
		`</w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`
	item := func(level int, runs string) string {
		return fmt.Sprintf(`<w:p><w:pPr><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="1"/></w:numPr></w:pPr>%s</w:p>`, level, runs)
	}
	src := minimalDocx(t, item(0, `<w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:b/></w:rPr><w:t xml:space="preserve">to </w:t><w:sym w:font="Wingdings" w:char="F0E0"/><w:t xml:space="preserve"> here</w:t></w:r>`)+
		item(1, `<w:r><w:sym w:char="2192"/><w:t>x</w:t></w:r>`)+item(2, `<w:r><w:t>y</w:t></w:r>`), "", numbering)

	for _, format := range []Format{Docx, Odt} {
		doc, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
		check(t, err)
		doc.format = format
		for trip := range 3 {
			ps := doc.Paragraphs()
			var got []string
			for _, p := range ps {
				lv := p.model.List.Levels[p.model.ListLevel]
				got = append(got, fmt.Sprintf("%+q in %q", lv.Text, lv.Font))
				for _, r := range p.model.Runs {
					got = append(got, fmt.Sprintf("%+q in %q, bold %v", r.Text, r.Format.Font, r.Format.Bold == model.Some(true)))
				}
			}
			want := []string{`"\uf0b7" in "Symbol"`, `"to " in "Arial", bold true`, `"\uf0e0" in "Wingdings", bold true`, `" here" in "Arial", bold true`,
				`"o" in "Courier New"`, `"\u2192x" in "", bold false`, `"\u2013" in ""`, `"y" in "", bold false`}
			if !slices.Equal(got, want) {
				t.Errorf("%v, trip %d:\n%q\nwant\n%q", format, trip, got, want)
			}
			doc = reread(t, doc)
		}
		if parts := written(t, doc); format == Odt {
			// LibreOffice draws no character of private use without the character set.
			wantIn(t, parts, "content.xml", `<style:text-properties fo:font-family="Symbol" style:font-charset="x-symbol"/>`, `<style:text-properties fo:font-family="'Courier New'"/>`)
		} else {
			wantIn(t, parts, "word/numbering.xml", `<w:rPr><w:rFonts w:ascii="Symbol" w:hAnsi="Symbol"/></w:rPr></w:lvl>`)
		}
		l, _, _ := doc.Paragraphs()[0].List()
		check(t, l.SetBullet(1, "•"))
		check(t, l.SetNumbering(2, NumberDecimal, "%2."))
		if f := l.model.Levels; f[0].Font != "" || f[1].Font != "" {
			t.Errorf("%v: a new bullet and a new number keep the fonts %q and %q", format, f[0].Font, f[1].Font)
		}
	}
}
