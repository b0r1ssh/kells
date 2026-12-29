package model

import "slices"

// SetLayout gives s, a slide of p, the layout l, as office suites change it: its
// placeholders become those of l of their role, or of the content where l has none,
// at the place it gives them, a picture or a table where it is; one that l has no
// place for becomes a text box that looks as it did, left out when empty; those of l
// that s lacks are added, empty, but for those of the footer. The colors of s linked to
// its theme become those of the theme of l.
func (p *Presentation) SetLayout(s *Slide, l *Layout) {
	from := p.ThemeOf(s).OrDefault()
	became, free := s.Match(l)
	shapes := make([]*Shape, 0, len(free)+len(s.Shapes))
	for _, ph := range free {
		shapes = append(shapes, ph.newPlaceholder())
	}
	for _, sh := range s.Shapes {
		ph := became[sh]
		switch {
		case ph != nil:
			sh.Placeholder, sh.Index = ph.Placeholder, ph.Index
			if sh.Kind == TextBoxShape {
				sh.Put(ph.Place())
			}
			if sh.Placeholder == TitlePlaceholder {
				for _, para := range sh.Paragraphs {
					para.ListLevel = 0 // the level of content only
				}
			}
		case sh.Placeholder != NoPlaceholder && sh.empty():
			continue
		case sh.Placeholder != NoPlaceholder:
			p.Release(s, sh)
		}
		shapes = append(shapes, sh)
	}
	s.Shapes, s.Layout = shapes, l
	if to := p.ThemeOf(s).OrDefault(); *to != *from {
		eachColor(s, relinked(from, to, false))
	}
}

// Match returns the placeholders of l that those of s become, and those that none
// does: of the same role and the same index, or of the same role, or that take after
// the same of the master, those of s that hold something first.
func (s *Slide) Match(l *Layout) (became map[*Shape]*Shape, free []*Shape) {
	for _, ph := range l.Shapes {
		if ph.Placeholder != NoPlaceholder && !ph.Placeholder.Footer() {
			free = append(free, ph)
		}
	}
	became = map[*Shape]*Shape{}
	for _, empty := range []bool{false, true} {
		for _, alike := range []func(sh, ph *Shape) bool{
			func(sh, ph *Shape) bool { return ph.Placeholder == sh.Placeholder && ph.Index == sh.Index },
			func(sh, ph *Shape) bool { return ph.Placeholder == sh.Placeholder },
			func(sh, ph *Shape) bool { return ph.Placeholder.base() == sh.Placeholder.base() },
		} {
			for _, sh := range s.Shapes {
				if sh.Placeholder == NoPlaceholder || sh.empty() != empty || became[sh] != nil {
					continue
				}
				if i := slices.IndexFunc(free, func(ph *Shape) bool { return alike(sh, ph) }); i >= 0 {
					became[sh] = free[i]
					free = slices.Delete(free, i, i+1)
				}
			}
		}
	}
	return became, free
}

// empty reports whether sh, a placeholder of a slide, holds nothing.
func (sh *Shape) empty() bool { return sh.Kind == TextBoxShape && len(sh.Paragraphs) == 0 }

// Release makes sh, a placeholder of page, a shape of its own that looks as it did.
func (p *Presentation) Release(page Page, sh *Shape) {
	levels, shown := p.Levels(page, sh), p.Shown(page, sh)
	*sh = *shown
	sh.Filling = sh.Filling.Clone() // that of the shape it took it from stays its own
	sh.Placeholder, sh.Index, sh.Levels = NoPlaceholder, 0, nil
	SettleText(sh)
	for _, para := range sh.Paragraphs {
		para.Settle(levels.At(para.ListLevel))
	}
}

// Settle gives p what level sets where it sets nothing.
func (p *Paragraph) Settle(level TextLevel) {
	p.Format = level.Paragraph.Overlay(p.Format)
	if p.Label == nil && level.Label.Set && level.Label.Value.Style != NoLabel {
		label := level.Label.Value
		p.Label = &label
	}
	for _, r := range p.Runs {
		r.Format = level.Run.Overlay(r.Format)
	}
}

// AddMaster adds a master called name to p, as [NewMaster] makes it, of the theme of
// p, and returns it.
func (p *Presentation) AddMaster(name string) *Master {
	p.first()
	w, h := p.SlideSize()
	m := NewMaster(p.Theme, w, h)
	m.Name = name
	p.Masters = append(p.Masters, m)
	return m
}

// RemoveMaster removes m, a master of p whose layouts no slide has, and which is not
// the only one: the theme of the first one left is that of p.
func (p *Presentation) RemoveMaster(m *Master) {
	i := slices.Index(p.Masters, m)
	p.Masters = slices.Delete(p.Masters, i, i+1)
	first := p.Masters[0]
	if first.Theme == nil {
		return // the same
	}
	p.keepThemes(p.Masters[1:])
	ChangeTheme(p, *first.Theme)
	first.Theme = nil
}

// keepThemes gives those of masters that share the theme of p one of their own, the
// same, which stays when that of p changes.
func (p *Presentation) keepThemes(masters []*Master) {
	for _, m := range masters {
		if m.Theme == nil {
			own := *p.Theme.OrDefault()
			m.Theme = &own
		}
	}
}
