package ppt

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadTextStyles checks that the text of shapes that sets no alignment
// nor color reads with those the master style of its type gives its level:
// that of the text of shapes, in the environment, and those of titles,
// bodies and their variants, in the main master, in the colors of the
// slide; else left and in the color of text. Centered and white, which
// writers write when unset, stay unset.
func TestReadTextStyles(t *testing.T) {
	t.Parallel()

	const main = 0x80000000
	level := func(align uint16, color ...byte) []byte {
		b := append(le32(pfAlign), le16(align)...)
		if color == nil {
			return append(b, le32(0)...)
		}
		return append(append(b, le32(cfColor)...), color...)
	}
	style := func(typ uint16, levels ...[]byte) []byte {
		b := le16(uint16(len(levels)))
		for i, l := range levels {
			if typ >= txCenterBody {
				b = append(b, le16(uint16(i))...)
			}
			b = append(b, l...)
		}
		return rec(rtTxMasterStyleAtom, typ, b)
	}
	text := func(typ uint32, level uint16, s string) []byte {
		n := uint32(len(s) + 1)
		return shape(1, 0, anchor(0, 0, 100, 100), rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(typ)), rec(rtTextCharsAtom, 0, utf16le(s)), styles(n, level, le32(0), le32(0))))
	}
	drawn := func() []byte {
		return drawing(text(txOther, 0, "shape"), text(txOther, 1, "second"), text(txOther, 4, "last"), text(txTitle, 0, "title"), text(txCenterTitle, 0, "centered title"),
			text(txBody, 0, "body"), text(txHalfBody, 0, "half"), text(txHalfBody, 1, "half below"), text(txCenterBody, 0, "centered body"))
	}
	// The scheme: the background, text, shadows, titles, fills...
	scheme := rec(rtColorSchemeAtom, 1, le32(0xFFFFFF, 0x000080, 0x808080, 0x00FF00, 0, 0, 0, 0))
	read := func(env, master []byte) []string {
		t.Helper()
		doc := document(4320, 1, env, slideListOf(0, persistAtom(2, 256)), slideListOf(1, persistAtom(3, main)))
		p, _, err := readWith(compound(t, builtFile(doc, [][]byte{slide(main, fMasterScheme, drawn())}, [][]byte{master})), "")
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(p.Slides[0].Shapes))
		for _, sh := range p.Slides[0].Shapes {
			para, align, color := sh.Paragraphs[0], "-", "-"
			if a := para.Format.Align; a.Set {
				align = []string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right", model.AlignJustify: "justify"}[a.Value]
			}
			if c := para.Runs[0].Format.Color; c.Set {
				color = c.Value.Hex()
			}
			got = append(got, fmt.Sprintf("%s: %s %s", para.Text(), align, color))
		}
		return got
	}

	got := read(rec(rtEnvironment, 0, style(txOther, level(2), level(1, 0xFF, 0, 0, 0xFE), level(1, 0, 0, 0, 0))),
		rec(rtMainMaster, 0, scheme, style(txTitle, level(1, 0, 0, 0, 3)), style(txBody, level(3, 1, 2, 3, 0xFE)), style(txCenterTitle, level(2)), style(txHalfBody, level(0), level(1))))
	want := []string{"shape: right 800000", "second: - FF0000", "last: - -", "title: - 00FF00", "centered title: right 00FF00",
		"body: justify 010203", "half: left 010203", "half below: - 010203", "centered body: justify 010203"}
	if !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}

	// No style; then one cut short, whose first level is whole.
	for i, s := range want {
		name, _, _ := strings.Cut(s, ":")
		want[i] = name + ": left 800000"
	}
	if got := read(rec(rtEnvironment, 0), rec(rtMainMaster, 0, scheme)); !slices.Equal(got, want) {
		t.Errorf("without styles, read %q, want %q", got, want)
	}
	cut := style(txOther, level(2), level(1))
	want[0], want[1], want[2] = "shape: right 800000", "second: right 800000", "last: right 800000"
	if got := read(rec(rtEnvironment, 0, rec(rtTxMasterStyleAtom, txOther, cut[8:len(cut)-7])), rec(rtMainMaster, 0, scheme)); !slices.Equal(got, want) {
		t.Errorf("of a style cut short, read %q, want %q", got, want)
	}
}
