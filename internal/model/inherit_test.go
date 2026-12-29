package model

import (
	"reflect"
	"testing"
)

// deck returns a presentation of a master, of a layout and of a slide of it, each with a title
// and content, the slide with a fill of its own color alone.
func deck() (p *Presentation, m *Master, l *Layout, s *Slide) {
	p = &Presentation{}
	m = &Master{
		Titles:  TextLevels{{Run: RunFormat{Size: Some[int64](44), Color: Some(p.Theme.At(Text1))}}},
		Content: TextLevels{{Run: RunFormat{Size: Some[int64](28)}}, {Run: RunFormat{Size: Some[int64](24)}}},
		Shapes: []*Shape{
			{Placeholder: TitlePlaceholder, Frame: Rect{Width: 100, Height: 10}, Filling: Filling{HasFill: true, Fill: p.Theme.At(Accent1)},
				Text: TextFrame{Insets: Some(Insets{Left: 1}), Anchor: Some(VAlignMiddle)}},
			{Placeholder: ContentPlaceholder, Index: 1, Frame: Rect{Y: 20, Width: 100, Height: 50}, HasLine: true, Line: 0xFF0000, LineWidth: 2,
				Effects: Effects{Glow: Glow{Radius: 3}}, Text: TextFrame{AutoFit: ShrinkText, NoWrap: true, Direction: Vertical},
				Levels: TextLevels{{Run: RunFormat{Bold: Some(true)}}}},
			{Kind: DrawnShape, Frame: Rect{Width: 5, Height: 5}, Filling: Filling{HasFill: true, Fill: p.Theme.At(Text1)}},
			{Placeholder: FooterPlaceholder, Index: 3, Frame: Rect{Y: 90, Width: 30, Height: 5}},
		},
	}
	l = &Layout{Name: "One", Kind: TitleContentLayout, Master: m, Shapes: []*Shape{
		{Placeholder: TitlePlaceholder, Frame: Rect{Width: 100, Height: 10}, Levels: TextLevels{{Run: RunFormat{Size: Some[int64](60)}}}},
		{Placeholder: ContentPlaceholder, Index: 1, Frame: Rect{Y: 20, Width: 100, Height: 50}},
	}}
	m.Layouts = []*Layout{l}
	s = l.NewSlide()
	p.Masters, p.Slides = []*Master{m}, []*Slide{s}
	return p, m, l, s
}

// A placeholder of a slide takes after that of its index, or else of its role, or, without an
// index, after any that takes after the same of the master.
func TestFollows(t *testing.T) {
	t.Parallel()

	title, left, right, text, footer := &Shape{Placeholder: TitlePlaceholder}, &Shape{Placeholder: ContentPlaceholder, Index: 1},
		&Shape{Placeholder: ContentPlaceholder, Index: 2}, &Shape{Placeholder: TextPlaceholder, Index: 5}, &Shape{Placeholder: FooterPlaceholder, Index: 10}
	drawn := &Shape{Kind: DrawnShape, Index: 2}
	l := &Layout{Shapes: []*Shape{drawn, title, left, right, text, footer}}
	for _, c := range []struct {
		role  Placeholder
		index int
		want  *Shape
	}{
		{TitlePlaceholder, 0, title}, {TitlePlaceholder, 7, title}, {ContentPlaceholder, 2, right}, {ContentPlaceholder, 9, left},
		{PicturePlaceholder, 5, text}, {TextPlaceholder, 0, text}, {SubtitlePlaceholder, 0, left}, {PicturePlaceholder, 9, nil},
		{FooterPlaceholder, 0, footer}, {NumberPlaceholder, 10, nil},
	} {
		if got := l.Follows(&Shape{Placeholder: c.role, Index: c.index}); got != c.want {
			t.Errorf("placeholder %d of index %d takes after %+v", c.role, c.index, got)
		}
	}
	m := &Master{Shapes: []*Shape{drawn, title, left, footer}}
	for role, want := range map[Placeholder]*Shape{TitlePlaceholder: title, SubtitlePlaceholder: left, PicturePlaceholder: left, FooterPlaceholder: footer, DatePlaceholder: nil} {
		if got := m.Follows(&Shape{Placeholder: role, Index: 4}); got != want {
			t.Errorf("placeholder %d of a layout takes after %+v", role, got)
		}
	}

	_, _, of, s := deck()
	if got := Followed(s, s.Shapes[0]); got != of.Shapes[0] {
		t.Errorf("the title of the slide takes after %+v", got)
	}
	if got := Followed(of, of.Shapes[1]); got != of.Master.Shapes[1] {
		t.Errorf("the content of the layout takes after %+v", got)
	}
	if got := Followed(&Slide{}, title); got != nil {
		t.Errorf("the title of a slide without layout takes after %+v", got)
	}
}

// The text of a placeholder has the formats of its master, of its layout and its own, one
// over the other, in the colors of the theme of its page.
func TestLevels(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	title, content := s.Shapes[0], s.Shapes[1]
	title.Levels = TextLevels{{Run: RunFormat{Italic: Some(true)}}}
	black := Some(p.Theme.At(Text1))
	if got, want := p.Levels(s, title), (TextLevels{{Run: RunFormat{Size: Some[int64](60), Color: black, Italic: Some(true)}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("the title is of format %+v", got)
	}
	if got, want := p.Under(s, title), (TextLevels{{Run: RunFormat{Size: Some[int64](60), Color: black}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("under the title is format %+v", got)
	}
	want := TextLevels{{Run: RunFormat{Size: Some[int64](28), Bold: Some(true)}}, {Run: RunFormat{Size: Some[int64](24)}}}
	if got := p.Levels(s, content); !reflect.DeepEqual(got, want) {
		t.Errorf("the content is of format %+v", got)
	}
	if got := p.Under(m, m.Shapes[1]); !reflect.DeepEqual(got, m.Content) {
		t.Errorf("under the content of the master is format %+v", got)
	}

	// A layout that swaps the colors of the theme shows its title in white.
	l.Theme = p.Theme.Swapped()
	if got, want := p.Levels(s, title)[0].Run.Color.Value, l.Theme.At(Text1); got != want || got.RGB() != 0xFFFFFF {
		t.Errorf("the title of a swapped layout is of color %x", got)
	}
	if m.Titles[0].Run.Color != black {
		t.Errorf("that of the master is now of color %x", m.Titles[0].Run.Color.Value)
	}
	if got := p.Levels(&Slide{}, &Shape{Placeholder: TitlePlaceholder}); got != nil {
		t.Errorf("the title of a slide without layout is of format %+v", got)
	}
}

// A placeholder shows what those it takes after have where it has nothing, but for what it
// clears.
func TestShown(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	title, content := s.Shapes[0], s.Shapes[1]
	if got := p.Shown(s, title); !got.HasFill || got.Fill != p.Theme.At(Accent1) || got.Text.Anchor != Some(VAlignMiddle) || got.Text.Insets != Some(Insets{Left: 1}) {
		t.Errorf("the title shows %+v, %+v", got.Filling, got.Text)
	}
	l.Shapes[0].Text.Insets, title.Text.Anchor = Some(Insets{Left: 5}), Some(VAlignBottom)
	if got := p.Shown(s, title); got.Text.Insets != Some(Insets{Left: 5}) || got.Text.Anchor != Some(VAlignBottom) {
		t.Errorf("the text of the title is placed as %+v", got.Text)
	}
	whole := p.Shown(s, content)
	if !whole.HasLine || whole.Line != 0xFF0000 || whole.LineWidth != 2 || whole.Glow.Radius != 3 || whole.Text.AutoFit != ShrinkText || !whole.Text.NoWrap || whole.Text.Direction != Vertical {
		t.Errorf("the content shows %+v", whole)
	}
	drawn := &Shape{Kind: DrawnShape}
	if p.Shown(s, drawn) != drawn {
		t.Error("a shape that is no placeholder does not show itself")
	}

	// What the layout clears, its slides do without, unless they have it again.
	l.Shapes[1].Clears = ClearsLine | ClearsEffects | ClearsNoWrap | ClearsDirection | ClearsAutoFit
	if got := p.Shown(s, content); got.HasLine || got.Effects != (Effects{}) || got.Text != (TextFrame{}) || got.Clears != 0 {
		t.Errorf("without what the layout clears, the content shows %+v", got)
	}
	content.HasLine, content.Line = true, 0x00FF00
	if got := p.Shown(s, content); !got.HasLine || got.Line != 0x00FF00 || got.LineWidth != 0 {
		t.Errorf("with a line of its own, the content shows %+v", got)
	}
	title.Clears = ClearsFill
	if got := p.Shown(s, title); got.HasFill {
		t.Errorf("without a fill, the title shows %+v", got.Filling)
	}

	// The colors of a swapped layout.
	title.Clears = 0
	m.Shapes[0].Fill = p.Theme.At(Background1)
	l.Theme = p.Theme.Swapped()
	if got := p.Shown(s, title); got.Fill != l.Theme.At(Background1) || m.Shapes[0].Fill != p.Theme.At(Background1) {
		t.Errorf("on a swapped layout, the title is filled with %x, that of the master with %x", got.Fill, m.Shapes[0].Fill)
	}
}

// Changing a part of the look of a placeholder gives it the whole part, and removing it
// clears it: the others and the other placeholders stay as they are.
func TestRestyle(t *testing.T) {
	t.Parallel()

	p, m, l, s := deck()
	content := s.Shapes[1]
	p.Restyle(s, content, ClearsLine, func(sh *Shape) { sh.LineWidth = 9 })
	if !content.HasLine || content.Line != 0xFF0000 || content.LineWidth != 9 || content.Clears != 0 || content.Effects != (Effects{}) {
		t.Errorf("with another width, the content has %+v", content)
	}
	if m.Shapes[1].LineWidth != 2 || l.Shapes[1].HasLine {
		t.Errorf("the master has a line of %d, the layout %v", m.Shapes[1].LineWidth, l.Shapes[1].HasLine)
	}
	p.Restyle(s, content, ClearsLine, func(sh *Shape) { sh.HasLine = false })
	if content.HasLine || content.Clears != ClearsLine || p.Shown(s, content).HasLine {
		t.Errorf("without its line, the content has %+v", content)
	}
	p.Restyle(s, content, ClearsLine, func(sh *Shape) { sh.HasLine = true })
	if !content.HasLine || content.Clears != 0 {
		t.Errorf("with a line again, the content has %+v", content)
	}

	// The gradient of the master is not that of the placeholder that changes it.
	m.Shapes[0].Gradient = &Gradient{Stops: []GradientStop{{Color: 1}, {Position: 1, Color: 2}}}
	title := s.Shapes[0]
	p.Restyle(s, title, ClearsFill, func(sh *Shape) { sh.Gradient.Stops[0].Color = 3 })
	if m.Shapes[0].Gradient.Stops[0].Color != 1 || title.Gradient.Stops[0].Color != 3 {
		t.Errorf("the gradient of the master is %+v, that of the title %+v", m.Shapes[0].Gradient, title.Gradient)
	}

	// What takes after nothing has nothing to clear, whether a placeholder or not.
	for _, sh := range []*Shape{{Kind: DrawnShape, Filling: Filling{HasFill: true}}, {Placeholder: DatePlaceholder, Filling: Filling{HasFill: true}}} {
		p.Restyle(s, sh, ClearsFill, func(sh *Shape) { sh.Filling = Filling{} })
		if sh.HasFill || sh.Clears != 0 {
			t.Errorf("without its fill, the shape is %+v", sh)
		}
	}
}

// A placeholder that has all it shows keeps what those it takes after do not give it.
func TestTakeAfter(t *testing.T) {
	t.Parallel()

	p, _, _, s := deck()
	for _, change := range []struct {
		name   string
		of     int
		change func(sh *Shape)
		want   Shape
	}{
		{"nothing", 1, func(*Shape) {}, Shape{}},
		{"a fill", 1, func(sh *Shape) { sh.Filling = Filling{HasFill: true, Fill: 1} }, Shape{Filling: Filling{HasFill: true, Fill: 1}}},
		{"another line", 1, func(sh *Shape) { sh.LineWidth = 7 }, Shape{HasLine: true, Line: 0xFF0000, LineWidth: 7}},
		{"no line", 1, func(sh *Shape) { sh.HasLine, sh.Line, sh.LineWidth = false, 0, 0 }, Shape{Clears: ClearsLine}},
		{"no fill", 0, func(sh *Shape) { sh.Filling = Filling{} }, Shape{Clears: ClearsFill}},
		{"no glow", 1, func(sh *Shape) { sh.Effects = Effects{} }, Shape{Clears: ClearsEffects}},
		{"plain text", 1, func(sh *Shape) { sh.Text = TextFrame{} }, Shape{Clears: ClearsAutoFit | ClearsNoWrap | ClearsDirection}},
		{"other margins", 0, func(sh *Shape) { sh.Text.Insets, sh.Text.Anchor = Some(Insets{}), Some(VAlignTop) },
			Shape{Text: TextFrame{Insets: Some(Insets{}), Anchor: Some(VAlignTop)}}},
	} {
		empty := s.Shapes[change.of]
		sh := p.Shown(s, empty)
		change.change(sh)
		whole := *sh
		p.TakeAfter(s, sh)
		want := change.want
		want.Kind, want.Placeholder, want.Index, want.Frame = empty.Kind, empty.Placeholder, empty.Index, empty.Frame
		if !reflect.DeepEqual(*sh, want) {
			t.Errorf("%s: the placeholder has %+v", change.name, *sh)
		}
		// Shown gives back the whole look, its insets and its anchor stated.
		insets, anchor := TextLayout(&whole)
		got := p.Shown(s, sh)
		gotInsets, gotAnchor := TextLayout(got)
		got.Text.Insets, got.Text.Anchor, whole.Text.Insets, whole.Text.Anchor = Opt[Insets]{}, Opt[VAlign]{}, Opt[Insets]{}, Opt[VAlign]{}
		if !reflect.DeepEqual(*got, whole) && got.outline() != whole.outline() || gotInsets != insets || gotAnchor != anchor {
			t.Errorf("%s: it shows %+v, not %+v", change.name, got, whole)
		}
	}
}

// The slides of a layout show its background, or that of its master, and the shapes of its
// master but its placeholders, in the colors of its theme.
func TestBackdrop(t *testing.T) {
	t.Parallel()

	p, m, l, _ := deck()
	if f := p.Backdrop(l); f.HasFill {
		t.Errorf("behind the slides is %+v", f)
	}
	m.Background = Filling{HasFill: true, Fill: p.Theme.At(Background2)}
	if f := p.Backdrop(l); !reflect.DeepEqual(f, m.Background) {
		t.Errorf("behind the slides is %+v, that of the master %+v", f, m.Background)
	}
	if got := p.Behind(l); len(got) != 1 || got[0] != m.Shapes[2] {
		t.Errorf("behind the slides are %d shapes", len(got))
	}
	l.Theme = p.Theme.Swapped()
	if f := p.Backdrop(l); f.Fill != l.Theme.At(Background2) || m.Background.Fill != p.Theme.At(Background2) {
		t.Errorf("behind the slides of a swapped layout is %x, that of the master %x", f.Fill, m.Background.Fill)
	}
	if got := p.Behind(l); len(got) != 1 || got[0].Fill != l.Theme.At(Text1) || m.Shapes[2].Fill != p.Theme.At(Text1) {
		t.Errorf("behind the slides of a swapped layout is a shape of %x, that of the master of %x", got[0].Fill, m.Shapes[2].Fill)
	}
	l.Background = Filling{HasFill: true, Fill: 1}
	if f := p.Backdrop(l); f.Fill != 1 || p.Backdrop(m).Fill != m.Background.Fill {
		t.Errorf("behind the slides is %+v, that of the master %+v", f, p.Backdrop(m))
	}
	l.HideMasterShapes = true
	if got := p.Behind(l); got != nil {
		t.Errorf("behind the slides of a layout that hides them are %d shapes", len(got))
	}
	if p.Behind(&Layout{}) != nil || p.Backdrop(&Layout{}).HasFill {
		t.Error("something shows behind the slides of a layout without master")
	}

	// The layout of a slide of its own theme.
	own := p.InTheme(l, &Theme{Colors: DefaultTheme.Colors, Fonts: DefaultTheme.Fonts})
	l.Shapes[0].Fill, l.Shapes[0].HasFill = l.Theme.At(Accent1), true
	swapped := p.InTheme(l, &DefaultTheme)
	if own.Master != m || own.Original != nil || swapped.Shapes[0] == l.Shapes[0] || swapped.Shapes[0].Fill != DefaultTheme.At(Accent1) {
		t.Errorf("in another theme, the layout is %+v, its title %+v", own, swapped.Shapes[0])
	}
}
