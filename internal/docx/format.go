package docx

import (
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// twips returns emu in twentieths of a point, the unit of most WordprocessingML
// lengths.
func twips(emu int64) string {
	return strconv.FormatInt(int64(math.Round(float64(emu)/model.Twip)), 10)
}

// halfPoints returns emu in half points, the unit of font sizes.
func halfPoints(emu int64) string {
	return strconv.FormatInt(max(1, int64(math.Round(float64(emu)/model.HalfPoint))), 10)
}

func hex(c model.Color) string {
	const digits = "0123456789ABCDEF"
	var b [6]byte
	for i := 5; i >= 0; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// highlights are the colors Word highlights text in, by their names.
var highlights = map[model.Color]string{
	0x000000: "black", 0x0000FF: "blue", 0x00FFFF: "cyan", 0x00FF00: "green",
	0xFF00FF: "magenta", 0xFF0000: "red", 0xFFFF00: "yellow", 0xFFFFFF: "white",
	0x000080: "darkBlue", 0x008080: "darkCyan", 0x008000: "darkGreen", 0x800080: "darkMagenta",
	0x800000: "darkRed", 0x808000: "darkYellow", 0x808080: "darkGray", 0xC0C0C0: "lightGray",
}

var underlines = [...]string{
	model.UnderlineNone: "none", model.UnderlineSingle: "single", model.UnderlineDouble: "double",
	model.UnderlineThick: "thick", model.UnderlineDotted: "dotted", model.UnderlineDashed: "dash",
	model.UnderlineWavy: "wave",
}

var vertAligns = [...]string{model.Baseline: "baseline", model.Superscript: "superscript", model.Subscript: "subscript"}

// toggle writes the on-off property name of a run, both for the Latin and
// for the complex scripts when cs is not "".
func toggle(x *xmlx.Writer, o model.Opt[bool], name, cs string) {
	if !o.Set {
		return
	}
	for _, n := range []string{name, cs} {
		if n == "" {
			continue
		}
		x.Start(n)
		if !o.Value {
			x.Attr("w:val", "0")
		}
		x.End()
	}
}

func val(x *xmlx.Writer, name, value string) {
	x.Start(name)
	x.Attr("w:val", value)
	x.End()
}

// writeRunFormat writes w:rPr: the character style of ID style, when not
// "", then the elements of f in the order of the schema, which Word
// requires.
func writeRunFormat(x *xmlx.Writer, style string, f model.RunFormat) {
	if style == "" && f == (model.RunFormat{}) {
		return
	}
	x.Start("w:rPr")
	if style != "" {
		val(x, "w:rStyle", style)
	}
	if f.Font != "" || f.EastAsianFont != "" || f.ComplexFont != "" {
		x.Start("w:rFonts")
		if f.Font != "" {
			x.Attr("w:ascii", f.Font)
			x.Attr("w:hAnsi", f.Font)
		}
		if f.EastAsianFont != "" {
			x.Attr("w:eastAsia", f.EastAsianFont)
		}
		if f.ComplexFont != "" {
			x.Attr("w:cs", f.ComplexFont)
		}
		x.End()
	}
	toggle(x, f.Bold, "w:b", "w:bCs")
	toggle(x, f.Italic, "w:i", "w:iCs")
	toggle(x, f.Caps, "w:caps", "")
	toggle(x, f.SmallCaps, "w:smallCaps", "")
	toggle(x, f.Strike, "w:strike", "")
	if f.Color.Set {
		val(x, "w:color", hex(f.Color.Value))
	}
	if f.LetterSpacing.Set {
		val(x, "w:spacing", twips(f.LetterSpacing.Value))
	}
	if f.Size.Set {
		val(x, "w:sz", halfPoints(f.Size.Value))
		val(x, "w:szCs", halfPoints(f.Size.Value))
	}
	name, named := highlights[f.Highlight.Value]
	if f.Highlight.Set && named {
		val(x, "w:highlight", name)
	}
	if f.Underline.Set {
		val(x, "w:u", underlines[f.Underline.Value])
	}
	if f.Highlight.Set && !named {
		x.Start("w:shd")
		x.Attr("w:val", "clear")
		x.Attr("w:color", "auto")
		x.Attr("w:fill", hex(f.Highlight.Value))
		x.End()
	}
	if f.VertAlign.Set {
		val(x, "w:vertAlign", vertAligns[f.VertAlign.Value])
	}
	if f.Language != "" {
		val(x, "w:lang", f.Language)
	}
	x.End()
}

var aligns = [...]string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right", model.AlignJustify: "both"}

// numPr is the list a paragraph is an item of: its w:numId, 0 for none,
// and its level, from 0.
type numPr struct{ id, level int }

// writeParagraphFormat writes w:pPr: the paragraph style of ID style,
// when not "", then the elements of f and the outline level, 1 to 9, of a
// heading style, in the order of the schema.
func writeParagraphFormat(x *xmlx.Writer, style string, f model.ParagraphFormat, outline int, num numPr) {
	if f.BreakBefore.Value == model.ColumnBreak {
		f.BreakBefore = model.Opt[model.Break]{} // in a run
	}
	if style == "" && f == (model.ParagraphFormat{}) && outline == 0 && num.id == 0 {
		return
	}
	x.Start("w:pPr")
	if style != "" {
		val(x, "w:pStyle", style)
	}
	toggle(x, f.KeepWithNext, "w:keepNext", "")
	toggle(x, f.KeepTogether, "w:keepLines", "")
	// A column break goes in a run, which only a paragraph has: see
	// writeParagraph. LibreOffice drops it beside w:pageBreakBefore off.
	toggle(x, model.Opt[bool]{Value: f.BreakBefore.Value == model.PageBreak, Set: f.BreakBefore.Set}, "w:pageBreakBefore", "")
	if num.id != 0 {
		x.Start("w:numPr")
		val(x, "w:ilvl", strconv.Itoa(num.level))
		val(x, "w:numId", strconv.Itoa(num.id))
		x.End()
	}
	if f.RightToLeft.Set {
		toggle(x, f.RightToLeft, "w:bidi", "")
	}
	if f.SpaceBefore.Set || f.SpaceAfter.Set || f.LineSpacing.Set {
		x.Start("w:spacing")
		if f.SpaceBefore.Set {
			x.Attr("w:before", twips(f.SpaceBefore.Value))
		}
		if f.SpaceAfter.Set {
			x.Attr("w:after", twips(f.SpaceAfter.Value))
		}
		if ls := f.LineSpacing; ls.Set {
			switch ls.Value.Rule {
			case model.LineMultiple:
				// In 240ths of a line.
				x.Attr("w:line", strconv.FormatInt(int64(math.Round(ls.Value.Multiple*singleLine)), 10))
				x.Attr("w:lineRule", "auto")
			case model.LineExact:
				x.Attr("w:line", twips(ls.Value.Height))
				x.Attr("w:lineRule", "exact")
			case model.LineAtLeast:
				x.Attr("w:line", twips(ls.Value.Height))
				x.Attr("w:lineRule", "atLeast")
			}
		}
		x.End()
	}
	if f.IndentLeft.Set || f.IndentRight.Set || f.FirstLine.Set {
		x.Start("w:ind")
		if f.IndentLeft.Set {
			x.Attr("w:left", twips(f.IndentLeft.Value))
		}
		if f.IndentRight.Set {
			x.Attr("w:right", twips(f.IndentRight.Value))
		}
		if fl := f.FirstLine; fl.Set {
			if fl.Value < 0 {
				x.Attr("w:hanging", twips(-fl.Value))
			} else {
				x.Attr("w:firstLine", twips(fl.Value))
			}
		}
		x.End()
	}
	if f.Align.Set {
		val(x, "w:jc", aligns[f.Align.Value])
	}
	if outline > 0 {
		val(x, "w:outlineLvl", strconv.Itoa(outline-1))
	}
	x.End()
}
