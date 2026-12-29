package ppt

import (
	"bytes"
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// schemeColors are the colors of the theme that those of a color scheme stand
// for, as PowerPoint 2007 takes them.
var schemeColors = [...]model.ThemeColor{
	model.Background1, model.Text1, model.Background2, model.Text2,
	model.Accent1, model.Accent2, model.HyperlinkColor, model.FollowedHyperlinkColor,
}

// defaultScheme is the color scheme of a master that states none, that of
// PowerPoint: the background, the text and lines, shadows, the text of
// titles, fills, then three accents.
var defaultScheme = []model.Color{0xFFFFFF, 0x000000, 0x808080, 0x000000, 0xBBE0E3, 0x333399, 0x009999, 0x99CC00}

// schemeOf returns the colors of the ColorSchemeAtom c, nil for a damaged
// one.
func schemeOf(c record) []model.Color {
	if len(c.Data) < 4*len(schemeColors) {
		return nil
	}
	out := make([]model.Color, len(schemeColors))
	for i := range out {
		b := c.Data[4*i:]
		out[i] = model.Color(b[0])<<16 | model.Color(b[1])<<8 | model.Color(b[2])
	}
	return out
}

// look is what a master gives the pages that have its colors: a page of other colors has a
// look of its own.
type look struct {
	rd     *reader
	theme  *model.Theme  // never nil
	scheme []model.Color // the color scheme, of the colors given by index: see link
	styles *textStyles
	known  [textTypes]model.TextLevels // the formats of the texts read, by type: see levels
}

// newLook returns the look of the pages of rd of the theme th, whose color scheme is scheme,
// and of the formats of text styles.
func newLook(rd *reader, th *model.Theme, scheme []model.Color, styles *textStyles) *look {
	return &look{rd: rd, theme: th, scheme: link(th, scheme), styles: styles}
}

// link returns the colors of a color scheme, each linked to the one of the
// theme th it stands for where they are the same.
func link(th *model.Theme, scheme []model.Color) []model.Color {
	out := make([]model.Color, len(scheme))
	for i, c := range scheme {
		out[i] = th.Own(c.RGB().Linked(model.ColorLink{To: schemeColors[i]}))
	}
	return out
}

// lookOf returns the look of pg, a page of the master m: that of m unless pg has colors of
// its own, in the theme of m then.
func (m *master) lookOf(pg *page) *look {
	if pg.flags&fMasterScheme != 0 || pg.scheme == nil {
		return m.look
	}
	th := withScheme(*m.theme, pg.scheme)
	if th == *m.theme {
		return m.look
	}
	return newLook(m.rd, &th, pg.scheme, m.styles)
}

// withScheme returns th in the colors of scheme, with the accents that PowerPoint 2007 makes
// of them; as it is when it has these colors.
func withScheme(th model.Theme, scheme []model.Color) model.Theme {
	own := th
	for i, to := range schemeColors {
		own.Colors[to] = scheme[i]
	}
	if own == th {
		return th
	}
	for to, l := range map[model.ThemeColor]model.ColorLink{
		model.Accent3: {To: model.Background1, Change: model.Tinted, Amount: 60000},
		model.Accent4: {To: model.Text1, Change: model.Shaded, Amount: 70000},
		model.Accent5: {To: model.Accent1, Change: model.Tinted, Amount: 60000},
		model.Accent6: {To: model.Accent2, Change: model.Shaded, Amount: 80000},
	} {
		own.Colors[to] = own.Color(l).RGB()
	}
	return own
}

// themeOf returns the theme of the main master rec, whose color scheme is scheme: the one
// kept with it, which it returns too, or else these colors; and as its fonts those that
// styles, the formats of its texts, give the first level of titles and of bodies.
func (rd *reader) themeOf(rec record, scheme []model.Color, styles *textStyles) (model.Theme, *dml.Theme) {
	kept := rd.readTheme(rec)
	th := withScheme(model.DefaultTheme, scheme)
	if kept != nil {
		th = kept.Model()
	}
	for typ, first := range map[uint16]model.ThemeFont{txTitle: model.HeadingFont, txBody: model.BodyFont} {
		if cf := &styles[typ][0].cf; cf.mask&cfTypeface != 0 && rd.font(cf.font) != "" {
			th.Fonts[first] = rd.font(cf.font)
		}
	}
	return th, kept
}

// readTheme reads the theme that PowerPoint 2007 and later keep with the main master rec: nil
// when there is none, or when it has not the colors of that master, which another program
// changed then.
func (rd *reader) readTheme(rec record) *dml.Theme {
	pkg, ok := rec.Child(rtRoundTripTheme)
	if !ok {
		return nil
	}
	colorMap := dml.DefaultColorMap
	if c, ok := rec.Child(rtRoundTripColorMap); ok {
		if root, err := xmlx.NewReader(bytes.NewReader(c.Data)).Root(); err == nil {
			colorMap = dml.ReadColorMap(root)
		}
	}
	t := dml.NewTheme()
	rd.readPackaged(pkg.Data, themePart, xmlx.NewReader, func(x *xmlx.Reader, _ xml.StartElement) error { return t.Read(x, colorMap) })
	if c, ok := childInstance(rec, rtColorSchemeAtom, 1); ok {
		own := t.Model()
		for i, c := range schemeOf(c) {
			if !own.Gives(c.Linked(model.ColorLink{To: schemeColors[i]})) {
				return nil
			}
		}
	}
	return t
}
