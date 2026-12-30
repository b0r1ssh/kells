package odf

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/extrusion"
	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// look is what a graphic style of shapes sets: shapes of the same look
// share one. A drawing of a text document is placed in its text, as its
// wrap and its anchor say.
type look struct {
	kind         model.ShapeKind
	paint        Paint
	head, tail   model.Arrowhead
	sizes        [2]model.ArrowSize // of the arrowheads, at the start and the end
	inText       bool
	wrap         model.Wrap
	across, down model.Placement
	text         model.TextFrame // of a text box, a rectangle or an ellipse
	align        model.Align     // of its text that does not wrap, which goes past its edges from there
	flipH, flipV bool            // of a picture
	picture      PictureLook
	effects      model.Effects
	// Of an extruded custom shape: the color of its sides, and whether it
	// is a metal of Office, an extension of LibreOffice.
	extruded, msMetal bool
	sides             model.Color
	// Of Fontwork, whose fill colors its letters, those its style sets.
	fontwork bool
	letters  letters
	parent   string // the style that gives what it does not set, "" for the default one
}

// FrameStyle is the style of the frames of LibreOffice Writer. The text of
// a drawing whose style is based on it is text of the document, with its
// styles, its pictures and its fields; that of the others has none of them.
const FrameStyle = "Frame"

// inFrame reports whether sh, a drawing of a text document, holds text of
// the document: any but one turned or bent with it, which that of a frame
// is not.
func inFrame(sh *model.Shape) bool {
	return sh.Rotation == 0 && !fontwork(sh) && (sh.Kind == model.TextBoxShape || sh.Kind == model.DrawnShape && len(sh.Paragraphs) > 0)
}

// Paint is the fill and the outline of a shape, which its style sets; a
// line has no fill.
type Paint struct {
	line      bool
	hasFill   bool
	fill      model.Color
	gradient  string // the key of the gradient that fills it
	pattern   model.PatternFill
	patterned bool
	picture   *model.Picture // of its picture fill, tiled or not
	tiled     bool
	// The transparency of the fill, of the stops of its gradient by their
	// key when they differ, and of the outline.
	fillTransparency float64
	opacity          string
	lineTransparency float64
	hasLine          bool
	stroke           model.Color
	width            int64
	dash             model.LineDash
	join             model.LineJoin
	cap              model.LineCap
}

// PaintOf returns the paint of sh.
func PaintOf(sh *model.Shape) Paint {
	p := Paint{line: sh.Kind == model.LineShape}
	if !p.line {
		p = FillPaint(&sh.Filling)
	}
	p.hasLine = sh.HasLine
	if sh.HasLine {
		p.stroke, p.width, p.dash, p.join, p.cap = sh.Line, sh.LineWidth, sh.Dash, sh.Join, sh.Cap
		p.lineTransparency = sh.LineTransparency
	}
	return p
}

// FillPaint returns the paint of the fill f, of a shape or a background.
func FillPaint(f *model.Filling) Paint {
	var p Paint
	if !f.HasFill {
		return p
	}
	p.hasFill, p.fill, p.fillTransparency = true, f.Fill, f.FillTransparency
	switch {
	case f.Gradient != nil:
		p.gradient = gradientKey(f.Gradient)
		p.fillTransparency = 0
		if t, same := uniform(f.Gradient); same {
			p.fillTransparency = t
		} else {
			p.opacity = opacityKey(f.Gradient)
		}
	case f.Pattern != nil:
		p.pattern, p.patterned = *f.Pattern, true
	case f.FillPicture != nil && f.FillPicture.Picture != nil:
		p.picture, p.tiled = f.FillPicture.Picture, f.FillPicture.Tiled
	}
	return p
}

func lookOf(sh *model.Shape, inText bool) look {
	l := look{kind: sh.Kind, paint: PaintOf(sh), inText: inText, effects: EffectsOf(sh)}
	if solid, _, ok := extrusionOf(sh); ok {
		l.extruded, l.msMetal, l.sides = true, solid.Metal && solid.MSMetal, sideColor(sh)
		if sh.ThreeD.DepthColor.Set {
			l.sides = sh.ThreeD.DepthColor.Value
		}
	}
	if sh.Kind == model.TextBoxShape || sh.Kind == model.DrawnShape {
		l.kind = model.DrawnShape // what tells them apart: text boxes and lines
		if sh.Kind == model.TextBoxShape {
			l.kind = model.TextBoxShape
		}
		l.text = sh.Text
		if sh.Text.NoWrap && len(sh.Paragraphs) > 0 {
			l.align = model.ShapeParagraph(sh, sh.Paragraphs[0]).Format.Align.Value
		}
	}
	if fontwork(sh) {
		var c model.Color
		c, l.letters = lettersOf(sh)
		l.kind, l.fontwork = model.DrawnShape, true
		l.paint = Paint{hasFill: true, fill: c}
	}
	if sh.Kind == model.PictureShape {
		l.picture = PictureLookOf(sh)
		l.flipH, l.flipV = sh.FlipH, sh.FlipV
		if !inText { // as PictureRotation turns it
			l.flipH, l.flipV = sh.FlipH != sh.FlipV, false
		}
	}
	if sh.Kind == model.LineShape {
		l.head, l.tail = sh.HeadEnd, sh.TailEnd
		l.sizes = [2]model.ArrowSize{sh.HeadSize, sh.TailSize}
	}
	if inText {
		l.wrap, l.across, l.down = sh.Wrap, sh.Across, sh.Down
		if inFrame(sh) {
			l.parent = FrameStyle
		}
	}
	return l
}

// Graphics names the graphic styles of shapes, prefix and gr1, gr2...,
// one per look, and the markers their arrowheads need. Those of the
// drawings of a text document place them in its text.
type Graphics struct {
	theme   *model.Theme
	prefix  string
	inText  bool
	names   map[look]string
	order   []look
	markers map[marker]bool
	dashes  map[model.LineDash]bool
	// The gradients, by key, named in their order, and their opacities.
	gradientNames map[string]string
	gradients     []namedGradient
	opacityNames  map[string]string
	opacities     []namedGradient
	// pictures holds the pictures of fills, whose draw:fill-image are
	// named by their path, in their order; tiles the pictures of patterns.
	pictures   *Pictures
	imageNames map[string]string
	images     []namedImage
	tiles      map[model.PatternFill]*model.Picture
}

// namedGradient is a gradient of a draw:gradient, and its name.
type namedGradient struct {
	name     string
	gradient *model.Gradient
}

// NewGraphics returns the graphic styles of the shapes of a file of theme t,
// or of the drawings of a text document when inText, named after prefix.
func NewGraphics(t *model.Theme, prefix string, inText bool, pictures *Pictures) *Graphics {
	return &Graphics{theme: t, prefix: prefix, inText: inText, names: map[look]string{}, markers: map[marker]bool{}, dashes: map[model.LineDash]bool{},
		gradientNames: map[string]string{}, opacityNames: map[string]string{}, pictures: pictures, imageNames: map[string]string{}, tiles: map[model.PatternFill]*model.Picture{}}
}

// Add gives sh a graphic style.
func (g *Graphics) Add(sh *model.Shape) {
	l := lookOf(sh, g.inText)
	if g.names[l] == "" {
		g.names[l] = g.prefix + "gr" + strconv.Itoa(len(g.order)+1)
		g.order = append(g.order, l)
	}
	for i, a := range []model.Arrowhead{l.head, l.tail} {
		if a != model.NoArrowhead {
			g.markers[marker{a, l.sizes[i]}] = true
		}
	}
	g.AddPaint(sh)
}

// AddPaint keeps the dashes and the gradient of the paint of sh, which
// WriteDrawStyles writes.
func (g *Graphics) AddPaint(sh *model.Shape) {
	p := PaintOf(sh)
	if p.hasLine && p.dash != model.SolidLine {
		g.dashes[p.dash] = true
	}
	if !p.line {
		g.AddFill(&sh.Filling)
	}
}

// AddFill keeps the gradient, the gradient of opacity and the picture of
// the fill f, of a shape or a background, which WriteDrawStyles writes.
func (g *Graphics) AddFill(f *model.Filling) {
	p := FillPaint(f)
	if p.gradient != "" && g.gradientNames[p.gradient] == "" {
		name := "Gradient_20_" + g.prefix + strconv.Itoa(len(g.gradients)+1)
		g.gradientNames[p.gradient] = name
		g.gradients = append(g.gradients, namedGradient{name, f.Gradient})
	}
	if p.opacity != "" && g.opacityNames[p.opacity] == "" {
		name := "Transparency_20_" + g.prefix + strconv.Itoa(len(g.opacities)+1)
		g.opacityNames[p.opacity] = name
		g.opacities = append(g.opacities, namedGradient{name, f.Gradient})
	}
	if href := g.fillImage(p); href != "" && g.imageNames[href] == "" {
		name := "Bitmap_20_" + g.prefix + strconv.Itoa(len(g.images)+1)
		g.imageNames[href] = name
		g.images = append(g.images, namedImage{name, href})
	}
}

// fillImage returns the path of the picture that p fills with, its pattern
// drawn as a tile, "" for none.
func (g *Graphics) fillImage(p Paint) string {
	pic := p.picture
	if p.patterned {
		if g.tiles[p.pattern] == nil {
			g.tiles[p.pattern] = p.pattern.Tile()
		}
		pic = g.tiles[p.pattern]
	}
	if pic == nil || g.pictures == nil {
		return ""
	}
	return g.pictures.Name(pic)
}

// WritePaint writes the outline and the fill p sets, or none, those of a
// line but its fill, the gradients and dashes AddPaint kept: WriteLinks
// writes the links of their colors.
func (g *Graphics) WritePaint(x *xmlx.Writer, p Paint) {
	if p.hasLine {
		if p.dash != model.SolidLine {
			x.Attr("draw:stroke", "dash")
			x.Attr("draw:stroke-dash", dashStyles[p.dash].name)
		} else {
			x.Attr("draw:stroke", "solid")
		}
		x.Attr("svg:stroke-color", Color(p.stroke))
		x.Attr("svg:stroke-width", Length(p.width))
		WriteEnds(x, p.join, p.cap)
		if p.lineTransparency > 0 {
			x.Attr("svg:stroke-opacity", Opacity(p.lineTransparency))
		}
	} else {
		x.Attr("draw:stroke", "none")
	}
	if !p.line {
		g.WriteFill(x, p)
	}
}

// WriteEnds writes the corners join and the ends cap of an outline, where it
// sets them.
func WriteEnds(x *xmlx.Writer, join model.LineJoin, cap model.LineCap) {
	if join != model.DefaultJoin {
		x.Attr("draw:stroke-linejoin", joinNames[join])
	}
	if cap != model.DefaultCap {
		x.Attr("svg:stroke-linecap", capNames[cap])
	}
}

// WriteFill writes the fill p sets, or none, and its transparency, the
// gradients and pictures AddFill kept: WriteLinks writes the link of its color.
func (g *Graphics) WriteFill(x *xmlx.Writer, p Paint) {
	href := g.fillImage(p)
	switch {
	case p.gradient != "":
		x.Attr("draw:fill", "gradient")
		x.Attr("draw:fill-gradient-name", g.gradientNames[p.gradient])
	case href != "":
		// A pattern is its tile repeated at its own size, as LibreOffice
		// writes one of Office, its color its foreground.
		x.Attr("draw:fill", "bitmap")
		if p.patterned {
			x.Attr("draw:fill-color", Color(p.fill))
		}
		x.Attr("draw:fill-image-name", g.imageNames[href])
		x.Attr("draw:fill-image-width", "0cm")
		x.Attr("draw:fill-image-height", "0cm")
		if p.tiled || p.patterned {
			x.Attr("style:repeat", "repeat")
		} else {
			x.Attr("style:repeat", "stretch")
		}
	case p.hasFill:
		x.Attr("draw:fill", "solid")
		x.Attr("draw:fill-color", Color(p.fill))
	default:
		x.Attr("draw:fill", "none")
	}
	switch {
	case !p.hasFill:
	case p.opacity != "":
		x.Attr("draw:opacity-name", g.opacityNames[p.opacity])
	case p.fillTransparency > 0:
		x.Attr("draw:opacity", Opacity(p.fillTransparency))
	}
}

// WriteLinks writes, after the attributes of the properties that WritePaint or
// WriteFill wrote p in, the links of its colors to the theme.
func (g *Graphics) WriteLinks(x *xmlx.Writer, p Paint) {
	if p.hasLine {
		WriteLink(x, "stroke", p.stroke)
	}
	if p.hasFill && p.gradient == "" && (p.patterned || g.fillImage(p) == "") {
		WriteLink(x, "fill", p.fill)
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
		if l.parent != "" {
			x.Attr("style:parent-style-name", l.parent)
		}
		x.Start("style:graphic-properties")
		g.WritePaint(x, l.paint)
		WriteEffects(x, l.effects)
		if l.parent == FrameStyle && l.kind == model.TextBoxShape {
			writeFrame(x, l.paint, l.effects.Shadow)
		}
		if l.extruded {
			x.Attr("draw:secondary-fill-color", Color(l.sides))
		}
		for i, end := range []struct {
			attr string
			head model.Arrowhead
		}{{"draw:marker-start", l.head}, {"draw:marker-end", l.tail}} {
			if end.head != model.NoArrowhead {
				x.Attr(end.attr, marker{end.head, l.sizes[i]}.name())
				x.Attr(end.attr+"-width", Length(markerWidth(l.sizes[i].Width, l.paint.width)))
			}
		}
		if l.kind == model.TextBoxShape || l.kind == model.DrawnShape {
			writeTextFrame(x, l.kind, l.text)
			if l.text.NoWrap && l.text.Direction == model.Horizontal {
				x.Attr("draw:textarea-horizontal-align", textAligns[l.align])
			}
			if l.inText && !l.text.NoWrap {
				x.Attr("fo:wrap-option", "wrap") // which shapes do unless told otherwise but in a text document
			}
		}
		l.picture.Write(x)
		if m := Mirror(l.flipH, l.flipV); m != "" {
			x.Attr("style:mirror", m)
		}
		if l.inText {
			WritePlace(x, l.wrap, l.across, l.down)
		}
		g.WriteLinks(x, l.paint)
		x.End()
		if l.fontwork {
			g.writeLetters(x, l.letters)
		}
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

// writeFrame writes the outline of p and the shadow s as the border and the
// shadow of a frame of a text document, which LibreOffice draws in place of
// those of a shape.
func writeFrame(x *xmlx.Writer, p Paint, s model.Shadow) {
	if p.hasLine {
		style := "dashed"
		switch p.dash {
		case model.SolidLine:
			style = "solid"
		case model.Dot, model.ShortDot:
			style = "dotted"
		}
		x.Attr("fo:border", Border(p.width, style, p.stroke))
	}
	if s.Kind == model.OuterShadow {
		dx, dy := s.Offset()
		x.Attr("style:shadow", Color(model.Mix(s.Color, 0xFFFFFF, 1-s.Transparency))+" "+Length(dx)+" "+Length(dy))
	}
}

// Border returns the fo:border of a line of width, in EMU, of style, solid,
// dashed or dotted, and of color c: one of no width, the thinnest line, is as
// LibreOffice writes that, which draws no border of no width.
func Border(width int64, style string, c model.Color) string {
	return strconv.FormatFloat(max(float64(width)/model.Point, 0.06), 'f', -1, 64) + "pt " + style + " " + Color(c)
}

// writeTextFrame writes how the text sits in a shape of kind, a text box
// or a rectangle, of text frame f: where from top to bottom, whether the
// shape grows to fit it or it shrinks, the space between the edges of the
// shape and the text, which PowerPoint gives a shape of an odp file that
// sets none, whether it wraps and its direction.
func writeTextFrame(x *xmlx.Writer, kind model.ShapeKind, f model.TextFrame) {
	insets, anchor := model.TextLayout(&model.Shape{Kind: kind, Text: f})
	x.Attr("draw:auto-grow-height", strconv.FormatBool(f.AutoFit == model.GrowShape))
	if kind == model.TextBoxShape { // whose text wraps unless it grows
		x.Attr("draw:auto-grow-width", strconv.FormatBool(f.NoWrap))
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

// Extruded reports whether the graphic styles are those of extruded
// custom shapes, whose geometries take attributes of the namespace dr3d,
// which the part then declares.
func (g *Graphics) Extruded() bool {
	for _, l := range g.order {
		if l.extruded {
			return true
		}
	}
	return false
}

// WriteDrawStyles writes in office:styles the markers the arrowheads of
// the shapes of gs need and the dashes of their outlines, each once, and
// the gradients and the pictures that fill them.
func WriteDrawStyles(x *xmlx.Writer, gs ...*Graphics) {
	var heads []marker
	for _, g := range gs {
		for m := range g.markers {
			heads = append(heads, m)
		}
	}
	slices.SortFunc(heads, func(a, b marker) int { return a.index() - b.index() })
	for _, m := range slices.Compact(heads) {
		writeMarker(x, m)
	}
	var dashes []model.LineDash
	for _, g := range gs {
		for d := range g.dashes {
			dashes = append(dashes, d)
		}
	}
	slices.Sort(dashes)
	for _, d := range slices.Compact(dashes) {
		writeDash(x, d)
	}
	for _, g := range gs {
		for _, n := range g.gradients {
			writeGradient(x, n.name, n.gradient)
		}
		for _, n := range g.opacities {
			writeOpacity(x, n.name, n.gradient)
		}
		for _, n := range g.images {
			writeFillImage(x, n)
		}
	}
}

// FillImaged reports whether the graphic styles of gs fill shapes with
// pictures, whose draw:fill-image office:styles holds, and its part then
// declares the namespace of their links, xlink.
func FillImaged(gs ...*Graphics) bool {
	for _, g := range gs {
		if len(g.images) > 0 {
			return true
		}
	}
	return false
}

// WriteHidden writes the attribute of the element of sh, hidden, that keeps
// it from showing: one OpenOffice adds to those of ODF 1.3. A frame of a text
// document has none.
func WriteHidden(x *xmlx.Writer, sh *model.Shape) {
	if sh.Hidden {
		x.Attr("xmlns:drawooo", NSDrawOOo)
		x.Attr("drawooo:display", "none")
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
// draw:text-box; a shape of a preset geometry, and in a text document a text
// box of a group, which holds no frames, or a hidden one, which a frame is
// not, as a draw:custom-shape holding its paragraphs, which wraps their text,
// as LibreOffice writes them, its geometry in units of unit EMU, DrawUnit or
// TextUnit; a line as a draw:line between its points, or as a draw:connector,
// of the glue points of the shapes it joins by the IDs ids gives them; each
// with its ID, whether it is hidden, and its alternative text where ODF puts
// it. place, when not nil, writes after its
// style the attributes that place it: text:anchor-type and draw:z-index in a
// text document, table:end-cell-address and the like in a spreadsheet. at
// tells whether it stands at the position of its frame, which a shape in the
// line of the text does not: it writes its position only when it is turned,
// as LibreOffice does. events, when not nil, writes its office:event-listeners
// where ODF puts them. text writes its paragraphs, as ShapeParagraph shows
// them.
func WriteShape(x *xmlx.Writer, sh *model.Shape, style string, place, events func(), at bool, unit float64, ids map[*model.Shape]string, text func()) {
	f := sh.Frame
	// Fontwork is a custom shape too.
	frame := sh.Kind == model.TextBoxShape && !fontwork(sh) && (unit != TextUnit || place != nil && !sh.Hidden)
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
			WriteHidden(x, sh)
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
			WriteHidden(x, sh)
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
	if frame {
		element = "draw:frame"
	}
	solid, rotation, extruded := extrusionOf(sh) // which turns the shape too
	x.Start(element)
	x.Attr("draw:style-name", style)
	WriteHidden(x, sh)
	place()
	WriteID(x, sh, ids)
	if at || rotation != 0 {
		WritePosition(x, f, rotation)
	}
	x.Attr("svg:width", Length(f.Width))
	x.Attr("svg:height", Length(f.Height))
	if frame {
		x.Start("draw:text-box")
		if unit == TextUnit { // where a frame says that it grows with its text
			if sh.Text.AutoFit == model.GrowShape {
				x.Attr("fo:min-height", Length(f.Height))
			}
			if sh.Text.NoWrap {
				x.Attr("fo:min-width", Length(f.Width))
			}
		}
	} else {
		WriteDesc(x, sh) // a custom shape has its description and events before its text
		events()
	}
	text()
	if frame {
		x.End()
		events() // a frame after its content, before its description
		WriteDesc(x, sh)
	} else {
		writeGeometry(x, sh, unit, solid, extruded)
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

// textBoxType is the draw:type of the custom shapes that are text boxes, by
// the number of those of the binary formats, as LibreOffice names them.
const textBoxType = "mso-spt202"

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
// LibreOffice knows its preset, or "non-primitive" for a path; or that
// of its Fontwork when its text is warped; with its extrusion solid when
// extruded.
func writeGeometry(x *xmlx.Writer, sh *model.Shape, unit float64, solid extrusion.Extrusion, extruded bool) {
	x.Start("draw:enhanced-geometry")
	if extruded {
		writeExtrusion(x, solid)
	}
	if sh.FlipH {
		x.Attr("draw:mirror-horizontal", "true")
	}
	if sh.FlipV {
		x.Attr("draw:mirror-vertical", "true")
	}
	if fontwork(sh) {
		writeFontwork(x, sh)
		x.End()
		return
	}
	g, ok := geometries[sh.Geometry.Preset]
	if !ok || sh.Geometry.Path != nil {
		g, ok = enhanced(sh, unit), false
	}
	if sh.Kind == model.TextBoxShape {
		g[1] = textBoxType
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
