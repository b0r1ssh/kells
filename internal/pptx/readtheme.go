package pptx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// themeInfo is what the shapes of a slide take from its master and the theme
// of the master: the colors of the color scheme, by the names the master
// maps (bg1, tx1...) and by their own (dk1, accent1...), the fonts of the
// headings and of the body, and the widths of the lines of the styles.
type themeInfo struct {
	colors     map[string]model.Color
	major      [3]string // the Latin, East Asian and complex fonts of the headings
	minor      [3]string // those of the body
	lineWidths []int64
}

// defaultColorMap maps the names shapes use to those of the color scheme,
// as PowerPoint masters do.
var defaultColorMap = map[string]string{
	"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2",
	"accent1": "accent1", "accent2": "accent2", "accent3": "accent3", "accent4": "accent4",
	"accent5": "accent5", "accent6": "accent6", "hlink": "hlink", "folHlink": "folHlink",
}

// an and pn name the elements of DrawingML and of PresentationML.
func an(local string) xml.Name { return xml.Name{Space: opc.NSDrawing, Local: local} }
func pn(local string) xml.Name { return xml.Name{Space: nsP, Local: local} }

func attr(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return strings.TrimSpace(v)
}

func number(se xml.StartElement, local string) (int64, bool) {
	v, err := strconv.ParseInt(attr(se, local), 10, 64)
	return v, err == nil
}

// layoutOf returns the layout of the slide whose relationships are rels,
// and the master of that layout.
func (r *reader) layoutOf(rels map[string]opc.Rel) (layout, master string) {
	for _, rel := range rels {
		if rel.Type == relSlideLayout && !rel.External {
			layout = rel.Target
		}
	}
	if layout == "" {
		return "", ""
	}
	if m, ok := r.masters[layout]; ok {
		return layout, m
	}
	lrels, _ := opc.ReadRels(r.zr, layout)
	for _, rel := range lrels {
		if rel.Type == relSlideMaster && !rel.External {
			master = opc.Resolve(layout, rel.Target)
		}
	}
	r.masters[layout] = master
	return layout, master
}

// themeOf returns the theme of master, read once: the colors of its theme
// through its color map, the fonts and the widths of lines of its theme.
func (r *reader) themeOf(master string) *themeInfo {
	if t, ok := r.themes[master]; ok {
		return t
	}
	t := &themeInfo{colors: map[string]model.Color{}}
	r.themes[master] = t
	if master == "" || r.zr.File(master) == nil {
		return t
	}
	colorMap := defaultColorMap
	_ = opc.ReadXML(r.zr, master, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == pn("clrMap") {
				colorMap = map[string]string{}
				for _, at := range se.Attr {
					colorMap[at.Name.Local] = strings.TrimSpace(at.Value)
				}
			}
			return nil
		})
	})
	mrels, _ := opc.ReadRels(r.zr, master)
	for _, rel := range mrels {
		if rel.Type == opc.RelTheme && !rel.External {
			if name := opc.Resolve(master, rel.Target); r.zr.File(name) != nil {
				_ = opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error { return t.read(x) })
			}
			break
		}
	}
	for from, to := range colorMap {
		if c, ok := t.colors[to]; ok {
			t.colors[from] = c
		}
	}
	return t
}

// read reads a theme part: its color scheme, its font scheme and the
// widths of the lines of its format scheme.
func (t *themeInfo) read(x *xmlx.Reader) error {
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
						if c, ok := t.color(x, se); ok {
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
							w, _ := number(se, "w")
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

// font returns typeface, or the font of the theme it names: +mj-lt, +mn-ea
// and the like.
func (t *themeInfo) font(typeface string) string {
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

// color reads the color element se, srgbClr, schemeClr, sysClr, prstClr or
// scrgbClr, with the changes its children make to it: lumMod, lumOff,
// tint and shade.
func (t *themeInfo) color(x *xmlx.Reader, se xml.StartElement) (model.Color, bool) {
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
			v, _ := number(se, n)
			rgb[i] = math.Max(0, math.Min(1, float64(v)/hundredPercent))
		}
		c = model.Color(uint32(math.Round(rgb[0]*255))<<16 | uint32(math.Round(rgb[1]*255))<<8 | uint32(math.Round(rgb[2]*255)))
	default:
		return 0, false
	}
	lumMod, lumOff := 1.0, 0.0
	_ = x.Children(func(se xml.StartElement) error {
		v, _ := number(se, "val")
		f := float64(v) / hundredPercent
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

// fill reads the fill element se: whether it is one, whether it fills,
// and with what color; a gradient fills with its first color, a pattern
// with its foreground. A picture fill fills with nothing kells keeps.
func (t *themeInfo) fill(x *xmlx.Reader, se xml.StartElement) (known, fills bool, c model.Color) {
	switch se.Name {
	case an("noFill"):
		return true, false, 0
	case an("solidFill"):
		_ = x.Children(func(se xml.StartElement) error {
			if v, ok := t.color(x, se); ok {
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
					if v, ok := t.color(x, se); ok && first {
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
				if v, ok := t.color(x, se); ok {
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
