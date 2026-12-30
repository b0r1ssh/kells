package xlsx

import (
	"bytes"
	"encoding/xml"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// palette are the colors 0 to 63 a workbook names by index when it states
// none: the first eight of the palette of Excel, then all of it.
var palette = func() (p [64]model.Color) {
	for i := range p {
		k := i
		if i >= 8 {
			k = i - 8
		}
		p[i] = model.Color(numfmt.Palette[k])
	}
	return p
}()

// excelTheme is the theme Excel gives a workbook without one, that of Office
// since 2023.
var excelTheme = model.Theme{
	Colors: [model.ThemeColors]model.Color{0xFFFFFF, 0x000000, 0xE8E8E8, 0x0E2841, 0x156082, 0xE97132,
		0x196B24, 0x0F9ED5, 0xA02B93, 0x4EA72E, 0x467886, 0x96607D},
	Fonts: [model.ThemeFonts]string{model.HeadingFont: "Aptos Display", model.BodyFont: "Aptos Narrow"},
}

// colors resolves the colors of styles.xml: those of the theme, and of
// the palette the workbook states.
type colors struct {
	theme   *model.Theme
	palette []model.Color // the colors 0 to 63 the file states, if any
}

// readTheme reads the theme part called name, "" for that of Excel: the colors
// and the fonts that cells and shapes take.
func (r *reader) readTheme(name string) {
	if name == "" {
		r.theme = dml.ThemeOf([]byte(dml.ThemeXML(&excelTheme, dml.DefaultColorMap)), dml.DefaultColorMap)
	} else {
		// What a theme damaged does not give is that of kells.
		r.theme = dml.NewTheme()
		_ = opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error { return r.theme.Read(x, dml.DefaultColorMap) })
	}
	r.wb.SetTheme(r.theme.Model())
	r.colors.theme = r.wb.Theme
}

// parseRGB returns the color of a value of six hexadecimal digits, or of
// eight with an alpha first, which Excel ignores.
func parseRGB(v string) (model.Color, bool) {
	if len(v) == 8 {
		v = v[2:]
	}
	return model.ParseHex(v)
}

// color returns the color an element of type CT_Color states, linked to the
// theme when it is one of it, and whether it states one: an automatic color or
// one of the system is the default of what it colors.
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
		if !ok || i < 0 || i >= int(model.ThemeColors) {
			return 0, false
		}
		c = cs.theme.At(model.ThemeColor(i))
	} else if v := attr(se, "indexed"); v != "" {
		i, ok := parseInt(v)
		switch {
		case !ok || i < 0 || i >= len(palette):
			return 0, false // the colors of the system, 64 and 65
		case i < len(cs.palette):
			c = cs.palette[i]
		default:
			c = palette[i]
		}
	} else {
		return 0, false
	}
	if t, ok := parseFloat(attr(se, "tint")); ok {
		c = model.Tint(c, t)
	}
	return c, true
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
	"": model.NoBorder, "none": model.NoBorder, "thin": model.BorderThin, "hair": model.BorderThin, "medium": model.BorderMedium,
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

// readPalette reads the colors of the palette that element, the colors of a
// styles.xml, states.
func (cs *colors) readPalette(element []byte) {
	for _, m := range rgbColorRE.FindAllSubmatch(element, -1) {
		c, _ := parseRGB(string(m[1]))
		cs.palette = append(cs.palette, c)
	}
}

// readPalette reads the palette that styles.xml, the part called part, may state.
// It comes after the fonts, the fills and the borders that name its colors, so
// that it is looked for before they are read.
func (r *reader) readPalette(part string) {
	data, err := r.zr.ReadFile(part)
	if err != nil {
		return // there are no styles, or readStyles fails too
	}
	if i := bytes.Index(data, []byte("indexedColors")); i >= 0 {
		r.colors.readPalette(data[i:])
	}
}

// readStyles reads styles.xml: each cell format of cellXfs, with its font
// as far as it differs from the default one, the first, its fill, its
// borders, its alignment and its number format.
func (r *reader) readStyles(x *xmlx.Reader, root xml.StartElement) error {
	r.styles = opc.NewFragments(root, ownNamespaces)
	codes := map[int]string{}
	var fonts []font
	var fills []model.Opt[model.CellFill]
	var borders [][4]model.Border
	type xf struct {
		numFmt, font, fill, border int
		align                      model.CellFormat // its alignment alone
	}
	var xfs []xf
	var tableStyles []string
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("colors"), name("extLst"):
			return r.styles.Raw(x, se.Name.Local)
		case name("dxfs"):
			count := 0
			err := x.Children(func(se xml.StartElement) error {
				if se.Name != name("dxf") {
					return nil
				}
				count++
				return r.styles.Raw(x, dxfsKey)
			})
			if r.styles.OK && count > 0 {
				r.styles.M[dxfCountKey] = strconv.AppendInt(nil, int64(count), 10)
			}
			return err
		case name("tableStyles"):
			var err error
			tableStyles, err = r.keepTableStyles(x, se)
			return err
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
				f, err := r.colors.readFont(x)
				fonts = append(fonts, f)
				return err
			})
		case name("fills"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("fill") {
					return nil
				}
				f, err := r.colors.readFill(x, false)
				fills = append(fills, f)
				return err
			})
		case name("borders"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name("border") {
					return nil
				}
				b, err := r.colors.readBorders(x)
				borders = append(borders, [4]model.Border{b[0].Value, b[1].Value, b[2].Value, b[3].Value})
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
	var def font
	if len(fonts) > 0 {
		def = fonts[0]
		r.wb.SetFont(def.RunFormat)
	}
	r.wb.TableStyles = r.colors.tableStyles(tableStyles, func(key string) []byte { return r.styles.M[key] })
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
			own := fonts[f.font]
			run := own.Unlike(def.RunFormat)
			if own.color != def.color && !run.Color.Set {
				run.Color = own.Color
			}
			cf.SetRun(run)
		}
		if f.fill >= 0 && f.fill < len(fills) && fills[f.fill].Value.Filled {
			cf.Fill = model.Some(fills[f.fill].Value.Color)
		}
		if f.border >= 0 && f.border < len(borders) {
			b := borders[f.border]
			cf.Left, cf.Right, cf.Top, cf.Bottom = b[0], b[1], b[2], b[3]
		}
		r.xfs[i].format = cf
	}
	return err
}

// font is a font of styles.xml: what it sets, and the attributes that state its
// color. A cell sets the color of the default font too when its own font states it
// otherwise: Excel keeps it, whatever the style of its table.
type font struct {
	model.RunFormat
	color [4]string
}

// schemeFonts are the fonts of the theme by the scheme of a font of styles.xml.
var schemeFonts = map[string]model.ThemeFont{"major": model.HeadingFont, "minor": model.BodyFont}

// readFont reads a font of styles.xml: what it states, each element of
// b, i, strike and u set when present. Its font is that of the theme that its
// scheme names, as long as it is the one its name says.
func (cs *colors) readFont(x *xmlx.Reader) (font, error) {
	var f font
	var scheme string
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
		case "scheme":
			scheme = val
		case "sz":
			if v, ok := parseFloat(val); ok && v >= 1 && v <= 4096 {
				f.Size = model.Some(int64(math.Round(v * model.Point)))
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
			if c, ok := cs.color(se); ok {
				f.Color = model.Some(c)
				f.color = [...]string{attr(se, "rgb"), attr(se, "theme"), attr(se, "indexed"), attr(se, "tint")}
			}
		}
		return nil
	})
	if own, ok := schemeFonts[scheme]; ok && cs.theme.Font(own.Name()) == f.Font {
		f.Font = own.Name()
	}
	return f, err
}

// readFill reads a fill of styles.xml as one color: that of a solid
// pattern; the foreground of another pattern mixed with its background,
// black over white by default; the mean of the stops of a gradient. The
// pattern none is set too, without a fill. The fill of a dxf is solid unless it
// says otherwise, and Excel has the color of a solid one in its background.
func (cs *colors) readFill(x *xmlx.Reader, dxf bool) (model.Opt[model.CellFill], error) {
	var fill model.Opt[model.CellFill]
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("patternFill"):
			pattern := attr(se, "patternType")
			fg, bg := model.Opt[model.Color]{}, model.Opt[model.Color]{}
			err := x.Children(func(se xml.StartElement) error {
				c, ok := cs.color(se)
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
				fill = model.FillOf(model.Some(model.Mix(fg.Value, back, cover)))
			} else if pattern == "solid" || dxf && pattern == "" {
				if fill = model.FillOf(fg); dxf && bg.Set {
					fill = model.FillOf(bg)
				}
			} else if pattern == "none" {
				fill = model.Some(model.CellFill{})
			}
			return err
		case name("gradientFill"):
			var stops []model.Color
			err := x.Children(func(se xml.StartElement) error {
				if se.Name != name("stop") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if c, ok := cs.color(se); ok && se.Name == name("color") {
						stops = append(stops, c)
					}
					return nil
				})
			})
			if len(stops) > 0 {
				fill = model.FillOf(model.Some(model.Average(stops)))
			}
			return err
		}
		return nil
	})
	return fill, err
}

// borderSides are the sides of a border of styles.xml, in the order the
// writer writes them; the last two, between columns and between rows, are
// those of a dxf.
var borderSides = [...]string{"left", "right", "top", "bottom", "vertical", "horizontal"}

// readBorders reads a border of styles.xml: its sides, in the order of
// borderSides, left and right also written start and end, those it states set,
// without a line too. The diagonals are left out.
func (cs *colors) readBorders(x *xmlx.Reader) ([len(borderSides)]model.Opt[model.Border], error) {
	var b [len(borderSides)]model.Opt[model.Border]
	err := x.Children(func(se xml.StartElement) error {
		side := se.Name.Local
		switch side {
		case "start":
			side = "left"
		case "end":
			side = "right"
		}
		i := slices.Index(borderSides[:], side)
		style, ok := borderKinds[attr(se, "style")]
		if i < 0 || !ok || se.Name.Space != nsMain {
			return nil
		}
		line := model.Border{Style: style}
		err := x.Children(func(se xml.StartElement) error {
			if c, ok := cs.color(se); ok && se.Name == name("color") && style != model.NoBorder {
				line.Color = c
			}
			return nil
		})
		b[i] = model.Some(line)
		return err
	})
	return b, err
}

// xfInfo is a cell format of cellXfs: its format, and, once a cell takes
// it, its id in the workbook.
type xfInfo struct {
	format model.CellFormat
	id     uint32
	known  bool
}

// format returns the id in the workbook of the cell format of index style
// in cellXfs for c, 0 for none. A date the format shows in the ISO format
// kells shows the dates of no format with takes none, as kells writes it,
// and a text of several lines that does not wrap keeps showing as one.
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
	if !xf.format.Wrap.Set && c.HasLines() {
		f := xf.format
		f.Wrap = model.Some(false)
		return r.wb.FormatID(f)
	}
	if !xf.known {
		xf.id, xf.known = r.wb.FormatID(xf.format), true
	}
	return xf.id
}
