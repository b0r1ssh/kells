package xls

import (
	"bytes"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/numfmt"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// font is a FONT record: its format, and the index of its color in the
// palette, which the PALETTE record may give after it.
type font struct {
	f   model.RunFormat
	icv int
}

// xf is an XF record: the format of cells, its colors indexes in the
// palette. An XF of a cell holds all its attributes, which LibreOffice
// and kells read, whatever the flags that say which differ from its
// style.
type xf struct {
	font, format   int
	hAlign, vAlign int
	wrap           bool
	// border and borderColor are the lines and colors of the left, right,
	// top and bottom sides.
	border, borderColor [4]int
	pattern, fore, back int
	// ext are the colors of Excel 2007 an XFEXT record gives, by the type
	// of the property they color, and scheme the font of the theme it
	// says the font is (FontScheme), one of schemeFonts or none.
	ext    map[int]extColor
	scheme int
	// id is the format of the workbook its cells take, once known.
	id    uint32
	known bool
}

// extColor is a color of an XFEXT record ([MS-XLS] 2.5.108): its kind,
// its value and its tint.
type extColor struct {
	kind  int // 1 an index of the palette, 2 RGB, 3 a color of the theme
	value uint32
	tint  float64
}

// The types of the properties of XFEXT records that kells reads: colors, but
// for the last.
const (
	extFore   = 4
	extBack   = 5
	extTop    = 7
	extBottom = 8
	extLeft   = 9
	extRight  = 10
	extText   = 13
	extScheme = 14
)

// officeTheme is the theme of Office 2007, which a workbook without another
// has.
var officeTheme = model.Theme{
	Colors: [model.ThemeColors]model.Color{0xFFFFFF, 0x000000, 0xEEECE1, 0x1F497D, 0x4F81BD, 0xC0504D,
		0x9BBB59, 0x8064A2, 0x4BACC6, 0xF79646, 0x0000FF, 0x800080},
	Fonts: [model.ThemeFonts]string{model.HeadingFont: "Cambria", model.BodyFont: "Calibri"},
}

// schemeFonts are the fonts of the theme, by the number of their scheme
// (FontScheme).
var schemeFonts = map[int]model.ThemeFont{1: model.HeadingFont, 2: model.BodyFont}

// schemeFont returns the name of a font called name of the scheme scheme: that
// of the theme, as long as it is the one name says.
func (rd *reader) schemeFont(name string, scheme int) string {
	if own, ok := schemeFonts[scheme]; ok && rd.wb.Theme.Font(own.Name()) == name {
		return own.Name()
	}
	return name
}

// readFont reads a FONT record ([MS-XLS] 2.4.122): all it states, which
// the format of a cell keeps beside the default font.
func (rd *reader) readFont(r *record) font {
	d := r.data
	flags := int(binx.U16(d, 2))
	f := model.RunFormat{
		Italic: model.Some(flags&0x02 != 0),
		Strike: model.Some(flags&0x08 != 0),
		Bold:   model.Some(int(binx.U16(d, 6)) >= 700),
	}
	if size := int64(int(binx.U16(d, 0))); size > 0 {
		f.Size = model.Some(size * model.Twip)
	}
	f.Underline = model.Some(underline(int(binx.U8(d, 10))))
	f.Font = rd.shortString(newCursor(r, 14))
	return font{f: f, icv: int(binx.U16(d, 4))}
}

// underline returns the underline of number v (Underline), those of accounting
// as the others.
func underline(v int) model.Underline {
	switch v {
	case 0x01, 0x21:
		return model.UnderlineSingle
	case 0x02, 0x22:
		return model.UnderlineDouble
	}
	return model.UnderlineNone
}

// readTheme reads the theme of the workbook from the package its THEME record
// holds ([MS-XLS] 2.4.326).
func (rd *reader) readTheme() {
	zr, err := zipx.NewReader(bytes.NewReader(rd.packedTheme), int64(len(rd.packedTheme)), zipx.Limits{})
	if err != nil {
		return
	}
	t := dml.NewTheme()
	if err := opc.ReadXML(zr, "theme/theme/theme1.xml", func(x *xmlx.Reader) error { return t.Read(x, dml.DefaultColorMap) }); err == nil {
		rd.wb.SetTheme(t.Model())
	}
}

// fontRecord returns font i of the FONT records, which number them without 4,
// one of the automatic color when there is none.
func (rd *reader) fontRecord(i int) font {
	if i >= 4 {
		i--
	}
	if i < 0 || i >= len(rd.fonts) {
		return font{icv: 0x7FFF}
	}
	return rd.fonts[i]
}

// font returns the font of the cells of the XF x, with its color, unset when
// automatic, and that of the theme when it is one.
func (rd *reader) font(x *xf) model.RunFormat {
	r := rd.fontRecord(x.font)
	f := r.f
	f.Font = rd.schemeFont(f.Font, x.scheme)
	if c, ok := rd.extColor(x.ext[extText]); ok {
		f.Color = model.Some(c)
	} else if c, ok := rd.color(r.icv); ok {
		f.Color = model.Some(c)
	}
	return f
}

// readDefaultFont reads the font of the cells of no other, as in xlsx: the
// first one, as the first XF, that of the style Normal, has it.
func (rd *reader) readDefaultFont() {
	var normal xf
	if len(rd.xfs) > 0 && rd.xfs[0].font == 0 {
		normal = rd.xfs[0]
	}
	rd.defaultFont = rd.font(&normal)
	rd.wb.SetFont(rd.defaultFont)
}

// readPalette reads the PALETTE record: the colors 8 to 63 of the
// workbook.
func (rd *reader) readPalette(d []byte) {
	n := min(int(binx.U16(d, 0)), 56)
	rd.palette = make([]model.Color, 0, n)
	for i := range n {
		p := 2 + 4*i
		if p+3 > len(d) {
			break
		}
		rd.palette = append(rd.palette, model.Color(d[p])<<16|model.Color(d[p+1])<<8|model.Color(d[p+2]))
	}
}

// color returns color icv of the palette, and false for those of the
// system, which are automatic: the first eight are those of Excel, the
// others those of the PALETTE record, or else of Excel.
func (rd *reader) color(icv int) (model.Color, bool) {
	switch {
	case icv < 0 || icv >= 64:
		return 0, false
	case icv < 8:
		return model.Color(numfmt.Palette[icv]), true
	case icv-8 < len(rd.palette):
		return rd.palette[icv-8], true
	}
	return model.Color(numfmt.Palette[icv-8]), true
}

// extColor returns the color of an XFEXT record, and whether it gives one.
func (rd *reader) extColor(e extColor) (model.Color, bool) {
	switch e.kind {
	case 1:
		return rd.color(int(e.value))
	case 2:
		c := model.Color(e.value&0xFF)<<16 | model.Color(e.value>>8&0xFF)<<8 | model.Color(e.value>>16&0xFF)
		return model.Tint(c, e.tint), true
	case 3:
		return rd.themeColor(e.value, e.tint)
	}
	return 0, false
}

// themeColor returns the color i of the theme, as workbooks number them, of the
// tint tint, linked to it, and whether there is one.
func (rd *reader) themeColor(i uint32, tint float64) (model.Color, bool) {
	if i >= uint32(model.ThemeColors) {
		return 0, false
	}
	return model.Tint(rd.wb.Theme.At(model.ThemeColor(i)), tint), true
}

// maxTint is the tint of XFEXT and DXF records that is all of it.
const maxTint = 32767

// readXF reads an XF record ([MS-XLS] 2.4.353), of BIFF8 or of BIFF5.
func (rd *reader) readXF(d []byte) xf {
	x := xf{font: int(binx.U16(d, 0)), format: int(binx.U16(d, 2))}
	b := int(binx.U8(d, 6))
	x.hAlign, x.wrap, x.vAlign = b&7, b&8 != 0, b>>4&7
	if rd.biff >= 8 {
		w := binx.U32(d, 10)
		x.border = [4]int{int(w & 0xF), int(w >> 4 & 0xF), int(w >> 8 & 0xF), int(w >> 12 & 0xF)}
		x.borderColor[0], x.borderColor[1] = int(w>>16&0x7F), int(w>>23&0x7F)
		w = binx.U32(d, 14)
		x.borderColor[2], x.borderColor[3] = int(w&0x7F), int(w>>7&0x7F)
		x.pattern = int(w >> 26 & 0x3F)
		w2 := int(binx.U16(d, 18))
		x.fore, x.back = w2&0x7F, w2>>7&0x7F
		return x
	}
	w := binx.U32(d, 8)
	x.fore, x.back = int(w&0x7F), int(w>>7&0x7F)
	x.pattern = int(w >> 16 & 0x3F)
	x.border[3], x.borderColor[3] = int(w>>22&7), int(w>>25&0x7F)
	w = binx.U32(d, 12)
	x.border[2], x.border[0], x.border[1] = int(w&7), int(w>>3&7), int(w>>6&7)
	x.borderColor[2], x.borderColor[0], x.borderColor[1] = int(w>>9&0x7F), int(w>>16&0x7F), int(w>>23&0x7F)
	return x
}

// readXFExt reads an XFEXT record: the colors of Excel 2007 of an XF
// record, and the scheme of its font ([MS-XLS] 2.4.355).
func (rd *reader) readXFExt(d []byte) {
	i := int(binx.U16(d, 14))
	if i >= len(rd.xfs) {
		return
	}
	x := &rd.xfs[i]
	n := int(binx.U16(d, 18))
	for p, k := 20, 0; k < n && p+4 <= len(d); k++ {
		typ, cb := int(binx.U16(d, p)), int(binx.U16(d, p+2))
		if cb < 4 || p+cb > len(d) {
			break
		}
		switch typ {
		case extFore, extBack, extTop, extBottom, extLeft, extRight, extText:
			if cb >= 16 {
				if x.ext == nil {
					x.ext = map[int]extColor{}
				}
				x.ext[typ] = extColor{kind: int(binx.U16(d, p+4)), value: binx.U32(d, p+8), tint: float64(int16(int(binx.U16(d, p+6)))) / maxTint}
			}
		case extScheme:
			if cb >= 5 {
				x.scheme = int(d[p+4])
			}
		}
		p += cb
	}
}

// patternCovers is the part of a cell the foreground of each pattern of
// fills covers, by its number (FillPattern), solid apart, as xlsx reads
// them.
var patternCovers = [...]float64{2: 0.5, 3: 0.75, 4: 0.25, 5: 0.5, 6: 0.5, 7: 0.5, 8: 0.5, 9: 0.75, 10: 0.75,
	11: 0.25, 12: 0.25, 13: 0.25, 14: 0.25, 15: 0.4375, 16: 0.375, 17: 0.125, 18: 0.0625}

// borderStyles are the styles of borders, by their number (BorderStyle),
// as the model holds them: those with dashes and dots all dashed, the
// hairline thin, as xlsx reads them.
var borderStyles = [...]model.BorderStyle{model.NoBorder, model.BorderThin, model.BorderMedium,
	model.BorderDashed, model.BorderDotted, model.BorderThick, model.BorderDouble, model.BorderThin,
	model.BorderDashed, model.BorderDashed, model.BorderDashed, model.BorderDashed, model.BorderDashed,
	model.BorderDashed}

// horizontals are the alignments of the model, by their number (HorizAlign):
// general and fill leave it unset.
var horizontals = [...]model.Opt[model.Align]{1: model.Some(model.AlignLeft), 2: model.Some(model.AlignCenter),
	3: model.Some(model.AlignRight), 5: model.Some(model.AlignJustify), 6: model.Some(model.AlignCenter),
	7: model.Some(model.AlignJustify)}

// verticals are the vertical alignments of the model, by their number
// (VertAlign): bottom, the default, leaves it unset, and justified and
// distributed are at the top, as xlsx reads them.
var verticals = [...]model.Opt[model.VAlign]{0: model.Some(model.VAlignTop), 1: model.Some(model.VAlignMiddle),
	3: model.Some(model.VAlignTop), 4: model.Some(model.VAlignTop)}

// cellFormat returns the format of the XF x: its font beside the default
// one, its fill as one color, its borders, its alignment and its number
// format.
func (rd *reader) cellFormat(x *xf) model.CellFormat {
	var f model.CellFormat
	code, ok := rd.formats[x.format]
	if ok {
		code = numfmt.Literal(code)
	} else {
		code = numfmt.Builtin(x.format)
	}
	if !strings.EqualFold(code, "General") {
		f.NumFmt = code
	}
	run := rd.font(x)
	color := run.Color
	run = run.Unlike(rd.defaultFont)
	if icv := rd.fontRecord(x.font).icv; icv < 64 && icv != rd.fontRecord(0).icv {
		run.Color = color // that of the default font too, which it states otherwise
	}
	f.SetRun(run)
	fore, foreOK := rd.color(x.fore)
	if c, ok := rd.extColor(x.ext[extFore]); ok {
		fore, foreOK = c, true
	}
	switch p := x.pattern; {
	case p == 1 && foreOK:
		f.Fill = model.Some(fore)
	case p > 1 && p < len(patternCovers):
		back, ok := rd.color(x.back)
		if c, ext := rd.extColor(x.ext[extBack]); ext {
			back, ok = c, true
		}
		if !ok {
			back = 0xFFFFFF
		}
		if !foreOK {
			fore = 0
		}
		f.Fill = model.Some(model.Mix(fore, back, patternCovers[p]))
	}
	sides := [4]*model.Border{&f.Left, &f.Right, &f.Top, &f.Bottom}
	exts := [4]int{extLeft, extRight, extTop, extBottom}
	for k, side := range sides {
		s := x.border[k]
		if s <= 0 || s >= len(borderStyles) {
			continue
		}
		c, _ := rd.color(x.borderColor[k])
		if e, ok := rd.extColor(x.ext[exts[k]]); ok {
			c = e
		}
		*side = model.Border{Style: borderStyles[s], Color: c}
	}
	if x.hAlign < len(horizontals) {
		f.Align = horizontals[x.hAlign]
	}
	if x.vAlign < len(verticals) {
		f.VAlign = verticals[x.vAlign]
	}
	if x.wrap {
		f.Wrap = model.Some(true)
	}
	return f
}

// format returns the id in the workbook of the format of the cells of the
// XF i for the cell c, 0 for the default one. A date its format shows in
// the ISO format kells shows the dates of no format with takes none, as
// kells writes it.
func (rd *reader) format(i int, c *model.Cell) uint32 {
	if i < 0 || i >= len(rd.xfs) {
		return 0
	}
	x := &rd.xfs[i]
	if iso := c.ISOCode(); iso != "" {
		if f := rd.cellFormat(x); f.NumFmt == iso {
			f.NumFmt = ""
			return rd.wb.FormatID(f)
		}
	}
	if c.HasLines() {
		// The lines of a text that does not wrap keep showing as one.
		if f := rd.cellFormat(x); !f.Wrap.Set {
			f.Wrap = model.Some(false)
			return rd.wb.FormatID(f)
		}
	}
	if !x.known {
		x.id, x.known = rd.wb.FormatID(rd.cellFormat(x)), true
	}
	return x.id
}
