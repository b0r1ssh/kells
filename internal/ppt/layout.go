package ppt

import (
	"fmt"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// The placeholders of a .ppt file take after those of its master alone: PowerPoint 97 to 2003
// have no layouts, only types of slides, which tell what placeholders a slide starts with.
// Each type that slides have is a layout of their master, made for the first one of it.

// held is a placeholder of the page read, before the layout it takes after is known.
type held struct {
	*model.Shape
	of       int             // its type, a PlaceholderEnum
	position int             // its place among those of the type of the slide
	typ      uint16          // the type of its text
	lead     model.TextLevel // what the first paragraph of one of a master sets
}

// settlePlaceholders gives s, the slide of pg whose placeholders are held, its layout, and
// these the formats that they do not take from those of the layout. One that the layout has
// no place for becomes a shape of its own.
func (sc *scope) settlePlaceholders(s *model.Slide, pg *page) {
	s.Layout = sc.layoutOf(s, pg)
	became := sc.match(s, s.Layout)
	for _, h := range sc.held {
		of := became[h.Shape]
		if of != nil {
			h.Placeholder, h.Index = of.Placeholder, of.Index
		}
		if h.Placeholder == model.TitlePlaceholder {
			for _, p := range h.Paragraphs {
				p.ListLevel = 0 // the level of content only
			}
		}
		sc.settle(h.Paragraphs, h.typ, sc.rd.p.Levels(s, h.Shape).At)
		sc.rd.p.TakeAfter(s, h.Shape)
		if of == nil {
			sc.rd.p.Release(s, h.Shape)
		}
	}
}

// layoutOf returns the layout of s, the slide of pg whose placeholders are held: the one that
// its master of title slides is, or that of the slides of its main master of the same type,
// with the same placeholders: those of the type or, where these are not those of the slide,
// its own.
func (sc *scope) layoutOf(s *model.Slide, pg *page) *model.Layout {
	if sc.from.title != nil {
		return sc.from.title
	}
	types := pg.types
	var own []int
	var of, held []model.Placeholder
	for _, pt := range types {
		of = append(of, roles[pt])
	}
	for _, h := range sc.held {
		if h.Placeholder == model.TitlePlaceholder && slices.Contains(held, h.Placeholder) {
			continue // a slide has one title
		}
		own, held = append(own, h.of), append(held, h.Placeholder)
	}
	if !model.Fits(of, held) {
		types = own
	}
	key := fmt.Sprint(pg.geom, types)
	l := sc.from.made[key]
	if l == nil {
		l = sc.newLayout(s, types)
		sc.from.made[key] = l
	}
	return l
}

// newLayout returns a layout of the placeholders of types, made for s, its first slide, whose
// placeholders are held: a title across the slide and content alone are where those of the
// master are, the others where those of s are.
func (sc *scope) newLayout(s *model.Slide, types []int) *model.Layout {
	m := sc.from
	l := &model.Layout{Master: m.model}
	bodies := 0
	for _, pt := range types {
		ph := &model.Shape{Kind: model.TextBoxShape, Placeholder: roles[pt]}
		l.Shapes = append(l.Shapes, ph)
		if ph.Placeholder != model.TitlePlaceholder {
			bodies++
		}
	}
	of := map[*model.Shape]*held{}
	became := sc.match(s, l)
	for _, h := range sc.held {
		if ph := became[h.Shape]; ph != nil {
			of[ph] = h
		}
	}
	for i, ph := range l.Shapes {
		pt, size := types[i], byte(sizeFull)
		if bodies > 1 {
			size = sizeHalf
		}
		typ := textType(pt, size)
		if under := m.model.Follows(ph); under != nil {
			ph.Put(under.Place())
		}
		if h := of[ph]; h != nil {
			typ = h.typ
			if pt != ptTitle && (bodies > 1 || pt == ptCenterTitle || pt == ptSubTitle || vertical(pt)) {
				ph.Put(h.Place())
			}
			if vertical(pt) {
				ph.Text.Direction = h.Text.Direction
			}
		}
		ph.Levels = m.beyond(l, ph, typ, model.TextLevel{})
	}
	l.Master.AddFooter(l)
	l.Master.Add(l)
	return l
}

// match returns the placeholder of the layout l that each of those held of the slide s is:
// the one of its position, or else, where these do not tell, the one that Match finds.
func (sc *scope) match(s *model.Slide, l *model.Layout) map[*model.Shape]*model.Shape {
	var phs []*model.Shape
	for _, ph := range l.Shapes {
		if ph.Placeholder != model.NoPlaceholder && !ph.Placeholder.Footer() {
			phs = append(phs, ph)
		}
	}
	became, taken := map[*model.Shape]*model.Shape{}, make([]bool, len(phs))
	for _, h := range sc.held {
		if i := h.position; i < 0 || i >= len(phs) || taken[i] || phs[i].Placeholder != h.Placeholder {
			became, _ = s.Match(l)
			break
		}
		became[h.Shape], taken[h.position] = phs[h.position], true
	}
	return became
}
