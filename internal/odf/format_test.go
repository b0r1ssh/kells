package odf

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// LibreOffice takes one of capitals and small capitals, whichever it finds: that
// which is on is written alone.
func TestWriteCapitals(t *testing.T) {
	t.Parallel()

	const upper, noUpper, small, noSmall = `fo:text-transform="uppercase"`, `fo:text-transform="none"`, `fo:font-variant="small-caps"`, `fo:font-variant="normal"`
	on, off := model.Some(true), model.Some(false)
	for _, tt := range []struct {
		caps, small model.Opt[bool]
		want        string
	}{
		{on, off, upper},
		{off, on, small},
		{on, on, upper},
		{off, off, noUpper + " " + noSmall},
		{on, model.Opt[bool]{}, upper},
		{model.Opt[bool]{}, on, small},
	} {
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		WriteTextProperties(x, nil, model.RunFormat{Caps: tt.caps, SmallCaps: tt.small})
		if err := x.Flush(); err != nil {
			t.Fatal(err)
		}
		if got := b.String(); !strings.Contains(got, "<style:text-properties "+tt.want+"/>") {
			t.Errorf("capitals %v, small ones %v: %s", tt.caps, tt.small, got)
		}
	}
}

// A style that states capitals or small ones has one or the other, as in LibreOffice.
func TestReadCapitals(t *testing.T) {
	t.Parallel()

	on, off, unset := model.Some(true), model.Some(false), model.Opt[bool]{}
	for attrs, want := range map[string][2]model.Opt[bool]{
		``: {unset, unset}, `fo:text-transform="uppercase"`: {on, off}, `fo:text-transform="none"`: {off, unset}, `fo:font-variant="small-caps"`: {off, on},
		`fo:font-variant="normal"`: {unset, off}, `fo:text-transform="none" fo:font-variant="normal"`: {off, off}, `fo:text-transform="lowercase"`: {off, unset},
	} {
		var f model.RunFormat
		readIn(t, `<style:text-properties `+attrs+`/>`, func(x *xmlx.Reader, se xml.StartElement) error { return ReadTextProperties(x, se, nil, &f) })
		if f.Caps != want[0] || f.SmallCaps != want[1] {
			t.Errorf("%s: capitals %v, small ones %v", attrs, f.Caps, f.SmallCaps)
		}
	}
}

// The fonts that text alone names, without a style, are declared too.
func TestAddFonts(t *testing.T) {
	t.Parallel()

	styles := NewStyles(nil, "")
	styles.AddFonts(model.RunFormat{Font: "Georgia"})
	if s := xmlOf(t, styles.WriteFontFaces); !strings.Contains(s, `style:name="Georgia"`) {
		t.Errorf("the fonts are written %s", s)
	}
}

// TestTransparencyOf checks the transparency of opacities, none out of their
// range, as LibreOffice shows them.
func TestTransparencyOf(t *testing.T) {
	t.Parallel()

	for opacity, want := range map[string]float64{"": 0, "100%": 0, "75%": 0.25, "0%": 1, "100.5%": 0, "-1%": 0, "full": 0} {
		if got := transparencyOf(opacity); got != want {
			t.Errorf("an opacity of %q: a transparency of %g, want %g", opacity, got, want)
		}
	}
}
