package dml

import (
	_ "embed"
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Theme is what DrawingML shapes take from a theme: the colors of its
// color scheme, by their own names (dk1, accent1...) and by those a color
// map gives them (bg1, tx1...), the fonts of the headings and of the body,
// and the widths of the lines of its format scheme.
type Theme struct {
	colors     map[string]model.Color
	major      [3]string // the Latin, East Asian and complex fonts of the headings
	minor      [3]string // those of the body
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
	Text ListStyle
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

// NewTheme returns an empty theme, which knows no color.
func NewTheme() *Theme { return &Theme{colors: map[string]model.Color{}} }

// DefaultColorMap maps the names shapes use to those of the color scheme,
// as PowerPoint masters and Word settings do.
var DefaultColorMap = map[string]string{
	"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2",
	"accent1": "accent1", "accent2": "accent2", "accent3": "accent3", "accent4": "accent4",
	"accent5": "accent5", "accent6": "accent6", "hlink": "hlink", "folHlink": "folHlink",
}

// schemeColors are the names of the colors of a scheme, in the order workbooks
// number them: Excel puts the light color of each of the first two pairs first,
// whatever [ECMA-376] says.
var schemeColors = [len(model.Theme{})]string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3",
	"accent4", "accent5", "accent6", "hlink", "folHlink"}

// Workbook returns the colors of the scheme of t as a workbook has them, those of
// model.DefaultTheme for the ones t lacks.
func (t *Theme) Workbook() *model.Theme {
	th := model.DefaultTheme
	for i, name := range schemeColors {
		if c, ok := t.colors[name]; ok {
			th[i] = c
		}
	}
	return &th
}

//go:embed theme1.xml
var themeXML string

// ThemeXML returns a theme part of the colors th, nil for model.DefaultTheme, and
// of the fonts heading and body.
func ThemeXML(th *model.Theme, heading, body string) string {
	s := strings.NewReplacer(`<a:latin typeface="Calibri Light"/>`, `<a:latin typeface="`+xmlx.Escape(heading)+`"/>`,
		`<a:latin typeface="Calibri"/>`, `<a:latin typeface="`+xmlx.Escape(body)+`"/>`).Replace(themeXML)
	if th == nil {
		return s
	}
	const end = "</a:clrScheme>"
	colors := s[strings.Index(s, "<a:dk1>"):strings.Index(s, end)]
	var b strings.Builder
	for i := range schemeColors {
		if i < 4 {
			i ^= 1 // the dark color of each pair first
		}
		b.WriteString(`<a:` + schemeColors[i] + `><a:srgbClr val="` + th[i].Hex() + `"/></a:` + schemeColors[i] + `>`)
	}
	return strings.Replace(s, colors, b.String(), 1)
}

// ReadColorMap returns the color map of se, the p:clrMap of a master or
// another element of its attributes, for MapColors.
func ReadColorMap(se xml.StartElement) map[string]string {
	colorMap := make(map[string]string, len(se.Attr))
	for _, at := range se.Attr {
		colorMap[at.Name.Local] = strings.TrimSpace(at.Value)
	}
	return colorMap
}

// Scheme returns the color of the scheme called name: dk1, accent1 and the
// like, or a name MapColors gave it.
func (t *Theme) Scheme(name string) (model.Color, bool) {
	c, ok := t.colors[name]
	return c, ok
}

// MapColors gives each name of colorMap the color of the scheme it maps.
func (t *Theme) MapColors(colorMap map[string]string) {
	for from, to := range colorMap {
		if c, ok := t.colors[to]; ok {
			t.colors[from] = c
		}
	}
}

// Read reads a theme part: its color scheme, its font scheme and the
// widths of the lines of its format scheme.
func (t *Theme) Read(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != an("themeElements") {
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case an("clrScheme"):
				return x.Children(func(se xml.StartElement) error {
					name := se.Name.Local
					return x.Children(func(se xml.StartElement) error {
						if c, ok := t.Color(x, se); ok {
							t.colors[name] = c
						}
						return nil
					})
				})
			case an("fontScheme"):
				return x.Children(func(se xml.StartElement) error {
					var fonts *[3]string
					switch se.Name {
					case an("majorFont"):
						fonts = &t.major
					case an("minorFont"):
						fonts = &t.minor
					default:
						return nil
					}
					return x.Children(func(se xml.StartElement) error {
						switch se.Name {
						case an("latin"):
							fonts[0] = attr(se, "typeface")
						case an("ea"):
							fonts[1] = attr(se, "typeface")
						case an("cs"):
							fonts[2] = attr(se, "typeface")
						}
						return nil
					})
				})
			case an("fmtScheme"):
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
	})
}

// Font returns typeface, or the font of the theme it names: +mj-lt, +mn-ea
// and the like.
func (t *Theme) Font(typeface string) string {
	if len(typeface) != 6 || typeface[0] != '+' || typeface[3] != '-' {
		return typeface
	}
	fonts := &t.minor
	if typeface[1:3] == "mj" {
		fonts = &t.major
	}
	switch typeface[4:] {
	case "lt":
		return fonts[0]
	case "ea":
		return fonts[1]
	case "cs":
		return fonts[2]
	}
	return typeface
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
// satMod, tint and shade. The color of the style, phClr, is none.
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
		v, err := strconv.ParseUint(attr(se, "val"), 16, 32)
		c.c, ok = model.Color(v), err == nil && v <= 0xFFFFFF
	case an("sysClr"):
		v, err := strconv.ParseUint(attr(se, "lastClr"), 16, 32)
		c.c, ok = model.Color(v), err == nil && v <= 0xFFFFFF
		if !ok && attr(se, "val") == "window" {
			c.c, ok = 0xFFFFFF, true
		} else if !ok {
			c.c, ok = 0, attr(se, "val") == "windowText"
		}
	case an("schemeClr"):
		if attr(se, "val") == "phClr" {
			c.style = true
		} else {
			c.c, ok = t.colors[attr(se, "val")]
		}
	case an("prstClr"):
		c.c, ok = presetColors[attr(se, "val")]
	case an("scrgbClr"):
		var rgb [3]float64
		for i, n := range []string{"r", "g", "b"} {
			v := number(se, n)
			rgb[i] = math.Max(0, math.Min(1, float64(v)/HundredPercent))
		}
		c.c = model.Color(uint32(math.Round(rgb[0]*255))<<16 | uint32(math.Round(rgb[1]*255))<<8 | uint32(math.Round(rgb[2]*255)))
	default:
		return c, false
	}
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name.Local {
		case "lumMod", "lumOff", "satMod", "tint", "shade", "alpha", "alphaMod", "alphaOff":
			if len(c.changes) < 16 {
				c.changes = append(c.changes, colorChange{se.Name.Local, float64(number(se, "val")) / HundredPercent})
			}
		}
		return nil
	})
	return c, ok
}

// resolve returns the color of c, that of the style style for phClr, as
// its changes make it in their order, as Office does: tint and shade in
// linear light, the changes of luminance and saturation in HSL.
func (c colorSpec) resolve(style model.Color) model.Color {
	base := c.c
	if c.style {
		base = style
	}
	rgb := [3]float64{float64(base>>16&0xFF) / 255, float64(base>>8&0xFF) / 255, float64(base&0xFF) / 255}
	unit := func(v float64) float64 { return math.Max(0, math.Min(1, v)) }
	for _, ch := range c.changes {
		f := unit(ch.f)
		switch ch.name {
		case "tint", "shade":
			for i, v := range rgb {
				l := model.Linear(v)
				if ch.name == "tint" {
					l = 1 - (1-l)*f
				} else {
					l *= f
				}
				rgb[i] = gamma(l)
			}
		case "alpha", "alphaMod", "alphaOff":
		default:
			h, s, l := toHSL(rgb)
			switch ch.name {
			case "lumMod":
				l *= ch.f
			case "lumOff":
				l += ch.f
			case "satMod":
				s *= ch.f
			}
			rgb = fromHSL(h, unit(s), unit(l))
		}
	}
	to := func(v float64) model.Color { return model.Color(math.Round(unit(v) * 255)) }
	return to(rgb[0])<<16 | to(rgb[1])<<8 | to(rgb[2])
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

// gamma is model.Linear the other way: it returns v, in linear light, as a
// part of an sRGB color.
func gamma(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// toHSL returns the hue, from 0 to 360, the saturation and the luminance of
// rgb; fromHSL the other way.
func toHSL(rgb [3]float64) (h, s, l float64) {
	r, g, b := rgb[0], rgb[1], rgb[2]
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	d := hi - lo
	if d <= 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

func fromHSL(h, s, l float64) [3]float64 {
	ch := (1 - math.Abs(2*l-1)) * s
	xc := ch * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - ch/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = ch, xc
	case h < 120:
		r, g = xc, ch
	case h < 180:
		g, b = ch, xc
	case h < 240:
		g, b = xc, ch
	case h < 300:
		r, b = xc, ch
	default:
		r, b = ch, xc
	}
	return [3]float64{r + m, g + m, b + m}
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
