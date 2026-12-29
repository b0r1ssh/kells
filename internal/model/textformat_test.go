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
	plain := RunFormat{Italic: Some(true), Strike: Some(true), VertAlign: Some(Superscript), LetterSpacing: Some[int64](5)}
	want := RunFormat{Italic: Some(false), Strike: Some(false), VertAlign: Some(Baseline), LetterSpacing: Some[int64](0)}
	if got := (RunFormat{}).Unlike(plain); got != want {
		t.Errorf("against italic, struck through, raised and spaced: %+v", got)
	}
}
