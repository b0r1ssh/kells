package dml

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/xml"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Theme is what DrawingML shapes take from a theme: its colors and its fonts,
// and the widths of the lines of its format scheme.
type Theme struct {
	own model.Theme
	// colors are those of own by the names shapes give them, linked to it:
	// bg1, tx1 and the like, which a color map gives the colors of the color
	// scheme, and dk1, lt1, dk2 and lt2, their names there.
	colors     map[string]model.Color
	lineWidths []int64
	// The fills of the format scheme, those of backgrounds, and its
	// effects.
	fills, backgroundFills []fillStyle
	effects                []effectsSpec
	// Pictures gives the pictures of the part of the theme, those of its
	// fills.
	Pictures Pictures
	// Text is the default text style of a presentation, in the colors of
	// the theme: what the text of its shapes takes last.
	Text model.TextLevels
}

// fillStyle is a fill of the format scheme of a theme: none, a color or a
// gradient, whose colors may be that of the style that picks it. A fill
// kells does not keep fills with that color.
type fillStyle struct {
	none     bool
	color    colorSpec
	gradient *gradientSpec
	picture  *model.PictureFill
}

// themeColors are the names shapes use for the colors of a theme, those of a
// color map, and schemeColors those the default map gives them, in the order
// workbooks number them: Excel puts the light color of each of the first two
// pairs first, whatever [ECMA-376] says.
var (
	themeColors  = [model.ThemeColors]string{"bg1", "tx1", "bg2", "tx2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}
	schemeColors = [model.ThemeColors]string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}
)

// ColorMap gives the names shapes use for the colors of a theme those they
// have in its color scheme.
type ColorMap map[string]string

// DefaultColorMap is the map of PowerPoint masters and of Word settings.
var DefaultColorMap = func() ColorMap {
	m := ColorMap{}
	for i, name := range themeColors {
		m[name] = schemeColors[i]
	}
	return m
}()

// MapOf returns the color map of a master of theme th. The first two colors of
// a scheme are a dark one and a light one, as the next two: in a dark theme,
// the background has the dark one, as in those of PowerPoint, whose table
// styles count on it.
func MapOf(th *model.Theme) ColorMap {
	m := maps.Clone(DefaultColorMap)
	for i := model.Background1; i < model.Accent1; i += 2 {
		if background, text := themeColors[i], themeColors[i+1]; th.Dark(i) {
			m[background], m[text] = m[text], m[background]
		}
	}
	return m
}

// Swapped returns m with the colors of the backgrounds in place of those of the
// texts, and those in place of these: see model.Theme.Swapped.
func (m ColorMap) Swapped() ColorMap {
	s := maps.Clone(m)
	for i := model.Background1; i < model.Accent1; i += 2 {
		s[themeColors[i]], s[themeColors[i+1]] = m[themeColors[i+1]], m[themeColors[i]]
	}
	return s
}

// Following returns m, the map of a master of theme from, for the theme to: with the
// colors of a background and of its text one in place of the other when one of the
// two themes alone has that background dark, see MapOf.
func (m ColorMap) Following(from, to *model.Theme) ColorMap {
	f := maps.Clone(m)
	for i := model.Background1; i < model.Accent1; i += 2 {
		if from.Dark(i) != to.Dark(i) {
			f[themeColors[i]], f[themeColors[i+1]] = m[themeColors[i+1]], m[themeColors[i]]
		}
	}
	return f
}

// Key returns a string that maps alike have alike.
func (m ColorMap) Key() string {
	var b strings.Builder
	for _, name := range themeColors {
		b.WriteString(m[name] + " ")
	}
	return b.String()
}

// Write writes m as element: the p:clrMap of a master, or the
// a:overrideClrMapping of another part.
func (m ColorMap) Write(x *xmlx.Writer, element string) {
	x.Start(element)
	for _, name := range themeColors {
		x.Attr(name, m[name])
	}
	x.End()
}

// ReadColorMap returns the color map of se, the p:clrMap of a master or
// another element of its attributes.
func ReadColorMap(se xml.StartElement) ColorMap {
	colorMap := make(ColorMap, len(se.Attr))
	for _, at := range se.Attr {
		colorMap[at.Name.Local] = strings.TrimSpace(at.Value)
	}
	return colorMap
}

// NewTheme returns the theme of a file without any, of the colors and the
// fonts of model.DefaultTheme.
func NewTheme() *Theme {
	t := &Theme{own: model.DefaultTheme}
	t.mapColors(nil, DefaultColorMap)
	return t
}

// Model returns the colors and the fonts of t, for a model.
func (t *Theme) Model() model.Theme { return t.own }

//go:embed theme1.xml
var themeXML string

// ThemeXML returns a theme part of the colors of th, by the names that colorMap
// gives them, and of its fonts.
func ThemeXML(th *model.Theme, colorMap ColorMap) string {
	th = th.OrDefault()
	if *th == model.DefaultTheme {
		return themeXML
	}
	var b strings.Builder
	x := xmlx.NewWriter(&b)
	for i := range schemeColors {
		if i < 4 {
			i ^= 1 // the dark color of each pair first
		}
		own := schemeColors[i]
		x.Start("a:" + own)
		switch c := th.Colors[slices.IndexFunc(themeColors[:], func(name string) bool { return colorMap[name] == own })]; {
		case own == "lt1" && c == 0xFFFFFF:
			x.Raw(`<a:sysClr val="window" lastClr="FFFFFF"/>`)
		case own == "dk1" && c == 0:
			x.Raw(`<a:sysClr val="windowText" lastClr="000000"/>`)
		default:
			writeColor(x, c, 0)
		}
		x.End()
	}
	_ = x.Flush() // a strings.Builder fails no write
	s := within(themeXML, `<a:clrScheme name="Kells">`, "</a:clrScheme>", b.String())
	for i, name := range []string{"majorFont", "minorFont"} {
		b.Reset()
		for j, script := range []string{"latin", "ea", "cs"} {
			x.Start("a:" + script)
			x.Attr("typeface", th.Fonts[3*i+j])
			x.End()
		}
		_ = x.Flush()
		s = within(s, "<a:"+name+">", "</a:"+name+">", b.String())
	}
	return s
}

// OverrideXML returns a part that overrides the theme of another with the colors
// and the fonts of th: see ThemeXML.
func OverrideXML(th *model.Theme, colorMap ColorMap) string {
	s := ThemeXML(th, colorMap)
	from, to := strings.Index(s, "<a:clrScheme"), strings.Index(s, "<a:fmtScheme")
	return xmlx.Declaration + `<a:themeOverride xmlns:a="` + opc.NSDrawing + `">` + s[from:to] + `</a:themeOverride>`
}

// rootExpr finds the start tag of the root of a theme part.
var rootExpr = regexp.MustCompile(`<(?:[\w.-]+:)?theme\b(?:[^>"']|"[^"]*"|'[^']*')*>`)

// Rename returns part, a theme part, with the name name.
func Rename(part []byte, name string) []byte {
	m := rootExpr.FindIndex(part)
	if m == nil {
		return part
	}
	return slices.Concat(part[:m[0]], xmlx.SetAttr(part[m[0]:m[1]], "name", name), part[m[1]:])
}

// within returns s with inner between start and end, which it has.
func within(s, start, end, inner string) string {
	before, rest, _ := strings.Cut(s, start)
	_, after, _ := strings.Cut(rest, end)
	return before + start + inner + end + after
}

// ThemeOf returns the theme of part, a theme part read already whose colors
// shapes name by colorMap.
func ThemeOf(part []byte, colorMap ColorMap) *Theme {
	t := NewTheme()
	x := xmlx.NewReader(bytes.NewReader(part))
	if _, err := x.Root(); err == nil {
		_ = t.Read(x, colorMap) // without an error the first time
	}
	return t
}

// WithTheme returns o, the parts kept of a file whose main part links to its
// theme, with the theme to in it when it has another, o itself left as it is;
// and whether it holds a theme part at all. The properties of that part are the
// map of its colors, none for the default one.
func WithTheme(o *model.Original, to *model.Theme) (*model.Original, bool) {
	if o == nil {
		return nil, false
	}
	for i, part := range o.Parts {
		if link, ok := o.Link(part.Name); !ok || link.Kind != opc.RelTheme {
			continue
		}
		colorMap := ColorMap(part.Props)
		if colorMap == nil {
			colorMap = DefaultColorMap
		}
		if from, to := ThemeOf(part.Data, colorMap).Model(), *to.OrDefault(); from != to {
			changed := *o
			changed.Parts = slices.Clone(o.Parts)
			changed.Parts[i].Data = ChangeTheme(part.Data, colorMap, from, to)
			o = &changed
		}
		return o, true
	}
	return o, false
}

// Expressions of the colors of a scheme, and of the fonts of the headings and
// of the body, in a theme part, whatever its prefix, which the first group is.
var (
	colorExprs = func() map[string]*regexp.Regexp {
		exprs := map[string]*regexp.Regexp{}
		for _, name := range schemeColors {
			exprs[name] = regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)` + name + `(?:\s[^>]*)?>.*?</(?:[\w.-]+:)?` + name + `\s*>`)
		}
		return exprs
	}()
	fontExprs = [...]*regexp.Regexp{
		regexp.MustCompile(`(?s)<(?:[\w.-]+:)?majorFont\b.*?</(?:[\w.-]+:)?majorFont\s*>`),
		regexp.MustCompile(`(?s)<(?:[\w.-]+:)?minorFont\b.*?</(?:[\w.-]+:)?minorFont\s*>`),
	}
	typefaceExprs = [...]*regexp.Regexp{
		regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)latin\b[^>]*?(?:/>|>.*?</(?:[\w.-]+:)?latin\s*>)`),
		regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)ea\b[^>]*?(?:/>|>.*?</(?:[\w.-]+:)?ea\s*>)`),
		regexp.MustCompile(`(?s)<((?:[\w.-]+:)?)cs\b[^>]*?(?:/>|>.*?</(?:[\w.-]+:)?cs\s*>)`),
	}
)

// ChangeTheme returns part, a theme part whose colors shapes name by colorMap
// and which reads as the theme from, with the colors and the fonts that the
// theme to has in place of its own. It leaves the rest of the part as it is.
func ChangeTheme(part []byte, colorMap ColorMap, from, to model.Theme) []byte {
	for i, name := range themeColors {
		if expr := colorExprs[colorMap[name]]; expr != nil && from.Colors[i] != to.Colors[i] {
			own := colorMap[name]
			part = replaceFirst(part, expr, func(prefix string) string {
				return "<" + prefix + own + "><" + prefix + `srgbClr val="` + to.Colors[i].Hex() + `"/></` + prefix + own + ">"
			})
		}
	}
	for i, font := range to.Fonts {
		if font == from.Fonts[i] {
			continue
		}
		fonts := fontExprs[i/3].FindIndex(part)
		if fonts == nil {
			continue
		}
		script := [...]string{"latin", "ea", "cs"}[i%3]
		changed := replaceFirst(part[fonts[0]:fonts[1]], typefaceExprs[i%3], func(prefix string) string {
			return "<" + prefix + script + ` typeface="` + xmlx.Escape(font) + `"/>`
		})
		part = slices.Concat(part[:fonts[0]], changed, part[fonts[1]:])
	}
	return part
}

// replaceFirst returns data with the first match of expr replaced by what with
// returns for its first group.
func replaceFirst(data []byte, expr *regexp.Regexp, with func(prefix string) string) []byte {
	m := expr.FindSubmatchIndex(data)
	if m == nil {
		return data
	}
	return slices.Concat(data[:m[0]], []byte(with(string(data[m[2]:m[3]]))), data[m[1]:])
}

// Read reads a theme part: its color scheme, whose colors shapes name by
// colorMap, its font scheme and the widths of the lines of its format scheme.
// Of the colors, and of the Latin fonts, those of model.DefaultTheme stand for
// the ones it lacks.
func (t *Theme) Read(x *xmlx.Reader, colorMap ColorMap) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != an("themeElements") {
			return nil
		}
		return t.Override(x, colorMap)
	})
}

// Override reads the elements of a theme x is in, those of a:themeElements or of
// a:themeOverride, in place of those of t.
func (t *Theme) Override(x *xmlx.Reader, colorMap ColorMap) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("clrScheme"):
			scheme := map[string]model.Color{}
			err := x.Children(func(se xml.StartElement) error {
				name := se.Name.Local
				return x.Children(func(se xml.StartElement) error {
					if c, ok := t.Color(x, se); ok {
						scheme[name] = c.RGB()
					}
					return nil
				})
			})
			t.mapColors(scheme, colorMap)
			return err
		case an("fontScheme"):
			return x.Children(func(se xml.StartElement) error {
				latin := model.HeadingFont
				switch se.Name {
				case an("majorFont"):
				case an("minorFont"):
					latin = model.BodyFont
				default:
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					typeface := attr(se, "typeface")
					switch se.Name {
					case an("latin"):
						t.own.Fonts[latin] = cmp.Or(typeface, model.DefaultTheme.Fonts[latin])
					case an("ea"):
						t.own.Fonts[latin+1] = typeface
					case an("cs"):
						t.own.Fonts[latin+2] = typeface
					}
					return nil
				})
			})
		case an("fmtScheme"):
			t.lineWidths, t.fills, t.backgroundFills, t.effects = nil, nil, nil, nil
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("lnStyleLst"):
					return x.Children(func(se xml.StartElement) error {
						if se.Name == an("ln") {
							w := number(se, "w")
							t.lineWidths = append(t.lineWidths, w)
						}
						return nil
					})
				case an("effectStyleLst"):
					return x.Children(func(se xml.StartElement) error {
						if se.Name != an("effectStyle") || len(t.effects) >= maxFillStyles {
							return nil
						}
						var e effectsSpec
						err := x.Children(func(se xml.StartElement) error {
							switch se.Name {
							case an("effectLst"):
								t.readEffectList(x, &e)
							case an("scene3d"), an("sp3d"):
								t.read3D(x, se, &e)
							}
							return nil
						})
						t.effects = append(t.effects, e)
						return err
					})
				case an("fillStyleLst"), an("bgFillStyleLst"):
					fills := &t.fills
					if se.Name.Local == "bgFillStyleLst" {
						fills = &t.backgroundFills
					}
					return x.Children(func(se xml.StartElement) error {
						if len(*fills) < maxFillStyles {
							*fills = append(*fills, t.readFillStyle(x, se))
						}
						return nil
					})
				}
				return nil
			})
		}
		return nil
	})
}

// Named returns the color of t that shapes call name, "tx1" or the like, linked
// to it, and whether it has one.
func (t *Theme) Named(name string) (model.Color, bool) {
	c, ok := t.colors[name]
	return c, ok
}

// mapColors gives t the colors of scheme, by their names there, as colorMap
// maps them.
func (t *Theme) mapColors(scheme map[string]model.Color, colorMap ColorMap) {
	t.colors = map[string]model.Color{}
	for _, name := range schemeColors[:model.Accent1] {
		if c, ok := scheme[name]; ok {
			t.colors[name] = c // not linked, unless colorMap maps it
		}
	}
	for i, name := range themeColors {
		if c, ok := scheme[colorMap[name]]; ok {
			t.own.Colors[i] = c
		}
		linked := t.own.At(model.ThemeColor(i))
		t.colors[name] = linked
		if own := colorMap[name]; slices.Contains(schemeColors[:model.Accent1], own) {
			t.colors[own] = linked
		}
	}
}

// presetColors are the preset colors of DrawingML that slides use most.
var presetColors = map[string]model.Color{
	"black": 0x000000, "white": 0xFFFFFF, "red": 0xFF0000, "green": 0x008000, "blue": 0x0000FF,
	"yellow": 0xFFFF00, "cyan": 0x00FFFF, "magenta": 0xFF00FF, "gray": 0x808080, "grey": 0x808080,
	"darkGray": 0xA9A9A9, "lightGray": 0xD3D3D3, "orange": 0xFFA500, "purple": 0x800080,
	"darkBlue": 0x00008B, "darkRed": 0x8B0000, "darkGreen": 0x006400, "navy": 0x000080,
}

// Color reads the color element se, srgbClr, schemeClr, sysClr, prstClr or
// scrgbClr, with the changes its children make to it: lumMod, lumOff,
// satMod, hueMod, tint and shade. The color of the style, phClr, is none.
func (t *Theme) Color(x *xmlx.Reader, se xml.StartElement) (model.Color, bool) {
	c, ok := t.readColor(x, se)
	if c.style {
		return 0, false
	}
	return c.resolve(0), ok
}

// colorSpec is a color element read: its color, or that of the style that
// uses it, and the changes its children make to it.
type colorSpec struct {
	c       model.Color
	style   bool // phClr: the color of the style
	changes []colorChange
}

// colorChange is a child of a color element: lumMod, tint and the like,
// with its value as a proportion.
type colorChange struct {
	name string
	f    float64
}

// readColor reads the color element se.
func (t *Theme) readColor(x *xmlx.Reader, se xml.StartElement) (colorSpec, bool) {
	var c colorSpec
	ok := true
	switch se.Name {
	case an("srgbClr"):
		c.c, ok = readRGB(attr(se, "val"))
	case an("sysClr"):
		c.c, ok = readRGB(attr(se, "lastClr"))
		if !ok && attr(se, "val") == "window" {
			c.c, ok = 0xFFFFFF, true
		} else if !ok {
			c.c, ok = 0, attr(se, "val") == "windowText"
		}
	case an("schemeClr"):
		name := attr(se, "val")
		c.style = name == "phClr"
		if !c.style {
			c.c, ok = t.Named(name)
		}
	case an("prstClr"):
		c.c, ok = presetColors[attr(se, "val")]
	case an("scrgbClr"):
		var rgb model.Parts
		for i, n := range []string{"r", "g", "b"} {
			rgb[i] = float64(number(se, n)) / HundredPercent
		}
		c.c = rgb.Color()
	default:
		return c, false
	}
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name.Local {
		case "lumMod", "lumOff", "satMod", "hueMod", "tint", "shade", "alpha", "alphaMod", "alphaOff":
			if len(c.changes) < 16 {
				c.changes = append(c.changes, colorChange{se.Name.Local, float64(number(se, "val")) / HundredPercent})
			}
		}
		return nil
	})
	return c, ok
}

// readRGB returns the color v names in hexadecimal digits.
func readRGB(v string) (model.Color, bool) {
	c, err := strconv.ParseUint(v, 16, 32)
	return model.Color(c), err == nil && c <= 0xFFFFFF
}

// resolve returns the color of c, that of the style style for phClr, as
// its changes make it in their order, as Office does: tint and shade in
// linear light, the changes of luminance, saturation and hue in HSL. It is linked
// to that of the theme when its changes are one the model has.
func (c colorSpec) resolve(style model.Color) model.Color {
	base := c.c
	if c.style {
		base = style
	}
	if change, amount, ok := c.change(); ok {
		return base.Changed(change, amount)
	}
	rgb := base.Parts()
	for _, ch := range c.changes {
		f := math.Max(0, math.Min(1, ch.f))
		switch ch.name {
		case "tint":
			rgb = rgb.Tint(f)
		case "shade":
			rgb = rgb.Shade(f)
		case "lumMod", "lumOff", "satMod", "hueMod":
			h, s, l := rgb.HSL()
			switch ch.name {
			case "lumMod":
				l *= ch.f
			case "lumOff":
				l += ch.f
			case "satMod":
				s *= ch.f
			case "hueMod":
				h = math.Mod(math.Max(h*ch.f, 0), 360)
			}
			rgb = model.FromHSL(h, s, l)
		}
	}
	return rgb.Color()
}

// change returns the change of the model that those of c make, and its amount,
// when they make one: none, a tint, a shade, or those of the menus of Office,
// lumMod to go darker, and lumMod with the lumOff that makes it whole to go
// lighter.
func (c colorSpec) change() (change model.ColorChange, amount int, ok bool) {
	kept := 1.0 // of the luminance
	for _, ch := range c.changes {
		if strings.HasPrefix(ch.name, "alpha") {
			continue
		}
		part := func(f float64) int { return int(math.Round(f * model.Whole)) }
		switch {
		case ch.f < 0 || ch.f > 1 || ok && change != model.Darker:
			return 0, 0, false
		case ok && ch.name == "lumOff" && math.Abs(kept+ch.f-1) < 1e-4:
			change, amount = model.Lighter, part(ch.f)
			continue
		case ok:
			return 0, 0, false
		case ch.name == "lumMod":
			change, amount, kept = model.Darker, part(1-ch.f), ch.f
		case ch.name == "tint":
			change, amount = model.Tinted, part(ch.f)
		case ch.name == "shade":
			change, amount = model.Shaded, part(ch.f)
		default:
			return 0, 0, false
		}
		ok = true
	}
	return change, amount, true
}

// transparency returns the transparency of c, from 0 to 1, as its alpha,
// alphaMod and alphaOff make it.
func (c colorSpec) transparency() float64 {
	a := 1.0
	for _, ch := range c.changes {
		switch ch.name {
		case "alpha":
			a = ch.f
		case "alphaMod":
			a *= ch.f
		case "alphaOff":
			a += ch.f
		}
	}
	return model.Transparency(1 - a)
}

// readSolid reads the color of the a:solidFill, or another element of a
// color, x is in.
func (t *Theme) readSolid(x *xmlx.Reader) (c colorSpec, ok bool) {
	_ = x.Children(func(se xml.StartElement) error {
		if v, found := t.readColor(x, se); found && !ok {
			c, ok = v, true
		}
		return nil
	})
	return c, ok
}

// maxFillStyles bounds the fills of a format scheme kells reads: Office
// gives it three of each.
const maxFillStyles = 64

// readFillStyle reads the fill se of a format scheme.
func (t *Theme) readFillStyle(x *xmlx.Reader, se xml.StartElement) fillStyle {
	f := fillStyle{color: colorSpec{style: true}}
	switch se.Name {
	case an("noFill"):
		f.none = true
	case an("gradFill"):
		g := t.readGradient(x)
		f.gradient = &g
	case an("blipFill"):
		f.picture, _ = readPictureFill(x, t.Pictures)
	case an("solidFill"), an("pattFill"):
		_ = x.Children(func(c xml.StartElement) error {
			if c.Name == an("fgClr") {
				return x.Children(func(c xml.StartElement) error {
					if v, ok := t.readColor(x, c); ok {
						f.color = v
					}
					return nil
				})
			}
			if v, ok := t.readColor(x, c); ok && se.Name == an("solidFill") {
				f.color = v
			}
			return nil
		})
	}
	return f
}

// StyleFill returns the fill of the format scheme of index idx, those of
// backgrounds from 1001, its colors the color of the style c. An index
// past those of the theme fills with c.
func (t *Theme) StyleFill(idx int64, c model.Color) model.Filling {
	list, i := t.fills, idx-1
	if idx > 1000 {
		list, i = t.backgroundFills, idx-1001
	}
	if i < 0 || i >= int64(len(list)) {
		return model.Filling{HasFill: true, Fill: c}
	}
	f := list[i]
	switch {
	case f.none:
		return model.Filling{}
	case f.picture != nil:
		return model.Filling{HasFill: true, Fill: c, FillPicture: f.picture}
	case f.gradient != nil:
		g := f.gradient.resolve(model.Some(c))
		switch len(g.Stops) {
		case 0:
			return model.Filling{HasFill: true, Fill: c}
		case 1:
			return model.Filling{HasFill: true, Fill: g.Stops[0].Color, FillTransparency: g.Stops[0].Transparency}
		}
		return model.Filling{HasFill: true, Fill: g.Stops[0].Color, Gradient: g}
	}
	return model.Filling{HasFill: true, Fill: f.color.resolve(c), FillTransparency: f.color.transparency()}
}

// Fill reads the fill element se: whether it is one, whether it fills,
// and with what color; a gradient fills with its first color, a pattern
// with its foreground. A picture fill fills with nothing kells keeps.
func (t *Theme) Fill(x *xmlx.Reader, se xml.StartElement) (known, fills bool, c model.Color) {
	switch se.Name {
	case an("noFill"):
		return true, false, 0
	case an("solidFill"):
		_ = x.Children(func(se xml.StartElement) error {
			if v, ok := t.Color(x, se); ok {
				fills, c = true, v
			}
			return nil
		})
		return true, fills, c
	case an("gradFill"):
		if g := t.ReadGradient(x); len(g.Stops) > 0 {
			return true, true, g.Stops[0].Color
		}
		return true, false, 0
	case an("pattFill"):
		_ = x.Children(func(se xml.StartElement) error {
			if se.Name != an("fgClr") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if v, ok := t.Color(x, se); ok {
					fills, c = true, v
				}
				return nil
			})
		})
		return true, fills, c
	case an("blipFill"), an("grpFill"):
		return true, false, 0
	}
	return false, false, 0
}
