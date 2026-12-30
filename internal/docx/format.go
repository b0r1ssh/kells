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
		writeFont(x, "w:ascii", "w:asciiTheme", f.Font)
		writeFont(x, "w:hAnsi", "w:hAnsiTheme", f.Font)
		writeFont(x, "w:eastAsia", "w:eastAsiaTheme", f.EastAsianFont)
		writeFont(x, "w:cs", "w:cstheme", f.ComplexFont)
		x.End()
	}
	toggle(x, f.Bold, "w:b", "w:bCs")
	toggle(x, f.Italic, "w:i", "w:iCs")
	toggle(x, f.Caps, "w:caps", "")
	toggle(x, f.SmallCaps, "w:smallCaps", "")
	toggle(x, f.Strike, "w:strike", "")
	toggle(x, f.Hidden, "w:vanish", "")
	if f.Color.Set {
		x.Start("w:color")
		writeColor(x, "w:val", linkOfColor, f.Color.Value)
		x.End()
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
		writeShade(x, model.FillOf(f.Highlight))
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

// paragraphFormat is what w:pPr sets: the format; for a paragraph the ID of
// its style, its list and whether the mark that ends it is hidden; for a
// style the outline level, 1 to 9, of a heading.
type paragraphFormat struct {
	format     model.ParagraphFormat
	style      string
	num        numPr
	hiddenMark model.Opt[bool]
	outline    int
	// numID and numLevel tell, once read, whether w:numPr gives a list, which
	// 0 removes, and a level.
	numID, numLevel bool
}

// writeParagraphFormat writes w:pPr, nothing when p sets nothing: its
// elements in the order of the schema.
func writeParagraphFormat(x *xmlx.Writer, p paragraphFormat) {
	if p.format.BreakBefore.Value == model.ColumnBreak {
		p.format.BreakBefore = model.Opt[model.Break]{} // in a run
	}
	if p.num.id == 0 {
		p.num = numPr{}
	}
	if p == (paragraphFormat{}) {
		return
	}
	f := &p.format
	x.Start("w:pPr")
	if p.style != "" {
		val(x, "w:pStyle", p.style)
	}
	toggle(x, f.KeepWithNext, "w:keepNext", "")
	toggle(x, f.KeepTogether, "w:keepLines", "")
	// A column break goes in a run, which only a paragraph has: see
	// writeParagraph. LibreOffice drops it beside w:pageBreakBefore off.
	toggle(x, model.Opt[bool]{Value: f.BreakBefore.Value == model.PageBreak, Set: f.BreakBefore.Set}, "w:pageBreakBefore", "")
	if p.num.id != 0 {
		x.Start("w:numPr")
		val(x, "w:ilvl", strconv.Itoa(p.num.level))
		val(x, "w:numId", strconv.Itoa(p.num.id))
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
	if p.outline > 0 {
		val(x, "w:outlineLvl", strconv.Itoa(p.outline-1))
	}
	writeRunFormat(x, "", model.RunFormat{Hidden: p.hiddenMark})
	x.End()
}
