// Package model holds the content of a file as plain structs, the same for
// every format: the package of each format writes and reads them, and the
// methods of package kells build and change them.
package model

import "time"

// Document is a text document.
type Document struct {
	Meta Meta
	Body []Block
	// DefaultRun and DefaultParagraph are the formats every style and
	// paragraph starts from, before the styles.
	DefaultRun       RunFormat
	DefaultParagraph ParagraphFormat
	Styles           []*Style
	// Lists are the lists the paragraphs refer to, and those unused.
	Lists []*List
}

// Block is a block of the body of a document: a *Paragraph or a *Table.
type Block interface{ block() }

// Paragraph is a paragraph of text, of a document or of a shape.
type Paragraph struct {
	Style  string // the name of its paragraph style, "" for the default one
	Format ParagraphFormat
	Runs   []Run
	// List makes the paragraph an item of a list, at level ListLevel from
	// 0. Restart, from 1, restarts the numbering of its level at it.
	List      *List
	ListLevel int
	Restart   int
}

func (*Paragraph) block() {}

// Run is a piece of the text of a paragraph, of one formatting. Its text
// holds tabs ("\t") and line breaks ("\n").
type Run struct {
	Text   string
	Style  string // the name of its character style, "" for none
	Format RunFormat
	Link   string // the target of a hyperlink: a URL, or a path relative to the file
	// Shape is a drawing of the paragraph, such as a picture, in place of
	// text: in the line of the text, or anchored to the paragraph.
	Shape *Shape
}

// Text returns the text of the paragraph.
func (p *Paragraph) Text() string {
	if len(p.Runs) == 1 {
		return p.Runs[0].Text
	}
	var b []byte
	for _, r := range p.Runs {
		b = append(b, r.Text...)
	}
	return string(b)
}

// Presentation is a slide show.
type Presentation struct {
	Meta   Meta
	Slides []*Slide
	// SlideWidth and SlideHeight are the size of the slides, in EMU; 0
	// stands for 16:9, 12192000 by 6858000, as PowerPoint makes them.
	SlideWidth, SlideHeight int64
}

// The size of the slides a presentation gets when it states none.
const (
	DefaultSlideWidth  = 12192000
	DefaultSlideHeight = 6858000
)

// SlideSize returns the size of the slides of p, in EMU.
func (p *Presentation) SlideSize() (width, height int64) {
	if p.SlideWidth <= 0 || p.SlideHeight <= 0 {
		return DefaultSlideWidth, DefaultSlideHeight
	}
	return p.SlideWidth, p.SlideHeight
}

// Slide is a slide of a presentation.
type Slide struct {
	Shapes []*Shape
}

// ShapeKind is the kind of a shape.
type ShapeKind int

// The kinds of shapes.
const (
	TextBoxShape ShapeKind = iota
	RectangleShape
	EllipseShape
	LineShape
	PictureShape
	TableShape
)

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

// Shape is a shape of a slide: a text box, a rectangle, an ellipse or a
// line, which may hold text, a line aside.
type Shape struct {
	Kind  ShapeKind
	Frame Rect
	// FlipH and FlipV mirror the shape: a line goes from the top left of
	// its frame to its bottom right, or from another corner when flipped.
	FlipH, FlipV bool
	// The fill, and the outline of LineWidth, when HasFill and HasLine.
	Fill      Color
	HasFill   bool
	Line      Color
	LineWidth int64
	HasLine   bool
	// The arrowheads of a line, at its start and at its end.
	HeadEnd, TailEnd Arrowhead
	Paragraphs       []*Paragraph
	// The picture of a PictureShape: Picture, held in the file, or
	// PictureLink, the target of a picture kept out of it, a URL or a path
	// relative to the file.
	Picture     *Picture
	PictureLink string
	// Alt is the alternative text of the shape, which screen readers say.
	Alt string
	// Table is the table of a TableShape, spread over its frame.
	Table *Table
	// Wrap places a drawing of a document: in the line of its text, or
	// anchored to its paragraph, at Frame.X from the left margin and
	// Frame.Y from the top of the paragraph, the text flowing around it.
	Wrap Wrap
}

// Wrap is how the text of a document flows around a drawing.
type Wrap uint8

// The wraps. WrapInline sets the drawing in the line of the text.
const (
	WrapInline    Wrap = iota
	WrapSquare         // the text on both sides of its frame
	WrapTopBottom      // the text above and below it, none beside
	WrapInFront        // over the text, which ignores it
	WrapBehind         // under the text, which ignores it
)

// Rect is a position and a size, in EMU: 914400 to the inch, 360000 to
// the centimetre.
type Rect struct {
	X, Y, Width, Height int64
}

// Workbook is a spreadsheet.
type Workbook struct {
	Meta   Meta
	Sheets []*Sheet
	// Date1904 counts dates from 1904, as Excel for the Mac did, rather
	// than from 1900.
	Date1904 bool
	// Formats are the formats of the cells, each once: format n of a
	// cell is Formats[n-1]. FormatID adds them.
	Formats   []CellFormat
	formatIDs map[CellFormat]uint32
	// Active is the sheet shown when the workbook opens, from 0.
	Active int
}

// Meta holds the properties of a file, the ones office suites show in
// their File > Properties dialog.
type Meta struct {
	Title       string
	Subject     string
	Author      string // who created the file
	Keywords    []string
	Description string // the comments
	Category    string
	Company     string
	Manager     string
	Language    string // a BCP 47 tag, such as "fr-FR"

	Created        time.Time
	Modified       time.Time
	LastModifiedBy string
	Revision       int           // how many times the file was saved
	EditingTime    time.Duration // total time spent editing the file
	Application    string        // the program that wrote the file

	Custom []Property
}

// Property is a custom property of a file. Its Value is a string, an
// int64, a float64, a bool or a time.Time.
type Property struct {
	Name  string
	Value any
}
