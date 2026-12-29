package odf

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// GraphicStyle is what a graphic style sets that kells reads: the outline,
// the fill and the arrowheads of shapes, the wrap of the drawings of a
// text document, and the border of its frames of pictures.
type GraphicStyle struct {
	Parent                 string
	stroke, fill           model.Opt[string] // none, solid, dash, gradient...
	strokeColor, fillColor model.Opt[model.Color]
	sideColor              model.Opt[model.Color] // draw:secondary-fill-color, of the sides of an extrusion
	fillGradient           model.Opt[string]      // the name of the draw:gradient of the fill
	gradient               *model.Gradient        // that fillGradient names, which Look finds
	fillImage, repeat      model.Opt[string]      // the name of the draw:fill-image of the fill, and how it repeats
	fillPicture            *model.Picture         // its picture, which Look finds
	// The opacity of the fill, or the name of its draw:opacity, those of
	// the outline and of a picture, and the edges a picture cuts off.
	opacity, opacityName, strokeOpacity, imageOpacity, clip model.Opt[string]
	opacityGradient                                         *model.Gradient // that opacityName names, which Look finds
	strokeWidth                                             model.Opt[int64]
	markerStart, markerEnd                                  model.Opt[string]
	// The dashes of the outline, by name, the joins and the ends of its
	// lines, and the widths of the arrowheads.
	strokeDash, join, cap            model.Opt[string]
	markerStartWidth, markerEndWidth model.Opt[int64]
	dash                             *strokeDash // that strokeDash names, which Look finds
	wrap, runThrough                 model.Opt[string]
	// How the text sits in the shape: its padding, top, bottom, left and
	// right, where from top to bottom, whether it wraps, whether the shape
	// grows to fit it or it shrinks, and its direction.
	padding                          [4]model.Opt[int64]
	vAlign, wrapOption, grow, shrink model.Opt[string]
	growWidth                        model.Opt[string]
	fitToSize, writingMode           model.Opt[string]
	// Whether its lines run down, one after the other from the right, and where from
	// left to right they are then: what the properties of the paragraphs say.
	vertical model.Opt[bool]
	hAlign   model.Opt[string]
	// Words is what it gives the text, and EvenLines whether the size of the text alone
	// gives the height of its lines, whatever its font.
	Words     TextLook
	EvenLines bool
	// Where a drawing of a text document is placed, across and down, and
	// whether the text runs along its outline.
	hPos, hRel, vPos, vRel model.Opt[string]
	contour, contourMode   model.Opt[string]
	mirror                 model.Opt[string] // of a picture
	effects                effectStyle
	// The border of a frame, fo:border, which LibreOffice draws around
	// a picture.
	Border      model.Border
	BorderWidth int64
	HasBorder   bool
}

// ReadProperties reads se, the style:graphic-properties of g or other ones that
// hold the fill of g, into it. other, when not nil, reads the children of se
// that g leaves out.
func (g *GraphicStyle) ReadProperties(x *xmlx.Reader, se xml.StartElement, other func(se xml.StartElement) error) error {
	opt := func(o *model.Opt[string], space, local string) {
		if v, ok := xmlx.Attr(se, space, local); ok {
			*o = model.Some(strings.TrimSpace(v))
		}
	}
	g.effects.read(se)
	opt(&g.stroke, NSDraw, "stroke")
	opt(&g.fill, NSDraw, "fill")
	opt(&g.fillGradient, NSDraw, "fill-gradient-name")
	opt(&g.fillImage, NSDraw, "fill-image-name")
	opt(&g.repeat, NSStyle, "repeat")
	opt(&g.opacity, NSDraw, "opacity")
	opt(&g.opacityName, NSDraw, "opacity-name")
	opt(&g.strokeOpacity, NSSVG, "stroke-opacity")
	opt(&g.imageOpacity, NSDraw, "image-opacity")
	opt(&g.clip, NSFO, "clip")
	opt(&g.markerStart, NSDraw, "marker-start")
	opt(&g.markerEnd, NSDraw, "marker-end")
	opt(&g.strokeDash, NSDraw, "stroke-dash")
	opt(&g.join, NSDraw, "stroke-linejoin")
	if v, ok := xmlx.Attr(se, NSSVG, "stroke-linejoin"); ok {
		g.join = model.Some(strings.TrimSpace(v))
	}
	opt(&g.cap, NSSVG, "stroke-linecap")
	for _, m := range []struct {
		o     *model.Opt[int64]
		local string
	}{{&g.markerStartWidth, "marker-start-width"}, {&g.markerEndWidth, "marker-end-width"}} {
		if v, ok := ParseLength(attr(se, NSDraw, m.local)); ok {
			*m.o = model.Some(max(v, 0))
		}
	}
	opt(&g.wrap, NSStyle, "wrap")
	opt(&g.runThrough, NSStyle, "run-through")
	opt(&g.vAlign, NSDraw, "textarea-vertical-align")
	opt(&g.hAlign, NSDraw, "textarea-horizontal-align")
	opt(&g.wrapOption, NSFO, "wrap-option")
	opt(&g.grow, NSDraw, "auto-grow-height")
	opt(&g.growWidth, NSDraw, "auto-grow-width")
	opt(&g.shrink, NSStyle, "shrink-to-fit")
	opt(&g.fitToSize, NSDraw, "fit-to-size")
	opt(&g.writingMode, NSStyle, "writing-mode")
	opt(&g.hPos, NSStyle, "horizontal-pos")
	opt(&g.hRel, NSStyle, "horizontal-rel")
	opt(&g.vPos, NSStyle, "vertical-pos")
	opt(&g.vRel, NSStyle, "vertical-rel")
	opt(&g.contour, NSStyle, "wrap-contour")
	opt(&g.contourMode, NSStyle, "wrap-contour-mode")
	opt(&g.mirror, NSStyle, "mirror")
	if v, ok := xmlx.Attr(se, NSLoext, "writing-mode"); ok {
		g.writingMode = model.Some(strings.TrimSpace(v))
	}
	if v, ok := ParseLength(attr(se, NSFO, "padding")); ok {
		for i := range g.padding {
			g.padding[i] = model.Some(max(v, 0))
		}
	}
	for i, side := range []string{"padding-top", "padding-bottom", "padding-left", "padding-right"} {
		if v, ok := ParseLength(attr(se, NSFO, side)); ok {
			g.padding[i] = model.Some(max(v, 0))
		}
	}
	if c, ok := ParseColor(attr(se, NSSVG, "stroke-color")); ok {
		g.strokeColor = model.Some(c)
	}
	if v, ok := ParseLength(attr(se, NSSVG, "stroke-width")); ok {
		g.strokeWidth = model.Some(max(v, 0))
	}
	if c, ok := ParseColor(attr(se, NSDraw, "fill-color")); ok {
		g.fillColor = model.Some(c)
	}
	if c, ok := ParseColor(attr(se, NSDraw, "secondary-fill-color")); ok {
		g.sideColor = model.Some(c)
	}
	border := attr(se, NSFO, "border")
	if b, ok := ParseBorder(border); ok && b.Style != model.NoBorder {
		g.Border, g.HasBorder = b, true
		for field := range strings.FieldsSeq(border) {
			if w, ok := ParseLength(field); ok {
				g.BorderWidth = w
				break
			}
		}
	}
	return x.Children(func(se xml.StartElement) error {
		if se.Name.Space != NSLoext && other != nil {
			return other(se)
		}
		return ReadLink(x, se, func(name string) *model.Color {
			switch {
			case name == "stroke" && g.strokeColor.Set:
				return &g.strokeColor.Value
			case name == "fill" && g.fillColor.Set:
				return &g.fillColor.Value
			}
			return nil
		})
	})
}

// GraphicStyles are the graphic styles of a file, named and automatic, by
// their names, with its default graphic style.
type GraphicStyles struct {
	styles     map[string]*GraphicStyle
	Default    *GraphicStyle
	dashes     map[string]strokeDash      // the draw:stroke-dash, by name
	gradients  map[string]*model.Gradient // the draw:gradient, by name
	opacities  map[string]*model.Gradient // the draw:opacity, by name
	fillImages map[string]string          // the paths of the pictures of the draw:fill-image, by name
	// Zip is the package, whose pictures Picture reads once each.
	Zip      *zipx.Reader
	pictures map[string]*model.Picture
}

// NewGraphicStyles returns graphic styles without any, of the package zr.
func NewGraphicStyles(zr *zipx.Reader) *GraphicStyles {
	return &GraphicStyles{styles: map[string]*GraphicStyle{}, Zip: zr}
}

// Add adds g, the style called name.
func (gs *GraphicStyles) Add(name string, g *GraphicStyle) { gs.styles[name] = g }

// outlineStyle ends the names of the styles of the levels of the content of slides,
// before their number, from 1.
const outlineStyle = "-outline"

// Words returns what the style called name gives the text of the paragraphs of level,
// from 0, with what the styles it inherits from and the default style give it: those of
// the content of slides have a style for each level.
func (gs *GraphicStyles) Words(name string, level int) TextLook {
	var out TextLook
	for range len(gs.styles) + model.ListLevels { // but for styles that inherit from each other
		if page, ok := strings.CutSuffix(name, outlineStyle+"1"); ok && level > 0 {
			if own := page + outlineStyle + strconv.Itoa(level+1); gs.styles[own] != nil {
				name = own
			}
			level = 0
		}
		g := gs.styles[name]
		if g == nil {
			break
		}
		out.inherit(g.Words)
		name = g.Parent
	}
	if gs.Default != nil {
		out.inherit(gs.Default.Words)
	}
	return out
}

// AddGradient reads the draw:gradient se, which styles name.
func (gs *GraphicStyles) AddGradient(x *xmlx.Reader, se xml.StartElement) {
	if gs.gradients == nil {
		gs.gradients = map[string]*model.Gradient{}
	}
	gs.gradients[attr(se, NSDraw, "name")] = readGradient(x, se)
}

// Gradient returns the gradient of the draw:gradient called name, nil when
// there is none of two stops at least.
func (gs *GraphicStyles) Gradient(name string) *model.Gradient {
	if g := gs.gradients[name]; g != nil && len(g.Stops) >= 2 {
		return g
	}
	return nil
}

// AddDash adds the draw:stroke-dash se, which styles name.
func (gs *GraphicStyles) AddDash(se xml.StartElement) {
	if gs.dashes == nil {
		gs.dashes = map[string]strokeDash{}
	}
	gs.dashes[attr(se, NSDraw, "name")] = readDash(se)
}

// Inherit gives g what base sets where g sets nothing.
func (g *GraphicStyle) Inherit(base *GraphicStyle) {
	for _, o := range []struct{ to, from *model.Opt[string] }{
		{&g.stroke, &base.stroke}, {&g.fill, &base.fill}, {&g.markerStart, &base.markerStart},
		{&g.markerEnd, &base.markerEnd}, {&g.wrap, &base.wrap}, {&g.runThrough, &base.runThrough},
		{&g.vAlign, &base.vAlign}, {&g.wrapOption, &base.wrapOption}, {&g.grow, &base.grow},
		{&g.shrink, &base.shrink}, {&g.fitToSize, &base.fitToSize}, {&g.writingMode, &base.writingMode},
		{&g.hPos, &base.hPos}, {&g.hRel, &base.hRel}, {&g.vPos, &base.vPos}, {&g.vRel, &base.vRel},
		{&g.contour, &base.contour}, {&g.contourMode, &base.contourMode}, {&g.mirror, &base.mirror},
		{&g.strokeDash, &base.strokeDash}, {&g.join, &base.join}, {&g.cap, &base.cap}, {&g.fillGradient, &base.fillGradient},
		{&g.fillImage, &base.fillImage}, {&g.repeat, &base.repeat},
		{&g.opacity, &base.opacity}, {&g.opacityName, &base.opacityName}, {&g.strokeOpacity, &base.strokeOpacity},
		{&g.imageOpacity, &base.imageOpacity}, {&g.clip, &base.clip}, {&g.hAlign, &base.hAlign}, {&g.growWidth, &base.growWidth},
	} {
		if !o.to.Set {
			*o.to = *o.from
		}
	}
	for i := range g.padding {
		if !g.padding[i].Set {
			g.padding[i] = base.padding[i]
		}
	}
	if !g.vertical.Set {
		g.vertical = base.vertical
	}
	g.Words.inherit(base.Words)
	if !g.strokeColor.Set {
		g.strokeColor = base.strokeColor
	}
	if !g.fillColor.Set {
		g.fillColor = base.fillColor
	}
	if !g.sideColor.Set {
		g.sideColor = base.sideColor
	}
	if !g.strokeWidth.Set {
		g.strokeWidth = base.strokeWidth
	}
	if !g.markerStartWidth.Set {
		g.markerStartWidth = base.markerStartWidth
	}
	if !g.markerEndWidth.Set {
		g.markerEndWidth = base.markerEndWidth
	}
	g.effects.merge(base.effects)
	if !g.HasBorder && base.HasBorder {
		g.Border, g.BorderWidth, g.HasBorder = base.Border, base.BorderWidth, true
	}
}

// Look returns what the graphic style called name sets, with what the
// styles it inherits from and the default style set.
func (gs *GraphicStyles) Look(name string) GraphicStyle {
	var out GraphicStyle
	seen := map[string]bool{}
	for name != "" && !seen[name] {
		seen[name] = true
		g := gs.styles[name]
		if g == nil {
			break
		}
		out.Inherit(g)
		name = g.Parent
	}
	if gs.Default != nil {
		out.Inherit(gs.Default)
	}
	if d, ok := gs.dashes[out.strokeDash.Value]; ok {
		out.dash = &d
	}
	return gs.Resolve(out)
}

// Fill returns the fill that the style called name gives the background of a master page,
// ok false when there is none or it sets none: that of the style of the page is it then.
func (gs *GraphicStyles) Fill(name string) (f model.Filling, ok bool) {
	if gs.styles[name] == nil {
		return f, false
	}
	look := gs.Look(name)
	look.ApplyFill(&f)
	return f, look.fill.Set
}

// Resolve returns g with the gradient, the gradient of opacity and the
// picture of its fill, which it names, as those of gs.
func (gs *GraphicStyles) Resolve(g GraphicStyle) GraphicStyle {
	g.gradient = gs.Gradient(g.fillGradient.Value)
	if o := gs.opacities[g.opacityName.Value]; o != nil && len(o.Stops) >= 2 {
		g.opacityGradient = o
	}
	if g.fill.Value == "bitmap" {
		g.fillPicture = gs.Picture(gs.fillImages[g.fillImage.Value])
	}
	return g
}

// Apply gives sh the outline of g, its dashes, joins and ends, and its
// arrowheads and their widths to a line, its fill to the other shapes,
// its mirroring to a picture, one mirrored across and turned half a turn
// being one mirrored down, and its effects but to a table or a group, the
// sides of the extrusion of a custom shape of its secondary color when it
// is not the one LibreOffice gives them.
func (g GraphicStyle) Apply(sh *model.Shape) {
	if sh.Kind != model.TableShape && sh.Kind != model.GroupShape {
		threeD := sh.ThreeD // of the geometry of a custom shape
		sh.Effects = g.effects.model()
		sh.ThreeD = threeD
	}
	if sh.Kind == model.PictureShape {
		sh.FlipH, sh.FlipV = g.Mirrored()
		if sh.FlipH && !sh.FlipV && sh.Rotation == model.FullTurn/2 {
			// Mirrored down, as LibreOffice mirrors a picture of a slide.
			sh.FlipH, sh.FlipV, sh.Rotation = false, true, 0
		}
		g.ApplyPicture(sh)
	}
	if sh.Kind == model.TextBoxShape || sh.Kind == model.DrawnShape {
		warp := sh.Text.Warp // of the geometry of Fontwork
		sh.Text = g.textFrame(sh)
		sh.Text.Warp = warp
	}
	if g.stroke.Set && g.stroke.Value != "none" {
		sh.HasLine, sh.Line, sh.LineWidth = true, g.strokeColor.Value, g.strokeWidth.Value
		if g.stroke.Value == "dash" {
			sh.Dash = model.Dash
			if g.dash != nil {
				sh.Dash = dashOf(*g.dash, sh.LineWidth)
			}
		}
		sh.Join, sh.Cap = invertName[model.LineJoin](joinNames[:], g.join.Value), invertName[model.LineCap](capNames[:], g.cap.Value)
		if g.strokeOpacity.Set {
			sh.LineTransparency = transparencyOf(g.strokeOpacity.Value)
		}
	}
	if sh.Kind == model.LineShape {
		sh.HeadEnd, sh.TailEnd = Arrowhead(g.markerStart.Value), Arrowhead(g.markerEnd.Value)
		for _, end := range []struct {
			marker string
			width  model.Opt[int64]
			size   *model.ArrowSize
		}{{g.markerStart.Value, g.markerStartWidth, &sh.HeadSize}, {g.markerEnd.Value, g.markerEndWidth, &sh.TailSize}} {
			if s, ok := markerSize(end.marker); ok {
				*end.size = s // as LibreOffice reads it, whatever its width
			} else if end.width.Set {
				end.size.Width = arrowExtent(end.width.Value, sh.LineWidth)
			}
		}
	} else {
		g.ApplyFill(&sh.Filling)
		sh.Gradient = sh.Gradient.Unturned(sh)
	}
	model.SettleOutline(sh)
	if sh.ThreeD != (model.ThreeD{}) && g.sideColor.Set && g.sideColor.Value != sideColor(sh).RGB() {
		sh.ThreeD.DepthColor = g.sideColor
	}
	if sh.Kind == model.DrawnShape && sh.Text.Warp.Preset != "" {
		unwarp(sh)
	}
}

// unwarp makes sh, a custom shape of Fontwork, the text box of WordArt it
// draws: its letters of its fill, unless they set their own color, in a
// frame of no geometry, fill nor outline.
func unwarp(sh *model.Shape) {
	if sh.HasFill {
		for _, p := range sh.Paragraphs {
			for i := range p.Runs {
				if !p.Runs[i].Format.Color.Set {
					p.Runs[i].Format.Color = model.Some(sh.Fill)
				}
			}
		}
	}
	sh.Kind, sh.Geometry = model.TextBoxShape, model.Geometry{}
	sh.Filling, sh.HasLine, sh.Line, sh.LineWidth = model.Filling{}, false, 0, 0
	model.SettleOutline(sh)
}

// sideColor returns the color of the sides of the extrusion of sh when its
// 3D look sets none, as LibreOffice gives them: that of its outline, or
// of its fill.
func sideColor(sh *model.Shape) model.Color {
	if sh.HasLine {
		return sh.Line
	}
	return sh.Fill
}

// Mirrored reports whether a picture of style g shows mirrored across and
// down: on every page, the odd ones or the even ones, as LibreOffice shows
// it on a slide.
func (g GraphicStyle) Mirrored() (horizontal, vertical bool) {
	for m := range strings.FieldsSeq(g.mirror.Value) {
		switch m {
		case "horizontal", "horizontal-on-odd", "horizontal-on-even":
			horizontal = true
		case "vertical":
			vertical = true
		}
	}
	return horizontal, vertical
}

// Wrap returns how the text flows around a floating drawing of a text
// document of style g: above and below it but where g says otherwise.
func (g GraphicStyle) Wrap() model.Wrap {
	switch g.wrap.Value {
	case "run-through":
		if g.runThrough.Value == "background" {
			return model.WrapBehind
		}
		return model.WrapInFront
	case "parallel", "left", "right", "dynamic", "biggest":
		switch {
		case g.contour.Value != "true":
			return model.WrapSquare
		case g.contourMode.Value == "outside":
			return model.WrapTight
		}
		return model.WrapThrough
	}
	return model.WrapTopBottom
}

// placeFroms are what floating drawings are placed from, by their
// style:horizontal-rel and style:vertical-rel.
var placeFroms = map[string]model.PlaceFrom{
	"paragraph": model.FromText, "paragraph-content": model.FromText, "frame": model.FromText, "frame-content": model.FromText,
	"page-content": model.FromMargin, "page": model.FromPage,
	"char": model.FromCharacter, "line": model.FromCharacter, "baseline": model.FromCharacter, "text": model.FromCharacter,
	"page-start-margin": model.FromStartMargin, "paragraph-start-margin": model.FromStartMargin,
	"frame-start-margin": model.FromStartMargin, "page-content-top": model.FromStartMargin,
	"page-end-margin": model.FromEndMargin, "paragraph-end-margin": model.FromEndMargin,
	"frame-end-margin": model.FromEndMargin, "page-content-bottom": model.FromEndMargin,
}

// placeAligns are how floating drawings are placed, by their
// style:horizontal-pos and style:vertical-pos; the others are at svg:x or
// svg:y.
var placeAligns = map[string]model.PlaceAlign{
	"left": model.PlaceStart, "top": model.PlaceStart, "center": model.PlaceCenter, "middle": model.PlaceCenter,
	"right": model.PlaceEnd, "bottom": model.PlaceEnd, "inside": model.PlaceInside, "outside": model.PlaceOutside,
}

// Placements returns where g places a floating drawing of a text document
// of the text:anchor-type anchor, across and down: on the page, from its
// edges where g says nothing, to a character, from its line.
func (g GraphicStyle) Placements(anchor string) (across, down model.Placement) {
	across = model.Placement{From: placeFroms[g.hRel.Value], Align: placeAligns[g.hPos.Value]}
	down = model.Placement{From: placeFroms[g.vRel.Value], Align: placeAligns[g.vPos.Value]}
	switch anchor {
	case "page":
		if !g.hRel.Set {
			across.From = model.FromPage
		}
		if !g.vRel.Set {
			down.From = model.FromPage
		}
	case "char":
		if !g.vRel.Set {
			down.From = model.FromCharacter
		}
	}
	return across, down
}

// Arrowhead returns the arrowhead of a marker, by the names LibreOffice
// gives them, its own and those of Office.
func Arrowhead(marker string) model.Arrowhead {
	m := strings.ToLower(DisplayName(marker))
	switch {
	case m == "":
		return model.NoArrowhead
	case strings.Contains(m, "concave"), strings.HasPrefix(m, "msarrowstealth"):
		return model.StealthArrowhead
	case strings.HasPrefix(m, "msarrowopen"):
		return model.OpenArrowhead
	case strings.Contains(m, "circle"), strings.Contains(m, "oval"):
		return model.OvalArrowhead
	case strings.Contains(m, "square"), strings.Contains(m, "diamond"):
		return model.DiamondArrowhead
	case strings.HasPrefix(m, "line"):
		return model.OpenArrowhead
	}
	return model.TriangleArrowhead
}

// ShapeKinds gives the kind of the shape each element kells reads draws.
// A frame is a text box when it holds a draw:text-box.
var ShapeKinds = map[xml.Name]model.ShapeKind{
	{Space: NSDraw, Local: "rect"}: model.DrawnShape, {Space: NSDraw, Local: "ellipse"}: model.DrawnShape,
	{Space: NSDraw, Local: "circle"}: model.DrawnShape, {Space: NSDraw, Local: "custom-shape"}: model.DrawnShape,
	{Space: NSDraw, Local: "path"}: model.DrawnShape, {Space: NSDraw, Local: "polygon"}: model.DrawnShape,
	{Space: NSDraw, Local: "polyline"}: model.DrawnShape, {Space: NSDraw, Local: "regular-polygon"}: model.DrawnShape,
	{Space: NSDraw, Local: "caption"}: model.DrawnShape,
	{Space: NSDraw, Local: "frame"}:   model.TextBoxShape, {Space: NSDraw, Local: "line"}: model.LineShape,
	{Space: NSDraw, Local: "connector"}: model.LineShape,
}

// ReadShape reads the shape se of kind: its frame, or its points for a
// line, its alternative text, and its geometry: the preset or the path of a
// custom shape, which may flip it, or that of the element. text reads into
// sh the paragraphs of its draw:text-box, or else of a text:p, text:h or
// text:list, which a line and a frame have none of; other reads another
// child of it kells keeps, such as a picture. It reports whether the shape
// holds a draw:text-box.
func ReadShape(x *xmlx.Reader, se xml.StartElement, kind model.ShapeKind, text, other func(sh *model.Shape, se xml.StartElement) error) (*model.Shape, bool, error) {
	length := func(local string) int64 {
		v, _ := ParseLength(attr(se, NSSVG, local))
		return v
	}
	sh := &model.Shape{Kind: kind}
	moves, moved := parseTransform(attr(se, NSDraw, "transform"))
	var lean float64
	if kind == model.LineShape {
		x1, y1, x2, y2 := length("x1"), length("y1"), length("x2"), length("y2")
		if moved {
			ax, ay := moves.at(float64(x1), float64(y1))
			bx, by := moves.at(float64(x2), float64(y2))
			x1, y1, x2, y2 = rounded(ax), rounded(ay), rounded(bx), rounded(by)
		}
		sh.Frame = model.Rect{X: min(x1, x2), Y: min(y1, y2), Width: max(x1, x2) - min(x1, x2), Height: max(y1, y2) - min(y1, y2)}
		sh.FlipH, sh.FlipV = x1 > x2, y1 > y2
		if se.Name.Local == "connector" {
			sh.Geometry.Preset = connectorPresets[attr(se, NSDraw, "type")]
		}
	} else {
		sh.Frame = model.Rect{X: length("x"), Y: length("y"), Width: max(length("width"), 0), Height: max(length("height"), 0)}
		if moved {
			lean = moves.put(sh)
		}
	}
	if kind == model.DrawnShape {
		sh.Geometry = elementGeometry(se, sh.Frame)
	}
	textBox := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case xml.Name{Space: NSSVG, Local: "desc"}:
			t, err := x.Text()
			sh.Alt = strings.TrimSpace(t)
			return err
		case xml.Name{Space: NSSVG, Local: "title"}:
			t, err := x.Text()
			if sh.Alt == "" {
				sh.Alt = strings.TrimSpace(t)
			}
			return err
		case xml.Name{Space: NSDraw, Local: "text-box"}:
			textBox = true
			return text(sh, se)
		case xml.Name{Space: NSDraw, Local: "enhanced-geometry"}:
			flipH, flipV := attr(se, NSDraw, "mirror-horizontal") == "true", attr(se, NSDraw, "mirror-vertical") == "true"
			sh.Rotation = model.MirroredTurn(sh.Rotation, flipH, flipV)
			sh.FlipH, sh.FlipV = sh.FlipH != flipH, sh.FlipV != flipV
			if kind != model.DrawnShape {
				return nil
			}
			if w, ok := readWarp(se); ok {
				sh.Text.Warp = w // which GraphicStyle.Apply makes a text box
			}
			if solid, ok := readExtrusion(se); ok {
				sh.ThreeD = solid.ThreeD(sh.Rotation)
			}
			equations := map[string]string{}
			err := x.Children(func(eq xml.StartElement) error {
				if eq.Name == (xml.Name{Space: NSDraw, Local: "equation"}) && len(equations) < geom.MaxGuides {
					equations[attr(eq, NSDraw, "name")] = attr(eq, NSDraw, "formula")
				}
				return nil
			})
			sh.Geometry = customGeometry(se, equations, sh.Frame)
			return err
		case xml.Name{Space: NSText, Local: "p"}, xml.Name{Space: NSText, Local: "h"}, xml.Name{Space: NSText, Local: "list"}:
			if kind != model.LineShape && kind != model.TextBoxShape {
				return text(sh, se)
			}
		default:
			if other != nil {
				return other(sh, se)
			}
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	leanPath(sh, lean)
	if len(sh.Paragraphs) == 1 && len(sh.Paragraphs[0].Runs) == 0 && sh.Paragraphs[0].Format == (model.ParagraphFormat{}) {
		sh.Paragraphs = nil // the empty paragraph of a shape without text
	}
	return sh, textBox, nil
}

// connectorPresets are the preset geometries of the draw:type of
// connectors, which draw them alike: standard, the default, bends at
// right angles. One of lines is straight but close to its ends, and a
// line one all along.
var connectorPresets = map[string]string{"": "bentConnector3", "standard": "bentConnector3", "curve": "curvedConnector3"}

// Read reads the properties of a graphic style into g: its graphic properties, with the
// list style of the text, and what its paragraph and its text properties give the text, of
// the font faces fonts.
func (gs *GraphicStyles) Read(x *xmlx.Reader, fonts map[string]string, g *GraphicStyle) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name.Space != NSStyle {
			return nil
		}
		switch se.Name.Local {
		case "graphic-properties":
			return g.ReadProperties(x, se, func(se xml.StartElement) (err error) {
				if se.Name == (xml.Name{Space: NSText, Local: "list-style"}) {
					g.Words.List, err = ReadListStyle(x, fonts, gs.Picture)
				}
				return err
			})
		case "paragraph-properties":
			ReadParagraphProperties(se, &g.Words.Paragraph)
			if v := attr(se, NSStyle, "writing-mode"); v != "" {
				g.vertical = model.Some(v == "tb-rl" || v == "tb")
			}
			g.EvenLines = evenLines(se)
		case "text-properties":
			auto := attr(se, NSStyle, "use-window-font-color") == "true"
			err := ReadTextProperties(x, se, fonts, &g.Words.Run)
			if auto {
				g.Words.Auto, g.Words.Run.Color = true, model.Opt[model.Color]{}
			}
			return err
		}
		return nil
	})
}

// Text returns the alignment and the color g gives the text of the shape
// sh, on a page of the given background: left where it sets none, and an
// automatic color.
func (g GraphicStyle) Text(sh *model.Shape, background model.Filling) (model.Align, model.Color) {
	color := g.Words.Run.Color
	if !color.Set {
		color.Value = model.AutoColor(sh.Filling, background)
	}
	return g.Words.Paragraph.Align.Value, color.Value
}

// ReadImage reads the draw:image se of a frame, sh, of the package zr,
// which makes it a picture: held in the package, or linked to.
func ReadImage(zr *zipx.Reader, sh *model.Shape, se xml.StartElement) error {
	if se.Name != (xml.Name{Space: NSDraw, Local: "image"}) || sh.Kind != model.TextBoxShape {
		return nil
	}
	href := strings.TrimPrefix(attr(se, NSXLink, "href"), "./")
	switch {
	case href != "" && zr.File(href) != nil:
		data, err := zr.ReadFile(href)
		if err != nil {
			return err
		}
		if pic, err := model.DecodePicture(data); err == nil {
			sh.Kind, sh.Picture = model.PictureShape, pic
		}
	case href != "" && !strings.HasPrefix(href, "Pictures/"):
		sh.Kind, sh.PictureLink = model.PictureShape, Unhref(href)
	}
	return nil
}

// textFrame returns how g says the text sits in a shape, its unset fields
// those of the shape's kind.
func (g GraphicStyle) textFrame(sh *model.Shape) model.TextFrame {
	var f model.TextFrame
	if p := g.padding; sh.Placeholder != model.NoPlaceholder || p[0].Set || p[1].Set || p[2].Set || p[3].Set {
		in := model.DefaultInsets
		if sh.Placeholder != model.NoPlaceholder {
			in = model.Insets{} // those of Impress
		}
		for i, v := range []*int64{&in.Top, &in.Bottom, &in.Left, &in.Right} {
			if p[i].Set {
				*v = p[i].Value
			}
		}
		f.Insets = model.Some(in)
	}
	switch g.vAlign.Value {
	case "top", "justify":
		f.Anchor = model.Some(model.VAlignTop)
	case "middle":
		f.Anchor = model.Some(model.VAlignMiddle)
	case "bottom":
		f.Anchor = model.Some(model.VAlignBottom)
	}
	f.NoWrap = g.wrapOption.Value == "no-wrap"
	if sh.Kind == model.TextBoxShape { // which wraps unless it grows
		f.NoWrap = g.growWidth.Value == "true"
	}
	switch {
	case g.shrink.Value == "true" || g.fitToSize.Value == "shrink-to-fit":
		f.AutoFit = model.ShrinkText
	case g.grow.Value == "true":
		f.AutoFit = model.GrowShape
	}
	switch g.writingMode.Value {
	case "tb-rl90", "tb-rl", "tb":
		f.Direction = model.Vertical
	case "bt-lr":
		f.Direction = model.Vertical270
	}
	if g.vertical.Value && f.Direction == model.Horizontal {
		// Its insets and its place are those on the page.
		f.Direction = model.Vertical
		if in := f.Insets.Value; f.Insets.Set {
			f.Insets.Value = model.Insets{Left: in.Top, Top: in.Right, Right: in.Bottom, Bottom: in.Left}
		}
		switch f.Anchor = (model.Opt[model.VAlign]{}); g.hAlign.Value {
		case "right":
			f.Anchor = model.Some(model.VAlignTop)
		case "center":
			f.Anchor = model.Some(model.VAlignMiddle)
		case "left":
			f.Anchor = model.Some(model.VAlignBottom)
		}
	}
	return f
}

// ApplyFill gives f the fill of g: its color, gradient, pattern or
// picture, and its transparency.
func (g GraphicStyle) ApplyFill(f *model.Filling) {
	if g.fill.Set && g.fill.Value != "none" {
		f.HasFill, f.Fill = true, g.fillColor.Value
		switch {
		case g.fill.Value == "gradient" && g.gradient != nil:
			f.Gradient = g.gradient.Clone()
			f.Fill = f.Gradient.Stops[0].Color
		case g.fill.Value == "bitmap" && g.fillPicture != nil:
			tiled := g.repeat.Value != "stretch" && g.repeat.Value != "no-repeat" // repeated unless set
			if p, ok := model.PatternTile(g.fillPicture, g.fillColor); ok && tiled {
				f.Pattern, f.Fill = p, p.Foreground
			} else {
				f.FillPicture = &model.PictureFill{Picture: g.fillPicture, Tiled: tiled}
			}
		}
		f.FillTransparency = transparencyOf(g.opacity.Value)
		o := g.opacityGradient
		switch {
		case f.FillTransparency > 0:
			o = nil // LibreOffice takes the opacity of the whole first, unless it is 100%
		case o != nil && f.Pattern == nil && f.FillPicture == nil && f.Gradient == nil:
			f.Gradient = o.Clone() // one of the color of the fill
			for i := range f.Gradient.Stops {
				f.Gradient.Stops[i].Color = f.Fill
			}
		case o != nil:
			f.FillTransparency = o.Stops[0].Transparency
		}
		if gr := f.Gradient; gr != nil {
			// Its stops take the transparency of the fill, or that of the
			// gradient of opacity, which runs as the gradient does: of its
			// stops at the same places, or else where they are.
			same := o != nil && len(o.Stops) == len(gr.Stops)
			for i := range gr.Stops {
				same = same && math.Abs(o.Stops[i].Position-gr.Stops[i].Position) < 1e-6
			}
			for i := range gr.Stops {
				switch {
				case o == nil:
					gr.Stops[i].Transparency = f.FillTransparency
				case same:
					gr.Stops[i].Transparency = o.Stops[i].Transparency
				default:
					gr.Stops[i].Transparency = transparencyAt(o, gr.Stops[i].Position)
				}
			}
			f.FillTransparency = 0
		}
	}
}
