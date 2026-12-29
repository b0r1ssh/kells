package ppt

import (
	"bytes"
	"cmp"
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

// defaultScheme is the color scheme of a slide that states none, that of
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

// masterScheme returns the color scheme of the master whose slide id is
// id, nil for none: a main master, or a master of title slides.
func (rd *reader) masterScheme(id uint32) []model.Color {
	if s, ok := rd.schemes[id]; ok {
		return s
	}
	var s []model.Color
	if m, ok := rd.master(id); ok {
		if c, ok := childInstance(m, rtColorSchemeAtom, 1); ok {
			s = schemeOf(c)
		}
	}
	rd.schemes[id] = s
	return s
}

// link returns the colors of a color scheme, each linked to the one of the
// theme it stands for where they are the same.
func (rd *reader) link(scheme []model.Color) []model.Color {
	out := make([]model.Color, len(scheme))
	for i, c := range scheme {
		out[i] = rd.p.Theme.Own(c.Linked(model.ColorLink{To: schemeColors[i]}))
	}
	return out
}

// theme returns the theme that PowerPoint 2007 and later keep with the master
// whose slide id is id, or with the main master it follows, read once: nil when
// there is none, or when it has not the colors of that master, which another
// program changed then.
func (rd *reader) theme(id uint32) *dml.Theme {
	if t, ok := rd.themes[id]; ok {
		return t
	}
	var t *dml.Theme
	if m, ok := rd.mainMaster(id); ok {
		t = rd.readTheme(m)
	}
	rd.themes[id] = t
	return t
}

// readTheme reads the theme kept with master: see theme.
func (rd *reader) readTheme(master record) *dml.Theme {
	pkg, ok := master.Child(rtRoundTripTheme)
	if !ok {
		return nil
	}
	colorMap := dml.DefaultColorMap
	if c, ok := master.Child(rtRoundTripColorMap); ok {
		if root, err := xmlx.NewReader(bytes.NewReader(c.Data)).Root(); err == nil {
			colorMap = dml.ReadColorMap(root)
		}
	}
	t := dml.NewTheme()
	rd.readPackaged(pkg.Data, themePart, xmlx.NewReader, func(x *xmlx.Reader, _ xml.StartElement) error { return t.Read(x, colorMap) })
	if c, ok := childInstance(master, rtColorSchemeAtom, 1); ok {
		own := t.Model()
		for i, c := range schemeOf(c) {
			if !own.Gives(c.Linked(model.ColorLink{To: schemeColors[i]})) {
				return nil
			}
		}
	}
	return t
}

// setTheme gives the presentation the theme of its first master: the one kept
// with it, or else the colors of its color scheme, with accents made of them as
// PowerPoint 2007 makes them; and as its fonts those that the text styles of
// the master give the first level of titles and of bodies.
func (rd *reader) setTheme() {
	m, ok := rd.mainMaster(rd.firstMaster)
	if !ok {
		return
	}
	th := model.DefaultTheme
	if t := rd.theme(rd.firstMaster); t != nil {
		th = t.Model()
	} else {
		scheme := rd.masterScheme(rd.firstMaster)
		if scheme == nil {
			scheme = defaultScheme
		}
		for i, to := range schemeColors {
			th.Colors[to] = scheme[i]
		}
		for to, l := range map[model.ThemeColor]model.ColorLink{
			model.Accent3: {To: model.Background1, Change: model.Tinted, Amount: 60000},
			model.Accent4: {To: model.Text1, Change: model.Shaded, Amount: 70000},
			model.Accent5: {To: model.Accent1, Change: model.Tinted, Amount: 60000},
			model.Accent6: {To: model.Accent2, Change: model.Shaded, Amount: 80000},
		} {
			th.Colors[to] = th.Color(l).RGB()
		}
	}
	font := func(typ uint16) (font string) {
		masterStyle(m, typ, func(level int, _ pfRun, cf cfRun) {
			if level == 0 && cf.mask&cfTypeface != 0 && int(cf.font) < len(rd.fonts) {
				font = rd.fonts[cf.font]
			}
		})
		return font
	}
	th.Fonts[model.HeadingFont] = cmp.Or(font(txTitle), th.Fonts[model.HeadingFont])
	th.Fonts[model.BodyFont] = cmp.Or(font(txBody), th.Fonts[model.BodyFont])
	rd.p.SetTheme(th)
}
