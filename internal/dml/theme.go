package dml

import (
	"encoding/xml"
	"math"
	"strconv"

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
					if se.Name != an("lnStyleLst") {
						return nil
					}
					return x.Children(func(se xml.StartElement) error {
						if se.Name == an("ln") {
							w := number(se, "w")
							t.lineWidths = append(t.lineWidths, w)
						}
						return nil
					})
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
// tint and shade.
func (t *Theme) Color(x *xmlx.Reader, se xml.StartElement) (model.Color, bool) {
	var c model.Color
	ok := true
	switch se.Name {
	case an("srgbClr"):
		v, err := strconv.ParseUint(attr(se, "val"), 16, 32)
		c, ok = model.Color(v), err == nil && v <= 0xFFFFFF
	case an("sysClr"):
		v, err := strconv.ParseUint(attr(se, "lastClr"), 16, 32)
		c, ok = model.Color(v), err == nil && v <= 0xFFFFFF
		if !ok && attr(se, "val") == "window" {
			c, ok = 0xFFFFFF, true
		} else if !ok {
			c, ok = 0, attr(se, "val") == "windowText"
		}
	case an("schemeClr"):
		c, ok = t.colors[attr(se, "val")]
	case an("prstClr"):
		c, ok = presetColors[attr(se, "val")]
	case an("scrgbClr"):
		var rgb [3]float64
		for i, n := range []string{"r", "g", "b"} {
			v := number(se, n)
			rgb[i] = math.Max(0, math.Min(1, float64(v)/HundredPercent))
		}
		c = model.Color(uint32(math.Round(rgb[0]*255))<<16 | uint32(math.Round(rgb[1]*255))<<8 | uint32(math.Round(rgb[2]*255)))
	default:
		return 0, false
	}
	lumMod, lumOff := 1.0, 0.0
	_ = x.Children(func(se xml.StartElement) error {
		v := number(se, "val")
		f := float64(v) / HundredPercent
		switch se.Name {
		case an("lumMod"):
			lumMod = f
		case an("lumOff"):
			lumOff = f
		case an("tint"):
			c = mix(c, 0xFFFFFF, 1-f)
		case an("shade"):
			c = mix(c, 0, 1-f)
		}
		return nil
	})
	if lumMod != 1 || lumOff != 0 {
		c = luminance(c, lumMod, lumOff)
	}
	return c, ok
}

// mix returns c moved toward to by f, from 0 to 1.
func mix(c, to model.Color, f float64) model.Color {
	f = math.Max(0, math.Min(1, f))
	var out model.Color
	for shift := 16; shift >= 0; shift -= 8 {
		from, dest := float64(c>>shift&0xFF), float64(to>>shift&0xFF)
		out |= model.Color(math.Round(from+(dest-from)*f)) << shift
	}
	return out
}

// luminance returns c with its luminance, in HSL, multiplied by mod, then
// raised by off, as lumMod and lumOff change it.
func luminance(c model.Color, mod, off float64) model.Color {
	r, g, b := float64(c>>16&0xFF)/255, float64(c>>8&0xFF)/255, float64(c&0xFF)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (hi + lo) / 2
	var h, s float64
	if d := hi - lo; d > 0 {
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
	}
	l = math.Max(0, math.Min(1, l*mod+off))
	ch := (1 - math.Abs(2*l-1)) * s
	xc := ch * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - ch/2
	var rr, gg, bb float64
	switch {
	case h < 60:
		rr, gg = ch, xc
	case h < 120:
		rr, gg = xc, ch
	case h < 180:
		gg, bb = ch, xc
	case h < 240:
		gg, bb = xc, ch
	case h < 300:
		rr, bb = xc, ch
	default:
		rr, bb = ch, xc
	}
	to := func(v float64) model.Color { return model.Color(math.Round(math.Max(0, math.Min(1, v+m)) * 255)) }
	return to(rr)<<16 | to(gg)<<8 | to(bb)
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
		first := true
		_ = x.Children(func(se xml.StartElement) error {
			if se.Name != an("gsLst") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				return x.Children(func(se xml.StartElement) error {
					if v, ok := t.Color(x, se); ok && first {
						fills, c, first = true, v, false
					}
					return nil
				})
			})
		})
		return true, fills, c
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
