package dml

import (
	"math"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The limits of DrawingML, in hundredths of a point: the widest spacing of
// lines and paragraphs, and the sizes of fonts, the largest of which is the
// widest spacing of letters too.
const (
	maxSpacing  = 1584 * 100
	minFontSize = 1 * 100
	maxFontSize = 4000 * 100
)

// hundredths returns emu in hundredths of a point, the unit of DrawingML
// font sizes and spacings.
func hundredths(emu int64) int64 { return int64(math.Round(float64(emu) / model.HundredthPoint)) }

var aligns = [...]string{model.AlignLeft: "l", model.AlignCenter: "ctr", model.AlignRight: "r", model.AlignJustify: "just"}

// maxMargin is the largest paragraph margin DrawingML allows: 56 inches.
const maxMargin = 56 * model.Inch

// WriteParagraph writes a paragraph of DrawingML: its properties, then a:r
// for its pieces of text, which keep their tabs, and a:br for its line
// breaks.
func WriteParagraph(x *xmlx.Writer, p *model.Paragraph, links TextLinks) {
	x.Start("a:p")
	writeParagraphFormat(x, p, links.Bullets)
	for _, r := range p.Runs {
		for i, line := range strings.Split(r.Text, "\n") {
			if i > 0 {
				x.Start("a:br")
				WriteRunFormat(x, "a:rPr", r.Format, "")
				x.End()
			}
			if line == "" {
				continue
			}
			x.Start("a:r")
			WriteRunFormat(x, "a:rPr", r.Format, links.Text[r.Link])
			x.Leaf("a:t", line)
			x.End()
		}
	}
	x.End()
}

// TextLinks are the relationships that a text refers to: those of its hyperlinks,
// by target, and those of the pictures of its bullets.
type TextLinks struct {
	Text    map[string]string
	Bullets map[*model.Picture]string
}

// writeParagraphFormat writes the a:pPr of p: its level, its format and its label.
func writeParagraphFormat(x *xmlx.Writer, p *model.Paragraph, pictures map[*model.Picture]string) {
	if p.Format == (model.ParagraphFormat{}) && p.ListLevel == 0 && p.Label == nil {
		return
	}
	x.Start("a:pPr")
	writeParagraphAttributes(x, p.Format)
	if p.ListLevel > 0 {
		x.AttrInt("lvl", int64(p.ListLevel))
	}
	writeSpacings(x, p.Format)
	if p.Label != nil {
		writeLabel(x, *p.Label, pictures)
	}
	x.End()
}

// writeParagraphAttributes writes the attributes of f on a:pPr or another element
// of its type: its margins, which are not negative, its alignment and its direction.
func writeParagraphAttributes(x *xmlx.Writer, f model.ParagraphFormat) {
	if f.IndentLeft.Set {
		x.AttrInt("marL", min(max(f.IndentLeft.Value, 0), maxMargin))
	}
	if f.IndentRight.Set {
		x.AttrInt("marR", min(max(f.IndentRight.Value, 0), maxMargin))
	}
	if f.FirstLine.Set {
		x.AttrInt("indent", min(max(f.FirstLine.Value, -maxMargin), maxMargin))
	}
	if f.Align.Set {
		x.Attr("algn", aligns[f.Align.Value])
	}
	if f.RightToLeft.Set {
		x.Attr("rtl", boolean(f.RightToLeft.Value))
	}
}

// writeSpacings writes the spacing of the lines of f and those before and after its
// paragraph. DrawingML has no line spacing of a minimum height: such a spacing is
// written as an exact one.
func writeSpacings(x *xmlx.Writer, f model.ParagraphFormat) {
	if ls := f.LineSpacing; ls.Set {
		x.Start("a:lnSpc")
		if ls.Value.Rule == model.LineMultiple {
			x.Start("a:spcPct") // in thousandths of a percent
			x.AttrInt("val", int64(math.Round(ls.Value.Multiple*HundredPercent)))
		} else {
			x.Start("a:spcPts")
			x.AttrInt("val", min(hundredths(ls.Value.Height), maxSpacing))
		}
		x.End()
		x.End()
	}
	for _, s := range []struct {
		o    model.Opt[int64]
		name string
	}{{f.SpaceBefore, "a:spcBef"}, {f.SpaceAfter, "a:spcAft"}} {
		if s.o.Set {
			x.Start(s.name)
			x.Start("a:spcPts")
			x.AttrInt("val", min(hundredths(s.o.Value), maxSpacing))
			x.End()
			x.End()
		}
	}
}

func boolean(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

var underlines = [...]string{
	model.UnderlineNone: "none", model.UnderlineSingle: "sng", model.UnderlineDouble: "dbl",
	model.UnderlineThick: "heavy", model.UnderlineDotted: "dotted", model.UnderlineDashed: "dash",
	model.UnderlineWavy: "wavy",
}

// WriteRunFormat writes f as the element name, a:rPr or a:defRPr: its
// attributes, then its elements in the order of the schema, the hyperlink
// of relationship link last when link is not "". A run both in capitals
// and in small capitals shows in capitals: DrawingML has one attribute for
// both.
func WriteRunFormat(x *xmlx.Writer, name string, f model.RunFormat, link string) {
	writeRunFormat(x, name, f, link, "")
}

// writeRunFormat is WriteRunFormat with more attributes, attrs.
func writeRunFormat(x *xmlx.Writer, name string, f model.RunFormat, link, attrs string) {
	if f == (model.RunFormat{}) && link == "" && attrs == "" {
		return
	}
	x.Start(name)
	x.RawAttrs(attrs)
	if f.Language != "" {
		x.Attr("lang", f.Language)
	}
	if f.Size.Set {
		x.AttrInt("sz", min(max(hundredths(f.Size.Value), minFontSize), maxFontSize))
	}
	if f.Bold.Set {
		x.Attr("b", boolean(f.Bold.Value))
	}
	if f.Italic.Set {
		x.Attr("i", boolean(f.Italic.Value))
	}
	if f.Underline.Set {
		x.Attr("u", underlines[f.Underline.Value])
	}
	if f.Strike.Set {
		if f.Strike.Value {
			x.Attr("strike", "sngStrike")
		} else {
			x.Attr("strike", "noStrike")
		}
	}
	if f.LetterSpacing.Set {
		x.AttrInt("spc", min(max(hundredths(f.LetterSpacing.Value), -maxFontSize), maxFontSize))
	}
	switch {
	case f.Caps.Set && f.Caps.Value:
		x.Attr("cap", "all")
	case f.SmallCaps.Set && f.SmallCaps.Value:
		x.Attr("cap", "small")
	case f.Caps.Set || f.SmallCaps.Set:
		x.Attr("cap", "none")
	}
	if f.VertAlign.Set {
		baseline := "0"
		switch f.VertAlign.Value {
		case model.Superscript:
			baseline = "30000" // in thousandths of a percent of the font size
		case model.Subscript:
			baseline = "-25000"
		}
		x.Attr("baseline", baseline)
	}
	if f.Color.Set {
		SolidFill(x, "a:solidFill", f.Color.Value)
	}
	if f.Highlight.Set {
		SolidFill(x, "a:highlight", f.Highlight.Value)
	}
	for _, font := range []struct{ name, typeface string }{{"a:latin", f.Font}, {"a:ea", f.EastAsianFont}, {"a:cs", f.ComplexFont}} {
		if font.typeface != "" {
			x.Start(font.name)
			x.Attr("typeface", font.typeface)
			x.End()
		}
	}
	if link != "" {
		x.Start("a:hlinkClick")
		x.Attr("r:id", link)
		x.End()
	}
	x.End()
}
