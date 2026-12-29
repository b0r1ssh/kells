package model

// The frames of the placeholders of a new master and of its layouts, those
// PowerPoint gives them on slides of the default size.
var (
	titleFrame        = Rect{X: 838200, Y: 365125, Width: 10515600, Height: 1325563}
	contentFrame      = Rect{X: 838200, Y: 1825625, Width: 10515600, Height: 4351338}
	centerTitleFrame  = Rect{X: 1524000, Y: 1122363, Width: 9144000, Height: 2387600}
	subtitleFrame     = Rect{X: 1524000, Y: 3602038, Width: 9144000, Height: 1655762}
	sectionTitleFrame = Rect{X: 831850, Y: 1709738, Width: 10515600, Height: 2852737}
	sectionTextFrame  = Rect{X: 831850, Y: 4589463, Width: 10515600, Height: 1500187}
)

// onSlide returns r, a frame on a slide of the default size, on one of width by
// height, in proportion.
func onSlide(r Rect, width, height int64) Rect {
	return Rect{X: r.X * width / DefaultSlideWidth, Y: r.Y * height / DefaultSlideHeight,
		Width: r.Width * width / DefaultSlideWidth, Height: r.Height * height / DefaultSlideHeight}
}

// levelIndent is how far the text of a level is from that of the one above, and
// bulletHanging how far before it its bullet starts, in the text of presentations.
const (
	levelIndent   = Inch / 2
	bulletHanging = Inch / 4
)

// NewMaster returns a master as PowerPoint makes them, of theme th, for slides of
// width by height: a title of 44 points in the font of the headings, content in that
// of the body with bullets, of 28 points at its first level down to 18, and a layout
// of each kind.
func NewMaster(th *Theme, width, height int64) *Master {
	text := Some(th.At(Text1))
	title := TextLevel{
		Paragraph: ParagraphFormat{Align: Some(AlignLeft), SpaceBefore: Some[int64](0),
			LineSpacing: Some(LineSpacing{Rule: LineMultiple, Multiple: 0.9}), RightToLeft: Some(false)},
		Run: RunFormat{Font: HeadingFont.Name(), EastAsianFont: HeadingEastAsianFont.Name(), ComplexFont: HeadingComplexFont.Name(),
			Size: Some[int64](44 * Point), Color: text},
		Label: Some(ListLevel{Style: NoLabel}),
	}
	m := &Master{Name: "Kells", Titles: TextLevels{title}, Content: make(TextLevels, ListLevels)}
	for i := range m.Content {
		size, before := int64(18*Point), int64(5*Point)
		if i < 3 {
			size = int64(28-4*i) * Point
		}
		if i == 0 {
			before = 10 * Point
		}
		m.Content[i] = TextLevel{
			Paragraph: ParagraphFormat{Align: Some(AlignLeft), SpaceBefore: Some(before),
				IndentLeft: Some(int64(bulletHanging + i*levelIndent)), FirstLine: Some[int64](-bulletHanging),
				LineSpacing: Some(LineSpacing{Rule: LineMultiple, Multiple: 0.9}), RightToLeft: Some(false)},
			Run: RunFormat{Font: BodyFont.Name(), EastAsianFont: BodyEastAsianFont.Name(), ComplexFont: BodyComplexFont.Name(),
				Size: Some(size), Color: text},
			Label: Some(ListLevel{Style: NumBullet, Text: "•", Font: "Arial"}),
		}
	}
	m.Shapes = []*Shape{
		{Placeholder: TitlePlaceholder, Frame: onSlide(titleFrame, width, height),
			Text: TextFrame{Insets: Some(DefaultInsets), Anchor: Some(VAlignMiddle), AutoFit: ShrinkText}},
		{Placeholder: ContentPlaceholder, Index: 1, Frame: onSlide(contentFrame, width, height),
			Text: TextFrame{Insets: Some(DefaultInsets), AutoFit: ShrinkText}},
	}
	for _, kind := range []LayoutKind{TitleLayout, TitleContentLayout, SectionHeaderLayout, TwoContentLayout, TitleOnlyLayout, BlankLayout} {
		m.Layouts = append(m.Layouts, newLayout(m, kind, th, width, height))
	}
	return m
}

// newLayout returns a layout of kind of m, of theme th, for slides of width by
// height: see AddLayout.
func newLayout(m *Master, kind LayoutKind, th *Theme, width, height int64) *Layout {
	l := &Layout{Name: layoutNames[kind], Kind: kind, Master: m}
	add := func(role Placeholder, index int, frame Rect) *Shape {
		sh := &Shape{Placeholder: role, Index: index, Frame: onSlide(frame, width, height)}
		l.Shapes = append(l.Shapes, sh)
		return sh
	}
	// follow puts a placeholder where that of the master is.
	follow := func(role Placeholder, index int, frame Rect) *Shape {
		sh := add(role, index, frame)
		if ph := m.Follows(sh); ph != nil {
			sh.Frame = ph.Frame
		}
		return sh
	}
	// Text without bullets, smaller from a level to the next.
	plain := func(size, last int, format func(level *TextLevel)) TextLevels {
		ls := make(TextLevels, ListLevels)
		for i := range ls {
			ls[i] = TextLevel{Label: Some(ListLevel{Style: NoLabel}),
				Paragraph: ParagraphFormat{IndentLeft: Some(int64(i * levelIndent)), FirstLine: Some[int64](0)},
				Run:       RunFormat{Size: Some(int64(max(size-4*min(i, 1)-2*max(i-1, 0), last)) * Point)}}
			format(&ls[i])
		}
		return ls
	}
	switch kind {
	case TitleLayout:
		title := add(TitlePlaceholder, 0, centerTitleFrame)
		title.Text.Anchor = Some(VAlignBottom)
		title.Levels = TextLevels{{Paragraph: ParagraphFormat{Align: Some(AlignCenter)}, Run: RunFormat{Size: Some[int64](60 * Point)}}}
		add(SubtitlePlaceholder, 1, subtitleFrame).Levels = plain(24, 16, func(level *TextLevel) {
			level.Paragraph.Align = Some(AlignCenter)
		})
	case TitleContentLayout:
		follow(TitlePlaceholder, 0, titleFrame)
		follow(ContentPlaceholder, 1, contentFrame)
	case SectionHeaderLayout:
		title := add(TitlePlaceholder, 0, sectionTitleFrame)
		title.Text.Anchor = Some(VAlignBottom)
		title.Levels = TextLevels{{Run: RunFormat{Size: Some[int64](60 * Point)}}}
		add(TextPlaceholder, 1, sectionTextFrame).Levels = plain(24, 16, func(level *TextLevel) {
			level.Run.Color = Some(th.At(Text1).Changed(Tinted, Whole*3/4))
		})
	case TwoContentLayout:
		follow(TitlePlaceholder, 0, titleFrame)
		left := follow(ContentPlaceholder, 1, contentFrame)
		right := follow(ContentPlaceholder, 2, contentFrame)
		gap := left.Frame.Width * 152400 / contentFrame.Width
		half := (left.Frame.Width - gap) / 2
		left.Frame.Width = half
		right.Frame.X, right.Frame.Width = right.Frame.X+half+gap, half
	case TitleOnlyLayout:
		follow(TitlePlaceholder, 0, titleFrame)
	}
	return l
}
