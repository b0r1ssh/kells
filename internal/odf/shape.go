package odf

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// look is what a graphic style of shapes sets: shapes of the same look
// share one. A drawing of a text document is placed in its text, as its
// wrap and its anchor say.
type look struct {
	kind         model.ShapeKind
	hasFill      bool
	fill         model.Color
	hasLine      bool
	line         model.Color
	width        int64
	head, tail   model.Arrowhead
	inText       bool
	wrap         model.Wrap
	across, down model.Placement
	text         model.TextFrame // of a text box, a rectangle or an ellipse
	flipH, flipV bool            // of a picture
}

func lookOf(sh *model.Shape, inText bool) look {
	l := look{kind: sh.Kind, hasFill: sh.HasFill, hasLine: sh.HasLine, inText: inText}
	if sh.Kind == model.TextBoxShape || sh.Kind == model.DrawnShape {
		l.kind = model.DrawnShape // what tells them apart: text boxes and lines
		if sh.Kind == model.TextBoxShape {
			l.kind = model.TextBoxShape
		}
		l.text = sh.Text
	}
	if sh.Kind == model.PictureShape {
		l.flipH, l.flipV = sh.FlipH, sh.FlipV
		if !inText { // as PictureRotation turns it
			l.flipH, l.flipV = sh.FlipH != sh.FlipV, false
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
	if inText {
		l.wrap, l.across, l.down = sh.Wrap, sh.Across, sh.Down
	}
	return l
}

// Graphics names the graphic styles of shapes, prefix and gr1, gr2...,
// one per look, and the markers their arrowheads need. Those of the
// drawings of a text document place them in its text.
type Graphics struct {
	prefix  string
	inText  bool
	names   map[look]string
	order   []look
	markers map[model.Arrowhead]bool
}

// NewGraphics returns the graphic styles of the shapes of a presentation,
// or of the drawings of a text document when inText, named after prefix.
func NewGraphics(prefix string, inText bool) *Graphics {
	return &Graphics{prefix: prefix, inText: inText, names: map[look]string{}, markers: map[model.Arrowhead]bool{}}
}

// Add gives sh a graphic style.
func (g *Graphics) Add(sh *model.Shape) {
	l := lookOf(sh, g.inText)
	if g.names[l] == "" {
		g.names[l] = g.prefix + "gr" + strconv.Itoa(len(g.order)+1)
		g.order = append(g.order, l)
	}
	for _, a := range []model.Arrowhead{l.head, l.tail} {
		if a != model.NoArrowhead {
			g.markers[a] = true
		}
	}
}

// Name returns the name of the graphic style of sh, which Add gave it.
func (g *Graphics) Name(sh *model.Shape) string { return g.names[lookOf(sh, g.inText)] }

// Write writes the graphic styles. Text boxes keep their size; the text
// of rectangles and ellipses is centered vertically, ShapeParagraph
// making it white and centered across; pictures have neither fill nor
// outline unless set. A drawing of a text document sits on the baseline
// in the line of its text, or else is placed from the left and the top
// of its paragraph or its page, the text running around it as Word wraps
// it, an eighth of an inch away on either side of a square wrap. A picture
// mirrored is so by its style.
func (g *Graphics) Write(x *xmlx.Writer) {
	for _, l := range g.order {
		x.Start("style:style")
		x.Attr("style:name", g.names[l])
		x.Attr("style:family", "graphic")
		x.Start("style:graphic-properties")
		if l.hasLine {
			x.Attr("draw:stroke", "solid")
			x.Attr("svg:stroke-color", Color(l.line))
			x.Attr("svg:stroke-width", Length(l.width))
		} else {
			x.Attr("draw:stroke", "none")
		}
		if l.kind != model.LineShape {
			if l.hasFill {
				x.Attr("draw:fill", "solid")
				x.Attr("draw:fill-color", Color(l.fill))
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
				x.Attr(end.attr+"-width", Length(max(3*l.width, 6*model.Point)))
			}
		}
		if l.kind == model.TextBoxShape || l.kind == model.DrawnShape {
			writeTextFrame(x, l.kind, l.text)
		}
		if m := Mirror(l.flipH, l.flipV); m != "" {
			x.Attr("style:mirror", m)
		}
		if l.inText {
			WritePlace(x, l.wrap, l.across, l.down)
		}
		x.End()
		x.End()
	}
}

// PictureRotation returns the turn of the picture sh of a slide or a
// sheet, which LibreOffice mirrors across only: one mirrored down is
// mirrored across, as its graphic style says, and turned half a turn more.
func PictureRotation(sh *model.Shape) int32 {
	if sh.FlipV {
		return model.Turn(sh.Rotation, model.FullTurn/2)
	}
	return sh.Rotation
}

// Mirror returns the style:mirror of a picture mirrored across, when
// horizontal, and down, when vertical; "" for one that is not.
func Mirror(horizontal, vertical bool) string {
	switch {
	case horizontal && vertical:
		return "horizontal vertical"
	case horizontal:
		return "horizontal"
	case vertical:
		return "vertical"
	}
	return ""
}

// The style:horizontal-rel and style:vertical-rel of the floating drawings
// of a text document, by what they are placed from.
var (
	relAcross = [...]string{model.FromText: "paragraph", model.FromMargin: "page-content", model.FromPage: "page",
		model.FromCharacter: "char", model.FromStartMargin: "page-start-margin", model.FromEndMargin: "page-end-margin"}
	relDown = [...]string{model.FromText: "paragraph", model.FromMargin: "page-content", model.FromPage: "page",
		model.FromCharacter: "line", model.FromStartMargin: "page-content-top", model.FromEndMargin: "page-content-bottom"}
)

// The style:horizontal-pos and style:vertical-pos of the floating drawings
// of a text document, by how they are placed; ODF puts none inside or
// outside from top to bottom.
var (
	posAcross = [...]string{model.PlaceOffset: "from-left", model.PlaceStart: "left", model.PlaceCenter: "center",
		model.PlaceEnd: "right", model.PlaceInside: "inside", model.PlaceOutside: "outside"}
	posDown = [...]string{model.PlaceOffset: "from-top", model.PlaceStart: "top", model.PlaceCenter: "middle",
		model.PlaceEnd: "bottom", model.PlaceInside: "top", model.PlaceOutside: "bottom"}
)

// WritePlace writes where a drawing of a text document sits: on the
// baseline in the line of the text, or placed across and down, the text
// running around it as its wrap says.
func WritePlace(x *xmlx.Writer, wrap model.Wrap, across, down model.Placement) {
	if wrap == model.WrapInline {
		x.Attr("style:vertical-pos", "top")
		x.Attr("style:vertical-rel", "baseline")
		return
	}
	switch wrap {
	case model.WrapSquare, model.WrapTight, model.WrapThrough:
		x.Attr("style:wrap", "parallel")
		x.Attr("style:number-wrapped-paragraphs", "no-limit")
		x.Attr("fo:margin-left", "0.3175cm")
		x.Attr("fo:margin-right", "0.3175cm")
		if wrap != model.WrapSquare {
			// Along its outline, or in its hollows too, as LibreOffice
			// reads the wraps of Word.
			x.Attr("style:wrap-contour", "true")
			x.Attr("style:wrap-contour-mode", map[model.Wrap]string{model.WrapTight: "outside", model.WrapThrough: "full"}[wrap])
		}
	case model.WrapTopBottom:
		x.Attr("style:wrap", "none")
	case model.WrapInFront:
		x.Attr("style:wrap", "run-through")
		x.Attr("style:run-through", "foreground")
	case model.WrapBehind:
		x.Attr("style:wrap", "run-through")
		x.Attr("style:run-through", "background")
	}
	x.Attr("style:horizontal-pos", posAcross[across.Align])
	x.Attr("style:horizontal-rel", relAcross[across.From])
	x.Attr("style:vertical-pos", posDown[down.Align])
	x.Attr("style:vertical-rel", relDown[down.From])
}

// AnchorType returns the text:anchor-type of a drawing of a text document,
// sh: as a character in the line of its text, on the page when placed from
// it both ways, to a character when placed from one, else to its
// paragraph.
func AnchorType(sh *model.Shape) string {
	switch {
	case sh.Wrap == model.WrapInline:
		return "as-char"
	case model.OnPage(sh):
		return "page"
	case sh.Across.From == model.FromCharacter || sh.Down.From == model.FromCharacter:
		return "char"
	}
	return "paragraph"
}

// writeTextFrame writes how the text sits in a shape of kind, a text box
// or a rectangle, of text frame f: where from top to bottom, whether the
// shape grows to fit it or it shrinks, the space between the edges of the
// shape and the text, which PowerPoint gives a shape of an odp file that
// sets none, whether it wraps and its direction.
func writeTextFrame(x *xmlx.Writer, kind model.ShapeKind, f model.TextFrame) {
	insets, anchor := model.TextLayout(&model.Shape{Kind: kind, Text: f})
	x.Attr("draw:auto-grow-height", strconv.FormatBool(f.AutoFit == model.GrowShape))
	if kind == model.TextBoxShape {
		x.Attr("draw:auto-grow-width", "false")
	}
	x.Attr("draw:textarea-vertical-align", [...]string{model.VAlignTop: "top", model.VAlignMiddle: "middle", model.VAlignBottom: "bottom"}[anchor])
	if f.AutoFit == model.ShrinkText {
		x.Attr("style:shrink-to-fit", "true")
	}
	x.Attr("fo:padding-top", Length(insets.Top))
	x.Attr("fo:padding-bottom", Length(insets.Bottom))
	x.Attr("fo:padding-left", Length(insets.Left))
	x.Attr("fo:padding-right", Length(insets.Right))
	if f.NoWrap {
		x.Attr("fo:wrap-option", "no-wrap")
	}
	switch f.Direction {
	case model.Vertical:
		x.Attr("loext:writing-mode", "tb-rl90")
	case model.Vertical270:
		x.Attr("loext:writing-mode", "bt-lr")
	}
}

// Extended reports whether the graphic styles use the extensions of
// LibreOffice, whose namespace, loext, the part then declares: the
// directions of vertical text.
func (g *Graphics) Extended() bool {
	for _, l := range g.order {
		if l.text.Direction != model.Horizontal {
			return true
		}
	}
	return false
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

// WriteMarkers writes the markers the arrowheads of the shapes of gs
// need, each once, in office:styles.
func WriteMarkers(x *xmlx.Writer, gs ...*Graphics) {
	var heads []model.Arrowhead
	for _, g := range gs {
		for a := range g.markers {
			heads = append(heads, a)
		}
	}
	slices.Sort(heads)
	heads = slices.Compact(heads)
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

// WriteDesc writes the alternative text of sh, when it has one.
func WriteDesc(x *xmlx.Writer, sh *model.Shape) {
	if sh.Alt != "" {
		x.Start("svg:desc")
		x.Text(sh.Alt)
		x.End()
	}
}

// WriteShape writes sh, a text box, a shape of a preset geometry or a line,
// of the graphic style style: a text box as a draw:frame holding a
// draw:text-box, a shape of a preset geometry as a draw:custom-shape
// holding its paragraphs, which wraps their text, as LibreOffice writes
// them, its geometry in units of unit EMU, DrawUnit or TextUnit, a line as
// a draw:line between its points, or as a draw:connector, of the glue
// points of the shapes it joins by the IDs ids gives them; each with its
// ID, and its alternative text where ODF puts it. place, when not nil,
// writes after its style the attributes that place it: text:anchor-type and
// draw:z-index in a text document, table:end-cell-address and the like in a
// spreadsheet. at tells whether it stands at the position of its frame,
// which a shape in the line of the text does not. events, when not nil,
// writes its office:event-listeners where ODF puts them. paragraph writes
// each of its paragraphs, as ShapeParagraph shows them.
func WriteShape(x *xmlx.Writer, sh *model.Shape, style string, place, events func(), at bool, unit float64, ids map[*model.Shape]string, paragraph func(p *model.Paragraph)) {
	f := sh.Frame
	if place == nil {
		place = func() {}
	}
	if events == nil {
		events = func() {}
	}
	if sh.Kind == model.LineShape {
		x1, y1, x2, y2 := LinePoints(sh)
		if isConnector(sh) {
			x.Start("draw:connector")
			x.Attr("draw:style-name", style)
			place()
			x.Attr("draw:type", connectorType(sh))
			for _, e := range []struct {
				shape, pin string
				c          model.Connection
			}{{"draw:start-shape", "draw:start-glue-point", sh.Start}, {"draw:end-shape", "draw:end-glue-point", sh.End}} {
				if id := ids[e.c.Shape]; e.c.Shape != nil && id != "" {
					x.Attr(e.shape, id)
					x.AttrInt(e.pin, int64(geom.SideOf(e.c.Shape, e.c.Site)))
				}
			}
		} else {
			x.Start("draw:line")
			x.Attr("draw:style-name", style)
			place()
		}
		x.Attr("svg:x1", Length(x1))
		x.Attr("svg:y1", Length(y1))
		x.Attr("svg:x2", Length(x2))
		x.Attr("svg:y2", Length(y2))
		WriteDesc(x, sh)
		events()
		x.End()
		return
	}
	element := "draw:custom-shape"
	if sh.Kind == model.TextBoxShape {
		element = "draw:frame"
	}
	x.Start(element)
	x.Attr("draw:style-name", style)
	place()
	WriteID(x, sh, ids)
	if at {
		WritePosition(x, f, sh.Rotation)
	}
	x.Attr("svg:width", Length(f.Width))
	x.Attr("svg:height", Length(f.Height))
	if sh.Kind == model.TextBoxShape {
		x.Start("draw:text-box")
	} else {
		WriteDesc(x, sh) // a custom shape has its description and events before its text
		events()
	}
	for _, p := range sh.Paragraphs {
		paragraph(model.ShapeParagraph(sh, p))
	}
	if sh.Kind == model.TextBoxShape {
		x.End()
		events() // a frame after its content, before its description
		WriteDesc(x, sh)
	} else {
		writeGeometry(x, sh, unit)
	}
	x.End()
}

// The units of the enhanced geometries of custom shapes, in which
// LibreOffice reads the text areas of presets whatever their svg:viewBox:
// hundredths of a millimetre in presentations and spreadsheets, twips in
// text documents.
const (
	DrawUnit = 360
	TextUnit = model.Twip
)

// geometries are the enhanced geometries of rectangles and ellipses, as
// LibreOffice writes them: their view box, type, text area and path.
var geometries = map[string][4]string{
	"":        {"0 0 21600 21600", "rectangle", "", "M 0 0 L 21600 0 21600 21600 0 21600 Z N"},
	"ellipse": {"0 0 21600 21600", "ellipse", "3163 3163 18437 18437", "U 10800 10800 10800 10800 0 360 Z N"},
}

// writeGeometry writes the draw:enhanced-geometry of sh, a shape of a
// preset geometry or a path, mirrored as it is: as LibreOffice writes a
// rectangle and an ellipse, or else its outline drawn on its frame, in
// units of unit EMU, and the draw:type and draw:modifiers by which
// LibreOffice knows its preset, or "non-primitive" for a path.
func writeGeometry(x *xmlx.Writer, sh *model.Shape, unit float64) {
	x.Start("draw:enhanced-geometry")
	if sh.FlipH {
		x.Attr("draw:mirror-horizontal", "true")
	}
	if sh.FlipV {
		x.Attr("draw:mirror-vertical", "true")
	}
	g, ok := geometries[sh.Geometry.Preset]
	if !ok || sh.Geometry.Path != nil {
		g, ok = enhanced(sh, unit), false
	}
	x.Attr("svg:viewBox", g[0])
	x.Attr("draw:type", g[1])
	if g[2] != "" {
		x.Attr("draw:text-areas", g[2])
	}
	if _, modifiers := geom.ODFType(sh.Geometry); !ok && len(modifiers) > 0 {
		s := make([]string, len(modifiers))
		for i, m := range modifiers {
			s[i] = strconv.FormatInt(m, 10)
		}
		x.Attr("draw:modifiers", strings.Join(s, " "))
	}
	x.Attr("draw:enhanced-path", g[3])
	x.End()
}

// enhanced returns the view box, type, text area and path of the enhanced
// geometry of sh, its preset or its path drawn on its frame in units of
// unit EMU.
func enhanced(sh *model.Shape, unit float64) [4]string {
	w, h := float64(max(sh.Frame.Width, 1)), float64(max(sh.Frame.Height, 1))
	p := geom.Outline(sh.Geometry, w, h)
	vw, vh := max(1, math.Round(w/unit)), max(1, math.Round(h/unit))
	sx, sy := vw/w, vh/h
	num := func(v float64) string { return strconv.FormatInt(int64(math.Round(v)), 10) }
	var b strings.Builder
	word := func(s string) {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}
	pt := func(q model.PathPoint) { word(num(q.X*sx) + " " + num(q.Y*sy)) }
	for _, sp := range p.SubPaths {
		for _, c := range sp.Commands {
			switch c.Op {
			case model.MoveTo:
				word("M")
				pt(c.Pts[0])
			case model.LineTo:
				word("L")
				pt(c.Pts[0])
			case model.CubicTo:
				word("C")
				for _, q := range c.Pts {
					pt(q)
				}
			case model.ClosePath:
				word("Z")
			}
		}
		if f := pathFills[sp.Fill]; f != "" {
			word(f)
		}
		if sp.NoStroke {
			word("S")
		}
		word("N")
	}
	area := ""
	if ta := p.TextArea; ta != [4]float64{} {
		area = num(ta[0]*sx) + " " + num(ta[1]*sy) + " " + num(ta[2]*sx) + " " + num(ta[3]*sy)
	}
	typ, _ := geom.ODFType(sh.Geometry)
	return [4]string{"0 0 " + num(vw) + " " + num(vh), typ, area, b.String()}
}

// pathFills are the letters of the fills of the subpaths of enhanced
// paths but the normal one.
var pathFills = map[model.PathFill]string{
	model.NoPathFill: "F", model.Darken: "H", model.DarkenLess: "I", model.Lighten: "J", model.LightenLess: "K",
}

// StartLink starts the draw:a of the link a click on sh opens, which holds
// the shape in a text document or a spreadsheet, and reports whether it
// did: the caller ends it after the shape.
func StartLink(x *xmlx.Writer, sh *model.Shape) bool {
	if sh.Action.Kind != model.LinkAction {
		return false
	}
	x.Start("draw:a")
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:href", Href(sh.Action.Target))
	return true
}
