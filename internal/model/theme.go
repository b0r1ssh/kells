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
	f.EachColor(func(c *Color) { *c = t.Own(*c) })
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
		own[i] = p.Copy()
		for _, r := range own[i].Runs {
			r.Format = t.OwnText(r.Format, from)
		}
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
		f.EachColor(func(c *Color) { *c = t.Own(*c) })
		f.Run = t.OwnText(f.Run, from)
	}
	return &own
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

// LinkFonts makes the fonts of the text of m, read from a format whose themes have none,
// those of t, its theme: that of its titles, and that of the first level of its content.
// The levels that set them then take them from the theme.
func (m *Master) LinkFonts(t *Theme) {
	link := func(first ThemeFont, ls TextLevels) {
		formats := make([]*RunFormat, len(ls))
		for i := range ls {
			formats[len(ls)-1-i] = &ls[i].Run
		}
		t.linkFonts(first, formats)
	}
	link(HeadingFont, m.Titles)
	link(BodyFont, m.Content)
}

// LinkText makes the fonts of f that are those of t, from first on, one for each kind of
// script, those of the theme.
func (t *Theme) LinkText(f *RunFormat, first ThemeFont) {
	for i, font := range []*string{&f.Font, &f.EastAsianFont, &f.ComplexFont} {
		switch *font {
		case "":
		case t.Fonts[first]:
			*font = first.Name()
		case t.Fonts[first+ThemeFont(i)]:
			*font = (first + ThemeFont(i)).Name()
		}
	}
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

// WithColor returns t with c as its color to.
func (t *Theme) WithColor(to ThemeColor, c Color) Theme {
	own := *t.OrDefault()
	own.Colors[to] = c.RGB()
	return own
}

// WithFonts returns t with headings and body as its fonts.
func (t *Theme) WithFonts(headings, body string) Theme {
	own := *t.OrDefault()
	own.Fonts[HeadingFont], own.Fonts[BodyFont] = headings, body
	return own
}

// ChangeTheme makes to the theme of m, and changes with it the colors of m that
// are linked to it, those of a workbook as Excel does. The ready-made table styles
// that nothing changed become those of the new theme, and the pages of a
// presentation that swap the colors of the old one swap those of the new one.
func ChangeTheme(m Colored, to Theme) {
	f := m.Shared()
	from := f.Theme.OrDefault()
	var made []*TableStyle
	for _, s := range f.TableStyles {
		if b := BuiltinTableStyle(s.Name, from); b != nil && *s == *b {
			made = append(made, s)
		}
	}
	_, workbook := m.(*Workbook)
	relink := relinked(from, &to, workbook)
	if p, ok := m.(*Presentation); ok {
		p.eachColorOut(relink)
		p.retheme(from, &to, func(m *Master) bool { return m == nil || m.Theme == nil })
	} else {
		m.EachColor(relink)
	}
	f.SetTheme(to)
	for _, s := range made {
		*s = *BuiltinTableStyle(s.Name, f.Theme)
	}
}

// relinked returns what makes a color that the theme from gives the one that to
// gives in its place, as Excel does in a workbook.
func relinked(from, to *Theme, workbook bool) func(c *Color) {
	return func(c *Color) {
		l, linked := c.Link()
		if !linked || from.Colors[l.To] == to.Colors[l.To] || !from.Gives(*c) {
			return
		}
		*c = to.Color(l)
		if tint, ok := l.Tint(); ok && workbook {
			*c = Tint(to.At(l.To), tint)
		}
	}
}

// ChangeMasterTheme makes to the theme of m, a master of p, as ChangeTheme does:
// that of p with it when m is the first one, which it is the theme of.
func (p *Presentation) ChangeMasterTheme(m *Master, to Theme) {
	if m == p.Masters[0] {
		p.keepThemes(p.Masters[1:])
		ChangeTheme(p, to)
		return
	}
	p.retheme(p.ThemeOf(m).OrDefault(), &to, func(of *Master) bool { return of == m })
	m.Theme = &to
}

// retheme makes the colors of the pages of the masters that of holds for, of the
// theme from, linked to it, those that to gives in their place, and those of their
// pages that swap the colors of from those that to swapped gives. The master of a
// slide without layout is nil.
func (p *Presentation) retheme(from, to *Theme, of func(m *Master) bool) {
	fromSwapped, toSwapped := from.Swapped(), to.Swapped()
	type change struct {
		page     Page
		from, to *Theme
	}
	var changes []change // told before any is made
	for _, page := range p.Pages() {
		m := masterOf(page)
		if !of(m) {
			continue
		}
		var mastered *Theme
		if m != nil {
			mastered = m.Theme
		}
		switch own := page.OwnTheme(); {
		case own == mastered: // no other in between
			changes = append(changes, change{page, from, to})
		case *own.OrDefault() == *fromSwapped:
			changes = append(changes, change{page, fromSwapped, toSwapped})
		}
	}
	for _, c := range changes {
		eachColor(c.page, relinked(c.from, c.to, false))
		for _, page := range []Page{c.page, Remembered(c.page)} {
			var own **Theme
			switch page := page.(type) {
			case *Layout:
				own = &page.Theme
			case *Slide:
				own = &page.Theme
			}
			if own != nil && *own != nil {
				*own = c.to
			}
		}
	}
}

// Swapped returns t with the colors of its texts in place of those of its
// backgrounds, and those in place of these, as the layouts that Office makes dark
// in a light theme, or light in a dark one, have it.
func (t *Theme) Swapped() *Theme {
	s := *t.OrDefault()
	c := &s.Colors
	c[Background1], c[Text1] = c[Text1], c[Background1]
	c[Background2], c[Text2] = c[Text2], c[Background2]
	return &s
}
