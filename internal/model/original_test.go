package model

import (
	"reflect"
	"testing"
)

func TestOriginal(t *testing.T) {
	t.Parallel()

	o := &Original{Format: "f", Links: []OriginalLink{
		{ID: "1", Kind: "place", Target: "#A1"}, {ID: "2", Kind: "site", Target: "theme.xml", External: true}, {ID: "3", Kind: "theme", Target: "theme.xml"},
	}}
	var none *Original
	if o.Of("f") != o || o.Of("g") != nil || none.Of("f") != nil {
		t.Error("Of gives what another format kept")
	}
	if l, ok := o.Link("theme.xml"); !ok || l.ID != "3" {
		t.Errorf("the link to the theme is %+v, %v", l, ok)
	}
	if _, ok := o.Link("#A1"); ok {
		t.Error("a place in the content is taken for a part")
	}
	for _, c := range []struct {
		l    OriginalLink
		part bool
	}{{OriginalLink{Target: "a.xml"}, true}, {OriginalLink{Target: "#A1"}, false}, {OriginalLink{Target: "https://x", External: true}, false}} {
		if c.l.ToPart() != c.part {
			t.Errorf("%+v: ToPart() = %v", c.l, !c.part)
		}
	}
}

// What a page read is, but for its layouts and its master, tells whether something changed it.
func TestChanged(t *testing.T) {
	t.Parallel()

	read := func() (*Presentation, *Master, *Layout, *Slide) {
		p, m, l, s := deck()
		for _, page := range []Page{m, l} {
			shapes, _ := page.Drawn()
			o := &Original{Format: "f", Shapes: map[*Shape]OriginalShape{}}
			for i, sh := range *shapes {
				o.Shapes[sh] = OriginalShape{Element: i, Placed: page == Page(m)}
			}
			o.Remember(page)
		}
		return p, m, l, s
	}
	p, m, _, _ := read()
	was := m.Original.Shapes[m.Shapes[0]]
	if was.Was == m.Shapes[0] || !reflect.DeepEqual(was.Was, m.Shapes[0]) || was.Element != 0 || !was.Placed {
		t.Errorf("the file has the title as %+v", was)
	}
	if OriginalOf(m) != m.Original || OriginalOf(p.Slides[0]) != nil || Remembered(p.Slides[0]) != nil || Remembered(m).(*Master).Layouts != nil {
		t.Error("the file of a page is not that kept")
	}

	for _, c := range []struct {
		name           string
		change         func(p *Presentation, m *Master, l *Layout, s *Slide)
		master, layout bool
	}{
		{"nothing", func(*Presentation, *Master, *Layout, *Slide) {}, false, false},
		{"levels that set nothing", func(_ *Presentation, m *Master, l *Layout, _ *Slide) {
			m.Content = append(m.Content, TextLevel{})
			l.Shapes[1].Levels = make(TextLevels, 3)
		}, false, false},
		{"the slide", func(_ *Presentation, _ *Master, _ *Layout, s *Slide) { s.Shapes[0].Frame.X++ }, false, false},
		{"another layout", func(p *Presentation, m *Master, _ *Layout, _ *Slide) { p.AddLayout(m, BlankLayout) }, false, false},
		{"the title of the master", func(_ *Presentation, m *Master, _ *Layout, _ *Slide) { m.Titles[0].Run.Bold = Some(true) }, true, false},
		{"the background", func(_ *Presentation, m *Master, l *Layout, _ *Slide) {
			m.Background, l.Background = Filling{HasFill: true}, Filling{HasFill: true}
		}, true, true},
		{"a shape", func(_ *Presentation, m *Master, _ *Layout, _ *Slide) { m.Shapes[2].Fill = 1 }, true, false},
		{"the order of the shapes", func(_ *Presentation, _ *Master, l *Layout, _ *Slide) {
			l.Shapes[0], l.Shapes[1] = l.Shapes[1], l.Shapes[0]
		}, false, true},
		// The file of the layout does not place its title, which stays while that of the
		// master moves.
		{"a place that the layout took", func(_ *Presentation, m *Master, _ *Layout, _ *Slide) { m.Shapes[0].Frame.X = 9 }, true, true},
		{"the same place", func(p *Presentation, m *Master, _ *Layout, _ *Slide) {
			p.Move(m, m.Shapes[0], Place{Frame: Rect{X: 9}})
		}, true, true},
		{"a click to a slide", func(p *Presentation, m *Master, _ *Layout, s *Slide) {
			m.Shapes[2].Action = Action{Kind: SlideAction, Slide: s}
		}, true, false},
		{"no file", func(_ *Presentation, m *Master, _ *Layout, _ *Slide) { m.Original = nil }, true, false},
	} {
		p, m, l, s := read()
		c.change(p, m, l, s)
		if Changed(m) != c.master || Changed(l) != c.layout {
			t.Errorf("%s: the master is told changed %v, the layout %v", c.name, Changed(m), Changed(l))
		}
	}
}
