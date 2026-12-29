package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Slide is a slide of a presentation: it has a layout, whose placeholders it
// fills and whose look it takes, shapes in front of those of its layout and of its
// master, and a background when it takes none from them.
type Slide struct {
	page
	model *model.Slide
}

// wrapSlide returns s, a slide of pres.
func wrapSlide(s *model.Slide, pres *model.Presentation) *Slide {
	return &Slide{page: page{of: s, pres: pres}, model: s}
}

// SetName sets the name of the slide, "" at first, which Impress shows under it, and
// PowerPoint shows its macros only.
func (s *Slide) SetName(name string) { s.model.Name = name }

// Name returns the name of the slide, "" when it has none.
func (s *Slide) Name() string { return s.model.Name }

// page is what shapes are drawn on: a slide, a layout or a master. It has the
// methods of its shapes and of its background.
type page struct {
	of   model.Page
	pres *model.Presentation
}

// shapes returns the shapes of the page, to change them.
func (pg page) shapes() *[]*model.Shape {
	shapes, _ := pg.of.Drawn()
	return shapes
}

// background returns the background of the page, to change it.
func (pg page) background() *model.Filling {
	_, background := pg.of.Drawn()
	return background
}

// add adds sh in front of the shapes of the page, and returns it.
func (pg page) add(sh *model.Shape) *Shape {
	shapes := pg.shapes()
	*shapes = append(*shapes, sh)
	return pg.shape(sh)
}

// ShapeKind is the kind of a shape: one of those below, or of the preset
// geometries, RightArrow and the others.
type ShapeKind int

// The kinds of shapes.
const (
	TextBox         ShapeKind = iota // text, without fill nor outline
	Rectangle                        //
	Ellipse                          //
	Line                             // a straight line, which shows no text
	Picture                          // a picture, which shows no text
	TableFrame                       // a table, its text in its cells
	Group                            // shapes grouped, which move as one
	Freeform                         // a shape of a path, which holds text
	ElbowConnector                   // a line that bends at right angles, which may join shapes
	CurvedConnector                  // a curved line, which may join shapes
)

// String returns "text box", "rectangle", "ellipse", "line", "picture",
// "table", "group", "freeform", "elbow connector", "curved connector", or
// the name of a preset in words: "right arrow" for RightArrow.
func (k ShapeKind) String() string {
	switch k {
	case TextBox:
		return "text box"
	case Rectangle:
		return "rectangle"
	case Ellipse:
		return "ellipse"
	case Line:
		return "line"
	case Picture:
		return "picture"
	case TableFrame:
		return "table"
	case Group:
		return "group"
	case Freeform:
		return "freeform"
	case ElbowConnector:
		return "elbow connector"
	case CurvedConnector:
		return "curved connector"
	}
	if k >= AccentBorderCallout1 && int(k-AccentBorderCallout1) < len(presets) {
		return presets[k-AccentBorderCallout1].words
	}
	return fmt.Sprintf("ShapeKind(%d)", int(k))
}

// Point is a position on a slide, from its top left corner.
type Point struct {
	X, Y Length
}

// The widths of the outlines and of the lines of new shapes, as in PowerPoint.
var (
	shapeWidth = Pt(1)
	lineWidth  = Pt(0.75)
)

// shape returns sh, a shape of the page out of its groups.
func (pg page) shape(sh *model.Shape) *Shape {
	return &Shape{themed: pg.themed(), model: sh, in: pg.shapes(), pres: pg.pres}
}

func (pg page) themed() themed { return themed{file: &pg.pres.File, page: pg.of} }

// AddShape adds a shape of kind kind, in frame, in front of the others: a
// rectangle, an ellipse or another shape of a preset geometry, filled in the
// first accent color of the theme, blue at first, with a darker outline, as
// PowerPoint makes them; an empty text box; or a line across frame, from its
// top left to its bottom right. A kind kells does not know adds a rectangle,
// as do Picture and TableFrame, which AddPicture and AddTable add. A negative
// width or height counts as zero.
func (pg page) AddShape(kind ShapeKind, frame Rect) *Shape {
	return pg.add(newShape(kind, frame, pg.themed().theme()))
}

// newShape returns a shape of kind in frame, as AddShape adds it where the
// theme is theme.
func newShape(kind ShapeKind, frame Rect, theme *model.Theme) *model.Shape {
	accent := theme.At(model.Accent1)
	sh := &model.Shape{Frame: modelRect(frame)}
	switch kind {
	case TextBox:
		sh.Kind = model.TextBoxShape
	case Line, ElbowConnector, CurvedConnector:
		sh.Kind = model.LineShape
		sh.Line, sh.LineWidth, sh.HasLine = accent, int64(lineWidth), true
		switch kind {
		case ElbowConnector:
			sh.Geometry.Preset = elbowPreset
		case CurvedConnector:
			sh.Geometry.Preset = curvedPreset
		}
	default:
		sh.Kind = model.DrawnShape
		sh.Geometry.Preset, _ = presetOf(kind)
	}
	if sh.Kind == model.DrawnShape {
		sh.Fill, sh.HasFill = accent, true
		sh.Line, sh.LineWidth, sh.HasLine = accent.Changed(model.Shaded, model.Whole/2), int64(shapeWidth), true
	}
	return sh
}

// textLines returns the paragraphs of text, one per line.
func textLines(text string) []*model.Paragraph {
	var ps []*model.Paragraph
	for line := range strings.SplitSeq(normalizeNewlines(text), "\n") {
		ps = append(ps, newParagraph(line))
	}
	return ps
}

// AddLine adds a straight line from start to end, in front of the other
// shapes, in the first accent color of the theme as PowerPoint draws lines,
// without arrowheads.
func (pg page) AddLine(start, end Point) *Shape {
	sh := pg.AddShape(Line, Rect{})
	sh.setEndpoints(start, end)
	return sh
}

// AddTextBox adds a text box of frame, in front of the other shapes,
// holding text: one paragraph per line. A negative width or height counts
// as zero.
func (pg page) AddTextBox(frame Rect, text string) *Shape {
	sh := pg.AddShape(TextBox, frame)
	sh.model.Paragraphs = textLines(text)
	return sh
}

// Shapes returns the shapes of the slide, of the layout or of the master, from
// back to front: its own, its placeholders among them, not those it shows behind
// them from its layout and its master.
func (pg page) Shapes() []*Shape {
	shapes := make([]*Shape, len(*pg.shapes()))
	for i, sh := range *pg.shapes() {
		shapes[i] = pg.shape(sh)
	}
	return shapes
}

// Shape is a shape of a slide, of a layout or of a master, or a drawing of a
// document or a sheet: a text box, a rectangle, an ellipse or another shape of a
// preset geometry, a line, a picture, a table or a group of shapes. Text boxes and
// the shapes of a preset geometry hold paragraphs of text; a table holds them in its
// cells.
//
// A placeholder takes what it does not have itself, its place, its look and the format
// of its text, from that of its layout, then of its master, and follows their changes.
// Its methods give what it shows; those that set or remove something give it its own.
type Shape struct {
	themed
	model *model.Shape
	doc   *model.Document // the document of a drawing, nil on a slide
	sheet *model.Sheet    // the sheet of a drawing, nil on a slide
	// in is the list that holds the shape, back to front: the shapes of
	// its page, the drawings of its sheet or the shapes of its group; nil
	// for a drawing of the text of a document, which its Z orders.
	in *[]*model.Shape
	// group is the group the shape is a shape of, nil for none.
	group *model.Shape
	// pres is the presentation of a shape of a page, nil for the others.
	pres *model.Presentation
}

// shown returns the shape with the look it shows: a placeholder takes what it has
// none of itself from those of its layout and of its master.
func (sh *Shape) shown() *model.Shape { return sh.pres.Shown(sh.page, sh.model) }

// restyle has change change part of the look of the shape, that it shows: a
// placeholder then has it itself.
func (sh *Shape) restyle(part model.Clears, change func(m *model.Shape)) {
	sh.pres.Restyle(sh.page, sh.model, part, change)
}

// refill has fill change what fills the shape, and fails as it does.
func (sh *Shape) refill(fill func(f *model.Filling) error) error {
	f := sh.shown().Filling
	if err := fill(&f); err != nil {
		return err
	}
	sh.restyle(model.ClearsFill, func(m *model.Shape) { m.Filling = f })
	return nil
}

func modelRect(r Rect) model.Rect {
	return model.Rect{X: int64(r.X), Y: int64(r.Y), Width: max(0, int64(r.Width)), Height: max(0, int64(r.Height))}
}

// Kind returns the kind of the shape.
func (sh *Shape) Kind() ShapeKind {
	switch sh.model.Kind {
	case model.DrawnShape:
		if sh.model.Geometry.Path != nil {
			return Freeform
		}
		if k, ok := presetKinds[sh.model.Geometry.Preset]; ok {
			return k
		}
		return Rectangle
	case model.LineShape:
		return connectorKind(sh.model.Geometry)
	case model.PictureShape:
		return Picture
	case model.TableShape:
		return TableFrame
	case model.GroupShape:
		return Group
	}
	return TextBox
}

// Frame returns the position and the size of the shape; for a line, the
// rectangle its points span. That of a drawing of a sheet is from the top
// left corner of the sheet, where its cells place it.
func (sh *Shape) Frame() Rect {
	f := sh.model.Frame
	if sh.sheet != nil && sh.group == nil {
		f = sheetFrame(sh.sheet, sh.model)
	}
	return Rect{X: Length(f.X), Y: Length(f.Y), Width: Length(f.Width), Height: Length(f.Height)}
}

// SetFrame moves and sizes the shape to frame; a line then goes across
// frame, in the direction it had, and a drawing of a sheet lies over the
// cells under it. A negative width or height counts as zero. The placeholders that
// take their place from one of a master or of a layout go with it: those of the
// layouts and of the slides that were where it was.
func (sh *Shape) SetFrame(frame Rect) {
	to := sh.model.Place()
	to.Frame = modelRect(frame)
	sh.put(to)
	sh.placeCells()
}

// put puts the shape at to, with the placeholders that take their place from it.
func (sh *Shape) put(to model.Place) {
	if sh.pres != nil && sh.group == nil {
		sh.pres.Move(sh.page, sh.model, to)
		return
	}
	sh.model.Put(to)
}

// Endpoints returns the points a line goes from and to: the corners of its
// frame it joins.
func (sh *Shape) Endpoints() (start, end Point) {
	f := sh.Frame()
	start, end = Point{f.X, f.Y}, Point{f.X + f.Width, f.Y + f.Height}
	if sh.model.FlipH {
		start.X, end.X = end.X, start.X
	}
	if sh.model.FlipV {
		start.Y, end.Y = end.Y, start.Y
	}
	return start, end
}

// SetEndpoints makes the shape go from start to end, as a line does: it
// sets its frame to the rectangle they span, and its direction.
func (sh *Shape) SetEndpoints(start, end Point) { sh.setEndpoints(start, end) }

func (sh *Shape) setEndpoints(start, end Point) {
	to := sh.model.Place()
	to.Frame = model.Rect{
		X: int64(min(start.X, end.X)), Y: int64(min(start.Y, end.Y)),
		Width: int64(max(start.X, end.X) - min(start.X, end.X)), Height: int64(max(start.Y, end.Y) - min(start.Y, end.Y)),
	}
	to.FlipH, to.FlipV = end.X < start.X, end.Y < start.Y
	sh.put(to)
	sh.placeCells()
}

// SetFillColor fills the shape with color c, in place of another fill.
func (sh *Shape) SetFillColor(c Color) {
	sh.restyle(model.ClearsFill, func(m *model.Shape) { sh.setFillColor(&m.Filling, c) })
}

// setFillColor fills f with c, in place of another fill, of the
// transparency it had.
func (t themed) setFillColor(f *model.Filling, c Color) {
	*f = model.Filling{HasFill: true, Fill: t.own(c), FillTransparency: f.FillTransparency}
}

// RemoveFill leaves the shape without fill: what is behind it shows.
func (sh *Shape) RemoveFill() {
	sh.restyle(model.ClearsFill, func(m *model.Shape) { m.Filling = model.Filling{} })
}

// FillColor returns the color the shape is filled with, the first of a
// gradient, the foreground of a pattern, and false when it has no fill or
// a picture fills it.
func (sh *Shape) FillColor() (Color, bool) { return fillColorOf(&sh.shown().Filling) }

// fillColorOf returns the color of f, as FillColor does.
func fillColorOf(f *model.Filling) (Color, bool) {
	return color(model.Opt[model.Color]{Value: f.Fill, Set: f.HasFill && f.FillPicture == nil})
}

// SetOutline draws the outline of the shape, or a line, in color c and of
// width, from above 0 to 1584 points.
func (sh *Shape) SetOutline(c Color, width Length) error {
	if width <= 0 || width > maxMeasure {
		return fmt.Errorf("kells: outline width %v out of the range above 0 to %g points", width, maxMeasure.Points())
	}
	sh.restyle(model.ClearsLine, func(m *model.Shape) { m.Line, m.LineWidth, m.HasLine = sh.own(c), int64(width), true })
	return nil
}

// RemoveOutline leaves the shape without outline; a line then shows no
// more.
func (sh *Shape) RemoveOutline() {
	sh.restyle(model.ClearsLine, func(m *model.Shape) { m.HasLine = false })
}

// Outline returns the color and the width of the outline of the shape, and
// false when it has none.
func (sh *Shape) Outline() (Color, Length, bool) {
	m := sh.shown()
	c, ok := color(model.Opt[model.Color]{Value: m.Line, Set: m.HasLine})
	if !ok {
		return Color{}, 0, false
	}
	return c, Length(m.LineWidth), true
}

// Arrowhead is the end a line has at one of its points.
type Arrowhead int

// The arrowheads.
const (
	ArrowNone     Arrowhead = iota
	ArrowTriangle           // a filled triangle
	ArrowStealth            // a filled triangle with a notch at its back
	ArrowDiamond            // a filled diamond
	ArrowOval               // a filled circle
	ArrowOpen               // two strokes, an open V
)

// SetArrowheads sets the arrowheads of a line, at its start and at its
// end: an arrow is a line with ArrowTriangle at its end. Shapes other than
// lines do not show them.
func (sh *Shape) SetArrowheads(start, end Arrowhead) error {
	for _, a := range []Arrowhead{start, end} {
		if a < ArrowNone || a > ArrowOpen {
			return fmt.Errorf("kells: unknown arrowhead %d", a)
		}
	}
	sh.model.HeadEnd, sh.model.TailEnd = model.Arrowhead(start), model.Arrowhead(end)
	return nil
}

// Arrowheads returns the arrowheads of a line, at its start and at its end.
func (sh *Shape) Arrowheads() (start, end Arrowhead) {
	return Arrowhead(sh.model.HeadEnd), Arrowhead(sh.model.TailEnd)
}

// Text returns the text of the shape: its paragraphs, one per line.
func (sh *Shape) Text() string {
	lines := make([]string, len(sh.model.Paragraphs))
	for i, p := range sh.model.Paragraphs {
		lines[i] = p.Text()
	}
	return strings.Join(lines, "\n")
}

// AddParagraph adds a paragraph of text at the end of the shape. In text,
// "\t" is a tab and "\n" a line break, within the paragraph. The text of a
// rectangle or an ellipse is centered from top to bottom; a line shows
// none.
func (sh *Shape) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	sh.model.Paragraphs = append(sh.model.Paragraphs, p)
	return sh.paragraph(p)
}

// Paragraphs returns the paragraphs of the shape.
func (sh *Shape) Paragraphs() []*Paragraph {
	ps := make([]*Paragraph, len(sh.model.Paragraphs))
	for i, p := range sh.model.Paragraphs {
		ps[i] = sh.paragraph(p)
	}
	return ps
}
