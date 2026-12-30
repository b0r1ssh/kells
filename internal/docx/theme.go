package docx

import (
	"cmp"
	"encoding/xml"
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	themeName = "word/theme/theme1.xml"

	// colorMapping is the setting that maps the names of the colors of the
	// theme, and newColorMapping that of a new document.
	colorMapping    = "clrSchemeMapping"
	newColorMapping = `<w:clrSchemeMapping w:bg1="light1" w:t1="dark1" w:bg2="light2" w:t2="dark2" w:accent1="accent1" w:accent2="accent2" ` +
		`w:accent3="accent3" w:accent4="accent4" w:accent5="accent5" w:accent6="accent6" w:hyperlink="hyperlink" w:followedHyperlink="followedHyperlink"/>`
)

// themeColors are the names Word gives the colors of a theme.
var themeColors = [model.ThemeColors]string{"background1", "text1", "background2", "text2",
	"accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hyperlink", "followedHyperlink"}

// shapeColors are the names shapes give the colors that Word names otherwise.
var shapeColors = map[string]string{
	"background1": "bg1", "text1": "tx1", "background2": "bg2", "text2": "tx2", "t1": "tx1", "t2": "tx2",
	"light1": "lt1", "dark1": "dk1", "light2": "lt2", "dark2": "dk2", "hyperlink": "hlink", "followedHyperlink": "folHlink",
}

func shapeColor(name string) string { return cmp.Or(shapeColors[name], name) }

// readColorMapping returns the color map of se, the setting colorMapping.
func readColorMapping(se xml.StartElement) dml.ColorMap {
	colorMap := dml.ColorMap{}
	for _, at := range se.Attr {
		colorMap[shapeColor(at.Name.Local)] = shapeColor(at.Value)
	}
	return colorMap
}

// readTheme reads the theme part called name: its colors, which text and
// shapes take through the color map of the settings, and its fonts.
func (r *reader) readTheme(name string) error {
	r.theme, r.hasTheme = dml.NewTheme(), true
	err := opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error { return r.theme.Read(x, r.colorMap) })
	r.d.SetTheme(r.theme.Model())
	return err
}

// colorLink names the attributes that link a color of an element to the theme:
// to one of its colors, a tint and a shade of it.
type colorLink struct{ to, tint, shade string }

// The links of the color of an element, and of the one that fills it.
var (
	linkOfColor = colorLink{"themeColor", "themeTint", "themeShade"}
	linkOfFill  = colorLink{"themeFill", "themeFillTint", "themeFillShade"}
)

// writeColor writes c in the attribute name of the element open, and the
// attributes link that link it to the theme, but for a variant Word has not.
func writeColor(x *xmlx.Writer, name string, link colorLink, c model.Color) {
	x.Attr(name, c.Hex())
	l, linked := c.Link()
	if !linked || l.Change > model.Darker {
		return
	}
	x.Attr("w:"+link.to, themeColors[l.To])
	switch l.Change {
	case model.Lighter:
		x.Attr("w:"+link.tint, kept255(l.Amount))
	case model.Darker:
		x.Attr("w:"+link.shade, kept255(l.Amount))
	}
}

// kept255 returns what a change by amount keeps of the color, in 255ths, in two
// hexadecimal digits: the tint or the shade of Word.
func kept255(amount int) string {
	const digits = "0123456789ABCDEF"
	b := byte(math.Round(255 * (1 - float64(amount)/model.Whole)))
	return string([]byte{digits[b>>4], digits[b&0xF]})
}

// changedBy returns c changed by what kept255 returned: a whole percentage when
// one gives it.
func changedBy(c model.Color, change model.ColorChange, kept string) model.Color {
	b, err := strconv.ParseUint(kept, 16, 8)
	if err != nil {
		return c
	}
	part := 1 - float64(b)/255
	amount := int(math.Round(part*100)) * (model.Whole / 100)
	if math.Round(255*(1-float64(amount)/model.Whole)) != float64(b) { //nolint:gocritic // both are whole numbers
		amount = int(math.Round(part * model.Whole))
	}
	return c.Changed(change, amount)
}

// color returns the color of se in the attribute name, linked to the theme by
// the attributes link, and whether it has one. Word shows that of the theme,
// which name gives as well, up to its rounding: name alone gives the color in a
// document without a theme part.
func (r *reader) color(se xml.StartElement, name string, link colorLink) (model.Color, bool) {
	c, ok := model.ParseHex(attr(se, name))
	own, linked := r.theme.Named(shapeColor(attr(se, link.to)))
	if !linked {
		return c, ok
	}
	own = changedBy(own, model.Lighter, attr(se, link.tint))
	own = changedBy(own, model.Darker, attr(se, link.shade))
	if l, linked := own.Link(); ok && linked && r.d.Theme.Gives(c.Linked(l)) {
		return c.Linked(l), true
	}
	if ok && !r.hasTheme {
		return c, true
	}
	return own, true
}

// themeFonts gives the font of the theme each value of the w:*Theme attributes
// of w:rFonts names, and themeFontNames those the writer names them by.
var (
	themeFonts = map[string]model.ThemeFont{
		"majorAscii": model.HeadingFont, "majorHAnsi": model.HeadingFont, "majorEastAsia": model.HeadingEastAsianFont, "majorBidi": model.HeadingComplexFont,
		"minorAscii": model.BodyFont, "minorHAnsi": model.BodyFont, "minorEastAsia": model.BodyEastAsianFont, "minorBidi": model.BodyComplexFont,
	}
	themeFontNames = [model.ThemeFonts]string{"majorHAnsi", "majorEastAsia", "majorBidi", "minorHAnsi", "minorEastAsia", "minorBidi"}
)

// writeFont writes the font name in the attribute plain of w:rFonts, or in
// theme, that of the fonts of the theme.
func writeFont(x *xmlx.Writer, plain, theme, name string) {
	if f, ok := model.ThemeFontNamed(name); ok {
		x.Attr(theme, themeFontNames[f])
	} else if name != "" {
		x.Attr(plain, name)
	}
}

// font returns the font that w:rFonts se gives by its attribute theme, one of
// the theme, which Word takes first, or else by its attribute plain: the latter
// when the theme leaves the font to office suites.
func (r *reader) font(se xml.StartElement, theme, plain string) string {
	named := attr(se, plain)
	if f, ok := themeFonts[attr(se, theme)]; ok && (named == "" || r.hasTheme && r.d.Theme.Font(f.Name()) != "") {
		return f.Name()
	}
	return named
}
