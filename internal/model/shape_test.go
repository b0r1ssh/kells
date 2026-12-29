package model

import (
	"reflect"
	"testing"
)

// The text of a shape is centered and white where it sets nothing, that of a text box is as it
// is; and a paragraph read keeps what its file shows in place of these.
func TestShapeParagraphs(t *testing.T) {
	t.Parallel()

	paragraph := func() *Paragraph {
		return &Paragraph{Runs: []*Run{{Text: "a"}, {Text: "b", Format: RunFormat{Color: Some[Color](0xFF0000)}}}}
	}
	box, drawn := &Shape{Kind: TextBoxShape}, &Shape{Kind: DrawnShape}
	p := paragraph()
	if ShapeParagraph(box, p) != p {
		t.Error("the paragraph of a text box shows otherwise")
	}
	q := ShapeParagraph(drawn, p)
	if q.Format.Align != Some(AlignCenter) || q.Runs[0].Format.Color != Some[Color](0xFFFFFF) || q.Runs[1].Format.Color != Some[Color](0xFF0000) {
		t.Errorf("the paragraph of a shape shows as %+v", q)
	}
	if !reflect.DeepEqual(p, paragraph()) {
		t.Errorf("the paragraph itself becomes %+v", p)
	}

	for _, c := range []struct {
		name  string
		sh    *Shape
		align Align
		color Color
		want  ParagraphFormat
		run   Opt[Color]
	}{
		{"a text box", box, AlignLeft, 0, ParagraphFormat{}, Opt[Color]{}},
		{"a shape of dark text on the left", drawn, AlignLeft, 0x202020, ParagraphFormat{Align: Some(AlignLeft)}, Some[Color](0x202020)},
		{"a shape of white text in the middle", drawn, AlignCenter, 0xFFFFFF, ParagraphFormat{}, Opt[Color]{}},
	} {
		p := paragraph()
		SettleParagraph(c.sh, p, c.align, c.color)
		if p.Format != c.want || p.Runs[0].Format.Color != c.run || p.Runs[1].Format.Color != Some[Color](0xFF0000) {
			t.Errorf("%s: the paragraph becomes %+v", c.name, p)
		}
	}
}
