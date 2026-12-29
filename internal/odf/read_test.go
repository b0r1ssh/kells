package odf

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestParseBorder checks the values of fo:border that LibreOffice writes.
func TestParseBorder(t *testing.T) {
	t.Parallel()

	for v, want := range map[string]model.Opt[model.Border]{
		"":                           {},
		"none":                       model.Some(model.Border{}),
		"0.05pt solid #000000":       model.Some(model.Border{Style: model.BorderThin}),
		"0.99pt solid #0000ff":       model.Some(model.Border{Style: model.BorderThin, Color: 0x0000FF}),
		"1pt solid #000000":          model.Some(model.Border{Style: model.BorderThin}),
		"2.01pt solid #ff0000":       model.Some(model.Border{Style: model.BorderMedium, Color: 0xFF0000}),
		"2.49pt solid #000000":       model.Some(model.Border{Style: model.BorderThick}),
		"1.11pt double #c7c7c7":      model.Some(model.Border{Style: model.BorderDouble, Color: 0xC7C7C7}),
		"1.76pt double-thin #000000": model.Some(model.Border{Style: model.BorderDouble}),
		"0.74pt fine-dashed #00ff00": model.Some(model.Border{Style: model.BorderDashed, Color: 0x00FF00}),
		"0.74pt dotted #000000":      model.Some(model.Border{Style: model.BorderDotted}),
	} {
		b, ok := ParseBorder(v)
		if b != want.Value || ok != want.Set {
			t.Errorf("%q: %+v, %v, want %+v", v, b, ok, want)
		}
	}
}
