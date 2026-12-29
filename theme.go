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
func (f *file[M]) ThemeColor(c ThemeColor) Color { return themeColorOf(f.shared().Theme, c) }

func themeColorOf(th *model.Theme, c ThemeColor) Color {
	if c.check() != nil {
		return Color{}
	}
	return colorOf(th.At(model.ThemeColor(c)))
}

// SetThemeColor makes color the color c of the theme of the file, and changes
// with it all that is linked to it: what ThemeColor gave its color, new shapes
// and links, table styles, and, in a file read, what an office suite linked to
// its theme. The text and the background of a presentation, and the text of a
// workbook, are Text1 and Background1 where they set no color. The masters of a
// presentation that have another theme keep theirs, which Master.SetThemeColor
// changes. It fails for a color of the theme kells does not know.
func (f *file[M]) SetThemeColor(c ThemeColor, color Color) error {
	if err := c.check(); err != nil {
		return err
	}
	model.ChangeTheme(f.model, f.shared().Theme.WithColor(model.ThemeColor(c), color.model()))
	return nil
}

func (c ThemeColor) check() error {
	if c < Background1 || c > FollowedHyperlink {
		return fmt.Errorf("kells: unknown %v", c)
	}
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
func (f *file[M]) SetThemeFonts(headings, body string) error {
	if err := checkThemeFonts(headings, body); err != nil {
		return err
	}
	model.ChangeTheme(f.model, f.shared().Theme.WithFonts(headings, body))
	return nil
}

func checkThemeFonts(fonts ...string) error {
	for _, font := range fonts {
		if _, ok := model.ThemeFontNamed(font); ok || strings.TrimSpace(font) == "" || strings.IndexFunc(font, unicode.IsControl) >= 0 {
			return fmt.Errorf("kells: theme font %q, not the name of a font", font)
		}
	}
	return nil
}

// ThemeFonts returns the fonts of the theme of the file. Those of a new file are
// those of Office: Calibri Light for the headings, but Calibri in a document,
// and Calibri for the body.
func (f *file[M]) ThemeFonts() (headings, body string) { return themeFontsOf(f.shared().Theme) }

func themeFontsOf(th *model.Theme) (headings, body string) {
	fonts := th.OrDefault().Fonts
	return fonts[model.HeadingFont], fonts[model.BodyFont]
}

// themed is where a text or a shape is, which tells its theme: a file, or a
// slide, a layout or a master, whose theme may be another than that of its
// presentation.
type themed struct {
	file *model.File
	page model.Page // nil out of them, and for the notes of slides
}

// themed returns the file as the place of what it holds.
func (f *file[M]) themed() themed { return themed{file: f.shared()} }

func (t themed) theme() *model.Theme { return t.file.ThemeOf(t.page) }

// own returns c as what is there takes it: linked only if its theme gives it.
func (t themed) own(c Color) model.Color { return t.theme().Own(c.model()) }
