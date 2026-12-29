package model

import "testing"

// A level of numbers of no format shows its text alone, as a bullet.
func TestUnnumbered(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]ListLevel{
		"%1.":     {Style: NumBullet, Text: "."},
		"(%1-%2)": {Style: NumBullet, Text: "(-)"},
		"%1":      {Style: NoLabel},
		"%1 %2":   {Style: NoLabel},
		"100%":    {Style: NumBullet, Text: "100%"},
		"%0%a":    {Style: NumBullet, Text: "%0%a"},
	} {
		lv := ListLevel{Style: NumDecimal, Text: text}
		if lv.Unnumbered(); lv != want {
			t.Errorf("%q shows %+v", text, lv)
		}
	}
}

func TestSymbols(t *testing.T) {
	t.Parallel()

	for font, want := range map[string]bool{"Wingdings": true, "WINGDINGS 2": true, "Symbol": true, "ZapfDingbats": true, "Arial": false, "": false} {
		if SymbolFont(font) != want {
			t.Errorf("%q is a font of symbols: %v", font, !want)
		}
	}
	for char, want := range map[string]string{"§": "\uF0A7", "l": "\uF06C", "\uF0A7": "\uF0A7", "•": "•", "ab": "ab", "": "", "\t": "\t"} {
		if got := SymbolChar(char); got != want {
			t.Errorf("%q stands for %+q, not %+q", char, got, want)
		}
	}
}
