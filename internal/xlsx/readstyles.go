package xlsx

import (
	"encoding/xml"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const nsDrawing = "http://schemas.openxmlformats.org/drawingml/2006/main"

// themeOrder is the order SpreadsheetML numbers the colors of a theme in:
// the light and the dark color of the first two pairs swapped from the
// order of the theme ([ECMA-376] Part 1, 18.8.3).
var themeOrder = [...]string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3",
	"accent4", "accent5", "accent6", "hlink", "folHlink"}

// officeTheme are the colors of the theme of Office, in that order, those
// of a workbook without a theme.
var officeTheme = [...]model.Color{0xFFFFFF, 0x000000, 0xEEECE1, 0x1F497D, 0x4F81BD, 0xC0504D,
	0x9BBB59, 0x8064A2, 0x4BACC6, 0xF79646, 0x0000FF, 0x800080}

// palette are the colors 8 to 63 of the palette of Excel ([ECMA-376]
// Part 1, 18.8.27); the colors 0 to 7 are the first eight of them.
var palette = [56]model.Color{
	0x000000, 0xFFFFFF, 0xFF0000, 0x00FF00, 0x0000FF, 0xFFFF00, 0xFF00FF, 0x00FFFF,
	0x800000, 0x008000, 0x000080, 0x808000, 0x800080, 0x008080, 0xC0C0C0, 0x808080,
	0x9999FF, 0x993366, 0xFFFFCC, 0xCCFFFF, 0x660066, 0xFF8080, 0x0066CC, 0xCCCCFF,
	0x000080, 0xFF00FF, 0xFFFF00, 0x00FFFF, 0x800080, 0x800000, 0x008080, 0x0000FF,
	0x00CCFF, 0xCCFFFF, 0xCCFFCC, 0xFFFF99, 0x99CCFF, 0xFF99CC, 0xCC99FF, 0xFFCC99,
	0x3366FF, 0x33CCCC, 0x99CC00, 0xFFCC00, 0xFF9900, 0xFF6600, 0x666699, 0x969696,
	0x003366, 0x339966, 0x003300, 0x333300, 0x993300, 0x993366, 0x333399, 0x333333,
}

// colors resolves the colors of styles.xml: those of the theme, and of
// the palette the workbook states.
type colors struct {
	theme   [len(themeOrder)]model.Color
	palette []model.Color // the colors 0 to 63 the file states, if any
}

// readTheme reads the colors of the theme part called name.
func (cs *colors) readTheme(r *reader, part string) error {
	return opc.ReadXML(r.zr, part, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != (xml.Name{Space: nsDrawing, Local: "themeElements"}) {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name != (xml.Name{Space: nsDrawing, Local: "clrScheme"}) {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					i := -1
					for j, n := range themeOrder {
						if se.Name == (xml.Name{Space: nsDrawing, Local: n}) {
							i = j
						}
					}
					if i < 0 {
						return nil
					}
					return x.Children(func(se xml.StartElement) error {
						v := ""
						switch se.Name {
						case xml.Name{Space: nsDrawing, Local: "srgbClr"}:
							v = attr(se, "val")
						case xml.Name{Space: nsDrawing, Local: "sysClr"}:
							v = attr(se, "lastClr")
						}
						if c, ok := parseRGB(v); ok {
							cs.theme[i] = c
						}
						return nil
					})
				})
			})
		})
	})
}

// parseRGB returns the color of a value of six hexadecimal digits, or of
// eight with an alpha first, which Excel ignores.
func parseRGB(v string) (model.Color, bool) {
	if len(v) == 8 {
		v = v[2:]
	}
	if len(v) != 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(v, 16, 32)
	return model.Color(n), err == nil
}

// color returns the color an element of type CT_Color states, and whether
// it states one: an automatic color or one of the system is the default of
// what it colors.
func (cs *colors) color(se xml.StartElement) (model.Color, bool) {
	if on(attr(se, "auto")) {
		return 0, false
	}
	var c model.Color
	if v := attr(se, "rgb"); v != "" {
		var ok bool
		if c, ok = parseRGB(v); !ok {
			return 0, false
		}
	} else if v := attr(se, "theme"); v != "" {
		i, ok := parseInt(v)
		if !ok || i < 0 || i >= len(cs.theme) {
			return 0, false
		}
		c = cs.theme[i]
	} else if v := attr(se, "indexed"); v != "" {
		i, ok := parseInt(v)
		switch {
		case !ok || i < 0 || i >= 64:
			return 0, false // the colors of the system, 64 and 65
		case i < len(cs.palette):
			c = cs.palette[i]
		case i < 8:
			c = palette[i]
		default:
			c = palette[i-8]
		}
	} else {
		return 0, false
	}
	if t, ok := parseFloat(attr(se, "tint")); ok {
		c = tint(c, t)
	}
	return c, true
}

// tint lightens c toward white by t, from 0 to 1, or darkens it toward
// black by -t, as SpreadsheetML tints colors ([ECMA-376] Part 1, 18.8.19):
// it scales the luminance of the color in HLS space, whose values Excel
// rounds to 240ths.
func tint(c model.Color, t float64) model.Color {
	if t == 0 || math.IsNaN(t) {
		return c
	}
	const hlsMax = 240
	t = max(-1, min(1, t))
	h, l, s := toHLS(c)
	h, l, s = math.Round(h*hlsMax), math.Round(l*hlsMax), math.Round(s*hlsMax)
	if t < 0 {
		l = math.Round(l * (1 + t))
	} else {
		l = math.Round(l*(1-t) + hlsMax*t)
	}
	return fromHLS(h/hlsMax, l/hlsMax, s/hlsMax)
}

// toHLS returns the hue, from 0 to 1, the luminance and the saturation of
// c.
func toHLS(c model.Color) (h, l, s float64) {
	r, g, b := float64(c>>16&0xFF)/255, float64(c>>8&0xFF)/255, float64(c&0xFF)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	if hi == lo {
		return 0, l, 0
	}
	d := hi - lo
	if l < 0.5 {
		s = d / (hi + lo)
	} else {
		s = d / (2 - hi - lo)
	}
	switch hi {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, l, s
}

// fromHLS returns the color of hue h, luminance l and saturation s.
func fromHLS(h, l, s float64) model.Color {
	scale := func(v float64) model.Color { return model.Color(math.Round(max(0, min(1, v)) * 255)) }
	if s == 0 {
		v := scale(l)
		return v<<16 | v<<8 | v
	}
	q := l + s - l*s
	if l < 0.5 {
		q = l * (1 + s)
	}
	p := 2*l - q
	channel := func(t float64) model.Color {
		switch {
		case t < 0:
			t++
		case t > 1:
			t--
		}
		switch {
		case t < 1.0/6:
			return scale(p + (q-p)*6*t)
		case t < 0.5:
			return scale(q)
		case t < 2.0/3:
			return scale(p + (q-p)*(2.0/3-t)*6)
		}
		return scale(p)
	}
	return channel(h+1.0/3)<<16 | channel(h)<<8 | channel(h-1.0/3)
}

// mix returns the color a pattern of fg over bg shows from afar, fg
// covering the part cover of the cell.
func mix(fg, bg model.Color, cover float64) model.Color {
	var c model.Color
	for shift := 0; shift <= 16; shift += 8 {
		f, b := float64(fg>>shift&0xFF), float64(bg>>shift&0xFF)
		c |= model.Color(math.Round(f*cover+b*(1-cover))) << shift
	}
	return c
}

// patternCover is the part of a cell the foreground of each pattern of
// fills covers, solid apart.
var patternCover = map[string]float64{
	"gray0625": 0.0625, "gray125": 0.125, "lightGray": 0.25, "mediumGray": 0.5, "darkGray": 0.75,
	"lightHorizontal": 0.25, "lightVertical": 0.25, "lightDown": 0.25, "lightUp": 0.25,
	"lightGrid": 0.4375, "lightTrellis": 0.375, "darkHorizontal": 0.5, "darkVertical": 0.5,
	"darkDown": 0.5, "darkUp": 0.5, "darkGrid": 0.75, "darkTrellis": 0.75,
}

// borderKinds are the styles of borders of SpreadsheetML as the model
// holds them: those with dashes and dots all dashed, the hairline thin.
var borderKinds = map[string]model.BorderStyle{
	"thin": model.BorderThin, "hair": model.BorderThin, "medium": model.BorderMedium,
	"thick": model.BorderThick, "dashed": model.BorderDashed, "mediumDashed": model.BorderDashed,
	"dashDot": model.BorderDashed, "mediumDashDot": model.BorderDashed, "dashDotDot": model.BorderDashed,
	"mediumDashDotDot": model.BorderDashed, "slantDashDot": model.BorderDashed,
	"dotted": model.BorderDotted, "double": model.BorderDouble,
}

var horizontals = map[string]model.Align{
	"left": model.AlignLeft, "center": model.AlignCenter, "centerContinuous": model.AlignCenter,
	"right": model.AlignRight, "justify": model.AlignJustify, "distributed": model.AlignJustify,
}

var verticals = map[string]model.VAlign{
	"top": model.VAlignTop, "center": model.VAlignMiddle, "bottom": model.VAlignBottom,
	"justify": model.VAlignTop, "distributed": model.VAlignTop,
}

// rgbColorRE finds the colors of the palette a workbook states.
var rgbColorRE = regexp.MustCompile(`<(?:[\w.-]+:)?rgbColor\s+rgb\s*=\s*["']([0-9A-Fa-f]+)["']`)

// readStyles reads styles.xml: each cell format of cellXfs, with its font
// as far as it differs from the default one, the first, its fill, its
// borders, its alignment and its number format.
func (r *reader) readStyles(x *xmlx.Reader, root xml.StartElement) error {
	r.styles = newFragments(root)
	codes := map[int]string{}
	var fonts []model.RunFormat
	var fills []model.Opt[model.Color]
	var borders [][4]model.Border
	type xf struct {
		numFmt, font, fill, border int
		align                      model.CellFormat // its alignment alone
	}
	var xfs []xf
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("dxfs"), name("tableStyles"), name("extLst"):
			return r.styles.raw(x, se.Name.Local)
		case name("colors"):
			if err := r.styles.raw(x, "colors"); err != nil {
				return err
			}
			for _, m := range rgbColorRE.FindAllSubmatch(r.styles.m["colors"], -1) {
				c, _ := parseRGB(string(m[1]))
				r.colors.palette = append(r.colors.palette, c)
			}
		case name("numFmts"):
			return x.Children(func(se xml.StartElement) error {
				if id, ok := parseInt(attr(se, "numFmtId")); ok && se.Name == name("numFmt") {
					v, _ := xmlx.Attr(se, "", "formatCode")
					codes[id] = v
				}
				return nil
			})
		case name("fonts"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("font") {
					return nil
				}
				f, err := r.readFont(x)
				fonts = append(fonts, f)
				return err
			})
		case name("fills"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("fill") {
					return nil
				}
				f, err := r.readFill(x)
				fills = append(fills, f)
				return err
			})
		case name("borders"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("border") {
					return nil
				}
				b, err := r.readBorders(x)
				borders = append(borders, b)
				return err
			})
		case name("cellXfs"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("xf") {
					return nil
				}
				index := func(local string) int {
					i, _ := parseInt(attr(se, local))
					return i
				}
				f := xf{numFmt: index("numFmtId"), font: index("fontId"), fill: index("fillId"), border: index("borderId")}
				err := x.Children(func(se xml.StartElement) error {
					if se.Name != name("alignment") {
						return nil
					}
					if a, ok := horizontals[attr(se, "horizontal")]; ok {
						f.align.Align = model.Some(a)
					}
					if v, ok := verticals[attr(se, "vertical")]; ok {
						f.align.VAlign = model.Some(v)
					}
					if w := attr(se, "wrapText"); w != "" {
						f.align.Wrap = model.Some(on(w))
					}
					return nil
				})
				xfs = append(xfs, f)
				return err
			})
		}
		return nil
	})
	var def model.RunFormat
	if len(fonts) > 0 {
		def = fonts[0]
		r.wb.SetFont(def)
	}
	r.numFmts = codes
	r.xfs = make([]xfInfo, len(xfs))
	for i, f := range xfs {
		cf := f.align
		code, ok := codes[f.numFmt]
		if ok {
			code = numfmt.Literal(code)
		} else {
			code = numfmt.Builtin(f.numFmt)
		}
		if !strings.EqualFold(code, "General") {
			cf.NumFmt = code
		}
		if f.font >= 0 && f.font < len(fonts) {
			run := differ(fonts[f.font], def)
			cf.Font, cf.Size, cf.Bold, cf.Italic, cf.Strike = run.Font, run.Size, run.Bold, run.Italic, run.Strike
			cf.Underline, cf.Color = run.Underline, run.Color
		}
		if f.fill >= 0 && f.fill < len(fills) {
			cf.Fill = fills[f.fill]
		}
		if f.border >= 0 && f.border < len(borders) {
			b := borders[f.border]
			cf.Left, cf.Right, cf.Top, cf.Bottom = b[0], b[1], b[2], b[3]
		}
		r.xfs[i] = xfInfo{format: cf, date: numfmt.IsDate(cf.NumFmt)}
	}
	return err
}

// differ returns what f sets that def does not set alike, what def alone
// sets turned off.
func differ(f, def model.RunFormat) model.RunFormat {
	off := func(o *model.Opt[bool], def model.Opt[bool]) {
		if !o.Set && def.Value {
			*o = model.Some(false)
		}
	}
	off(&f.Bold, def.Bold)
	off(&f.Italic, def.Italic)
	off(&f.Strike, def.Strike)
	if !f.Underline.Set && def.Underline.Value != model.UnderlineNone {
		f.Underline = model.Some(model.UnderlineNone)
	}
	if !f.Color.Set && def.Color.Value != 0 {
		f.Color = model.Some[model.Color](0)
	}
	if f.Font == def.Font {
		f.Font = ""
	}
	if f.Size == def.Size {
		f.Size = model.Opt[int64]{}
	}
	if f.Bold == def.Bold {
		f.Bold = model.Opt[bool]{}
	}
	if f.Italic == def.Italic {
		f.Italic = model.Opt[bool]{}
	}
	if f.Strike == def.Strike {
		f.Strike = model.Opt[bool]{}
	}
	if f.Underline == def.Underline {
		f.Underline = model.Opt[model.Underline]{}
	}
	if f.Color == def.Color {
		f.Color = model.Opt[model.Color]{}
	}
	return f
}

// readFont reads a font of styles.xml: what it states, each element of
// b, i, strike and u set when present.
func (r *reader) readFont(x *xmlx.Reader) (model.RunFormat, error) {
	var f model.RunFormat
	err := x.Children(func(se xml.StartElement) error {
		if se.Name.Space != nsMain {
			return nil
		}
		val, has := xmlx.Attr(se, "", "val")
		val = strings.TrimSpace(val)
		flag := model.Some(!has || on(val))
		switch se.Name.Local {
		case "name":
			f.Font = val
		case "sz":
			if v, ok := parseFloat(val); ok && v >= 1 && v <= 4096 {
				f.Size = model.Some(int64(math.Round(v * 12700)))
			}
		case "b":
			f.Bold = flag
		case "i":
			f.Italic = flag
		case "strike":
			f.Strike = flag
		case "u":
			switch val {
			case "", "single", "singleAccounting":
				f.Underline = model.Some(model.UnderlineSingle)
			case "double", "doubleAccounting":
				f.Underline = model.Some(model.UnderlineDouble)
			case "none":
				f.Underline = model.Some(model.UnderlineNone)
			}
		case "color":
			if c, ok := r.colors.color(se); ok {
				f.Color = model.Some(c)
			}
		}
		return nil
	})
	return f, err
}

// readFill reads a fill of styles.xml as one color: that of a solid
// pattern; the foreground of another pattern mixed with its background,
// black over white by default; the mean of the stops of a gradient. Not
// set for no fill.
func (r *reader) readFill(x *xmlx.Reader) (model.Opt[model.Color], error) {
	var fill model.Opt[model.Color]
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("patternFill"):
			pattern := attr(se, "patternType")
			fg, bg := model.Opt[model.Color]{}, model.Opt[model.Color]{}
			err := x.Children(func(se xml.StartElement) error {
				c, ok := r.colors.color(se)
				switch {
				case !ok:
				case se.Name == name("fgColor"):
					fg = model.Some(c)
				case se.Name == name("bgColor"):
					bg = model.Some(c)
				}
				return nil
			})
			if cover, ok := patternCover[pattern]; ok {
				back := model.Color(0xFFFFFF)
				if bg.Set {
					back = bg.Value
				}
				fill = model.Some(mix(fg.Value, back, cover))
			} else if pattern == "solid" {
				fill = fg
			}
			return err
		case name("gradientFill"):
			var sum [3]float64
			n := 0
			err := x.Children(func(se xml.StartElement) error {
				if se.Name != name("stop") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if c, ok := r.colors.color(se); ok && se.Name == name("color") {
						sum[0], sum[1], sum[2] = sum[0]+float64(c>>16&0xFF), sum[1]+float64(c>>8&0xFF), sum[2]+float64(c&0xFF)
						n++
					}
					return nil
				})
			})
			if n > 0 {
				avg := func(v float64) model.Color { return model.Color(math.Round(v / float64(n))) }
				fill = model.Some(avg(sum[0])<<16 | avg(sum[1])<<8 | avg(sum[2]))
			}
			return err
		}
		return nil
	})
	return fill, err
}

// readBorders reads a border of styles.xml: its left, right, top and
// bottom sides, left and right also written start and end. The diagonals
// are left out.
func (r *reader) readBorders(x *xmlx.Reader) ([4]model.Border, error) {
	var b [4]model.Border
	err := x.Children(func(se xml.StartElement) error {
		i := -1
		switch se.Name {
		case name("left"), name("start"):
			i = 0
		case name("right"), name("end"):
			i = 1
		case name("top"):
			i = 2
		case name("bottom"):
			i = 3
		}
		style, ok := borderKinds[attr(se, "style")]
		if i < 0 || !ok {
			return nil
		}
		side := model.Border{Style: style}
		err := x.Children(func(se xml.StartElement) error {
			if c, ok := r.colors.color(se); ok && se.Name == name("color") {
				side.Color = c
			}
			return nil
		})
		b[i] = side
		return err
	})
	return b, err
}

// xfInfo is a cell format of cellXfs: its format, and, once a cell takes
// it, its id in the workbook.
type xfInfo struct {
	format model.CellFormat
	date   bool // it shows dates
	id     uint32
	known  bool
}

// format returns the id in the workbook of the cell format of index style
// in cellXfs for c, 0 for none. A date the format shows in the ISO format
// kells shows the dates of no format with takes none, as kells writes it.
func (r *reader) format(style int, c *model.Cell) uint32 {
	if style < 0 || style >= len(r.xfs) {
		return 0
	}
	xf := &r.xfs[style]
	if iso := c.ISOCode(); iso != "" && xf.format.NumFmt == iso {
		f := xf.format
		f.NumFmt = ""
		return r.wb.FormatID(f)
	}
	if !xf.known {
		xf.id, xf.known = r.wb.FormatID(xf.format), true
	}
	return xf.id
}
