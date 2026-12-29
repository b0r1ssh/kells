package model

import (
	"slices"
	"strconv"
)

// kindRoles are the roles of the placeholders of the layouts of each kind.
var kindRoles = [...][]Placeholder{
	BlankLayout:         nil,
	TitleLayout:         {TitlePlaceholder, SubtitlePlaceholder},
	TitleContentLayout:  {TitlePlaceholder, ContentPlaceholder},
	TitleOnlyLayout:     {TitlePlaceholder},
	SectionHeaderLayout: {TitlePlaceholder, TextPlaceholder},
	TwoContentLayout:    {TitlePlaceholder, ContentPlaceholder, ContentPlaceholder},
}

// footerIndex is the first index that office suites give the placeholders of the footer of a
// layout.
const footerIndex = 10

// Add adds l, a layout read or made of its shapes, to m: it gives its placeholders their
// indexes, and l its kind, which is that of its placeholders; and when l has no name, that of
// its kind, after 1_, 2_ and so on when other layouts of m have it.
func (m *Master) Add(l *Layout) {
	l.Master = m
	next := 1
	var footers []*Shape
	for _, sh := range l.Shapes {
		switch {
		case sh.Placeholder == NoPlaceholder:
		case sh.Placeholder == TitlePlaceholder:
			sh.Index = 0
		case sh.Placeholder.Footer():
			footers = append(footers, sh)
		default:
			sh.Index = next
			next++
		}
	}
	for i, sh := range footers {
		sh.Index = max(next, footerIndex) + i
	}
	l.Kind = l.KindOfRoles()
	if l.Name == "" {
		name := l.Kind.Name()
		l.Name = name
		for i := 1; slices.ContainsFunc(m.Layouts, func(other *Layout) bool { return other.Name == l.Name }); i++ {
			l.Name = strconv.Itoa(i) + "_" + name
		}
	}
	m.Layouts = append(m.Layouts, l)
}

// AddFooter gives l, a layout of m made of the placeholders of a slide, those of the footer of
// m, where m has them.
func (m *Master) AddFooter(l *Layout) {
	for _, sh := range m.Shapes {
		if sh.Placeholder.Footer() {
			ph := &Shape{Placeholder: sh.Placeholder}
			ph.Put(sh.Place())
			l.Shapes = append(l.Shapes, ph)
		}
	}
}

// KindOfRoles returns the kind of a layout of the placeholders of l. One of a title and a text
// is a section header when it is called so alone; one of content whose text runs down is
// another layout, and so is one of content above the other, unless it is called two content.
func (l *Layout) KindOfRoles() LayoutKind {
	var content []*Shape
	for _, sh := range l.Shapes {
		if sh.Placeholder != NoPlaceholder && !sh.Placeholder.Footer() {
			if sh.Text.Direction != Horizontal {
				return OtherLayout
			}
			if sh.Placeholder == ContentPlaceholder {
				content = append(content, sh)
			}
		}
	}
	roles := Roles(l.Shapes)
	i := slices.IndexFunc(kindRoles[:], func(of []Placeholder) bool { return slices.Equal(roles, of) })
	if i < 0 {
		return OtherLayout
	}
	kind := LayoutKind(i)
	if l.Name != kind.Name() && (kind == SectionHeaderLayout ||
		kind == TwoContentLayout && content[0].Frame.X+content[0].Frame.Width > content[1].Frame.X) {
		return OtherLayout
	}
	return kind
}

// Roles returns the roles of the placeholders of shapes, but those of the footer.
func Roles(shapes []*Shape) []Placeholder {
	var roles []Placeholder
	for _, sh := range shapes {
		if sh.Placeholder != NoPlaceholder && !sh.Placeholder.Footer() {
			roles = append(roles, sh.Placeholder)
		}
	}
	return roles
}

// Fits reports whether a layout of the placeholders of roles has one for each of those of a
// slide.
func Fits(roles, slide []Placeholder) bool {
	titles, others := 0, 0
	for _, role := range roles {
		if role == TitlePlaceholder {
			titles++
		} else {
			others++
		}
	}
	for _, role := range slide {
		if role == TitlePlaceholder {
			titles--
		} else {
			others--
		}
	}
	return titles >= 0 && others >= 0
}

// NewSlide returns a slide of layout l, with its placeholders, empty, where it
// puts them: but those of the footer.
func (l *Layout) NewSlide() *Slide {
	s := &Slide{Layout: l}
	for _, ph := range l.Shapes {
		if ph.Placeholder != NoPlaceholder && !ph.Placeholder.Footer() {
			s.Shapes = append(s.Shapes, ph.newPlaceholder())
		}
	}
	return s
}

// newPlaceholder returns the placeholder, empty, that a slide has for ph, one of its
// layout.
func (ph *Shape) newPlaceholder() *Shape {
	sh := &Shape{Kind: TextBoxShape, Placeholder: ph.Placeholder, Index: ph.Index}
	sh.Put(ph.Place())
	return sh
}

// Place is where a shape is: its frame, turned and mirrored.
type Place struct {
	Frame        Rect
	Rotation     int32
	FlipH, FlipV bool
}

// Place returns where sh is.
func (sh *Shape) Place() Place {
	return Place{Frame: sh.Frame, Rotation: sh.Rotation, FlipH: sh.FlipH, FlipV: sh.FlipV}
}

// Put puts sh at pl.
func (sh *Shape) Put(pl Place) {
	sh.Frame, sh.Rotation, sh.FlipH, sh.FlipV = pl.Frame, pl.Rotation, pl.FlipH, pl.FlipV
}

// Move puts sh, a shape of page, at to, and with it the placeholders that take
// their place from it: those of the layouts of the master it is of, and of the
// slides of the layout it is of, that are where it was.
func (p *Presentation) Move(page Page, sh *Shape, to Place) {
	from := sh.Place()
	sh.Put(to)
	if sh.Placeholder == NoPlaceholder || from == to {
		return
	}
	move := func(page Page, shapes []*Shape, followed func(*Shape) *Shape) {
		for _, ph := range shapes {
			if ph.Placeholder != NoPlaceholder && ph.Place() == from && followed(ph) == sh {
				p.Move(page, ph, to)
			}
		}
	}
	switch of := page.(type) {
	case *Master:
		for _, l := range of.Layouts {
			move(l, l.Shapes, of.Follows)
		}
	case *Layout:
		for _, s := range p.Slides {
			if s.Layout == of {
				move(s, s.Shapes, of.Follows)
			}
		}
	}
}

// Resize sets the size of the slides of p, and scales with it the shapes of its
// masters and of their layouts, and so the placeholders of its slides that take
// their place from them.
func (p *Presentation) Resize(width, height int64) {
	w, h := p.SlideSize()
	p.SlideWidth, p.SlideHeight = width, height
	if width == w && height == h {
		return
	}
	scale := func(page Page, shapes []*Shape) {
		for sh := range AllShapes(shapes) {
			to, r := sh.Place(), sh.Frame
			to.Frame = Rect{X: r.X * width / w, Y: r.Y * height / h, Width: r.Width * width / w, Height: r.Height * height / h}
			p.Move(page, sh, to)
		}
	}
	for _, m := range p.Masters {
		for _, l := range m.Layouts {
			scale(l, l.Shapes)
		}
		scale(m, m.Shapes)
	}
}

// Layout returns the layout of kind of the first master of p, which it adds when
// that master has none.
func (p *Presentation) Layout(kind LayoutKind) *Layout {
	m := p.first()
	for _, l := range m.Layouts {
		if l.Kind == kind {
			return l
		}
	}
	return p.AddLayout(m, kind)
}

// Complete gives p a master when it has none, that of kells, its masters without layout
// one, as office suites want it, and its slides without layout the blank one: readers,
// and what makes presentations, give them theirs.
func (p *Presentation) Complete() {
	p.first()
	for _, m := range p.Masters {
		if len(m.Layouts) == 0 {
			p.AddLayout(m, TitleContentLayout)
		}
	}
	for _, s := range p.Slides {
		if s.Layout == nil {
			s.Layout = p.Layout(BlankLayout)
		}
	}
}

// first returns the first master of p, that of kells when it has none.
func (p *Presentation) first() *Master {
	if len(p.Masters) == 0 {
		w, h := p.SlideSize()
		p.Masters = []*Master{NewMaster(p.Theme, w, h)}
	}
	return p.Masters[0]
}

// AddLayout adds a layout of kind to m, a master of p, and returns it: with its
// title and its content, where it has some, at the place of those of m, those that
// PowerPoint puts elsewhere at the place it gives them.
func (p *Presentation) AddLayout(m *Master, kind LayoutKind) *Layout {
	w, h := p.SlideSize()
	l := newLayout(m, kind, p.ThemeOf(m), w, h)
	m.Layouts = append(m.Layouts, l)
	return l
}
