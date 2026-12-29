package odf

import (
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// themeName is the name of the themes kells writes.
const themeName = "Kells"

// themeColorNames are the names of the colors of a theme, by
// model.ThemeColor.
var themeColorNames = [model.ThemeColors]string{"light1", "dark1", "light2", "dark2",
	"accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hyperlink", "followed-hyperlink"}

// WriteTheme writes the colors of t as a loext:theme: ODF has no themes, which
// LibreOffice adds to the styles of documents and workbooks and to the master
// pages of presentations.
func WriteTheme(x *xmlx.Writer, t *model.Theme) {
	x.Start("loext:theme")
	x.Attr("loext:name", themeName)
	x.Start("loext:theme-colors")
	x.Attr("loext:name", themeName)
	for i, c := range t.OrDefault().Colors {
		x.Start("loext:color")
		x.Attr("loext:name", themeColorNames[i])
		x.Attr("loext:color", Color(c))
		x.End()
	}
	x.End()
	x.End()
}

// ReadTheme gives t the colors of a loext:theme, whose start x read last.
func ReadTheme(x *xmlx.Reader, t *model.Theme) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != (xml.Name{Space: NSLoext, Local: "theme-colors"}) {
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			if i := slices.Index(themeColorNames[:], attr(se, NSLoext, "name")); i >= 0 {
				if c, ok := ParseColor(attr(se, NSLoext, "color")); ok {
					t.Colors[i] = c
				}
			}
			return nil
		})
	})
}

// wholeLink is all of an amount of a change of LibreOffice, in 10,000ths.
const wholeLink = model.Whole / 10

// WriteLink writes the link of c to a color of the theme, if it has one, as a
// child of the properties of a style that set c: as LibreOffice links the
// color of name, "char" for that of the text.
func WriteLink(x *xmlx.Writer, name string, c model.Color) {
	l, linked := c.Link()
	if !linked {
		return
	}
	x.Start("loext:" + name + linkSuffix)
	x.Attr("loext:theme-type", themeColorNames[l.To])
	x.Attr("loext:color-type", "theme")
	change := func(name string, amount int) {
		x.Start("loext:transformation")
		x.Attr("loext:type", name)
		x.AttrInt("loext:value", int64(amount))
		x.End()
	}
	amount := (l.Amount + 5) / 10
	switch l.Change {
	case model.Lighter:
		change("lummod", wholeLink-amount)
		change("lumoff", amount)
	case model.Darker:
		change("lummod", wholeLink-amount)
	case model.Tinted:
		change("tint", amount)
	case model.Shaded:
		change("shade", amount)
	}
	x.End()
}

// linkSuffix ends the names of the elements that link a color to the theme.
const linkSuffix = "-complex-color"

// ReadLink reads se, a child of the properties of a style. If it links a color
// to the theme, it links the one that colorOf returns for its name, as that of
// WriteLink; nil for none. SettleLinks then keeps the links that hold.
func ReadLink(x *xmlx.Reader, se xml.StartElement, colorOf func(name string) *model.Color) error {
	name, ok := strings.CutSuffix(se.Name.Local, linkSuffix)
	if !ok || se.Name.Space != NSLoext {
		return nil
	}
	to := slices.Index(themeColorNames[:], attr(se, NSLoext, "theme-type"))
	c := colorOf(name)
	if c == nil || to < 0 || attr(se, NSLoext, "color-type") != "theme" {
		return nil
	}
	l := model.ColorLink{To: model.ThemeColor(to)}
	kept, added := model.Whole, 0 // of the luminance
	err := x.Children(func(se xml.StartElement) error {
		kind := attr(se, NSLoext, "type")
		v, err := strconv.Atoi(attr(se, NSLoext, "value"))
		if err != nil || se.Name != (xml.Name{Space: NSLoext, Local: "transformation"}) {
			kind = "" // none that counts
		}
		switch amount := amountOf(v); kind {
		case "lummod":
			kept = amount
		case "lumoff":
			added = amount
		case "tint":
			l.Change, l.Amount = model.Tinted, amount
		case "shade":
			l.Change, l.Amount = model.Shaded, amount
		}
		return nil
	})
	switch {
	case kept == model.Whole:
	case added > 0:
		l.Change, l.Amount = model.Lighter, model.Whole-kept
	default:
		l.Change, l.Amount = model.Darker, model.Whole-kept
	}
	*c = c.Linked(l)
	return err
}

// amountOf returns v, the amount of a change of LibreOffice, in 100,000ths: a
// whole percentage when v is as near one as LibreOffice cuts those of Word, in
// 255ths, and of Excel.
func amountOf(v int) int {
	const percent, near = wholeLink / 100, wholeLink/(2*255) + 2
	v = min(max(v, 0), wholeLink)
	if whole := (v + percent/2) / percent * percent; max(whole-v, v-whole) <= near {
		v = whole
	}
	return v * 10
}

// SettleLinks unlinks the colors of m, as its file links them, that its theme
// does not give so: see SettleLink.
func SettleLinks(m model.Colored) {
	t := m.Shared().Theme
	m.EachColor(func(c *model.Color) { SettleLink(t, c) })
}

// SettleLink unlinks c, a color as its file links it, when the theme t does not give
// it so. LibreOffice writes a color of Word made lighter, or darker, by an amount as a
// tint, or a shade, of this amount, and one of DrawingML, of which this amount is
// left, likewise: it is the one that it shows.
func SettleLink(t *model.Theme, c *model.Color) {
	l, linked := c.Link()
	if !linked || t.Gives(*c) {
		return
	}
	switch l.Change {
	case model.Tinted:
		l.Change = model.Lighter
	case model.Shaded:
		l.Change = model.Darker
	}
	*c = t.Own(c.Linked(l))
}

// cellSides are the sides of a cell, in the order of model.TopLine and the
// others.
var cellSides = [4]string{"top", "left", "bottom", "right"}

// WriteCellLinks writes the links of the colors of a cell, those of its fill,
// not set for none, and of its sides, as children of its properties.
func WriteCellLinks(x *xmlx.Writer, fill model.Opt[model.Color], sides [4]model.Border) {
	if fill.Set {
		WriteLink(x, "background", fill.Value)
	}
	WriteBorderLinks(x, sides)
}

// WriteBorderLinks writes the links of the colors of the borders sides.
func WriteBorderLinks(x *xmlx.Writer, sides [4]model.Border) {
	for i, b := range sides {
		if b.Style != model.NoBorder {
			WriteLink(x, "border-"+cellSides[i], b.Color)
		}
	}
}

// ReadCellLinks reads the children of the properties of a cell, the links of
// its colors, into fill and sides.
func ReadCellLinks(x *xmlx.Reader, fill *model.Opt[model.Color], sides [4]*model.Border) error {
	return x.Children(func(se xml.StartElement) error {
		return ReadLink(x, se, func(name string) *model.Color {
			if name == "background" && fill.Set {
				return &fill.Value
			}
			side, _ := strings.CutPrefix(name, "border-")
			if i := slices.Index(cellSides[:], side); i >= 0 && sides[i].Style != model.NoBorder {
				return &sides[i].Color
			}
			return nil
		})
	})
}
