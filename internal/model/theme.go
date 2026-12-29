package model

import (
	"cmp"
	"slices"
)

// Theme is what the look of a file hangs on: the colors that those of its
// text, its fills and its lines may be linked to, see ColorLink, and the
// fonts of its headings and of the rest of its text. Its methods take nil
// for DefaultTheme.
type Theme struct {
	Colors [ThemeColors]Color
	Fonts  [ThemeFonts]string // by ThemeFont, "" for one it leaves to office suites
}

// ThemeColor is one of the colors of a theme, as the menus of Office name
// them, in the order workbooks number them.
type ThemeColor uint8

// The colors of a theme, and their number.
const (
	Background1 ThemeColor = iota
	Text1
	Background2
	Text2
	Accent1
	Accent2
	Accent3
	Accent4
	Accent5
	Accent6
	HyperlinkColor
	FollowedHyperlinkColor
	ThemeColors
)

// ThemeFont is one of the fonts of a theme: that of the headings or of the
// body, for the Latin, Greek and Cyrillic text, for the Chinese, Japanese and
// Korean one, or for that in the scripts of complex layout.
type ThemeFont uint8

// The fonts of a theme, and their number.
const (
	HeadingFont ThemeFont = iota
	HeadingEastAsianFont
	HeadingComplexFont
	BodyFont
	BodyEastAsianFont
	BodyComplexFont
	ThemeFonts
)

// themeFontNames are the names that stand for the fonts of the theme where
// the name of a font goes, those of DrawingML.
var themeFontNames = [ThemeFonts]string{"+mj-lt", "+mj-ea", "+mj-cs", "+mn-lt", "+mn-ea", "+mn-cs"}

// Name returns the name that stands for f where the name of a font goes, in
// a RunFormat: "+mj-lt" for that of the headings.
func (f ThemeFont) Name() string { return themeFontNames[f] }

// ThemeFontNamed returns the font of a theme that name stands for, and
// whether it stands for one.
func ThemeFontNamed(name string) (ThemeFont, bool) {
	i := slices.Index(themeFontNames[:], name)
	return ThemeFont(max(i, 0)), i >= 0
}

// DefaultTheme is the theme of the files kells makes, that of Office 2013 to
// 2021.
var DefaultTheme = Theme{
	Colors: [ThemeColors]Color{0xFFFFFF, 0x000000, 0xE7E6E6, 0x44546A, 0x4472C4, 0xED7D31,
		0xA5A5A5, 0xFFC000, 0x5B9BD5, 0x70AD47, 0x0563C1, 0x954F72},
	Fonts: [ThemeFonts]string{HeadingFont: "Calibri Light", BodyFont: "Calibri"},
}

// OrDefault returns t, DefaultTheme for nil.
func (t *Theme) OrDefault() *Theme {
	if t == nil {
		return &DefaultTheme
	}
	return t
}

// Font returns name, or the font of t it stands for: see ThemeFont.Name.
func (t *Theme) Font(name string) string {
	if f, ok := ThemeFontNamed(name); ok {
		return t.OrDefault().Fonts[f]
	}
	return name
}

// At returns the color to of t, linked to it.
func (t *Theme) At(to ThemeColor) Color { return t.OrDefault().Colors[to].Linked(ColorLink{To: to}) }

// Dark reports whether background, Background1 or Background2, is darker in t
// than the color of text after it.
func (t *Theme) Dark(background ThemeColor) bool {
	return t.At(background).luminance() < t.At(background+1).luminance()
}

// Color returns the color of t that l links to, linked to it.
func (t *Theme) Color(l ColorLink) Color { return t.At(l.To).Changed(l.Change, l.Amount) }

// Gives reports whether t gives c, a color linked to a theme, as it shows: so
// that a file of theme t may hold it, linked.
func (t *Theme) Gives(c Color) bool {
	l, linked := c.Link()
	if !linked {
		return false
	}
	return c.Near(t.Color(l))
}

// Own returns c as a file of theme t holds it: as it shows, and linked only
// when t gives it so.
func (t *Theme) Own(c Color) Color {
	if t.Gives(c) {
		return c
	}
	return c.RGB()
}

// OwnText returns f, of a file of theme from, as one of theme t holds it: in the
// same colors and fonts, linked where t has the same.
func (t *Theme) OwnText(f RunFormat, from *Theme) RunFormat {
	f.eachColor(func(c *Color) { *c = t.Own(*c) })
	for _, name := range []*string{&f.Font, &f.EastAsianFont, &f.ComplexFont} {
		if font := from.Font(*name); t.Font(*name) != font {
			*name = font
		}
	}
	return f
}

// OwnParagraphs does so with ps, paragraphs of text alone: ps itself when both
// themes are the same.
func (t *Theme) OwnParagraphs(ps []*Paragraph, from *Theme) []*Paragraph {
	if *t.OrDefault() == *from.OrDefault() {
		return ps
	}
	own := make([]*Paragraph, len(ps))
	for i, p := range ps {
		c := *p
		c.Runs = slices.Clone(p.Runs)
		for j := range c.Runs {
			c.Runs[j].Format = t.OwnText(c.Runs[j].Format, from)
		}
		own[i] = &c
	}
	return own
}

// OwnStyle does so with s, a table style: s itself when both themes are the
// same.
func (t *Theme) OwnStyle(s *TableStyle, from *Theme) *TableStyle {
	if *t.OrDefault() == *from.OrDefault() {
		return s
	}
	own := *s
	for i := range own.Parts {
		f := &own.Parts[i]
		f.eachColor(func(c *Color) { *c = t.Own(*c) })
		f.Run = t.OwnText(f.Run, from)
	}
	return &own
}

// InOneTheme returns p as a file of one theme holds it: p itself when all its
// slides are of its theme, or else a copy, whose slides show the same colors
// and fonts.
func (p *Presentation) InOneTheme() *Presentation {
	if !slices.ContainsFunc(p.Slides, func(s *Slide) bool { return s.Theme != nil }) {
		return p
	}
	one := *p
	one.Slides = make([]*Slide, len(p.Slides))
	copies := make(map[*Slide]*Slide, len(p.Slides))
	styles := p.TableStyles.SlideIndex()
	for i, s := range p.Slides {
		own := s.Clone()
		one.Slides[i], copies[s] = own, own
		if s.Theme == nil {
			continue
		}
		own.Theme = nil
		own.eachColor(func(c *Color) { *c = p.Theme.Own(*c) })
		own.ownText(p.Theme, s.Theme, styles)
		if c := s.Theme.At(Background1); !s.Background.HasFill && !p.Theme.Gives(c) {
			own.Background = Filling{HasFill: true, Fill: c.RGB()}
		}
	}
	for _, s := range one.Slides {
		for sh := range AllShapes(s.Shapes) {
			if to := copies[sh.Action.Slide]; to != nil {
				sh.Action.Slide = to
			}
		}
	}
	return &one
}

// ownText makes the text of s, of the theme from, show the same on a slide of
// theme t, whose tables have the styles styles: in the same fonts, and in the
// same color where it sets none.
func (s *Slide) ownText(t, from *Theme, styles TableIndex) {
	for sh := range AllShapes(s.Shapes) {
		// What a text that sets nothing shows, and what of it t gives another.
		shows := RunFormat{Font: BodyFont.Name(), Color: Some(from.At(Text1))}
		if sh.Placeholder == TitlePlaceholder {
			shows.Font = HeadingFont.Name()
		}
		if sh.Kind == DrawnShape {
			shows.Color = Opt[Color]{} // white, in any theme
		}
		lacks := t.OwnText(shows, from).Minus(shows)
		own := func(ps []*Paragraph, lacks RunFormat) {
			for _, p := range ps {
				for i := range p.Runs {
					f := &p.Runs[i].Format
					*f = t.OwnText(lacks.Overlay(*f), from)
				}
			}
		}
		own(sh.Paragraphs, lacks)
		if sh.Table == nil {
			continue
		}
		looks := styles.Looks(sh.Table)
		for r, row := range sh.Table.Cells {
			for c := range row {
				own(row[c].Paragraphs, lacks.Under(looks.Cell(r, c).Run))
			}
		}
	}
}

// LinkFonts makes the fonts of the text of d, read from a format whose themes
// have none, those of t, its theme: that of Normal, or else of the defaults,
// the font of its body, and that of Heading 1 the font of its headings. The
// defaults and the styles that set them then take them from the theme.
func (d *Document) LinkFonts(t *Theme) {
	body := []*RunFormat{&d.DefaultRun}
	normal := d.Style(NormalStyle, ParagraphStyle)
	if normal != nil {
		body = append(body, &normal.Run)
	}
	if t.linkFonts(BodyFont, body) { // which the headings inherit
		copy(t.Fonts[HeadingFont:], t.Fonts[BodyFont:])
	}
	// The styles of the headings, each after those it inherits from.
	var headings []*RunFormat
	index := d.IndexStyles()
	for level := 10; level > 0; level-- {
		name := HeadingStyle(level)
		if level == 10 {
			name = TitleStyle
		}
		first := len(headings)
		for range maxBasedOn {
			s := index[StyleKey{ParagraphStyle, name}]
			if s == nil || s == normal {
				break
			}
			headings = append(headings, &s.Run)
			name = s.BasedOn
		}
		slices.Reverse(headings[first:])
	}
	t.linkFonts(HeadingFont, headings)
}

// linkFonts makes the fonts of t from first on, one for each kind of script,
// those that the last of formats to set one sets: those of formats that set
// the same take it from t. It reports whether any does.
func (t *Theme) linkFonts(first ThemeFont, formats []*RunFormat) bool {
	linked := false
	for i, fontOf := range []func(f *RunFormat) *string{
		func(f *RunFormat) *string { return &f.Font },
		func(f *RunFormat) *string { return &f.EastAsianFont },
		func(f *RunFormat) *string { return &f.ComplexFont },
	} {
		name := ""
		for _, f := range formats {
			name = cmp.Or(*fontOf(f), name)
		}
		if name == "" {
			continue
		}
		font := first
		if name != t.Fonts[first] {
			font += ThemeFont(i)
			t.Fonts[font] = name
		}
		for _, f := range formats {
			if own := fontOf(f); *own == name {
				*own, linked = font.Name(), true
			}
		}
	}
	return linked
}

// Colored is a model of any kind, whose colors may be linked to its theme.
type Colored interface {
	Shared() *File
	// EachColor calls fn on each color of the text, the fills and the lines
	// of the model, to change it: on some more than once, and on none of a
	// slide of a theme of its own.
	EachColor(fn func(c *Color))
}

// SetThemeColor makes c the color to of the theme of m, and changes with it
// the colors of m that are linked to it, those of a workbook as Excel does. The
// ready-made table styles that nothing changed become those of the new theme.
func SetThemeColor(m Colored, to ThemeColor, c Color) {
	f := m.Shared()
	old := f.Theme.OrDefault()
	th := *old
	th.Colors[to] = c.RGB()
	var made []*TableStyle
	for _, s := range f.TableStyles {
		if b := BuiltinTableStyle(s.Name, old); b != nil && *s == *b {
			made = append(made, s)
		}
	}
	f.SetTheme(th)
	_, workbook := m.(*Workbook)
	m.EachColor(func(c *Color) {
		l, linked := c.Link()
		if !linked || l.To != to || !old.Gives(*c) {
			return
		}
		*c = f.Theme.Color(l)
		if tint, ok := l.Tint(); ok && workbook {
			*c = Tint(f.Theme.At(to), tint)
		}
	})
	for _, s := range made {
		*s = *BuiltinTableStyle(s.Name, f.Theme)
	}
}
