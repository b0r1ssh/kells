package model

// Presentation is a slide show.
type Presentation struct {
	File
	Slides []*Slide
	// SlideWidth and SlideHeight are the size of the slides, in EMU; 0
	// stands for 16:9, 12192000 by 6858000, as PowerPoint makes them.
	SlideWidth, SlideHeight int64
	// HeadingFont and BodyFont are the fonts of the theme, of the titles
	// and of the other text; "" for those of PowerPoint.
	HeadingFont, BodyFont string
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

// TableText returns the formats of the text of a table of p that sets none.
func (p *Presentation) TableText() CellLook {
	_, body := p.ThemeFonts()
	return CellLook{
		Paragraph: ParagraphFormat{
			Align: Some(AlignLeft), SpaceBefore: Some(int64(0)), SpaceAfter: Some(int64(0)),
			IndentLeft: Some(int64(0)), IndentRight: Some(int64(0)), FirstLine: Some(int64(0)),
			LineSpacing: Some(LineSpacing{Rule: LineMultiple, Multiple: 1}), RightToLeft: Some(false),
		},
		Run: RunFormat{Font: body, Size: Some(int64(18 * Point))},
	}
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
	// Background fills the slide, when it has a fill, in place of the
	// background of its master.
	Background Filling
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// Layout is the layout of a slide: the placeholders it starts with.
type Layout uint8

// The layouts, those of PowerPoint.
const (
	BlankLayout        Layout = iota // none
	TitleLayout                      // a title and a subtitle, centered
	TitleContentLayout               // a title, and content of bulleted paragraphs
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
