package kells

import (
	"fmt"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// Master is a slide master of a presentation, which gives the slides of its layouts
// their theme, their background, the shapes behind theirs and the formatting of their
// text. What changes in it changes for all of them, but for what they set themselves.
//
// It has a shape for its titles and one for the content, its placeholders: those of
// its layouts, then those of the slides, take their place, their look and their text
// styles from them. Its other shapes show on every slide, behind those of the slide.
type Master struct {
	page
	model *model.Master
}

// Layout is a layout of a master: the placeholders its slides start with, and the
// shapes they show behind theirs besides those of the master.
type Layout struct {
	page
	model *model.Layout
}

func wrapMaster(m *model.Master, pres *model.Presentation) *Master {
	return &Master{page: page{of: m, pres: pres}, model: m}
}

func wrapLayout(l *model.Layout, pres *model.Presentation) *Layout {
	return &Layout{page: page{of: l, pres: pres}, model: l}
}

// Masters returns the masters of the presentation, in order. It has one at least,
// the first, whose theme is that of the presentation.
func (pres *Presentation) Masters() []*Master {
	pres.model.Complete()
	masters := make([]*Master, len(pres.model.Masters))
	for i, m := range pres.model.Masters {
		masters[i] = wrapMaster(m, pres.model)
	}
	return masters
}

// AddMaster adds a master called name after the others, of the theme of the
// presentation, as NewPresentation makes one: with a title and content, and a layout
// of every kind but OtherLayout.
func (pres *Presentation) AddMaster(name string) *Master {
	return wrapMaster(pres.model.AddMaster(name), pres.model)
}

// RemoveMaster removes m from the presentation, with its layouts. The next master
// takes the place of the first one, and its theme becomes that of the presentation. It
// fails for the only master of the presentation, one of another presentation, and one
// whose layouts slides have: SetLayout gives them another.
func (pres *Presentation) RemoveMaster(m *Master) error {
	if m == nil || !slices.Contains(pres.model.Masters, m.model) {
		return fmt.Errorf("kells: a master of another presentation")
	}
	if len(pres.model.Masters) == 1 {
		return fmt.Errorf("kells: removing the only master, %q: a presentation has one", m.Name())
	}
	for i, s := range pres.model.Slides {
		if s.Layout != nil && s.Layout.Master == m.model {
			return fmt.Errorf("kells: removing the master %q, which slide %d has the layout %q of", m.Name(), i+1, s.Layout.Name)
		}
	}
	pres.model.RemoveMaster(m.model)
	return nil
}

// SetName sets the name of the master, which office suites show.
func (m *Master) SetName(name string) { m.model.Name = name }

// Name returns the name of the master.
func (m *Master) Name() string { return m.model.Name }

// SetThemeColor sets the color c of the theme of the master, and with it the colors
// linked to it on its shapes, its layouts and their slides, as
// Presentation.SetThemeColor does for the first master.
func (m *Master) SetThemeColor(c ThemeColor, color Color) error {
	if err := c.check(); err != nil {
		return err
	}
	m.pres.ChangeMasterTheme(m.model, m.themed().theme().WithColor(model.ThemeColor(c), color.model()))
	return nil
}

// ThemeColor returns the color c of the theme of the master, linked to it, as
// Presentation.ThemeColor does.
func (m *Master) ThemeColor(c ThemeColor) Color { return themeColorOf(m.themed().theme(), c) }

// SetThemeFonts sets the fonts of the theme of the master, as
// Presentation.SetThemeFonts does for the first master.
func (m *Master) SetThemeFonts(headings, body string) error {
	if err := checkThemeFonts(headings, body); err != nil {
		return err
	}
	m.pres.ChangeMasterTheme(m.model, m.themed().theme().WithFonts(headings, body))
	return nil
}

// ThemeFonts returns the fonts of the theme of the master.
func (m *Master) ThemeFonts() (headings, body string) { return themeFontsOf(m.themed().theme()) }

// Layouts returns the layouts of the master, in order.
func (m *Master) Layouts() []*Layout {
	layouts := make([]*Layout, len(m.model.Layouts))
	for i, l := range m.model.Layouts {
		layouts[i] = wrapLayout(l, m.pres)
	}
	return layouts
}

// AddLayout adds a layout of kind after the others of the master, with the
// placeholders of that kind and the name PowerPoint gives it, which SetName changes:
// one of OtherLayout has none, which AddPlaceholder adds. It fails for a kind kells
// does not know.
func (m *Master) AddLayout(kind LayoutKind) (*Layout, error) {
	if err := kind.check(); err != nil {
		return nil, err
	}
	return wrapLayout(m.pres.AddLayout(m.model, model.LayoutKind(kind)), m.pres), nil
}

// RemoveLayout removes l from the master. It fails for a layout of another master,
// and for one that slides have: SetLayout gives them another.
func (m *Master) RemoveLayout(l *Layout) error {
	i := -1
	if l != nil {
		i = slices.Index(m.model.Layouts, l.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: a layout of another master than %q", m.Name())
	}
	for n, s := range m.pres.Slides {
		if s.Layout == l.model {
			return fmt.Errorf("kells: removing the layout %q, which slide %d has", l.Name(), n+1)
		}
	}
	m.model.Layouts = slices.Delete(m.model.Layouts, i, i+1)
	return nil
}

// SetName sets the name of the layout, which office suites show.
func (l *Layout) SetName(name string) { l.model.Name = name }

// Name returns the name of the layout.
func (l *Layout) Name() string { return l.model.Name }

// Kind returns the kind of the layout, OtherLayout for one of other placeholders than
// those of the kinds.
func (l *Layout) Kind() LayoutKind { return LayoutKind(l.model.Kind) }

// Master returns the master of the layout.
func (l *Layout) Master() *Master { return wrapMaster(l.model.Master, l.pres) }

// AddSlide adds a slide of the layout at the end of the presentation, with its
// placeholders, empty, which office suites show with a prompt until they hold
// something. It fails for a layout removed from the presentation.
func (l *Layout) AddSlide() (*Slide, error) {
	if err := l.check(); err != nil {
		return nil, err
	}
	return addSlide(l.pres, l.model), nil
}

// check fails for a layout that its presentation has no more.
func (l *Layout) check() error {
	if !slices.Contains(l.pres.Masters, l.model.Master) || !slices.Contains(l.model.Master.Layouts, l.model) {
		return fmt.Errorf("kells: the layout %q, removed from the presentation", l.Name())
	}
	return nil
}

// AddPlaceholder adds a placeholder of role to the layout, in frame, in front of its
// other shapes: the slides added then have one, those there are none. The text of a
// title takes the text style of the titles of the master, the others that of its
// content, which TextStyle changes. It fails for NoPlaceholder, a role kells does not
// know, and one there is one of at most, a title, a date, a footer or a slide number,
// when the layout has it.
func (l *Layout) AddPlaceholder(role Placeholder, frame Rect) (*Shape, error) {
	if role <= NoPlaceholder || role > NumberPlaceholder {
		return nil, fmt.Errorf("kells: adding %v to a layout", role)
	}
	index := 0
	for _, sh := range l.model.Shapes {
		if sh.Placeholder == model.NoPlaceholder {
			continue
		}
		if alone := role == TitlePlaceholder || model.Placeholder(role).Footer(); alone && sh.Placeholder == model.Placeholder(role) {
			return nil, fmt.Errorf("kells: the layout %q has a %v", l.Name(), role)
		}
		index = max(index, sh.Index)
	}
	sh := &model.Shape{Placeholder: model.Placeholder(role), Frame: modelRect(frame)}
	if role != TitlePlaceholder {
		sh.Index = index + 1
	}
	l.model.Kind = model.OtherLayout
	return l.add(sh), nil
}

// SetMasterShapesHidden hides the shapes of the master on the slides of the layout,
// or shows them.
func (l *Layout) SetMasterShapesHidden(hidden bool) { l.model.HideMasterShapes = hidden }

// MasterShapesHidden returns whether the slides of the layout do not show the shapes
// of the master.
func (l *Layout) MasterShapesHidden() bool { return l.model.HideMasterShapes }

// SetMasterShapesHidden hides the shapes of the layout and of its master on the
// slide, or shows them.
func (s *Slide) SetMasterShapesHidden(hidden bool) { s.model.HideMasterShapes = hidden }

// MasterShapesHidden returns whether the slide does not show the shapes of its layout
// and of its master.
func (s *Slide) MasterShapesHidden() bool { return s.model.HideMasterShapes }
