package model

// Presentation is a slide show.
type Presentation struct {
	File
	Slides []*Slide
	// Masters are those of the slides, the first of the theme of the
	// presentation: see Complete.
	Masters []*Master
	// SlideWidth and SlideHeight are the size of the slides, in EMU; 0
	// stands for 16:9, 12192000 by 6858000, as PowerPoint makes them.
	SlideWidth, SlideHeight int64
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

// Pages returns the masters of p, each with its layouts, then its slides.
func (p *Presentation) Pages() []Page {
	var pages []Page
	for _, m := range p.Masters {
		pages = append(pages, m)
		for _, l := range m.Layouts {
			pages = append(pages, l)
		}
	}
	for _, s := range p.Slides {
		pages = append(pages, s)
	}
	return pages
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
	Name string // "" for none, as most have
	// Layout is the layout of the slide, whose placeholders are among its
	// shapes, one of a master of its presentation: see Complete.
	Layout *Layout
	Shapes []*Shape
	// Theme is that of the slide, which its shapes and its background take,
	// nil when it is that of its layout.
	Theme *Theme
	// Notes are the notes of the speaker, shown with the slide to the one
	// who presents, not on screen: of the theme of the presentation.
	Notes []*Paragraph
	// Hidden slides are skipped by the slide show.
	Hidden bool
	// Background fills the slide, when it has a fill, in place of the
	// background of its layout.
	Background Filling
	// HideMasterShapes keeps the slide from showing the shapes of its layout
	// and of its master.
	HideMasterShapes bool
}
