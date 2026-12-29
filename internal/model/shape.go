package model

import (
	"cmp"
	"iter"
)

// Shape is a shape of a slide or a drawing of a document: a text box, a
// rectangle, an ellipse or a line, which may hold text, a line aside, a
// picture or a table, or a group of shapes.
type Shape struct {
	Kind ShapeKind
	// Geometry is the outline of a DrawnShape.
	Geometry Geometry
	Frame    Rect
	// FlipH and FlipV mirror the shape: a line goes from the top left of
	// its frame to its bottom right, or from another corner when flipped.
	FlipH, FlipV bool
	// Rotation turns the shape clockwise about the center of its frame,
	// in 60,000ths of a degree, from 0 to less than a full turn.
	Rotation int32
	// Shapes are those of a GroupShape, from back to front, their frames
	// from the top left corner of the frame of the group.
	Shapes []*Shape
	// Z orders the floating drawings of a document, which their order in
	// the text does not: the higher in front, the same in the order of the
	// text.
	Z int
	// The fill, and the outline of LineWidth, when HasLine, of a
	// transparency from 0, opaque, to 1, invisible.
	Filling
	Line             Color
	LineWidth        int64
	HasLine          bool
	LineTransparency float64
	// Effects are drawn with the shape: its shadow.
	Effects
	// Dash, Join and Cap are how the outline is drawn: its dashes, the
	// corners where it turns and the ends of its lines; their zero values
	// leave the joins and the ends to office suites.
	Dash LineDash
	Join LineJoin
	Cap  LineCap
	// Start and End are the shapes a line joins, a connector: none for a
	// free end.
	Start, End Connection
	// The arrowheads of a line, at its start and at its end, and their
	// sizes.
	HeadEnd, TailEnd   Arrowhead
	HeadSize, TailSize ArrowSize
	Paragraphs         []*Paragraph
	// Text is how the paragraphs sit in the frame.
	Text TextFrame
	// The picture of a PictureShape: Picture, held in the file, or
	// PictureLink, the target of a picture kept out of it, a URL or a path
	// relative to the file.
	Picture     *Picture
	PictureLink string
	// PictureTransparency is that of the picture, from 0 to 1; Crop the
	// edges of the picture its frame cuts off.
	PictureTransparency float64
	Crop                Crop
	// Alt is the alternative text of the shape, which screen readers say.
	Alt string
	// Action is what a click on the shape does: open a link, or in a
	// slide show go to a slide.
	Action Action
	// Table is the table of a TableShape, spread over its frame.
	Table *Table
	// Wrap places a drawing of a document: in the line of its text, or
	// floating at its Anchor, the text flowing around it.
	Wrap Wrap
	// Across and Down place a floating drawing of a document, across and
	// down: what from, and how, at its frame or aligned.
	Across, Down Placement
	// Cells places a drawing of a sheet by its cells.
	Cells CellAnchor
	// Placeholder makes a text box of a slide, of a layout or of a master a
	// placeholder, whose text takes the formatting of the master; the ListLevel
	// of its paragraphs is their level in the content.
	Placeholder Placeholder
	// Index tells apart the placeholders of a layout: that of a slide takes
	// after the one of its index, 0 for a title.
	Index int
	// Clears are the parts of the look of a placeholder that it does without, where
	// it sets none and those it takes after have one.
	Clears Clears
	// Levels are the formats of the text of a placeholder, by level, in place of
	// those of the placeholder it takes after.
	Levels TextLevels
}

// ShapeKind is the kind of a shape.
type ShapeKind int

// The kinds of shapes.
const (
	TextBoxShape ShapeKind = iota
	DrawnShape             // a shape of the outline its Geometry draws, a preset or a path, which holds text
	LineShape
	PictureShape
	TableShape
	GroupShape
)

// Geometry is the outline of a DrawnShape: a preset geometry of
// DrawingML, which ODF and the binary formats draw too, or the path of a
// freeform shape. The zero Geometry is a rectangle.
type Geometry struct {
	// Preset names the preset as DrawingML does: "ellipse", "rightArrow"...;
	// "" for a rectangle.
	Preset string
	// Adjust holds the adjust values of the preset that differ from its
	// defaults, by their names ("adj", "adj1"...), in the units of
	// DrawingML: most in 100,000ths of the shorter side of the frame,
	// angles in 60,000ths of a degree.
	Adjust map[string]int64
	// Path is the outline of a freeform shape, in place of a preset.
	Path *Path
}

// LineDash is the dashes of an outline, as DrawingML and the binary
// formats give them, in the order of the binary formats: the short ones
// in proportion to the width of the line.
type LineDash uint8

// The dashes of outlines.
const (
	SolidLine LineDash = iota
	ShortDash
	ShortDot
	ShortDashDot
	ShortDashDotDot
	Dot
	Dash
	LongDash
	DashDot
	LongDashDot
	LongDashDotDot
)

// LineJoin is the corners where an outline turns.
type LineJoin uint8

// The joins of outlines; office suites draw them round unless told
// otherwise.
const (
	DefaultJoin LineJoin = iota
	RoundJoin
	BevelJoin
	MiterJoin
)

// LineCap is the ends of the lines of an outline.
type LineCap uint8

// The ends of lines; office suites draw them flat unless told otherwise.
const (
	DefaultCap LineCap = iota
	FlatCap
	RoundCap
	SquareCap
)

// SettleOutline drops what the outline of sh does not draw, as files keep
// it: the arrowheads of a shape but a line, the dashes, the joins and the
// ends of no outline, and the sizes of no arrowheads.
func SettleOutline(sh *Shape) {
	if sh.Kind != LineShape {
		sh.HeadEnd, sh.TailEnd = NoArrowhead, NoArrowhead
	}
	if !sh.HasLine {
		sh.Dash, sh.Join, sh.Cap, sh.LineTransparency = SolidLine, DefaultJoin, DefaultCap, 0
	}
	if sh.HeadEnd == NoArrowhead {
		sh.HeadSize = ArrowSize{}
	}
	if sh.TailEnd == NoArrowhead {
		sh.TailSize = ArrowSize{}
	}
}

// ArrowSize is the width and the length of an arrowhead.
type ArrowSize struct {
	Width, Length ArrowExtent
}

// ArrowExtent is a width or a length of an arrowhead, in proportion to the
// width of its line.
type ArrowExtent uint8

// The extents of arrowheads, medium the default.
const (
	MediumArrow ArrowExtent = iota
	SmallArrow
	LargeArrow
)

// Connection is the shape an end of a connector joins, at one of its
// connection sites: those of its preset geometry in DrawingML, in their
// order, or the middles of the sides of a freeform shape, from the top
// counterclockwise. A nil Shape is a free end.
type Connection struct {
	Shape *Shape
	Site  int
}

// MaxGroupDepth bounds the groups in groups readers read, and so what
// walks the shapes of groups.
const MaxGroupDepth = 16

// FullTurn is a turn, in the units of Shape.Rotation.
const FullTurn = 360 * 60000

// AllShapes returns the shapes and the shapes of their groups, a group
// before its shapes, those of groups deeper than MaxGroupDepth left out.
func AllShapes(shapes []*Shape) iter.Seq[*Shape] {
	return func(yield func(*Shape) bool) {
		walkShapes(shapes, 0, yield)
	}
}

func walkShapes(shapes []*Shape, depth int, yield func(*Shape) bool) bool {
	for _, sh := range shapes {
		if !yield(sh) {
			return false
		}
		if len(sh.Shapes) > 0 && depth < MaxGroupDepth && !walkShapes(sh.Shapes, depth+1, yield) {
			return false
		}
	}
	return true
}

// Arrowhead is the end a line has at one of its points.
type Arrowhead int

// The arrowheads, as DrawingML names them.
const (
	NoArrowhead Arrowhead = iota
	TriangleArrowhead
	StealthArrowhead // a triangle with a notch at its back
	DiamondArrowhead
	OvalArrowhead
	OpenArrowhead // two strokes
)

// Wrap is how the text of a document flows around a drawing.
type Wrap uint8

// The wraps. WrapInline sets the drawing in the line of the text.
const (
	WrapInline    Wrap = iota
	WrapSquare         // the text on both sides of its frame
	WrapTopBottom      // the text above and below it, none beside
	WrapInFront        // over the text, which ignores it
	WrapBehind         // under the text, which ignores it
	WrapTight          // the text along its outline
	WrapThrough        // the text along its outline and in its hollows
)

// Placement places a floating drawing of a document along one axis: from
// what, at the offset of its frame, Frame.X across and Frame.Y down, or
// aligned there.
type Placement struct {
	From  PlaceFrom
	Align PlaceAlign
}

// PlaceFrom is what a floating drawing of a document is placed from along
// one axis.
type PlaceFrom uint8

// What drawings are placed from.
const (
	FromText        PlaceFrom = iota // the column of the text across, its paragraph down
	FromMargin                       // the margins of the page
	FromPage                         // the edges of the page
	FromCharacter                    // the character it is anchored to across, its line down
	FromStartMargin                  // the left margin across, the top margin down
	FromEndMargin                    // the right margin across, the bottom margin down
)

// PlaceAlign is how a floating drawing of a document is placed along one
// axis.
type PlaceAlign uint8

// How drawings are placed.
const (
	PlaceOffset  PlaceAlign = iota // at the offset of its frame
	PlaceStart                     // at the left, or the top
	PlaceCenter                    // in the middle
	PlaceEnd                       // at the right, or the bottom
	PlaceInside                    // on the side of the binding, which pages facing each other swap
	PlaceOutside                   // on the other side
)

// OnPage reports whether the drawing sh is placed from the edges of the
// page both ways.
func OnPage(sh *Shape) bool { return sh.Across.From == FromPage && sh.Down.From == FromPage }

// CellAnchor places a drawing of a sheet by its cells: its top left
// corner at From, its bottom right corner at To, which it keeps when its
// cells move and change size, unless Move says otherwise.
type CellAnchor struct {
	From, To CellPoint
	Move     CellMove
}

// CellPoint is a point of a sheet: a cell, from 0, and an offset into it
// from its top left corner, in EMU.
type CellPoint struct {
	Col, Row int
	X, Y     int64
}

// CellMove is how a drawing of a sheet follows its cells.
type CellMove uint8

// The ways a drawing follows its cells.
const (
	MoveAndResize CellMove = iota // its corners stay at their points of its cells
	MoveOnly                      // its top left corner does, its size that of its Frame
	Fixed                         // it keeps its place and its size
)

// Rect is a position and a size, in EMU: 914400 to the inch, 360000 to
// the centimetre.
type Rect struct {
	X, Y, Width, Height int64
}

// ShapeParagraph returns p as a paragraph of sh shows it: in a shape of a
// preset geometry or a path, centered unless it sets its own alignment, and
// white where it sets no color, as PowerPoint and Word make shapes. Writers
// whose format gives shapes no such default write it so.
func ShapeParagraph(sh *Shape, p *Paragraph) *Paragraph {
	if sh.Kind != DrawnShape {
		return p
	}
	q := p.Copy()
	if !q.Format.Align.Set {
		q.Format.Align = Some(AlignCenter)
	}
	for _, r := range q.Runs {
		if !r.Format.Color.Set {
			r.Format.Color = Some[Color](0xFFFFFF)
		}
	}
	return q
}

// SettleParagraph sets in p, a paragraph read of the shape sh, what its
// file shows where p sets none, the alignment align and the color of its
// text, when ShapeParagraph would give it others.
func SettleParagraph(sh *Shape, p *Paragraph, align Align, color Color) {
	if sh.Kind != DrawnShape {
		return
	}
	if !p.Format.Align.Set && align != AlignCenter {
		p.Format.Align = Some(align)
	}
	for i := range p.Runs {
		if f := &p.Runs[i].Format; !f.Color.Set && color.RGB() != 0xFFFFFF {
			f.Color = Some(color)
		}
	}
}

// SettleParagraphs is SettleParagraph for each paragraph of sh, a shape
// read in d: what the styles of its text, found in index, and the defaults
// of d set goes before align and color.
func (d *Document) SettleParagraphs(sh *Shape, index StyleIndex, align Align, color Color) {
	if sh.Kind != DrawnShape {
		return
	}
	colorOf := func(s *Style) Opt[Color] { return s.Run.Color }
	for _, p := range sh.Paragraphs {
		style := cmp.Or(p.Style, NormalStyle)
		styled := inherited(index, ParagraphStyle, style, func(s *Style) Opt[Align] { return s.Paragraph.Align })
		p.Format.Align = over(over(d.DefaultParagraph.Align, styled), p.Format.Align)
		text := over(d.DefaultRun.Color, inherited(index, ParagraphStyle, style, colorOf))
		for _, r := range p.Runs {
			r.Format.Color = over(over(text, inherited(index, CharacterStyle, r.Style, colorOf)), r.Format.Color)
		}
		SettleParagraph(sh, p, align, color)
	}
}
