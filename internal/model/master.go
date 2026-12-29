package model

// Page is what shapes are drawn on: a slide, a layout or a master.
type Page interface {
	// OwnTheme returns the theme of the page, nil when it is that of the
	// presentation.
	OwnTheme() *Theme
	// Drawn returns the shapes of the page, from back to front, and its
	// background, to change them.
	Drawn() (shapes *[]*Shape, background *Filling)
}

// Master is a slide master: what its layouts and their slides show and take.
type Master struct {
	Name string
	// Theme is that of its layouts and of their slides, nil when it is that of
	// the presentation, as it is of the first master.
	Theme *Theme
	// Background fills its slides, when it has a fill, in place of the color
	// Background1 of the theme.
	Background Filling
	// Shapes are those its slides show behind theirs, but its placeholders,
	// which those of its layouts take after.
	Shapes []*Shape
	// Titles and Content are the formats of the text of its placeholders, of
	// titles and of the others.
	Titles, Content TextLevels
	Layouts         []*Layout
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// Layout is a layout of a master: the placeholders its slides start with, and
// what they show behind their shapes besides those of the master.
type Layout struct {
	Name   string
	Kind   LayoutKind
	Master *Master
	// Theme is that of its slides, nil when it is that of its master: another
	// for a layout that swaps the colors of its background and of its text.
	Theme *Theme
	// Background fills its slides, when it has a fill, in place of that of its
	// master.
	Background Filling
	Shapes     []*Shape
	// HideMasterShapes keeps its slides from showing the shapes of its master.
	HideMasterShapes bool
	// Original is what its file keeps, nil for none: see [Original].
	Original *Original
}

// LayoutKind is the kind of a layout: the placeholders it has.
type LayoutKind uint8

// The kinds of layouts, those of PowerPoint.
const (
	BlankLayout         LayoutKind = iota // none
	TitleLayout                           // a title and a subtitle, centered
	TitleContentLayout                    // a title, and content of bulleted paragraphs
	TitleOnlyLayout                       // a title
	SectionHeaderLayout                   // a title and a text under it, for the first slide of a section
	TwoContentLayout                      // a title, and content side by side
	OtherLayout                           // others
)

// layoutNames are the names PowerPoint gives the layouts of each kind.
var layoutNames = [...]string{BlankLayout: "Blank", TitleLayout: "Title Slide", TitleContentLayout: "Title and Content",
	TitleOnlyLayout: "Title Only", SectionHeaderLayout: "Section Header", TwoContentLayout: "Two Content", OtherLayout: "Custom Layout"}

// Name returns the name PowerPoint gives a layout of kind k.
func (k LayoutKind) Name() string { return layoutNames[k] }

// Placeholder is the role of a shape of a layout, whose text takes the
// formatting of the master.
type Placeholder uint8

// The placeholders. Those from DatePlaceholder on are of the footer of the
// slides.
const (
	NoPlaceholder Placeholder = iota
	TitlePlaceholder
	SubtitlePlaceholder
	ContentPlaceholder // text, or an object in its place
	TextPlaceholder    // text alone
	PicturePlaceholder
	TablePlaceholder
	ChartPlaceholder
	DiagramPlaceholder
	MediaPlaceholder // a sound or a video
	DatePlaceholder
	FooterPlaceholder
	NumberPlaceholder
)

// Footer reports whether ph is of the footer of slides, which a layout gives
// its slides only when they show it.
func (ph Placeholder) Footer() bool { return ph >= DatePlaceholder }

// MasterIndex returns the index that PowerPoint gives the placeholder of role ph of a master.
func (ph Placeholder) MasterIndex() int {
	switch {
	case ph == ContentPlaceholder:
		return 1
	case ph.Footer():
		return int(ph-DatePlaceholder) + 2
	}
	return 0
}

// Prompt returns what office suites show at level, from 0, of an empty placeholder of
// role ph of a master or of a layout, to give it a format.
func (ph Placeholder) Prompt(level int) string {
	switch {
	case ph == TitlePlaceholder:
		return "Click to edit Master title style"
	case level > 0 && level < ListLevels:
		return [...]string{"Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth"}[level-1] + " level"
	case ph == SubtitlePlaceholder:
		return "Click to edit Master subtitle style"
	}
	return "Click to edit Master text styles"
}

// base returns the role of the placeholder of a master that one of role ph takes
// after: content for all but titles and those of the footer.
func (ph Placeholder) base() Placeholder {
	if ph > TitlePlaceholder && !ph.Footer() {
		return ContentPlaceholder
	}
	return ph
}

// OwnTheme implements Page.
func (m *Master) OwnTheme() *Theme { return m.Theme }

// OwnTheme implements Page.
func (l *Layout) OwnTheme() *Theme {
	if l.Theme != nil || l.Master == nil {
		return l.Theme
	}
	return l.Master.Theme
}

// OwnTheme implements Page.
func (s *Slide) OwnTheme() *Theme {
	if s.Theme != nil || s.Layout == nil {
		return s.Theme
	}
	return s.Layout.OwnTheme()
}

// Drawn implements Page.
func (m *Master) Drawn() (*[]*Shape, *Filling) { return &m.Shapes, &m.Background }

// Drawn implements Page.
func (l *Layout) Drawn() (*[]*Shape, *Filling) { return &l.Shapes, &l.Background }

// Drawn implements Page.
func (s *Slide) Drawn() (*[]*Shape, *Filling) { return &s.Shapes, &s.Background }
