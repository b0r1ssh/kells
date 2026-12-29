package model

import "testing"

// What the text of the cells of a workbook sets is what differs from a workbook
// that sets nothing: the font of the body of the theme, of 11 points, in its
// first color of text.
func TestCellText(t *testing.T) {
	t.Parallel()

	dark := DefaultTheme
	dark.Colors[Background1], dark.Colors[Text1] = 0x000000, 0xFFFFFF
	plain := RunFormat{Font: BodyFont.Name(), Size: Some[int64](DefaultCellSize)}
	white, black := plain, plain
	white.Color, black.Color = Some(dark.At(Text1)), Some[Color](0)
	other := RunFormat{
		Font: "Arial", Size: Some[int64](9 * Point), Bold: Some(true), Italic: Some(true), Strike: Some(true),
		Underline: Some(UnderlineSingle), Color: Some(DefaultTheme.At(Accent1)),
	}
	for _, test := range []struct {
		name             string
		theme            *Theme
		set, font, shown RunFormat // the font given to the cells, that kept, and what a cell shows
	}{
		{"none", nil, RunFormat{}, RunFormat{}, plain},
		{"the default", nil, RunFormat{Font: "+mn-lt", Size: Some[int64](DefaultCellSize), Bold: Some(false), Underline: Some(UnderlineNone), Color: Some(DefaultTheme.At(Text1))}, RunFormat{}, plain},
		{"black", nil, RunFormat{Color: Some[Color](0)}, RunFormat{}, plain},
		{"another", nil, other, other, other},
		{"the default of a dark theme", &dark, RunFormat{Color: Some(dark.At(Text1))}, RunFormat{}, white},
		{"black in a dark theme", &dark, RunFormat{}, RunFormat{Color: Some[Color](0)}, black},
	} {
		wb := &Workbook{File: File{Theme: test.theme}}
		wb.SetFont(test.set)
		if wb.Font != test.font {
			t.Errorf("%s: the font of the cells is %+v, want %+v", test.name, wb.Font, test.font)
		}
		if got := wb.CellText(RunFormat{}); got != test.shown {
			t.Errorf("%s: a cell shows %+v, want %+v", test.name, got, test.shown)
		}
		// What a cell sets goes over it.
		if got, want := wb.CellText(RunFormat{Bold: Some(false), Color: Some[Color](1)}), test.shown; got.Bold != Some(false) || got.Color != Some[Color](1) || got.Font != want.Font || got.Size != want.Size {
			t.Errorf("%s: a cell of its own format shows %+v", test.name, got)
		}
	}
}

// The headings and the title of a new document are in the font of the headings
// of its theme, the rest of its text in that of the body.
func TestBuiltinStyles(t *testing.T) {
	t.Parallel()

	styles := BuiltinStyles()
	if len(styles) != 12 {
		t.Fatalf("%d styles", len(styles))
	}
	for _, s := range styles {
		want := HeadingFont.Name()
		if s.Name == NormalStyle || s.Name == SubtitleStyle {
			want = ""
		}
		if s.Run.Font != want || s.Run.EastAsianFont != want || s.Run.ComplexFont != want {
			t.Errorf("%s is in %q, %q and %q, want %q", s.Name, s.Run.Font, s.Run.EastAsianFont, s.Run.ComplexFont, want)
		}
		// Black, lighter by 35%.
		if c := s.Run.Color; s.Name == SubtitleStyle && c != Some(DefaultTheme.At(Text1).Vary(0.35)) || c.Value.RGB() != 0 && c.Value.RGB() != 0x595959 {
			t.Errorf("%s is of color %x", s.Name, c.Value)
		}
	}
	if DefaultRun.Font != BodyFont.Name() || DocumentTheme.Font(DefaultRun.Font) != "Calibri" || DocumentTheme.Font(HeadingFont.Name()) != "Calibri" {
		t.Errorf("the text is in %q, of the theme %q", DefaultRun.Font, DocumentTheme.Fonts)
	}
}

// TestLineStyle checks the widths of lines, in points, that office suites
// write for the thin, medium and thick ones.
func TestLineStyle(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		want   BorderStyle
		points []float64
	}{
		{BorderThin, []float64{0, 0.05, 0.25, 0.5, 0.74, 0.99, 1}},
		{BorderMedium, []float64{1.5, 1.75, 2, 2.01}},
		{BorderThick, []float64{2.25, 2.49, 2.5, 3, 6}},
	} {
		for _, p := range tt.points {
			if got := LineStyle(int64(p * Point)); got != tt.want {
				t.Errorf("a line of %g points: style %d, want %d", p, got, tt.want)
			}
		}
	}
}
