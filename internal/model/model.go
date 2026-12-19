// Package model holds the content of a file as plain structs, the same for
// every format: the package of each format writes and reads them, and the
// methods of package kells build and change them.
package model

import (
	"math"
	"time"
	"unicode/utf8"
)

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
	// Page is the page setup of the whole document.
	Page PageSetup
	// Headers and Footers are those of the pages, by kind: nil where the
	// pages of a kind have none.
	Headers, Footers [HeaderKinds]*HeaderFooter
	// Watermark is a text written across every page, behind the text; ""
	// for none.
	Watermark string
	// Original holds what a document read from a file keeps of it, nil
	// for one made by kells.
	Original *Original
}

// HeaderKind is the kind of pages a header or a footer goes on.
type HeaderKind int

// The kinds of pages, and their number.
const (
	AllPages  HeaderKind = iota // every page, or the odd ones when the even pages have their own
	FirstPage                   // the first page, which then has its own
	EvenPages                   // the even pages, which then have their own
	HeaderKinds
)

// HeaderFooter is a header or a footer: blocks, as the body.
type HeaderFooter struct {
	Body []Block
}

// WatermarkSize returns the size of the watermark of d, in EMU, as Word
// sizes it: its text as high as a quarter of its width for 12 letters,
// three times as high for a third of the letters, and so on; the shape,
// turned 45 degrees, as wide as the text area, or as high when it is
// lower.
func (d *Document) WatermarkSize() (width, height int64) {
	p := d.Page.Resolved()
	m := p.Margins.Value
	room := min(p.Width-m.Left-m.Right, p.Height-m.Top-m.Bottom)
	ratio := min(1, 3/float64(max(1, utf8.RuneCountInString(d.Watermark))))
	w := float64(room) * math.Sqrt2 / (1 + ratio)
	return int64(math.Round(w)), int64(math.Round(w * ratio))
}

// HasHeaders reports whether d has a header or a footer of kind.
func (d *Document) HasHeaders(kind HeaderKind) bool {
	return d.Headers[kind] != nil || d.Footers[kind] != nil
}

// PageSetup is the page setup of a document. Unset fields take the
// defaults of [DefaultPage].
type PageSetup struct {
	Width, Height int64 // 0 for the default
	Margins       Opt[Margins]
	// HeaderDistance and FooterDistance are the distances from the top
	// edge to the header and from the bottom edge to the footer.
	HeaderDistance Opt[int64]
	FooterDistance Opt[int64]
	Columns        int // 0 for one
	ColumnGap      Opt[int64]
}

// Margins are the margins of a page, from its edges to the text.
type Margins struct {
	Top, Right, Bottom, Left int64
}

// DefaultPage is the page of a document that sets none: A4, portrait, 2.5
// cm margins, the header and the footer 1.25 cm from the edges, as Word
// sets them for A4, one column, a gap of 1.25 cm between columns.
var DefaultPage = PageSetup{
	Width:          210 * Millimeter,
	Height:         297 * Millimeter,
	Margins:        Some(Margins{Top: defaultMargin, Right: defaultMargin, Bottom: defaultMargin, Left: defaultMargin}),
	HeaderDistance: Some[int64](defaultMargin / 2),
	FooterDistance: Some[int64](defaultMargin / 2),
	Columns:        1,
	ColumnGap:      Some[int64](defaultMargin / 2),
}

const defaultMargin = 25 * Millimeter

// Resolved returns p with the defaults in place of what it does not set.
func (p PageSetup) Resolved() PageSetup {
	if p.Width <= 0 || p.Height <= 0 {
		p.Width, p.Height = DefaultPage.Width, DefaultPage.Height
	}
	p.Margins = over(DefaultPage.Margins, p.Margins)
	p.HeaderDistance = over(DefaultPage.HeaderDistance, p.HeaderDistance)
	p.FooterDistance = over(DefaultPage.FooterDistance, p.FooterDistance)
	p.ColumnGap = over(DefaultPage.ColumnGap, p.ColumnGap)
	if p.Columns < 1 {
		p.Columns = 1
	}
	return p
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
	// Field is a value the office suite fills in, in place of text, such
	// as the number of the page.
	Field Field
}

// Field is a value an office suite fills in.
type Field uint8

// The fields.
const (
	NoField    Field = iota
	PageNumber       // the number of the page
	PageCount        // the number of pages of the document
)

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
	// HeadingFont and BodyFont are the fonts of the theme, of the titles
	// and of the other text; "" for those of PowerPoint.
	HeadingFont, BodyFont string
	// Original holds what a presentation read from a file keeps of it,
	// nil for one made by kells.
	Original *Original
}

// The fonts of the theme of a presentation that sets none, those of the
// Office theme of PowerPoint.
const (
	DefaultHeadingFont = "Calibri Light"
	DefaultBodyFont    = "Calibri"
)

// ThemeFonts returns the fonts of the theme of p, its defaults in place of
// those it does not set.
func (p *Presentation) ThemeFonts() (heading, body string) {
	heading, body = p.HeadingFont, p.BodyFont
	if heading == "" {
		heading = DefaultHeadingFont
	}
	if body == "" {
		body = DefaultBodyFont
	}
	return heading, body
}

// Layout is the layout of a slide: the placeholders it starts with.
type Layout uint8

// The layouts, those of PowerPoint.
const (
	BlankLayout        Layout = iota // none
	TitleLayout                      // a title and a subtitle, centered
	TitleContentLayout               // a title, and content of bulleted paragraphs
)

// Placeholder is the role of a shape of a layout, whose text takes the
// formatting of the master: a title, a subtitle or content.
type Placeholder uint8

// The placeholders.
const (
	NoPlaceholder Placeholder = iota
	TitlePlaceholder
	SubtitlePlaceholder
	ContentPlaceholder
)

// Placeholders returns the placeholders of layout l, in order.
func (l Layout) Placeholders() []Placeholder {
	switch l {
	case TitleLayout:
		return []Placeholder{TitlePlaceholder, SubtitlePlaceholder}
	case TitleContentLayout:
		return []Placeholder{TitlePlaceholder, ContentPlaceholder}
	}
	return nil
}

// PlaceholderFrame returns the frame of placeholder ph of layout l on the
// slides of p: that of PowerPoint on a 16:9 slide, in proportion on the
// others.
func (p *Presentation) PlaceholderFrame(l Layout, ph Placeholder) Rect {
	var r Rect
	switch {
	case l == TitleLayout && ph == TitlePlaceholder:
		r = Rect{X: 1524000, Y: 1122363, Width: 9144000, Height: 2387600}
	case l == TitleLayout && ph == SubtitlePlaceholder:
		r = Rect{X: 1524000, Y: 3602038, Width: 9144000, Height: 1655762}
	case ph == TitlePlaceholder:
		r = Rect{X: 838200, Y: 365125, Width: 10515600, Height: 1325563}
	default:
		r = Rect{X: 838200, Y: 1825625, Width: 10515600, Height: 4351338}
	}
	w, h := p.SlideSize()
	x := func(v int64) int64 { return v * w / DefaultSlideWidth }
	y := func(v int64) int64 { return v * h / DefaultSlideHeight }
	return Rect{X: x(r.X), Y: y(r.Y), Width: x(r.Width), Height: y(r.Height)}
}

// HasNotes reports whether a slide of p has notes.
func (p *Presentation) HasNotes() bool {
	for _, s := range p.Slides {
		if len(s.Notes) > 0 {
			return true
		}
	}
	return false
}

// The size of the slides a presentation gets when it states none.
const (
	DefaultSlideWidth  = 960 * Point
	DefaultSlideHeight = 540 * Point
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
	// Layout is the layout of the slide, whose placeholders are among its
	// shapes.
	Layout Layout
	Shapes []*Shape
	// Notes are the notes of the speaker, shown with the slide to the one
	// who presents, not on screen.
	Notes []*Paragraph
	// Hidden slides are skipped by the slide show.
	Hidden bool
	// BackgroundColor or BackgroundPicture, stretched over the slide, is
	// the background of the slide in place of that of its master.
	BackgroundColor   Opt[Color]
	BackgroundPicture *Picture
	// OriginalLayout is the name of the part of the layout of the slide in
	// the parts its presentation keeps of its file, "" for none.
	OriginalLayout string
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
	// Placeholder makes a text box of a slide a placeholder of its layout,
	// whose text takes the formatting of the master; the ListLevel of its
	// paragraphs is their level in the content.
	Placeholder Placeholder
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
	// Font is the text formatting of the cells, which their formats change:
	// what it leaves unset is that of Calibri of 11 points, black.
	Font RunFormat
	// Active is the sheet shown when the workbook opens, from 0.
	Active int
	// Names are the names its formulas may refer to.
	Names []Name
	// Original holds the parts of the file read that kells does not model.
	Original *Original
}

// DefaultSheetName is the name of the sheet a workbook without sheets gets
// when written: office suites open no workbook without one.
const DefaultSheetName = "Sheet1"

// ActiveSheet returns the sheet of sheets, those wb writes, shown when the
// workbook opens: the active one, unless it is out of sheets or hidden, then
// the first one shown.
func (wb *Workbook) ActiveSheet(sheets []*Sheet) int {
	if a := wb.Active; a >= 0 && a < len(sheets) && !sheets[a].Hidden {
		return a
	}
	for i, sh := range sheets {
		if !sh.Hidden {
			return i
		}
	}
	return 0
}

// HasFormulas reports whether a cell of sheets holds a formula.
func HasFormulas(sheets []*Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == FormulaCell {
					return true
				}
			}
		}
	}
	return false
}

// Name is a name given to cells or to a formula.
type Name struct {
	Name string
	// Sheet is the sheet whose formulas alone may use it, nil for a name of
	// the whole workbook.
	Sheet *Sheet
	// Formula is in the syntax of Excel, without "=", its relative
	// references seen from A1.
	Formula string
	Comment string
	Hidden  bool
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
