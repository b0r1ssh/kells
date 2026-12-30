package model

import "testing"

// TestHiddenFormat checks that the text a style hides hides, unless its own
// format shows it, and that Hidden goes through the formats as the others do.
func TestHiddenFormat(t *testing.T) {
	t.Parallel()

	on, off := Some(true), Some(false)
	d := &Document{Styles: []*Style{
		{Name: "Secret", Kind: ParagraphStyle, Run: RunFormat{Hidden: on}},
		{Name: "Based", Kind: ParagraphStyle, BasedOn: "Secret"},
		{Name: "Whisper", Kind: CharacterStyle, Run: RunFormat{Hidden: on}},
		{Name: "Loud", Kind: CharacterStyle, Run: RunFormat{Hidden: off}},
	}}
	index := d.IndexStyles()
	for _, tt := range []struct {
		paragraph, run string
		own            Opt[bool]
		want           bool
	}{
		{"", "", Opt[bool]{}, false}, {"", "", on, true}, {"Secret", "", Opt[bool]{}, true}, {"Based", "", Opt[bool]{}, true},
		{"Secret", "", off, false}, {"", "Whisper", Opt[bool]{}, true}, {"", "Whisper", off, false}, {"Secret", "Loud", Opt[bool]{}, false},
		{"Unknown", "Unknown", Opt[bool]{}, false},
	} {
		if got := index.Hides(&Paragraph{Style: tt.paragraph}, &Run{Style: tt.run, Format: RunFormat{Hidden: tt.own}}); got != tt.want {
			t.Errorf("text of the styles %q and %q, hidden %+v: %v", tt.paragraph, tt.run, tt.own, got)
		}
	}

	hidden, plain := RunFormat{Hidden: on}, RunFormat{}
	if f := hidden.Overlay(plain); f != hidden {
		t.Errorf("hidden under nothing: %+v", f)
	}
	if f := hidden.Overlay(RunFormat{Hidden: off}); f.Hidden != off {
		t.Errorf("hidden under shown: %+v", f)
	}
	if f := hidden.Minus(hidden); f != plain {
		t.Errorf("hidden less hidden: %+v", f)
	}
	if f := plain.Unlike(hidden); f.Hidden != off {
		t.Errorf("against hidden: %+v", f)
	}
}

func TestHideParagraph(t *testing.T) {
	t.Parallel()

	p := &Paragraph{Runs: []*Run{{Text: "text"}, {Shape: &Shape{}}}}
	if p.Hidden() {
		t.Error("a plain paragraph is hidden")
	}
	p.SetHidden(true)
	if !p.Hidden() || !p.Runs[0].Format.Hidden.Value || !p.Runs[1].Shape.Hidden || !p.HiddenMark.Value {
		t.Errorf("hidden: %+v", p)
	}
	p.Runs[1].Shape.Hidden = false
	if p.Hidden() {
		t.Error("a paragraph whose drawing shows is hidden")
	}
	p.SetHidden(false)
	if p.Hidden() || p.Runs[0].Format.Hidden != Some(false) || p.HiddenMark != Some(false) {
		t.Errorf("shown: %+v", p)
	}
	if p.Runs[0].Format.Hidden = Some(true); p.Hidden() {
		t.Error("a paragraph whose mark shows is hidden")
	}
	if !(&Paragraph{HiddenMark: Some(true)}).Hidden() {
		t.Error("an empty paragraph whose mark is hidden shows")
	}
}

// TestBreaksOfHiddenMarks checks that the mark of a paragraph split at its
// breaks ends what is after the last one.
func TestBreaksOfHiddenMarks(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		breaks []RunBreak
		want   []bool // whether the mark of each paragraph is hidden
	}{
		{"none", nil, []bool{true}},
		{"inside", []RunBreak{{1, PageBreak}}, []bool{false, true}},
		{"before", []RunBreak{{0, PageBreak}}, []bool{true}},
		{"after", []RunBreak{{2, PageBreak}}, []bool{false, false}},
	} {
		p := runs("a", "b")
		p.HiddenMark = Some(true)
		var b Breaker
		var blocks []Block
		b.Add(&blocks, p, tt.breaks)
		b.End(&blocks)
		got := make([]bool, len(blocks))
		for i, block := range blocks {
			got[i] = block.(*Paragraph).HiddenMark.Value
		}
		if len(got) != len(tt.want) || got[0] != tt.want[0] || got[len(got)-1] != tt.want[len(got)-1] {
			t.Errorf("a break %s: marks hidden %v, want %v", tt.name, got, tt.want)
		}
	}
}
