package model

import (
	"reflect"
	"testing"
)

// The placeholders of a slide become those of its new layout: those that hold something first,
// by their role and their index, then by their role, then as content.
func TestSetLayout(t *testing.T) {
	t.Parallel()

	p, m, _, s := deck()
	two := p.AddLayout(m, TwoContentLayout)
	s.Shapes[0].Paragraphs = []*Paragraph{{ListLevel: 2, Runs: []*Run{{Text: "A title"}}}}
	picture := &Shape{Kind: PictureShape, Placeholder: ContentPlaceholder, Index: 1, Frame: Rect{X: 3, Y: 3, Width: 3, Height: 3}}
	drawn := &Shape{Kind: DrawnShape, Frame: Rect{X: 1}}
	s.Shapes = []*Shape{drawn, s.Shapes[0], picture}
	p.SetLayout(s, two)
	if s.Layout != two || len(s.Shapes) != 4 {
		t.Fatalf("the slide has %d shapes of layout %q", len(s.Shapes), s.Layout.Name)
	}
	free, title := s.Shapes[0], s.Shapes[2]
	if free.Placeholder != ContentPlaceholder || free.Index != 2 || free.Frame != two.Shapes[2].Frame || len(free.Paragraphs) != 0 {
		t.Errorf("the placeholder it lacked is %+v", free)
	}
	if s.Shapes[1] != drawn || s.Shapes[3] != picture || picture.Frame.X != 3 || picture.Index != 1 {
		t.Errorf("the picture is %+v", picture)
	}
	if title.Frame != two.Shapes[0].Frame || title.Paragraphs[0].ListLevel != 0 {
		t.Errorf("the title is %+v, at level %d", title, title.Paragraphs[0].ListLevel)
	}

	// On a layout without place for them, what holds nothing goes, and the others become
	// shapes that look as they did.
	p, m, l, s := deck()
	blank := p.AddLayout(m, BlankLayout)
	title = s.Shapes[0]
	title.Paragraphs = []*Paragraph{{Runs: []*Run{{Text: "A title"}}}}
	p.SetLayout(s, blank)
	if len(s.Shapes) != 1 || s.Shapes[0] != title || title.Placeholder != NoPlaceholder || title.Levels != nil || title.Fill != p.Theme.At(Accent1) || !title.HasFill ||
		title.Paragraphs[0].Runs[0].Format.Size != Some[int64](60) || title.Paragraphs[0].Runs[0].Format.Color != Some(p.Theme.At(Text1)) {
		t.Errorf("the title left is %+v of %+v", title, title.Paragraphs[0].Runs[0].Format)
	}

	// The colors of the slide become those of the theme of its new layout.
	swapped := p.InTheme(l, p.Theme.Swapped())
	m.Add(swapped)
	s.Shapes[0].Fill = p.Theme.At(Text1)
	p.SetLayout(s, swapped)
	if s.Shapes[len(s.Shapes)-1].Fill != swapped.Theme.At(Text1) {
		t.Errorf("on a swapped layout, a shape is of color %x", s.Shapes[len(s.Shapes)-1].Fill)
	}
}

// A shape released from its layout has a gradient of its own, which changes alone.
func TestReleasedGradient(t *testing.T) {
	t.Parallel()

	p, m, _, s := deck()
	of := &m.Follows(s.Shapes[0]).Filling
	*of = Filling{HasFill: true, Gradient: &Gradient{Stops: []GradientStop{{Color: p.Theme.At(Accent1)}, {Position: 1, Color: p.Theme.At(Accent2)}}}}
	want := of.Clone()
	title := s.Shapes[0]
	title.Paragraphs = []*Paragraph{{Runs: []*Run{{Text: "A title"}}}}
	th := p.Theme.WithColor(Accent1, 0x102030)
	dark := p.InTheme(p.AddLayout(m, BlankLayout), &th)
	m.Add(dark)
	p.SetLayout(s, dark)
	if title.Placeholder != NoPlaceholder || title.Gradient == nil || title.Gradient.Stops[0].Color.RGB() != 0x102030 {
		t.Fatalf("the title is filled with %+v", title.Filling)
	}
	if !reflect.DeepEqual(*of, want) {
		t.Errorf("that of the master changes to %+v", of.Gradient)
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()

	full := []*Paragraph{{Runs: []*Run{{Text: "x"}}}}
	empty, text := &Shape{Kind: TextBoxShape, Placeholder: ContentPlaceholder, Index: 1}, &Shape{Kind: TextBoxShape, Placeholder: ContentPlaceholder, Index: 3, Paragraphs: full}
	sub := &Shape{Kind: TextBoxShape, Placeholder: SubtitlePlaceholder, Index: 1, Paragraphs: full}
	date := &Shape{Placeholder: DatePlaceholder}
	left, right, other := &Shape{Placeholder: ContentPlaceholder, Index: 1}, &Shape{Placeholder: ContentPlaceholder, Index: 2}, &Shape{Placeholder: PicturePlaceholder, Index: 3}
	l := &Layout{Shapes: []*Shape{{Kind: DrawnShape}, date, left, right, other}}

	became, free := (&Slide{Shapes: []*Shape{empty, text, sub, {Kind: DrawnShape}}}).Match(l)
	if became[text] != left || became[sub] != right || became[empty] != other || len(free) != 0 || len(became) != 3 {
		t.Errorf("%d placeholders became others, %d are free", len(became), len(free))
	}
	became, free = (&Slide{Shapes: []*Shape{sub}}).Match(l)
	if became[sub] != left || !reflect.DeepEqual(free, []*Shape{right, other}) {
		t.Errorf("the subtitle became %+v, free are %d", became[sub], len(free))
	}
}

// A placeholder released is a shape of its own that looks as it did: the bullets and the
// formats its levels gave its text are its own.
func TestRelease(t *testing.T) {
	t.Parallel()

	p, m, _, s := deck()
	m.Content[0].Label = Some(ListLevel{Style: NumBullet, Text: "•"})
	m.Content[1].Label = Some(ListLevel{Style: NoLabel})
	m.Content[1].Paragraph.Align = Some(AlignRight)
	own := ListLevel{Style: NumDecimal, Text: "%1."}
	content := s.Shapes[1]
	content.Paragraphs = []*Paragraph{
		{Runs: []*Run{{Text: "a"}, {Text: "b", Format: RunFormat{Size: Some[int64](9)}}}},
		{ListLevel: 1, Runs: []*Run{{Text: "c"}}}, {Label: &own}, {ListLevel: 5},
	}
	p.Release(s, content)
	if content.Placeholder != NoPlaceholder || content.Index != 0 || content.Levels != nil || !content.HasLine || content.Text.AutoFit != ShrinkText {
		t.Errorf("the shape is %+v", content)
	}
	ps := content.Paragraphs
	if ps[0].Label == nil || ps[0].Label.Text != "•" || ps[0].Runs[0].Format.Size != Some[int64](28) || ps[0].Runs[1].Format.Size != Some[int64](9) || ps[0].Runs[1].Format.Bold != Some(true) {
		t.Errorf("the first paragraph is %+v of %+v", ps[0].Label, ps[0].Runs)
	}
	if ps[1].Label != nil || ps[1].Format.Align != Some(AlignRight) || ps[1].Runs[0].Format.Size != Some[int64](24) || ps[2].Label != &own || ps[3].Label != nil {
		t.Errorf("the others are %+v, %+v, %+v", ps[1], ps[2].Label, ps[3].Label)
	}
	ps[0].Label.Text = "-"
	if m.Content[0].Label.Value.Text != "•" {
		t.Error("the label of the paragraph is that of the master")
	}
}

// The first master has the theme of the presentation: another that takes its place gives it
// its own, and those that shared it keep it.
func TestMastersAndThemes(t *testing.T) {
	t.Parallel()

	p, m, _, s := deck()
	first := p.Theme.OrDefault()
	second, third := p.AddMaster("Second"), p.AddMaster("Third")
	if len(p.Masters) != 3 || second.Name != "Second" || second.Theme != nil || len(second.Layouts) != 6 || p.Masters[2] != third {
		t.Fatalf("the masters are %+v", p.Masters)
	}
	red := p.Theme.WithColor(Accent1, 0xFF0000)
	second.Shapes[0].Filling = Filling{HasFill: true, Fill: p.Theme.At(Accent1)}
	on := second.Layouts[1].NewSlide()
	on.Shapes[0].Filling = Filling{HasFill: true, Fill: p.Theme.At(Accent1)}
	p.Slides = append(p.Slides, on)
	p.ChangeMasterTheme(second, red)
	if p.Theme != nil || *second.Theme != red || second.Shapes[0].Fill != red.At(Accent1) || on.Shapes[0].Fill != red.At(Accent1) || m.Shapes[0].Fill != first.At(Accent1) {
		t.Errorf("the second master is of %x, its slide of %x, the first of %x", second.Shapes[0].Fill, on.Shapes[0].Fill, m.Shapes[0].Fill)
	}
	if *p.ThemeOf(on) != red || p.ThemeOf(s).OrDefault() != first {
		t.Errorf("the slides are of themes %+v and %+v", p.ThemeOf(on), p.ThemeOf(s))
	}

	// The theme of the first is that of the presentation, not that of the others.
	green := p.Theme.WithColor(Accent1, 0x00FF00)
	p.ChangeMasterTheme(m, green)
	if *p.Theme != green || m.Theme != nil || m.Shapes[0].Fill != green.At(Accent1) || third.Theme == nil || *third.Theme != *first || *second.Theme != red {
		t.Errorf("the theme is %+v, that of the third master %+v", p.Theme, third.Theme)
	}

	p.Slides = p.Slides[1:]
	p.RemoveMaster(m)
	if len(p.Masters) != 2 || p.Masters[0] != second || second.Theme != nil || *p.Theme != red || on.Shapes[0].Fill != red.At(Accent1) || *third.Theme != *first {
		t.Errorf("without its first master, the presentation is of theme %+v, the others of %+v and %+v", p.Theme, second.Theme, third.Theme)
	}
	p.RemoveMaster(third)
	if len(p.Masters) != 1 || *p.Theme != red {
		t.Errorf("left are %d masters", len(p.Masters))
	}
}

// A layout that swaps the colors of the theme of its master swaps those of the new one, as do
// its slides and those that have a theme of their own like it; what a file has of it follows.
func TestSwappedPagesFollowTheme(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	swapped := p.InTheme(l, p.Theme.Swapped())
	m.Add(swapped)
	(&Original{Format: "f", Shapes: map[*Shape]OriginalShape{}}).Remember(swapped)
	on := swapped.NewSlide()
	on.Background = Filling{HasFill: true, Fill: swapped.Theme.At(Background1)}
	own := &Theme{Colors: DefaultTheme.Colors, Fonts: DefaultTheme.Fonts}
	own.Colors[Accent1] = 0x123456
	apart := l.NewSlide()
	apart.Theme, apart.Background = own, Filling{HasFill: true, Fill: own.At(Accent1)}
	p.Slides = append(p.Slides, on, apart)

	dark := p.Theme.WithColor(Text1, 0x101010)
	ChangeTheme(p, dark)
	if *swapped.Theme != *dark.Swapped() || on.Background.Fill != swapped.Theme.At(Background1) || on.Background.Fill.RGB() != 0x101010 {
		t.Errorf("the swapped layout is of theme %x, its slide of %x", swapped.Theme.Colors, on.Background.Fill)
	}
	if apart.Theme != own || own.Colors[Accent1] != 0x123456 || apart.Background.Fill != own.At(Accent1) || s.OwnTheme() != nil {
		t.Errorf("a slide of its own theme is of %x", apart.Background.Fill)
	}
	if Changed(swapped) {
		t.Error("the layout that only follows the theme is told changed")
	}
	swapped.Name = "Another"
	if !Changed(swapped) {
		t.Error("the layout of another name is not told changed")
	}
}
