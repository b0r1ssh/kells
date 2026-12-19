package odp

import (
	"sort"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// look is what a graphic style sets: shapes of the same look share one.
type look struct {
	kind       model.ShapeKind
	hasFill    bool
	fill       model.Color
	hasLine    bool
	line       model.Color
	width      int64
	head, tail model.Arrowhead
}

func lookOf(sh *model.Shape) look {
	l := look{kind: sh.Kind, hasFill: sh.HasFill, hasLine: sh.HasLine}
	if sh.Kind == model.TextBoxShape || sh.Kind == model.RectangleShape || sh.Kind == model.EllipseShape {
		l.kind = model.RectangleShape // what tells them apart: text boxes and lines
		if sh.Kind == model.TextBoxShape {
			l.kind = model.TextBoxShape
		}
	}
	if sh.HasFill {
		l.fill = sh.Fill
	}
	if sh.HasLine {
		l.line, l.width = sh.Line, sh.LineWidth
	}
	if sh.Kind == model.LineShape {
		l.hasFill = false
		l.head, l.tail = sh.HeadEnd, sh.TailEnd
	}
	return l
}

// graphicStyles names the graphic styles of the shapes of a presentation,
// gr1, gr2..., and the markers their arrowheads need.
type graphicStyles struct {
	names   map[look]string
	order   []look
	markers map[model.Arrowhead]bool
}

func newGraphicStyles(p *model.Presentation) *graphicStyles {
	g := &graphicStyles{names: map[look]string{}, markers: map[model.Arrowhead]bool{}}
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if sh.Placeholder != model.NoPlaceholder {
				continue // a presentation style
			}
			l := lookOf(sh)
			if g.names[l] == "" {
				g.names[l] = "gr" + strconv.Itoa(len(g.order)+1)
				g.order = append(g.order, l)
			}
			for _, a := range []model.Arrowhead{l.head, l.tail} {
				if a != model.NoArrowhead {
					g.markers[a] = true
				}
			}
		}
	}
	return g
}

func (g *graphicStyles) name(sh *model.Shape) string { return g.names[lookOf(sh)] }

func hexColor(c model.Color) string {
	const digits = "0123456789ABCDEF"
	b := [7]byte{'#'}
	for i := 6; i >= 1; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// write writes the graphic styles. Text boxes keep their size; the text
// of rectangles and ellipses is centered vertically, shapeParagraph making
// it white and centered across; pictures have neither fill nor outline
// unless set.
func (g *graphicStyles) write(x *xmlx.Writer) {
	for _, l := range g.order {
		x.Start("style:style")
		x.Attr("style:name", g.names[l])
		x.Attr("style:family", "graphic")
		x.Start("style:graphic-properties")
		if l.hasLine {
			x.Attr("draw:stroke", "solid")
			x.Attr("svg:stroke-color", hexColor(l.line))
			x.Attr("svg:stroke-width", odf.Length(l.width))
		} else {
			x.Attr("draw:stroke", "none")
		}
		if l.kind != model.LineShape {
			if l.hasFill {
				x.Attr("draw:fill", "solid")
				x.Attr("draw:fill-color", hexColor(l.fill))
			} else {
				x.Attr("draw:fill", "none")
			}
		}
		for _, end := range []struct {
			attr string
			head model.Arrowhead
		}{{"draw:marker-start", l.head}, {"draw:marker-end", l.tail}} {
			if end.head != model.NoArrowhead {
				x.Attr(end.attr, markers[end.head].name)
				// As wide as PowerPoint draws a medium arrowhead: three
				// times the line, but not too thin to see.
				x.Attr(end.attr+"-width", odf.Length(max(3*l.width, 6*model.Point)))
			}
		}
		switch l.kind {
		case model.TextBoxShape:
			x.Attr("draw:auto-grow-height", "false")
			x.Attr("draw:auto-grow-width", "false")
			writePadding(x)
		case model.RectangleShape:
			x.Attr("draw:auto-grow-height", "false")
			x.Attr("draw:textarea-vertical-align", "middle")
			writePadding(x)
		}
		x.End()
		x.End()
	}
}

// writePadding writes the space between the edges of a shape and its
// text, that of PowerPoint: 0.1 inch at the sides, 0.05 inch above and
// below. PowerPoint sets none of its own on a shape of an odp file.
func writePadding(x *xmlx.Writer) {
	x.Attr("fo:padding-top", "0.127cm")
	x.Attr("fo:padding-bottom", "0.127cm")
	x.Attr("fo:padding-left", "0.254cm")
	x.Attr("fo:padding-right", "0.254cm")
}

// markers are the arrowheads, under the names LibreOffice gives them, each
// pointing up to the end of its line.
var markers = map[model.Arrowhead]struct{ name, display, viewBox, d string }{
	model.TriangleArrowhead: {"Arrow", "", "0 0 20 30", "M10 0l-10 30h20z"},
	model.StealthArrowhead:  {"Arrow_20_concave", "Arrow concave", "0 0 20 30", "M10 0l10 30-10-8-10 8z"},
	model.DiamondArrowhead:  {"Square_20_45", "Square 45", "0 0 20 20", "M10 0l10 10-10 10-10-10z"},
	model.OvalArrowhead: {"Circle", "", "0 0 20 20",
		"M10 0C15.52 0 20 4.48 20 10 20 15.52 15.52 20 10 20 4.48 20 0 15.52 0 10 0 4.48 4.48 0 10 0z"},
	model.OpenArrowhead: {"Line_20_Arrow", "Line Arrow", "0 0 20 30", "M10 0l10 28-3 2-7-21-7 21-3-2z"},
}

// writeMarkers writes the markers the arrowheads need, in office:styles.
func (g *graphicStyles) writeMarkers(x *xmlx.Writer) {
	heads := make([]model.Arrowhead, 0, len(g.markers))
	for a := range g.markers {
		heads = append(heads, a)
	}
	sort.Slice(heads, func(i, j int) bool { return heads[i] < heads[j] })
	for _, a := range heads {
		m := markers[a]
		x.Start("draw:marker")
		x.Attr("draw:name", m.name)
		if m.display != "" {
			x.Attr("draw:display-name", m.display)
		}
		x.Attr("svg:viewBox", m.viewBox)
		x.Attr("svg:d", m.d)
		x.End()
	}
}

// shapeParagraph returns p as a paragraph of sh shows it: in a rectangle or
// an ellipse, centered unless it sets its own alignment, and white where
// it sets no color, as PowerPoint makes shapes. LibreOffice takes neither
// from a graphic style, but the color of the window, black or white for
// the fill.
func shapeParagraph(sh *model.Shape, p *model.Paragraph) *model.Paragraph {
	if sh.Kind != model.RectangleShape && sh.Kind != model.EllipseShape {
		return p
	}
	q := *p
	if !q.Format.Align.Set {
		q.Format.Align = model.Some(model.AlignCenter)
	}
	q.Runs = make([]model.Run, len(p.Runs))
	for i, r := range p.Runs {
		if !r.Format.Color.Set {
			r.Format.Color = model.Some[model.Color](0xFFFFFF)
		}
		q.Runs[i] = r
	}
	return &q
}
