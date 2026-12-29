package ppt

import (
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// tags returns the ProgTags of what PowerPoint 2000 and later add, the records recs.
func tags(recs ...[]byte) []byte {
	return rec(rtProgTags, 0, rec(rtProgBinaryTag, 0, rec(rtCString, 0, utf16le("___PPT9")), rec(rtBinaryTagDataBlob, 0, recs...)))
}

// prop9 returns the item of a StyleTextProp9Atom, or without the last field that of a
// TxMasterStyle9Atom, of the mask and values pf.
func prop9(mask uint32, pf ...uint16) []byte {
	return append(append(le32(mask), le16(pf...)...), le32(0, 0)...)
}

// Each item of a StyleTextProp9Atom is of the runs that follow each other of the same count,
// from 0 to 15 and again.
func TestProp9Of(t *testing.T) {
	t.Parallel()

	runs := func(counts ...uint16) []cfRun {
		cfs := make([]cfRun, len(counts))
		for i, c := range counts {
			cfs[i] = cfRun{count: 1, mask: cfStyle, style: c << 10}
		}
		return cfs
	}
	items := func(n int) (b []byte) {
		for range n {
			b = append(b, prop9(pf9HasNumber, 1)...)
		}
		return b
	}
	const size, none = 14, -1 // of an item
	for _, tt := range []struct {
		name  string
		items []byte
		runs  []cfRun
		want  []int
	}{
		{"no text", items(1), nil, []int{0}},
		{"no items", nil, runs(0, 1), []int{none, none}},
		{"runs alike", items(3), runs(0, 0, 1, 1, 2), []int{0, 0, 1, 1, 2}},
		{"items of no run", items(5), runs(1, 1, 4), []int{1, 1, 4}},
		{"runs after the last item", items(2), runs(0, 1, 2), []int{0, 1, none}},
		{"more than sixteen", items(18), runs(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 0, 1), []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17}},
		{"the count of another text", items(20), runs(3, 0), []int{3, 16}},
		{"cut short", items(3)[:2*size+6], runs(0, 1, 2), []int{0, 1, none}},
		{"an unknown field", append(items(1), append(prop9(1), items(1)...)...), runs(0, 1, 2), []int{0, 1, none}},
	} {
		for i, at := range tt.want {
			if tt.want[i] = at * size; at == none {
				tt.want[i] = len(tt.items)
			}
		}
		if got := prop9Of(tt.items, tt.runs); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	// Runs whose style says no count are of the first one.
	if got := prop9Of(items(2), []cfRun{{style: 1 << 10}}); !slices.Equal(got, []int{0}) {
		t.Errorf("without a count: %v", got)
	}
}

// Bullets are those of the levels of the master or of paragraphs; numbers and pictures, those
// that the tags of the document, of the master or of the shape add.
func TestReadBullets(t *testing.T) {
	t.Parallel()

	red := []byte{0xC0, 0, 0, 0xFE}
	level := func(mask uint32, values []byte) []byte {
		return slices.Concat(le32(mask), values, le32(cfSize), le16(20)) // of 20 points
	}
	has := uint16(pfHasBullet)
	style := rec(rtTxMasterStyleAtom, txBody, le16(4),
		level(pfBulletFlags|pfBulletChar|pfBulletFont|pfBulletSize|pfBulletColor|pfLeftMargin|pfIndent, slices.Concat(le16(0xF, 0xA7, 1, 80), red, le16(216, 0))),
		level(pfBulletFlags|pfBulletChar, le16(has, '-')),
		level(pfBulletFlags, le16(0)),
		level(pfBulletFlags|pfBulletSize, le16(has|pfBulletHasSize, 0xFFF6))) // of 10 points
	style9 := rec(rtTxMasterStyle9Atom, txBody, le16(3), le32(0, 0), le32(pf9HasNumber|pf9Scheme), le16(1, 3, 4), le32(0), le32(pf9HasNumber), le16(0), le32(0))
	// The text of the slide: a paragraph for each level, and for each item added to them.
	text := "a\rb\rc\rd\re\rf\rg\rh"
	runs := func(pf ...[]byte) []byte {
		cf := make([][]byte, len(pf))
		for i := range cf {
			cf[i] = slices.Concat(le32(2, cfStyle), le16(uint16(i)<<10))
		}
		return rec(rtStyleTextPropAtom, 0, slices.Concat(pf...), slices.Concat(cf...))
	}
	paragraph := func(level uint16, bullet ...uint16) []byte {
		if bullet == nil {
			return slices.Concat(le32(2), le16(level), le32(0))
		}
		return slices.Concat(le32(2), le16(level), le32(pfHasBullet), le16(bullet...))
	}
	props := runs(paragraph(0), paragraph(1), paragraph(2), paragraph(3), paragraph(0), paragraph(0), paragraph(2, has), paragraph(0, 0))
	added := rec(rtStyleTextProp9Atom, 0, prop9(0), prop9(0), prop9(0), prop9(0), prop9(pf9HasNumber|pf9Scheme, 1, 4, 1),
		prop9(pf9Blip, 1), prop9(pf9HasNumber|pf9Scheme|pf9PP10Ext, 1, 40, 0xFFFF, 0, 0), prop9(pf9HasNumber, 1))
	pic := rec(rtBlipEntityAtom, 0, []byte{6, 0}, pngBlip(pngOf(t, 2, 2)))
	outline := func(slideID, typ uint32) []byte { return rec(rtOutlineTextPropsHeader, 0, le32(slideID, typ)) }
	doc := document(4320, 1, rec(rtEnvironment, 0, rec(rtFontCollection, 0, fontAtom("Arial"), fontAtom("Wingdings"))),
		slideListOf(0, persistAtom(2, 256), rec(rtTextHeaderAtom, 0, le32(txTitle)), rec(rtTextCharsAtom, 0, utf16le("title")), rec(rtTextHeaderAtom, 0, le32(txBody)), rec(rtTextCharsAtom, 0, utf16le(text)), props),
		slideListOf(1, persistAtom(3, main)),
		rec(rtDocInfoList, 0, tags(rec(rtBlipCollection9, 0, rec(rtBlipEntityAtom, 0, []byte{6, 0}), pic, rec(rtCString, 0)),
			rec(rtOutlineTextProps9, 0, outline(257, txBody), added, outline(256, txBody), added, rec(rtCString, 0)))))
	ref := func(i uint32, pt byte) []byte {
		return shape(sptTextBox, 0, anchor(0, 0, 576, 144), rec(0xF00D, 0, rec(rtOutlineTextRefAtom, 0, le32(i))), placeholder(pt))
	}
	boxed := func(tagged ...[]byte) []byte {
		return shape(sptTextBox, 0, anchor(0, 0, 576, 144), rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(txOther)), rec(rtTextCharsAtom, 0, utf16le("box")), styles(4, 0, slices.Concat(le32(pfHasBullet), le16(has)), le32(0))), rec(0xF011, 0, tagged...))
	}
	p, _, err := readWith(compound(t, builtFile(doc, [][]byte{
		slide(main, 0, drawing(ref(0, ptTitle), ref(1, ptBody), boxed(tags(rec(rtStyleTextProp9Atom, 0, prop9(pf9HasNumber|pf9Scheme, 1, 0, 3)))), boxed())),
	}, [][]byte{rec(rtMainMaster, 0, style, tags(style9), drawing())})), "")
	if err != nil {
		t.Fatal(err)
	}
	section := model.SymbolChar("§")
	want := []model.ListLevel{
		{Style: model.NumBullet, Text: section, Font: "Wingdings", Color: model.Some[model.Color](0xC00000), Size: 80},
		{Style: model.NumDecimal, Text: "%2.", Start: 4},
		{Style: model.NoLabel},
		{Style: model.NumBullet, Text: "-", Size: 50}, // that of the second level
	}
	m := p.Masters[0]
	for i, w := range want {
		if l := m.Content[i].Label; l.Set != (w.Style != model.NoLabel) || l.Set && l.Value != w {
			t.Errorf("level %d of the master has %+v, want %+v", i+1, l, w)
		}
	}
	if f := m.Content[0].Paragraph; f.IndentLeft != model.Some[int64](342900) || f.FirstLine != model.Some[int64](-342900) {
		t.Errorf("the first level is of the indents %+v", f)
	}
	s := p.Slides[0]
	for i, w := range []*model.ListLevel{nil, nil, nil, nil,
		{Style: model.NumLowerRoman, Text: "(%1)", Start: 1, Color: want[0].Color, Size: 80},
		{Style: model.NumBullet, Text: "•", Font: "Wingdings", Color: want[0].Color, Size: 80},
		{Style: model.NumDecimal, Text: "%3.", Start: 1},
		{Style: model.NoLabel},
	} {
		q := s.Shapes[1].Paragraphs[i]
		if q.Label != nil && q.Label.Picture != nil {
			if i != 5 || q.Label.Picture.PixelWidth != 2 {
				t.Errorf("paragraph %q has the picture %+v", q.Text(), q.Label.Picture)
			}
			label := *q.Label
			label.Picture, q.Label = nil, &label
		} else if i == 5 {
			t.Errorf("paragraph %q has no picture: %+v", q.Text(), q.Label)
		}
		if (q.Label == nil) != (w == nil) || w != nil && *q.Label != *w {
			t.Errorf("paragraph %q has %+v, want %+v", q.Text(), q.Label, w)
		}
	}
	for i, w := range []model.ListLevel{{Style: model.NumLowerLetter, Text: "%1.", Start: 3}, {Style: model.NumBullet, Text: "•"}} {
		if l := s.Shapes[2+i].Paragraphs[0].Label; l == nil || *l != w {
			t.Errorf("text box %d has %+v, want %+v", i+1, l, w)
		}
	}
}
