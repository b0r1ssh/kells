package model

import "testing"

func TestUnlike(t *testing.T) {
	t.Parallel()

	def := RunFormat{Font: "Arial", Size: Some(int64(10 * Point)), Bold: Some(true), Underline: Some(UnderlineSingle), Color: Some(Color(0xFF0000))}
	for _, tt := range []struct {
		name string
		f    RunFormat
		want RunFormat
	}{
		{"the default", def, RunFormat{}},
		{"its own", RunFormat{Font: "Calibri", Size: Some(int64(12 * Point)), Italic: Some(true), Strike: Some(true)},
			RunFormat{Font: "Calibri", Size: Some(int64(12 * Point)), Bold: Some(false), Italic: Some(true), Strike: Some(true),
				Underline: Some(UnderlineNone), Color: Some(Color(0))}},
		{"stated alike", RunFormat{Font: "Arial", Bold: Some(true), Color: Some(Color(0xFF0000))},
			RunFormat{Underline: Some(UnderlineNone)}},
	} {
		if got := tt.f.Unlike(def); got != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
	plain := RunFormat{Italic: Some(true), Strike: Some(true)}
	if got := (RunFormat{}).Unlike(plain); got != (RunFormat{Italic: Some(false), Strike: Some(false)}) {
		t.Errorf("against italic and struck through: %+v", got)
	}
}

// TestStyleFormats checks that the formats of a style are its own over those
// of the styles it is based on, whose loops end.
func TestStyleFormats(t *testing.T) {
	t.Parallel()

	styles := []*Style{
		{Name: "Base", Kind: ParagraphStyle, Paragraph: ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some[int64](Point)}, Run: RunFormat{Font: "Georgia", Bold: Some(true)}},
		{Name: "Text", Kind: ParagraphStyle, BasedOn: "Base", Paragraph: ParagraphFormat{SpaceAfter: Some[int64](2 * Point)}, Run: RunFormat{Bold: Some(false)}},
		{Name: "Text", Kind: CharacterStyle, Run: RunFormat{Italic: Some(true)}},
		{Name: "Loop", Kind: ParagraphStyle, BasedOn: "Loop", Run: RunFormat{Italic: Some(true)}},
	}
	index := StyleIndex{}
	for _, s := range styles {
		index[StyleKey{s.Kind, s.Name}] = s
	}
	for _, tt := range []struct {
		kind      StyleKind
		name      string
		paragraph ParagraphFormat
		run       RunFormat
	}{
		{ParagraphStyle, "Text", ParagraphFormat{Align: Some(AlignCenter), SpaceAfter: Some[int64](2 * Point)}, RunFormat{Font: "Georgia", Bold: Some(false)}},
		{CharacterStyle, "Text", ParagraphFormat{}, RunFormat{Italic: Some(true)}},
		{ParagraphStyle, "Loop", ParagraphFormat{}, RunFormat{Italic: Some(true)}},
		{ParagraphStyle, "None", ParagraphFormat{}, RunFormat{}},
	} {
		if p, r := index.Formats(tt.kind, tt.name); p != tt.paragraph || r != tt.run {
			t.Errorf("%s: %+v, %+v, want %+v, %+v", tt.name, p, r, tt.paragraph, tt.run)
		}
	}
}
