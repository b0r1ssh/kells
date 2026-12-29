package model

import (
	"reflect"
	"slices"
)

// Follows returns the placeholder of m that sh, a placeholder of one of its
// layouts, takes after, nil for none.
func (m *Master) Follows(sh *Shape) *Shape {
	for _, ph := range m.Shapes {
		if ph.Placeholder != NoPlaceholder && ph.Placeholder.base() == sh.Placeholder.base() {
			return ph
		}
	}
	return nil
}

// Follows returns the placeholder of l that sh, a placeholder of one of its
// slides, takes after: that of its index, or else the first of its role, or else,
// for one without index, the first that takes after the same of the master; nil
// for none.
func (l *Layout) Follows(sh *Shape) *Shape {
	var role, base *Shape
	for _, ph := range l.Shapes {
		if ph.Placeholder == NoPlaceholder || ph.Placeholder.base() != sh.Placeholder.base() {
			continue
		}
		switch {
		case ph.Index == sh.Index:
			return ph
		case role == nil && ph.Placeholder == sh.Placeholder:
			role = ph
		case base == nil && sh.Index == 0:
			base = ph
		}
	}
	if role != nil {
		return role
	}
	return base
}

// follower is a placeholder that another takes after, and the page it is on.
type follower struct {
	*Shape
	page Page
}

// followed returns the placeholders that sh, a placeholder of page, takes after,
// the nearest first: that of its layout, then that of its master.
func followed(page Page, sh *Shape) []follower {
	var from []follower
	l, _ := page.(*Layout)
	if s, ok := page.(*Slide); ok && s.Layout != nil {
		l = s.Layout
		if ph := l.Follows(sh); ph != nil {
			from = append(from, follower{ph, l})
			sh = ph
		}
	}
	if l != nil && l.Master != nil {
		if ph := l.Master.Follows(sh); ph != nil {
			from = append(from, follower{ph, l.Master})
		}
	}
	return from
}

// Followed returns the placeholder that sh, a placeholder of page, takes after: that
// of its layout, or else that of its master; nil for none.
func Followed(page Page, sh *Shape) *Shape {
	if from := followed(page, sh); len(from) > 0 {
		return from[0].Shape
	}
	return nil
}

// masterOf returns the master of page, nil for none.
func masterOf(page Page) *Master {
	switch p := page.(type) {
	case *Master:
		return p
	case *Layout:
		return p.Master
	case *Slide:
		if p.Layout != nil {
			return p.Layout.Master
		}
	}
	return nil
}

// recolor returns what gives a color of the page from that a slide or a layout, page,
// shows the one it has there, nil when it is the same: a color linked to a theme is
// that of the theme of the page that shows it.
func (p *Presentation) recolor(from, page Page) func(c *Color) {
	was, is := p.ThemeOf(from).OrDefault(), p.ThemeOf(page).OrDefault()
	if was == is || was.Colors == is.Colors {
		return nil
	}
	return relinked(was, is, false)
}

// Levels returns the formats of the text of sh, a placeholder of page, where its
// paragraphs set none: its own over those of Under.
func (p *Presentation) Levels(page Page, sh *Shape) TextLevels {
	return p.Under(page, sh).Overlay(sh.Levels)
}

// Under returns the formats of the text of sh, a placeholder of page, where it sets
// none: those of its master for its role, under those of the placeholders it takes
// after.
func (p *Presentation) Under(page Page, sh *Shape) TextLevels {
	var ls TextLevels
	over := func(from Page, top TextLevels) {
		if recolor := p.recolor(from, page); recolor != nil && len(top) > 0 {
			top = slices.Clone(top)
			top.EachColor(recolor)
		}
		ls = ls.Overlay(top)
	}
	if m := masterOf(page); m != nil {
		switch sh.Placeholder.base() {
		case TitlePlaceholder:
			over(m, m.Titles)
		case ContentPlaceholder:
			over(m, m.Content)
		}
	}
	for _, ph := range slices.Backward(followed(page, sh)) {
		over(ph.page, ph.Levels)
	}
	return ls
}

// Clears is a set of parts of the look of a placeholder.
type Clears uint8

// The parts of the look of a placeholder.
const (
	ClearsFill      Clears = 1 << iota
	ClearsLine             // the outline
	ClearsEffects          // the shadow and the other effects
	ClearsAutoFit          // its text overflows the frame
	ClearsNoWrap           // its text wraps
	ClearsDirection        // its text runs across
)

// Shown returns sh, a shape of page, as it shows: for a placeholder, with the
// fill, the outline, the effects and the text frame that those it takes after
// have where it has none and does not clear them.
func (p *Presentation) Shown(page Page, sh *Shape) *Shape {
	if sh.Placeholder == NoPlaceholder {
		return sh
	}
	c := *sh
	for _, ph := range followed(page, sh) {
		of := ph.Shape
		if recolor := p.recolor(ph.page, page); recolor != nil {
			own := *of
			own.Filling, own.Paragraphs, own.Levels = of.Filling.Clone(), nil, nil
			own.EachColor(recolor)
			of = &own
		}
		c.inherit(of)
	}
	c.Clears = 0
	return &c
}

// inherit gives sh what it does not set of the look of ph.
func (sh *Shape) inherit(ph *Shape) {
	for part := ClearsFill; part <= ClearsDirection; part <<= 1 {
		if !sh.has(part) && sh.Clears&part == 0 {
			sh.take(part, ph)
		}
	}
	f, under := &sh.Text, ph.Text
	f.Insets, f.Anchor = over(under.Insets, f.Insets), over(under.Anchor, f.Anchor)
	sh.Clears |= ph.Clears
}

// has returns whether sh has a part of a look.
func (sh *Shape) has(part Clears) bool {
	switch part {
	case ClearsFill:
		return sh.HasFill
	case ClearsLine:
		return sh.HasLine
	case ClearsEffects:
		return sh.Effects != Effects{}
	case ClearsAutoFit:
		return sh.Text.AutoFit != NoAutoFit
	case ClearsNoWrap:
		return sh.Text.NoWrap
	}
	return sh.Text.Direction != Horizontal
}

// take gives sh a part of the look of from.
func (sh *Shape) take(part Clears, from *Shape) {
	switch part {
	case ClearsFill:
		sh.Filling = from.Filling
	case ClearsLine:
		sh.HasLine, sh.Line, sh.LineWidth, sh.LineTransparency = from.HasLine, from.Line, from.LineWidth, from.LineTransparency
		sh.Dash, sh.Join, sh.Cap = from.Dash, from.Join, from.Cap
	case ClearsEffects:
		sh.Effects = from.Effects
	case ClearsAutoFit:
		sh.Text.AutoFit = from.Text.AutoFit
	case ClearsNoWrap:
		sh.Text.NoWrap = from.Text.NoWrap
	case ClearsDirection:
		sh.Text.Direction = from.Text.Direction
	}
}

// Restyle has change change a part of the look of sh, a shape of page: a placeholder
// then has it itself, whole, or does without it, whatever those it takes after have.
func (p *Presentation) Restyle(page Page, sh *Shape, part Clears, change func(sh *Shape)) {
	if sh.Placeholder == NoPlaceholder {
		change(sh)
		return
	}
	sh.take(part, p.Shown(page, sh))
	sh.Filling = sh.Filling.Clone()
	change(sh)
	sh.Clears &^= part
	if !sh.has(part) && Followed(page, sh) != nil {
		sh.Clears |= part
	}
}

// TakeAfter keeps of the look of sh, a placeholder of page that has all of what it shows,
// what those it takes after do not give it, and says what of theirs it does without:
// Shown then gives it back.
func (p *Presentation) TakeAfter(page Page, sh *Shape) {
	under := p.Shown(page, &Shape{Kind: sh.Kind, Placeholder: sh.Placeholder, Index: sh.Index})
	last := ClearsEffects
	if sh.Kind == TextBoxShape { // pictures and tables have no text of their own
		last = ClearsDirection
		insets, anchor := TextLayout(sh)
		underInsets, underAnchor := TextLayout(under)
		sh.Text.Insets, sh.Text.Anchor = minus(Some(insets), Some(underInsets)), minus(Some(anchor), Some(underAnchor))
	}
	for part := ClearsFill; part <= last; part <<= 1 {
		has, alike := sh.has(part), sh.alike(part, under)
		if has && alike {
			sh.take(part, &Shape{})
		}
		if !has && !alike {
			sh.Clears |= part
		}
	}
}

// alike returns whether a part of the look of sh and of other is the same.
func (sh *Shape) alike(part Clears, other *Shape) bool {
	switch part {
	case ClearsFill:
		return sh.HasFill == other.HasFill && (!sh.HasFill || reflect.DeepEqual(sh.Filling, other.Filling))
	case ClearsLine:
		return sh.outline() == other.outline()
	case ClearsEffects:
		return sh.Effects == other.Effects
	case ClearsAutoFit:
		return sh.Text.AutoFit == other.Text.AutoFit
	case ClearsNoWrap:
		return sh.Text.NoWrap == other.Text.NoWrap
	}
	return sh.Text.Direction == other.Text.Direction
}

// outline is how the outline of a shape shows, its zero value for one of none.
type outline struct {
	color        Color
	width        int64
	transparency float64
	dash         LineDash
	join         LineJoin
	cap          LineCap
}

func (sh *Shape) outline() outline {
	if !sh.HasLine {
		return outline{}
	}
	return outline{sh.Line, max(sh.LineWidth, 1), sh.LineTransparency, sh.Dash, sh.Join, sh.Cap}
}

// Backdrop returns the background of page, a layout or a master, that its slides
// show when they have none of their own: that of the layout, or else that of its
// master, which fills nothing for the color Background1 of the theme.
func (p *Presentation) Backdrop(page Page) Filling {
	_, own := page.Drawn()
	m := masterOf(page)
	if own.HasFill || m == nil || m == page {
		return *own
	}
	f := m.Background
	if recolor := p.recolor(m, page); recolor != nil {
		f = f.Clone()
		f.EachColor(recolor)
	}
	return f
}

// Behind returns the shapes of its master that the slides of l show behind the
// others, but its placeholders: none when l hides them.
func (p *Presentation) Behind(l *Layout) []*Shape {
	if l.Master == nil || l.HideMasterShapes {
		return nil
	}
	var shapes []*Shape
	for _, sh := range l.Master.Shapes {
		if sh.Placeholder == NoPlaceholder {
			shapes = append(shapes, sh)
		}
	}
	if recolor := p.recolor(l.Master, l); recolor != nil {
		shapes = cloneShapes(shapes)
		for _, sh := range shapes {
			sh.EachColor(recolor)
		}
	}
	return shapes
}

// InTheme returns a layout like l of the theme th, in its colors, as a slide of l
// that has this theme shows it.
func (p *Presentation) InTheme(l *Layout, th *Theme) *Layout {
	c := *l
	c.Theme, c.Original = th, nil
	c.Shapes, c.Background = cloneShapes(l.Shapes), l.Background.Clone()
	if recolor := p.recolor(l, &c); recolor != nil {
		eachColor(&c, recolor)
	}
	return &c
}
