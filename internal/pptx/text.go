package pptx

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// hundredths returns emu in hundredths of a point, the unit of DrawingML
// font sizes and spacings.
func hundredths(emu int64) int64 { return int64(math.Round(float64(emu) / 127)) }

func hex(c model.Color) string {
	const digits = "0123456789ABCDEF"
	var b [6]byte
	for i := 5; i >= 0; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

func solidFill(x *xmlx.Writer, name string, c model.Color) {
	x.Start(name)
	x.Start("a:srgbClr")
	x.Attr("val", hex(c))
	x.End()
	x.End()
}

var aligns = [...]string{model.AlignLeft: "l", model.AlignCenter: "ctr", model.AlignRight: "r", model.AlignJustify: "just"}

// maxMargin is the largest paragraph margin DrawingML allows: 56 inches.
const maxMargin = 51206400

// writeParagraph writes a paragraph of DrawingML: its properties, then a:r
// for its pieces of text, which keep their tabs, and a:br for its line
// breaks. links gives the relationship of each hyperlink target.
func writeParagraph(x *xmlx.Writer, p *model.Paragraph, links map[string]string) {
	x.Start("a:p")
	writeParagraphFormat(x, p.Format)
	for _, r := range p.Runs {
		for i, line := range strings.Split(r.Text, "\n") {
			if i > 0 {
				x.Start("a:br")
				writeRunFormat(x, r.Format, "")
				x.End()
			}
			if line == "" {
				continue
			}
			x.Start("a:r")
			writeRunFormat(x, r.Format, links[r.Link])
			x.Leaf("a:t", line)
			x.End()
		}
	}
	x.End()
}

// writeParagraphFormat writes a:pPr. DrawingML has no line spacing of a
// minimum height: such a spacing is written as an exact one. Its margins
// are not negative.
func writeParagraphFormat(x *xmlx.Writer, f model.ParagraphFormat) {
	if f == (model.ParagraphFormat{}) {
		return
	}
	x.Start("a:pPr")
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
	if ls := f.LineSpacing; ls.Set {
		x.Start("a:lnSpc")
		if ls.Value.Rule == model.LineMultiple {
			x.Start("a:spcPct") // in thousandths of a percent
			x.AttrInt("val", int64(math.Round(ls.Value.Multiple*100000)))
		} else {
			x.Start("a:spcPts")
			x.AttrInt("val", min(hundredths(ls.Value.Height), 158400))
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
			x.AttrInt("val", min(hundredths(s.o.Value), 158400))
			x.End()
			x.End()
		}
	}
	x.End()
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

// writeRunFormat writes a:rPr: its attributes, then its elements in the
// order of the schema, the hyperlink of relationship link last when link
// is not "". A run both in capitals and in small capitals shows in
// capitals: DrawingML has one attribute for both.
func writeRunFormat(x *xmlx.Writer, f model.RunFormat, link string) {
	if f == (model.RunFormat{}) && link == "" {
		return
	}
	x.Start("a:rPr")
	if f.Language != "" {
		x.Attr("lang", f.Language)
	}
	if f.Size.Set {
		x.AttrInt("sz", min(max(hundredths(f.Size.Value), 100), 400000))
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
		x.AttrInt("spc", min(max(hundredths(f.LetterSpacing.Value), -400000), 400000))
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
		solidFill(x, "a:solidFill", f.Color.Value)
	}
	if f.Highlight.Set {
		solidFill(x, "a:highlight", f.Highlight.Value)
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

// slideLinks gives the hyperlink targets of the text of s relationships of
// the slide, after the first, which goes to its layout.
func slideLinks(s *model.Slide) (map[string]string, []string) {
	ids := map[string]string{}
	var targets []string
	for _, sh := range s.Shapes {
		for _, p := range sh.Paragraphs {
			for _, r := range p.Runs {
				if r.Link != "" && ids[r.Link] == "" {
					ids[r.Link] = "rId" + strconv.Itoa(len(targets)+2)
					targets = append(targets, r.Link)
				}
			}
		}
	}
	return ids, targets
}
