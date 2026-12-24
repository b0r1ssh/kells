package odf

import (
	"encoding/xml"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// strokeDash is a draw:stroke-dash: its dots, then its other dots, and the
// space between them, in proportion to the width of the line when
// relative, in EMU otherwise.
type strokeDash struct {
	dots1, dots2                           int
	length1, length2                       float64
	distance                               float64
	relative1, relative2, relativeDistance bool
}

// dashOf returns the dashes of the model a stroke-dash d of a line of the
// width width draws, by their proportions.
func dashOf(d strokeDash, width int64) model.LineDash {
	w := float64(max(width, model.Pixel)) // a line of no width, drawn a pixel wide
	part := func(v float64, relative bool) float64 {
		switch {
		case relative:
			return v
		case v == 0:
			return 1 // a dot, as wide as the line
		}
		return v / w
	}
	l1, l2, gap := part(d.length1, d.relative1), part(d.length2, d.relative2), part(d.distance, d.relativeDistance)
	short := gap < 2
	switch {
	case d.dots2 == 0 && short && l1 < 2:
		return model.ShortDot
	case d.dots2 == 0 && short:
		return model.ShortDash
	case d.dots2 == 0 && l1 < 2:
		return model.Dot
	case d.dots2 == 0 && l1 < 6:
		return model.Dash
	case d.dots2 == 0:
		return model.LongDash
	}
	if l2 > l1 {
		l1 = l2 // the longer of the two the dash, the other the dot
	}
	switch {
	case short && d.dots2 == 1:
		return model.ShortDashDot
	case short:
		return model.ShortDashDotDot
	case d.dots2 == 1 && l1 < 6:
		return model.DashDot
	case d.dots2 == 1:
		return model.LongDashDot
	}
	return model.LongDashDotDot
}

// readDash reads the draw:stroke-dash se.
func readDash(se xml.StartElement) strokeDash {
	n := func(local string) int {
		v, _ := strconv.Atoi(strings.TrimSpace(attr(se, NSDraw, local)))
		return min(max(v, 0), 1<<10)
	}
	length := func(local string) (float64, bool) {
		s := strings.TrimSpace(attr(se, NSDraw, local))
		if p, ok := strings.CutSuffix(s, "%"); ok {
			v, err := strconv.ParseFloat(p, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return 1, true
			}
			return max(v, 0) / 100, true
		}
		v, _ := ParseLength(s)
		return float64(max(v, 0)), false
	}
	d := strokeDash{dots1: n("dots1"), dots2: n("dots2")}
	d.length1, d.relative1 = length("dots1-length")
	d.length2, d.relative2 = length("dots2-length")
	d.distance, d.relativeDistance = length("distance")
	return d
}

// dashStyles are the draw:stroke-dash kells writes for the dashes of the
// model: their names, their dots, then their other dots, and the space
// between them, in widths of the line, as DrawingML draws its presets.
var dashStyles = [...]struct {
	name                  string
	dots1, dots2          int
	length1, length2, gap int
}{
	model.ShortDash:       {"Short_20_Dash", 1, 0, 300, 0, 100},
	model.ShortDot:        {"Short_20_Dot", 1, 0, 100, 0, 100},
	model.ShortDashDot:    {"Short_20_Dash_20_Dot", 1, 1, 300, 100, 100},
	model.ShortDashDotDot: {"Short_20_Dash_20_Dot_20_Dot", 1, 2, 300, 100, 100},
	model.Dot:             {"Dot", 1, 0, 100, 0, 300},
	model.Dash:            {"Dash", 1, 0, 400, 0, 300},
	model.LongDash:        {"Long_20_Dash", 1, 0, 800, 0, 300},
	model.DashDot:         {"Dash_20_Dot", 1, 1, 400, 100, 300},
	model.LongDashDot:     {"Long_20_Dash_20_Dot", 1, 1, 800, 100, 300},
	model.LongDashDotDot:  {"Long_20_Dash_20_Dot_20_Dot", 1, 2, 800, 100, 300},
}

// writeDash writes the draw:stroke-dash of the dashes d, round when the
// line has round ends.
func writeDash(x *xmlx.Writer, d model.LineDash) {
	s := dashStyles[d]
	x.Start("draw:stroke-dash")
	x.Attr("draw:name", s.name)
	x.Attr("draw:display-name", strings.ReplaceAll(s.name, "_20_", " "))
	x.Attr("draw:style", "rect")
	pct := func(v int) string { return strconv.Itoa(v) + "%" }
	x.AttrInt("draw:dots1", int64(s.dots1))
	x.Attr("draw:dots1-length", pct(s.length1))
	if s.dots2 > 0 {
		x.AttrInt("draw:dots2", int64(s.dots2))
		x.Attr("draw:dots2-length", pct(s.length2))
	}
	x.Attr("draw:distance", pct(s.gap))
	x.End()
}

// The svg:stroke-linejoin and svg:stroke-linecap of the joins and the
// ends of the lines of the model.
var (
	joinNames = [...]string{model.RoundJoin: "round", model.BevelJoin: "bevel", model.MiterJoin: "miter"}
	capNames  = [...]string{model.FlatCap: "butt", model.RoundCap: "round", model.SquareCap: "square"}
)

// arrowFactors are the widths and the lengths of the arrowheads of each
// extent, in widths of their line: those LibreOffice gives the arrowheads
// of DrawingML.
var arrowFactors = [...]int64{model.MediumArrow: 3, model.SmallArrow: 2, model.LargeArrow: 5}

// markerWidth returns the draw:marker-start-width or draw:marker-end-width
// of an arrowhead of the extent e at the end of a line of the width width:
// in proportion to it, but not too thin to see.
func markerWidth(e model.ArrowExtent, width int64) int64 {
	f := arrowFactors[e]
	return max(f*width, f*2*model.Point)
}

// arrowExtent returns the extent of an arrowhead of the width marker at the
// end of a line of the width width, as markerWidth gives it.
func arrowExtent(marker, width int64) model.ArrowExtent {
	r := float64(marker) / float64(max(width, 2*model.Point))
	best, at := math.Inf(1), model.MediumArrow
	for e, f := range arrowFactors {
		if d := math.Abs(r - float64(f)); d < best {
			best, at = d, model.ArrowExtent(e)
		}
	}
	return at
}

// invertName returns the value of names named name, its zero value for a
// name of none.
func invertName[T ~uint8](names []string, name string) T {
	for i, n := range names {
		if n != "" && n == name {
			return T(i)
		}
	}
	return 0
}

// A marker is an arrowhead of a size. It is named as LibreOffice names
// those of Office, after its kind and its size, which it reads back from
// the name: "msArrowEnd 5" is a triangle of a medium width and length.
type marker struct {
	head model.Arrowhead
	size model.ArrowSize
}

// markerShapes are the names of the markers of each arrowhead, before
// their sizes, and their outlines, pointing up to the end of their line, in
// a box 20 wide of the height of a medium length: of absolute points, which
// writeMarker stretches to the length.
var markerShapes = [...]struct {
	name   string
	height float64
	d      string
}{
	model.TriangleArrowhead: {"msArrowEnd", 30, "M10 0L0 30 20 30Z"},
	model.StealthArrowhead:  {"msArrowStealthEnd", 30, "M10 0L20 30 10 22 0 30Z"},
	model.DiamondArrowhead:  {"msArrowDiamondEnd", 20, "M10 0L20 10 10 20 0 10Z"},
	model.OvalArrowhead: {"msArrowOvalEnd", 20,
		"M10 0C15.52 0 20 4.48 20 10 20 15.52 15.52 20 10 20 4.48 20 0 15.52 0 10 0 4.48 4.48 0 10 0Z"},
	model.OpenArrowhead: {"msArrowOpenEnd", 30, "M10 0L20 28 17 30 10 9 3 30 0 28Z"},
}

// extentIndexes are the extents of the arrowheads in the order of the
// names of markers: small, medium, then large.
var extentIndexes = [...]model.ArrowExtent{model.SmallArrow, model.MediumArrow, model.LargeArrow}

// index returns the number of the marker, by its kind and its size.
func (m marker) index() int {
	at := func(e model.ArrowExtent) int { return slices.Index(extentIndexes[:], e) }
	return int(m.head)*16 + at(m.size.Width)*3 + at(m.size.Length) + 1
}

// name returns the draw:name of the marker.
func (m marker) name() string {
	return markerShapes[m.head].name + "_20_" + strconv.Itoa(m.index()%16)
}

// writeMarker writes the draw:marker of m, as long as its size says.
func writeMarker(x *xmlx.Writer, m marker) {
	s := markerShapes[m.head]
	k := float64(arrowFactors[m.size.Length]) / float64(arrowFactors[m.size.Width])
	x.Start("draw:marker")
	x.Attr("draw:name", m.name())
	x.Attr("draw:display-name", strings.ReplaceAll(m.name(), "_20_", " "))
	x.Attr("svg:viewBox", "0 0 20 "+number(s.height*k))
	var d strings.Builder
	n := 0 // the numbers of the points so far: their heights are the odd ones
	for i := 0; i < len(s.d); {
		j := i
		for j < len(s.d) && (s.d[j] == '.' || s.d[j] >= '0' && s.d[j] <= '9') {
			j++
		}
		if j == i {
			d.WriteByte(s.d[i])
			i++
			continue
		}
		v, _ := strconv.ParseFloat(s.d[i:j], 64)
		if n%2 == 1 {
			v *= k
		}
		d.WriteString(number(v))
		n, i = n+1, j
	}
	x.Attr("svg:d", d.String())
	x.End()
}

// number formats v with two decimals at most.
func number(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// markerSize returns the size of an arrowhead the marker named name draws,
// when its name says it.
func markerSize(name string) (model.ArrowSize, bool) {
	f := strings.Fields(DisplayName(name))
	if len(f) < 2 || !strings.HasPrefix(f[0], "msArrow") {
		return model.ArrowSize{}, false
	}
	n, err := strconv.Atoi(f[1])
	if err != nil || n < 1 || n > 9 {
		return model.ArrowSize{}, false
	}
	return model.ArrowSize{Width: extentIndexes[(n-1)/3], Length: extentIndexes[(n-1)%3]}, true
}
