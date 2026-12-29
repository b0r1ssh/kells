package odf

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// LibreOffice takes one of capitals and small capitals, the last written:
// that which is on comes last.
func TestWriteCapitals(t *testing.T) {
	t.Parallel()

	const upper, noUpper, small, noSmall = `fo:text-transform="uppercase"`, `fo:text-transform="none"`, `fo:font-variant="small-caps"`, `fo:font-variant="normal"`
	on, off := model.Some(true), model.Some(false)
	for _, tt := range []struct {
		caps, small model.Opt[bool]
		want        string
	}{
		{on, off, noSmall + " " + upper},
		{off, on, noUpper + " " + small},
		{on, on, small + " " + upper},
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

// TestReadBreak checks what the paragraphs and the tables start on.
func TestReadBreak(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]model.Opt[model.Break]{
		"page": model.Some(model.PageBreak), "column": model.Some(model.ColumnBreak), "auto": model.Some(model.NoBreak), "other": {}, "": {},
	} {
		se := xml.StartElement{Attr: []xml.Attr{{Name: xml.Name{Space: NSFO, Local: "break-before"}, Value: value}}}
		if got := ReadBreak(se); got != want {
			t.Errorf("%q reads as %+v, want %+v", value, got, want)
		}
	}
	if got := ReadBreak(xml.StartElement{}); got.Set {
		t.Errorf("no break reads as %+v", got)
	}
}
