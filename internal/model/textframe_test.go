package model

import "testing"

// TestSettleText checks that the insets and the anchor of a text read are
// left unset when they are those of its shape, and that a text of no anchor
// sits at the top.
func TestSettleText(t *testing.T) {
	t.Parallel()

	text := []*Paragraph{{Runs: []*Run{{Text: "x"}}}}
	for name, c := range map[string]struct {
		sh   Shape
		want TextFrame
	}{
		"shape of no anchor":    {Shape{Kind: DrawnShape, Paragraphs: text}, TextFrame{Anchor: Some(VAlignTop)}},
		"shape at the top":      {Shape{Kind: DrawnShape, Text: TextFrame{Anchor: Some(VAlignTop)}}, TextFrame{Anchor: Some(VAlignTop)}},
		"shape in the middle":   {Shape{Kind: DrawnShape, Paragraphs: text, Text: TextFrame{Anchor: Some(VAlignMiddle)}}, TextFrame{}},
		"shape without text":    {Shape{Kind: DrawnShape}, TextFrame{}},
		"text box of no anchor": {Shape{Paragraphs: text}, TextFrame{}},
		"text box at the top":   {Shape{Paragraphs: text, Text: TextFrame{Anchor: Some(VAlignTop)}}, TextFrame{}},
		"text box, middle":      {Shape{Paragraphs: text, Text: TextFrame{Anchor: Some(VAlignMiddle)}}, TextFrame{Anchor: Some(VAlignMiddle)}},
		"default insets":        {Shape{Text: TextFrame{Insets: Some(DefaultInsets)}}, TextFrame{}},
		"other insets":          {Shape{Text: TextFrame{Insets: Some(Insets{Left: 1})}}, TextFrame{Insets: Some(Insets{Left: 1})}},
	} {
		if SettleText(&c.sh); c.sh.Text != c.want {
			t.Errorf("%s: %+v, want %+v", name, c.sh.Text, c.want)
		}
	}
}
