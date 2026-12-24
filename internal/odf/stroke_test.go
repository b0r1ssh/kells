package odf

import (
	"encoding/xml"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestDashes(t *testing.T) {
	t.Parallel()

	// The dashes kells writes come back, whatever the width of the line.
	for d := model.ShortDash; d <= model.LongDashDotDot; d++ {
		s := dashStyles[d]
		dash := strokeDash{dots1: s.dots1, dots2: s.dots2, length1: float64(s.length1) / 100, length2: float64(s.length2) / 100,
			distance: float64(s.gap) / 100, relative1: true, relative2: true, relativeDistance: true}
		for _, w := range []int64{0, 12700, 50800} {
			if got := dashOf(dash, w); got != d {
				t.Errorf("%s on a line of %d: %d", s.name, w, got)
			}
		}
	}
	// Dashes of lengths, as LibreOffice writes its own: fine dashes of
	// 0.05 cm on a line of a point are short dots; a dot of no length is
	// as wide as the line.
	attrs := func(kv ...string) xml.StartElement {
		se := xml.StartElement{}
		for i := 0; i+1 < len(kv); i += 2 {
			se.Attr = append(se.Attr, xml.Attr{Name: xml.Name{Space: NSDraw, Local: kv[i]}, Value: kv[i+1]})
		}
		return se
	}
	for _, c := range []struct {
		se    xml.StartElement
		width int64
		want  model.LineDash
	}{
		{attrs("dots1", "1", "dots1-length", "0.05cm", "distance", "0.05cm"), 12700, model.ShortDot},
		{attrs("dots1", "1", "distance", "0.1cm"), 12700, model.Dot},
		{attrs("dots1", "1", "dots1-length", "0.5cm", "dots2", "2", "distance", "0.2cm"), 12700, model.LongDashDotDot},
		{attrs("dots1", "1", "dots1-length", "bad%", "distance", "200%"), 0, model.Dot},
	} {
		if got := dashOf(readDash(c.se), c.width); got != c.want {
			t.Errorf("%v: %d, want %d", c.se.Attr, got, c.want)
		}
	}
}

func TestArrowExtents(t *testing.T) {
	t.Parallel()

	for _, w := range []int64{0, 12700, 50800, 127000} {
		for e := model.MediumArrow; e <= model.LargeArrow; e++ {
			if got := arrowExtent(markerWidth(e, w), w); got != e {
				t.Errorf("extent %d on a line of %d read as %d", e, w, got)
			}
		}
	}
}

func TestMarkers(t *testing.T) {
	t.Parallel()

	// Every arrowhead of every size comes back by the name of its marker,
	// as do those LibreOffice reads from Office.
	for a := model.TriangleArrowhead; a <= model.OpenArrowhead; a++ {
		for _, w := range extentIndexes {
			for _, l := range extentIndexes {
				m := marker{a, model.ArrowSize{Width: w, Length: l}}
				size, ok := markerSize(m.name())
				if Arrowhead(m.name()) != a || !ok || size != m.size {
					t.Errorf("%s: %d %+v", m.name(), Arrowhead(m.name()), size)
				}
			}
		}
	}
	for name, want := range map[string]model.ArrowSize{
		"msArrowOpenEnd_20_9_20_25400": {Width: model.LargeArrow, Length: model.LargeArrow},
		"msArrowEnd 1":                 {Width: model.SmallArrow, Length: model.SmallArrow},
	} {
		if got, ok := markerSize(name); !ok || got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for _, name := range []string{"Arrow", "msArrowEnd", "msArrowEnd 10", "msArrowEnd x", "Arrowheads 5"} {
		if _, ok := markerSize(name); ok {
			t.Errorf("%s has a size", name)
		}
	}
}
