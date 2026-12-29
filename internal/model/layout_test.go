package model

import (
	"reflect"
	"slices"
	"testing"
)

// A layout made of its shapes has the kind of its placeholders, whose indexes tell them apart,
// and a name of its own among those of its master.
func TestAddLayoutOfShapes(t *testing.T) {
	t.Parallel()

	ph := func(roles ...Placeholder) []*Shape {
		shapes := make([]*Shape, len(roles))
		for i, role := range roles {
			shapes[i] = &Shape{Placeholder: role, Frame: Rect{X: int64(20 * i), Width: 10}}
		}
		return shapes
	}
	vertical := ph(TitlePlaceholder, ContentPlaceholder)
	vertical[1].Text.Direction = Vertical
	stacked := ph(TitlePlaceholder, ContentPlaceholder, ContentPlaceholder)
	stacked[1].Frame, stacked[2].Frame = Rect{Width: 10}, Rect{Y: 20, Width: 10}
	comparison := ph(TitlePlaceholder, TextPlaceholder, ContentPlaceholder, TextPlaceholder, ContentPlaceholder)
	m := &Master{}
	for _, c := range []struct {
		name    string
		shapes  []*Shape
		kind    LayoutKind
		named   string
		indexes []int
	}{
		{"", nil, BlankLayout, "Blank", nil},
		{"", ph(NoPlaceholder, TitlePlaceholder), TitleOnlyLayout, "Title Only", []int{0, 0}},
		{"", ph(TitlePlaceholder, SubtitlePlaceholder, DatePlaceholder), TitleLayout, "Title Slide", []int{0, 1, 10}},
		{"", ph(ContentPlaceholder, TitlePlaceholder), OtherLayout, "Custom Layout", []int{1, 0}},
		{"", ph(TitlePlaceholder, ContentPlaceholder), TitleContentLayout, "Title and Content", []int{0, 1}},
		{"", ph(TitlePlaceholder, ContentPlaceholder, NumberPlaceholder, FooterPlaceholder), TitleContentLayout, "1_Title and Content", []int{0, 1, 10, 11}},
		{"", ph(TitlePlaceholder, ContentPlaceholder), TitleContentLayout, "2_Title and Content", []int{0, 1}},
		{"", ph(TitlePlaceholder, ContentPlaceholder, ContentPlaceholder), TwoContentLayout, "Two Content", []int{0, 1, 2}},
		{"Stacked", stacked, OtherLayout, "Stacked", []int{0, 1, 2}},
		{"Vertical", vertical, OtherLayout, "Vertical", []int{0, 1}},
		{"Section Header", ph(TitlePlaceholder, TextPlaceholder), SectionHeaderLayout, "Section Header", []int{0, 1}},
		{"Caption", ph(TitlePlaceholder, TextPlaceholder), OtherLayout, "Caption", []int{0, 1}},
		{"", comparison, OtherLayout, "1_Custom Layout", []int{0, 1, 2, 3, 4}},
		{"", ph(slices.Repeat([]Placeholder{PicturePlaceholder}, 11)...), OtherLayout, "2_Custom Layout", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}},
		{"", append(ph(slices.Repeat([]Placeholder{PicturePlaceholder}, 11)...), ph(DatePlaceholder)...), OtherLayout, "3_Custom Layout",
			[]int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
	} {
		l := &Layout{Name: c.name, Shapes: c.shapes}
		m.Add(l)
		var indexes []int
		for _, sh := range l.Shapes {
			indexes = append(indexes, sh.Index)
		}
		if l.Master != m || l.Kind != c.kind || l.Name != c.named || !slices.Equal(indexes, c.indexes) || m.Layouts[len(m.Layouts)-1] != l {
			t.Errorf("a layout %q of %v is %q, of kind %d and of indexes %v, not %q, %d and %v", c.name, Roles(c.shapes), l.Name, l.Kind, indexes, c.named, c.kind, c.indexes)
		}
	}

	m = &Master{Shapes: ph(TitlePlaceholder, DatePlaceholder, NoPlaceholder, NumberPlaceholder)}
	m.Shapes[1].Rotation = 9
	l := &Layout{Shapes: ph(TitlePlaceholder)}
	m.AddFooter(l)
	if len(l.Shapes) != 3 || l.Shapes[1].Placeholder != DatePlaceholder || l.Shapes[1].Place() != m.Shapes[1].Place() || l.Shapes[2].Placeholder != NumberPlaceholder {
		t.Errorf("with the footer of its master, the layout has %+v", l.Shapes)
	}
}

func TestFits(t *testing.T) {
	t.Parallel()

	title, text, content := TitlePlaceholder, TextPlaceholder, ContentPlaceholder
	for _, c := range []struct {
		layout, slide []Placeholder
		want          bool
	}{
		{nil, nil, true}, {[]Placeholder{title}, nil, true}, {nil, []Placeholder{title}, false}, {[]Placeholder{title, text}, []Placeholder{title, content}, true},
		{[]Placeholder{title, text}, []Placeholder{content, content}, false}, {[]Placeholder{content}, []Placeholder{title}, false},
	} {
		if got := Fits(c.layout, c.slide); got != c.want {
			t.Errorf("a layout of %v fits a slide of %v: %v", c.layout, c.slide, got)
		}
	}
}

func TestPlaceholderRoles(t *testing.T) {
	t.Parallel()

	for ph, c := range map[Placeholder]struct {
		footer bool
		index  int
		base   Placeholder
		prompt string
	}{
		TitlePlaceholder:    {false, 0, TitlePlaceholder, "Click to edit Master title style"},
		SubtitlePlaceholder: {false, 0, ContentPlaceholder, "Click to edit Master subtitle style"},
		ContentPlaceholder:  {false, 1, ContentPlaceholder, "Click to edit Master text styles"},
		PicturePlaceholder:  {false, 0, ContentPlaceholder, "Click to edit Master text styles"},
		DatePlaceholder:     {true, 2, DatePlaceholder, "Click to edit Master text styles"},
		NumberPlaceholder:   {true, 4, NumberPlaceholder, "Click to edit Master text styles"},
	} {
		if ph.Footer() != c.footer || ph.MasterIndex() != c.index || ph.base() != c.base || ph.Prompt(0) != c.prompt {
			t.Errorf("placeholder %d: footer %v, index %d, of the master %d, %q", ph, ph.Footer(), ph.MasterIndex(), ph.base(), ph.Prompt(0))
		}
	}
	if a, b := ContentPlaceholder.Prompt(1), ContentPlaceholder.Prompt(8); a != "Second level" || b != "Ninth level" {
		t.Errorf("the prompts of levels 2 and 9 are %q and %q", a, b)
	}
}

// A new master has a layout of each kind, which find their placeholders in it, on slides of
// any size.
func TestNewMaster(t *testing.T) {
	t.Parallel()

	m := NewMaster(nil, DefaultSlideWidth, DefaultSlideHeight)
	if got := Roles(m.Shapes); !slices.Equal(got, []Placeholder{TitlePlaceholder, ContentPlaceholder}) {
		t.Fatalf("the master has placeholders %v", got)
	}
	if m.Titles[0].Run.Size != Some[int64](44*Point) || m.Titles[0].Run.Color != Some(DefaultTheme.At(Text1)) || len(m.Content) != ListLevels ||
		m.Content[0].Run.Size != Some[int64](28*Point) || m.Content[8].Run.Size != Some[int64](18*Point) || m.Content[1].Label.Value.Text != "•" ||
		m.Content[2].Paragraph.IndentLeft != Some[int64](1143000) || m.Content[2].Paragraph.FirstLine != Some[int64](-228600) {
		t.Errorf("its titles are of format %+v, its content %+v", m.Titles, m.Content)
	}
	kinds := make([]LayoutKind, 0, len(m.Layouts))
	for _, l := range m.Layouts {
		kinds = append(kinds, l.Kind)
		if l.Master != m || l.Name != l.Kind.Name() || l.KindOfRoles() != l.Kind || !slices.Equal(Roles(l.Shapes), kindRoles[l.Kind]) {
			t.Errorf("layout %q is of kind %d, with placeholders %v", l.Name, l.Kind, Roles(l.Shapes))
		}
		for _, sh := range l.Shapes {
			if f := sh.Frame; f.X < 0 || f.Y < 0 || f.X+f.Width > DefaultSlideWidth || f.Y+f.Height > DefaultSlideHeight || f.Width <= 0 || f.Height <= 0 || m.Follows(sh) == nil {
				t.Errorf("placeholder %d of layout %q is at %+v", sh.Placeholder, l.Name, f)
			}
		}
	}
	if !slices.Equal(kinds, []LayoutKind{TitleLayout, TitleContentLayout, SectionHeaderLayout, TwoContentLayout, TitleOnlyLayout, BlankLayout}) {
		t.Errorf("the layouts are of kinds %v", kinds)
	}
	title := m.Layouts[0]
	if title.Shapes[0].Levels[0].Run.Size != Some[int64](60*Point) || title.Shapes[1].Levels[0].Run.Size != Some[int64](24*Point) ||
		title.Shapes[1].Levels[1].Run.Size != Some[int64](20*Point) || title.Shapes[1].Levels[8].Run.Size != Some[int64](16*Point) ||
		title.Shapes[1].Levels[0].Label.Value.Style != NoLabel {
		t.Errorf("the title slide has levels %+v and %+v", title.Shapes[0].Levels, title.Shapes[1].Levels)
	}
	if c := m.Layouts[2].Shapes[1].Levels[0].Run.Color.Value; c.RGB() == 0 || c.RGB() == 0xFFFFFF {
		t.Errorf("the text of a section is of color %x", c)
	}

	small := NewMaster(nil, DefaultSlideWidth/2, DefaultSlideHeight*2)
	for i, l := range small.Layouts {
		for j, sh := range l.Shapes {
			if got, want := sh.Frame.Width, m.Layouts[i].Shapes[j].Frame.Width/2; got < want-1 || got > want+1 || sh.Frame.Height < sh.Frame.Y/9 {
				t.Errorf("on small slides, placeholder %d of layout %q is of width %d, not %d", j, l.Name, got, want)
			}
		}
	}

	// A layout added to another master puts its title and its content where that master does.
	p, deck, _, _ := deck()
	l := p.AddLayout(deck, TwoContentLayout)
	if l.Shapes[0].Frame != deck.Shapes[0].Frame || l.Shapes[1].Frame != (Rect{Y: 20, Width: 49, Height: 50}) || l.Shapes[2].Frame != (Rect{X: 50, Y: 20, Width: 49, Height: 50}) {
		t.Errorf("a layout added has frames %+v, %+v, %+v", l.Shapes[0].Frame, l.Shapes[1].Frame, l.Shapes[2].Frame)
	}
	if deck.Layouts[1] != l {
		t.Error("a layout added is not among those of its master")
	}
}

// A presentation gets a master, a layout and slides of it where it lacks them.
func TestComplete(t *testing.T) {
	t.Parallel()

	p := &Presentation{Slides: []*Slide{{}}}
	p.Complete()
	if len(p.Masters) != 1 || len(p.Masters[0].Layouts) != 6 || p.Slides[0].Layout != p.Layout(BlankLayout) || len(p.Slides[0].Shapes) != 0 {
		t.Errorf("the presentation has %d masters, its slide layout %+v", len(p.Masters), p.Slides[0].Layout)
	}
	m := &Master{Name: "Bare"}
	p = &Presentation{Masters: []*Master{m}, Slides: []*Slide{{}}}
	p.Complete()
	if len(p.Masters) != 1 || len(m.Layouts) != 2 || m.Layouts[0].Kind != TitleContentLayout || p.Slides[0].Layout != m.Layouts[1] || m.Layouts[1].Kind != BlankLayout {
		t.Errorf("the master has %d layouts, the slide %+v", len(m.Layouts), p.Slides[0].Layout)
	}
	if l := p.Layout(TitleOnlyLayout); l.Kind != TitleOnlyLayout || len(m.Layouts) != 3 || p.Layout(TitleOnlyLayout) != l {
		t.Errorf("a layout asked for twice is added twice: %d layouts", len(m.Layouts))
	}
	if pages := p.Pages(); len(pages) != 5 || pages[0] != Page(m) || pages[1] != Page(m.Layouts[0]) || pages[4] != Page(p.Slides[0]) {
		t.Errorf("the presentation has %d pages", len(pages))
	}
}

// A slide of a layout has its placeholders, but those of its footer.
func TestNewSlide(t *testing.T) {
	t.Parallel()

	l := &Layout{Shapes: []*Shape{
		{Kind: DrawnShape}, {Placeholder: TitlePlaceholder, Frame: Rect{X: 1}, Rotation: 3, FlipH: true, Paragraphs: []*Paragraph{{}}},
		{Placeholder: PicturePlaceholder, Index: 4, Frame: Rect{X: 2}, Filling: Filling{HasFill: true}}, {Placeholder: NumberPlaceholder, Index: 12},
	}}
	s := l.NewSlide()
	want := []*Shape{{Kind: TextBoxShape, Placeholder: TitlePlaceholder, Frame: Rect{X: 1}, Rotation: 3, FlipH: true}, {Kind: TextBoxShape, Placeholder: PicturePlaceholder, Index: 4, Frame: Rect{X: 2}}}
	if s.Layout != l || !reflect.DeepEqual(s.Shapes, want) {
		t.Errorf("the slide has %+v", s.Shapes)
	}
}

// Moving a placeholder moves those that are where it was because they take their place from
// it, down to the slides, and no other.
func TestMove(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	own := l.NewSlide()
	own.Shapes[0].Frame.X = 7
	p.Slides = append(p.Slides, own)
	to := Place{Frame: Rect{X: 5, Y: 5, Width: 50, Height: 5}, Rotation: 60000, FlipH: true}
	p.Move(m, m.Shapes[0], to)
	if m.Shapes[0].Place() != to || l.Shapes[0].Place() != to || s.Shapes[0].Place() != to {
		t.Errorf("the titles are at %+v, %+v and %+v", m.Shapes[0].Place(), l.Shapes[0].Place(), s.Shapes[0].Place())
	}
	if own.Shapes[0].Frame.X != 7 || s.Shapes[1].Frame != m.Shapes[1].Frame {
		t.Errorf("a title placed apart is at %+v, the content at %+v", own.Shapes[0].Frame, s.Shapes[1].Frame)
	}
	p.Move(l, l.Shapes[1], Place{Frame: Rect{X: 9}})
	if s.Shapes[1].Frame.X != 9 || own.Shapes[1].Frame.X != 9 || m.Shapes[1].Frame.X != 0 {
		t.Errorf("the content is at %d, %d, that of the master at %d", s.Shapes[1].Frame.X, own.Shapes[1].Frame.X, m.Shapes[1].Frame.X)
	}
	p.Move(m, m.Shapes[2], Place{Frame: Rect{X: 3}})
	if m.Shapes[2].Frame.X != 3 {
		t.Errorf("a shape is at %+v", m.Shapes[2].Frame)
	}
}

// Another size of slides scales the masters and the layouts, and the placeholders of slides
// that take their place from them.
func TestResize(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	m.Shapes = append(m.Shapes, &Shape{Kind: GroupShape, Frame: Rect{X: 100, Width: 200, Height: 80}, Shapes: []*Shape{{Frame: Rect{X: 40, Width: 60, Height: 20}}}})
	s.Shapes = append(s.Shapes, &Shape{Kind: DrawnShape, Frame: Rect{X: 30, Width: 10, Height: 10}})
	p.Resize(DefaultSlideWidth/2, DefaultSlideHeight*2)
	if w, h := p.SlideSize(); w != DefaultSlideWidth/2 || h != DefaultSlideHeight*2 {
		t.Errorf("the slides are of %d by %d", w, h)
	}
	content := Rect{Y: 40, Width: 50, Height: 100}
	if m.Shapes[1].Frame != content || l.Shapes[1].Frame != content || s.Shapes[1].Frame != content {
		t.Errorf("the content is at %+v, %+v and %+v", m.Shapes[1].Frame, l.Shapes[1].Frame, s.Shapes[1].Frame)
	}
	if g := m.Shapes[4]; g.Frame != (Rect{X: 50, Width: 100, Height: 160}) || g.Shapes[0].Frame != (Rect{X: 20, Width: 30, Height: 40}) {
		t.Errorf("the group is at %+v, its shape at %+v", g.Frame, g.Shapes[0].Frame)
	}
	if s.Shapes[2].Frame != (Rect{X: 30, Width: 10, Height: 10}) {
		t.Errorf("a shape of the slide is at %+v", s.Shapes[2].Frame)
	}
	p.Resize(DefaultSlideWidth/2, DefaultSlideHeight*2)
	if m.Shapes[1].Frame != content {
		t.Errorf("the same size again puts the content at %+v", m.Shapes[1].Frame)
	}
}
