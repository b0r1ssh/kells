package kells

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
)

// ThemeColor is one of the twelve colors of the theme of a file, which the
// menus of Office offer first, each with lighter and darker variants.
type ThemeColor int

// The colors of a theme, and those of the theme of the files kells makes.
const (
	Background1       ThemeColor = iota // white
	Text1                               // black
	Background2                         // light gray
	Text2                               // dark blue gray
	Accent1                             // blue, that of new shapes
	Accent2                             // orange
	Accent3                             // gray
	Accent4                             // gold
	Accent5                             // light blue
	Accent6                             // green
	Hyperlink                           // blue, that of links
	FollowedHyperlink                   // purple
)

// String returns "background 1", "text 1", "accent 1" and so on.
func (c ThemeColor) String() string {
	names := [model.ThemeColors]string{"background 1", "text 1", "background 2", "text 2",
		"accent 1", "accent 2", "accent 3", "accent 4", "accent 5", "accent 6", "hyperlink", "followed hyperlink"}
	if c < 0 || int(c) >= len(names) {
		return fmt.Sprintf("ThemeColor(%d)", int(c))
	}
	return names[c]
}

// ThemeColor returns the color c of the theme of the file, linked to it: the
// text, the fills and the lines it is set to follow SetThemeColor, as do those
// of its Lighter and Darker variants. It returns black for a color kells does
// not know.
func (f *file) ThemeColor(c ThemeColor) Color {
	if c < Background1 || c > FollowedHyperlink {
		return Color{}
	}
	return colorOf(f.anyModel.Shared().Theme.At(model.ThemeColor(c)))
}

// SetThemeColor makes color the color c of the theme of the file, and changes
// with it all that is linked to it: what ThemeColor gave its color, new shapes
// and links, table styles, and, in a file read, what an office suite linked to
// its theme. The text and the background of a presentation, and the text of a
// workbook, are Text1 and Background1 where they set no color. The slides that a
// presentation read has in another theme keep theirs. It fails for a color of
// the theme kells does not know.
func (f *file) SetThemeColor(c ThemeColor, color Color) error {
	if c < Background1 || c > FollowedHyperlink {
		return fmt.Errorf("kells: unknown %v", c)
	}
	model.SetThemeColor(f.anyModel, model.ThemeColor(c), color.model())
	return nil
}

// ThemeFont is one of the two fonts of the theme of a file.
type ThemeFont int

// The fonts of a theme.
const (
	HeadingFont ThemeFont = iota // that of titles and headings
	BodyFont                     // that of the rest of the text
)

// String returns "heading font" or "body font".
func (f ThemeFont) String() string {
	switch f {
	case HeadingFont:
		return "heading font"
	case BodyFont:
		return "body font"
	}
	return fmt.Sprintf("ThemeFont(%d)", int(f))
}

// name returns the name that stands for f in the formats of text.
func (f ThemeFont) name() (string, error) {
	switch f {
	case HeadingFont:
		return model.HeadingFont.Name(), nil
	case BodyFont:
		return model.BodyFont.Name(), nil
	}
	return "", fmt.Errorf("kells: unknown %v", f)
}

// themeFontOf returns the font of the theme that name stands for, and false
// when it is that of a font.
func themeFontOf(name string) (ThemeFont, bool) {
	f, ok := model.ThemeFontNamed(name)
	if f >= model.BodyFont {
		return BodyFont, ok
	}
	return HeadingFont, ok
}

// SetThemeFonts sets the fonts of the theme of the file: that of the headings,
// which the titles of slides and the headings of a document take, and that of
// the body, which the rest of the text takes, unless they set their own. It
// fails for an empty font name, or one with control characters.
func (f *file) SetThemeFonts(headings, body string) error {
	for _, font := range []string{headings, body} {
		if _, ok := model.ThemeFontNamed(font); ok || strings.TrimSpace(font) == "" || strings.IndexFunc(font, unicode.IsControl) >= 0 {
			return fmt.Errorf("kells: theme font %q, not the name of a font", font)
		}
	}
	shared := f.anyModel.Shared()
	theme := *shared.Theme.OrDefault()
	theme.Fonts[model.HeadingFont], theme.Fonts[model.BodyFont] = headings, body
	shared.SetTheme(theme)
	return nil
}

// ThemeFonts returns the fonts of the theme of the file. Those of a new file are
// those of Office: Calibri Light for the headings, but Calibri in a document,
// and Calibri for the body.
func (f *file) ThemeFonts() (headings, body string) {
	fonts := f.anyModel.Shared().Theme.OrDefault().Fonts
	return fonts[model.HeadingFont], fonts[model.BodyFont]
}

// themed is where a text or a shape is, which tells its theme: a file, or a
// slide, whose theme may be another than that of its presentation.
type themed struct {
	file  *model.File
	slide *model.Slide // nil out of slides, and for their notes
}

// themed returns the file as the place of what it holds.
func (f *file) themed() themed { return themed{file: f.anyModel.Shared()} }

func (t themed) theme() *model.Theme { return t.file.ThemeOf(t.slide) }

// own returns c as what is there takes it: linked only if its theme gives it.
func (t themed) own(c Color) model.Color { return t.theme().Own(c.model()) }
