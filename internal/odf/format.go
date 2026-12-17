package odf

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// More namespaces of ODF.
const (
	NSFO  = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	NSSVG = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
)

// Styles names the automatic styles of the paragraphs and runs of a
// content.xml, one per distinct format, and the fonts they use.
type Styles struct {
	paragraphs map[model.ParagraphFormat]string
	texts      map[model.RunFormat]string
	pOrder     []model.ParagraphFormat
	tOrder     []model.RunFormat
	fonts      []string
	font       map[string]bool
}

// NewStyles returns an empty Styles.
func NewStyles() *Styles {
	return &Styles{
		paragraphs: map[model.ParagraphFormat]string{},
		texts:      map[model.RunFormat]string{},
		font:       map[string]bool{},
	}
}

// Add names the formats of p and of its runs.
func (s *Styles) Add(p *model.Paragraph) {
	if f := p.Format; f != (model.ParagraphFormat{}) && s.paragraphs[f] == "" {
		s.paragraphs[f] = "P" + strconv.Itoa(len(s.pOrder)+1)
		s.pOrder = append(s.pOrder, f)
	}
	for _, r := range p.Runs {
		f := r.Format
		if f == (model.RunFormat{}) || s.texts[f] != "" {
			continue
		}
		s.texts[f] = "T" + strconv.Itoa(len(s.tOrder)+1)
		s.tOrder = append(s.tOrder, f)
		for _, name := range []string{f.Font, f.EastAsianFont, f.ComplexFont} {
			if name != "" && !s.font[name] {
				s.font[name] = true
				s.fonts = append(s.fonts, name)
			}
		}
	}
}

// WriteFontFaces writes office:font-face-decls, the fonts the styles name.
func (s *Styles) WriteFontFaces(x *xmlx.Writer) {
	if len(s.fonts) == 0 {
		return
	}
	x.Start("office:font-face-decls")
	for _, name := range s.fonts {
		x.Start("style:font-face")
		x.Attr("style:name", name)
		family := name
		if strings.ContainsAny(name, " ,") {
			family = "'" + name + "'" // a CSS font family
		}
		x.Attr("svg:font-family", family)
		x.End()
	}
	x.End()
}

// WriteStyles writes the automatic styles, inside office:automatic-styles.
func (s *Styles) WriteStyles(x *xmlx.Writer) {
	for _, f := range s.pOrder {
		x.Start("style:style")
		x.Attr("style:name", s.paragraphs[f])
		x.Attr("style:family", "paragraph")
		writeParagraphProperties(x, f)
		x.End()
	}
	for _, f := range s.tOrder {
		x.Start("style:style")
		x.Attr("style:name", s.texts[f])
		x.Attr("style:family", "text")
		writeTextProperties(x, f)
		x.End()
	}
}

// Paragraph returns the name of the style of p, "" when it has none.
func (s *Styles) Paragraph(p *model.Paragraph) string { return s.paragraphs[p.Format] }

// WriteRuns writes the runs of a paragraph: each formatted one in a
// text:span of its style, those that follow each other to the same target
// in one text:a.
func (s *Styles) WriteRuns(x *xmlx.Writer, runs []model.Run) {
	afterSpace := true
	link := ""
	for _, r := range runs {
		if r.Text == "" {
			continue
		}
		if r.Link != link {
			if link != "" {
				x.End()
			}
			if r.Link != "" {
				x.Start("text:a")
				x.Attr("xlink:type", "simple")
				x.Attr("xlink:href", r.Link)
			}
			link = r.Link
		}
		if style := s.texts[r.Format]; style != "" {
			x.Start("text:span")
			x.Attr("text:style-name", style)
			afterSpace = WriteText(x, r.Text, afterSpace)
			x.End()
		} else {
			afterSpace = WriteText(x, r.Text, afterSpace)
		}
	}
	if link != "" {
		x.End()
	}
}

// points returns emu in points, to the hundredth: "10.5pt".
func points(emu int64) string {
	return strconv.FormatFloat(math.Round(float64(emu)/127)/100, 'f', -1, 64) + "pt"
}

func color(c model.Color) string {
	const digits = "0123456789ABCDEF"
	b := [7]byte{'#'}
	for i := 6; i >= 1; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// onOff writes an attribute of a toggle, for each of names.
func onOff(x *xmlx.Writer, o model.Opt[bool], on, off string, names ...string) {
	if !o.Set {
		return
	}
	v := off
	if o.Value {
		v = on
	}
	for _, n := range names {
		x.Attr(n, v)
	}
}

func writeTextProperties(x *xmlx.Writer, f model.RunFormat) {
	x.Start("style:text-properties")
	if f.Font != "" {
		x.Attr("style:font-name", f.Font)
	}
	if f.EastAsianFont != "" {
		x.Attr("style:font-name-asian", f.EastAsianFont)
	}
	if f.ComplexFont != "" {
		x.Attr("style:font-name-complex", f.ComplexFont)
	}
	if f.Size.Set {
		size := points(f.Size.Value)
		x.Attr("fo:font-size", size)
		x.Attr("style:font-size-asian", size)
		x.Attr("style:font-size-complex", size)
	}
	onOff(x, f.Bold, "bold", "normal", "fo:font-weight", "style:font-weight-asian", "style:font-weight-complex")
	onOff(x, f.Italic, "italic", "normal", "fo:font-style", "style:font-style-asian", "style:font-style-complex")
	onOff(x, f.Strike, "solid", "none", "style:text-line-through-style")
	onOff(x, f.Caps, "uppercase", "none", "fo:text-transform")
	onOff(x, f.SmallCaps, "small-caps", "normal", "fo:font-variant")
	if f.Underline.Set {
		style, typ, width := "solid", "single", "auto"
		switch f.Underline.Value {
		case model.UnderlineNone:
			style = "none"
		case model.UnderlineDouble:
			typ = "double"
		case model.UnderlineThick:
			width = "bold"
		case model.UnderlineDotted:
			style = "dotted"
		case model.UnderlineDashed:
			style = "dash"
		case model.UnderlineWavy:
			style = "wave"
		}
		x.Attr("style:text-underline-style", style)
		if style != "none" {
			x.Attr("style:text-underline-type", typ)
			x.Attr("style:text-underline-width", width)
			x.Attr("style:text-underline-color", "font-color")
		}
	}
	if f.Color.Set {
		x.Attr("fo:color", color(f.Color.Value))
	}
	if f.Highlight.Set {
		x.Attr("fo:background-color", color(f.Highlight.Value))
	}
	if f.VertAlign.Set {
		switch f.VertAlign.Value {
		case model.Superscript:
			x.Attr("style:text-position", "super 58%")
		case model.Subscript:
			x.Attr("style:text-position", "sub 58%")
		default:
			x.Attr("style:text-position", "0% 100%")
		}
	}
	if f.LetterSpacing.Set {
		if f.LetterSpacing.Value == 0 {
			x.Attr("fo:letter-spacing", "normal")
		} else {
			x.Attr("fo:letter-spacing", Length(f.LetterSpacing.Value))
		}
	}
	if f.Language != "" {
		writeLanguage(x, f.Language)
	}
	x.End()
}

// writeLanguage writes a BCP 47 tag as ODF splits it: its language, its
// script and its country.
func writeLanguage(x *xmlx.Writer, tag string) {
	parts := strings.Split(tag, "-")
	x.Attr("fo:language", strings.ToLower(parts[0]))
	for _, p := range parts[1:] {
		switch {
		case len(p) == 4 && isLetters(p):
			x.Attr("fo:script", strings.ToUpper(p[:1])+strings.ToLower(p[1:]))
		case len(p) == 2 && isLetters(p) || len(p) == 3 && !isLetters(p):
			x.Attr("fo:country", strings.ToUpper(p))
			return
		}
	}
}

func isLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

var textAligns = [...]string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right", model.AlignJustify: "justify"}

func writeParagraphProperties(x *xmlx.Writer, f model.ParagraphFormat) {
	x.Start("style:paragraph-properties")
	if f.Align.Set {
		x.Attr("fo:text-align", textAligns[f.Align.Value])
	}
	for _, m := range []struct {
		o    model.Opt[int64]
		attr string
	}{
		{f.IndentLeft, "fo:margin-left"}, {f.IndentRight, "fo:margin-right"}, {f.FirstLine, "fo:text-indent"},
		{f.SpaceBefore, "fo:margin-top"}, {f.SpaceAfter, "fo:margin-bottom"},
	} {
		if m.o.Set {
			x.Attr(m.attr, Length(m.o.Value))
		}
	}
	if ls := f.LineSpacing; ls.Set {
		switch ls.Value.Rule {
		case model.LineMultiple:
			x.Attr("fo:line-height", strconv.FormatFloat(math.Round(ls.Value.Multiple*10000)/100, 'f', -1, 64)+"%")
		case model.LineExact:
			x.Attr("fo:line-height", Length(ls.Value.Height))
		case model.LineAtLeast:
			x.Attr("style:line-height-at-least", Length(ls.Value.Height))
		}
	}
	if f.RightToLeft.Set {
		onOff(x, f.RightToLeft, "rl-tb", "lr-tb", "style:writing-mode")
	}
	x.End()
}
