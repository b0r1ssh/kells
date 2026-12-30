package odf

import (
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// More namespaces of ODF.
const (
	NSFO  = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	NSSVG = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
)

// Styles names the automatic styles of the paragraphs and runs of a
// content.xml, one per distinct format over a named style, and the fonts
// they use.
type Styles struct {
	paragraphs map[paragraphKey]string
	texts      map[textKey]string
	pOrder     []paragraphKey
	tOrder     []textKey
	normal     string // the parent of the paragraphs without a style
	theme      *model.Theme
	fonts      Fonts
	prefix     string // of the names of the styles
	fields     bool   // the runs may be fields
}

// An automatic style sets a format over the named style it inherits from.
type paragraphKey struct {
	parent string
	format model.ParagraphFormat
}

type textKey struct {
	parent string
	format model.RunFormat
}

// NewStyles returns an empty Styles, of a file of theme t. normal is the
// named style the paragraphs without a style inherit from, "" in a
// presentation, which has none.
func NewStyles(t *model.Theme, normal string) *Styles {
	return &Styles{
		paragraphs: map[paragraphKey]string{},
		texts:      map[textKey]string{},
		normal:     normal,
		theme:      t,
		fonts:      Fonts{Theme: t},
	}
}

// StyleName returns the name ODF gives the named style called name: that
// of LibreOffice, Standard, for Normal, and for the others name with each
// character a name cannot hold written as _ and its code in hexadecimal
// then _, as LibreOffice writes Heading_20_1.
func StyleName(name string) string {
	if name == model.NormalStyle {
		return "Standard"
	}
	var b strings.Builder
	for i, r := range name {
		if unicode.IsLetter(r) || r == '_' || i > 0 && (unicode.IsDigit(r) || r == '-' || r == '.') {
			if r == '_' {
				b.WriteString("_5f_")
				continue
			}
			b.WriteRune(r)
			continue
		}
		fmt.Fprintf(&b, "_%x_", r)
	}
	return b.String()
}

// ForHeaders makes s name the styles of the headers and footers of a
// document, in its styles.xml: MP1, MT1..., as LibreOffice names them,
// apart from those of content.xml; and write the fields of their runs.
func (s *Styles) ForHeaders() *Styles {
	s.prefix = "M"
	return s.WithFields()
}

// WithFields makes s write the fields of runs, page numbers, which the
// text of documents holds and that of slides does not.
func (s *Styles) WithFields() *Styles {
	s.fields = true
	return s
}

func (s *Styles) parent(style string) string {
	if style == "" {
		return s.normal
	}
	return StyleName(style)
}

// Add names the formats of p and of its runs.
func (s *Styles) Add(p *model.Paragraph) {
	if f := p.Format; f != (model.ParagraphFormat{}) {
		k := paragraphKey{s.parent(p.Style), f}
		if s.paragraphs[k] == "" {
			s.paragraphs[k] = s.prefix + "P" + strconv.Itoa(len(s.pOrder)+1)
			s.pOrder = append(s.pOrder, k)
		}
	}
	if p.HiddenMark.Set {
		s.addText(textKey{"", model.RunFormat{Hidden: p.HiddenMark}})
	}
	for _, r := range p.Runs {
		if r.Format == (model.RunFormat{}) {
			continue
		}
		k := textKey{"", r.Format}
		if r.Style != "" {
			k.parent = StyleName(r.Style)
		}
		s.addText(k)
	}
}

// addText names the style of text k.
func (s *Styles) addText(k textKey) {
	if s.texts[k] != "" {
		return
	}
	s.texts[k] = s.prefix + "T" + strconv.Itoa(len(s.tOrder)+1)
	s.tOrder = append(s.tOrder, k)
	s.fonts.Add(k.format)
}

// hiddenText is the style of hidden text, which hides the drawings in it.
var hiddenText = textKey{"", model.RunFormat{Hidden: model.Some(true)}}

// AddHidden names the style of hidden text, for Hidden.
func (s *Styles) AddHidden() { s.addText(hiddenText) }

// Hidden returns the name of the style of hidden text.
func (s *Styles) Hidden() string { return s.texts[hiddenText] }

// Fonts lists the fonts that the styles of a file of theme Theme name, each
// once, in order.
type Fonts struct {
	Theme *model.Theme
	names []string
	seen  map[string]bool
}

// Add adds the fonts f names.
func (fs *Fonts) Add(f model.RunFormat) {
	if fs.seen == nil {
		fs.seen = map[string]bool{}
	}
	for _, name := range []string{f.Font, f.EastAsianFont, f.ComplexFont} {
		if name = fs.Theme.Font(name); name != "" && !fs.seen[name] {
			fs.seen[name] = true
			fs.names = append(fs.names, name)
		}
	}
}

// Write writes office:font-face-decls, the fonts listed.
func (fs *Fonts) Write(x *xmlx.Writer) {
	if len(fs.names) == 0 {
		return
	}
	x.Start("office:font-face-decls")
	for _, name := range fs.names {
		x.Start("style:font-face")
		x.Attr("style:name", name)
		x.Attr("svg:font-family", FontFamily(name))
		x.End()
	}
	x.End()
}

// FontFamily returns the font called name as a CSS font family, quoted
// when it holds a space or a comma.
func FontFamily(name string) string {
	if strings.ContainsAny(name, " ,") {
		return "'" + name + "'"
	}
	return name
}

// WriteFontFaces writes office:font-face-decls, the fonts the automatic
// styles name.
func (s *Styles) WriteFontFaces(x *xmlx.Writer) { s.fonts.Write(x) }

// WriteStyles writes the automatic styles, inside office:automatic-styles.
func (s *Styles) WriteStyles(x *xmlx.Writer) {
	for _, k := range s.pOrder {
		x.Start("style:style")
		x.Attr("style:name", s.paragraphs[k])
		x.Attr("style:family", "paragraph")
		if k.parent != "" {
			x.Attr("style:parent-style-name", k.parent)
		}
		WriteParagraphProperties(x, k.format)
		x.End()
	}
	for _, k := range s.tOrder {
		x.Start("style:style")
		x.Attr("style:name", s.texts[k])
		x.Attr("style:family", "text")
		if k.parent != "" {
			x.Attr("style:parent-style-name", k.parent)
		}
		WriteTextProperties(x, s.theme, k.format)
		x.End()
	}
}

// Paragraph returns the name of the style of p: its automatic style, or
// its named style, "" when it has neither.
func (s *Styles) Paragraph(p *model.Paragraph) string {
	if p.Format != (model.ParagraphFormat{}) {
		return s.paragraphs[paragraphKey{s.parent(p.Style), p.Format}]
	}
	if p.Style == "" {
		return ""
	}
	return StyleName(p.Style)
}

// Mark returns the name of the style of the mark that ends p, which hides
// it, "" for none.
func (s *Styles) Mark(p *model.Paragraph) string {
	return s.texts[textKey{"", model.RunFormat{Hidden: p.HiddenMark}}]
}

// run returns the name of the style of r: its automatic style, or its
// named style, "" when it has neither.
func (s *Styles) run(r *model.Run) string {
	if r.Format != (model.RunFormat{}) {
		k := textKey{"", r.Format}
		if r.Style != "" {
			k.parent = StyleName(r.Style)
		}
		return s.texts[k]
	}
	if r.Style == "" {
		return ""
	}
	return StyleName(r.Style)
}

// WriteRuns writes the runs of a paragraph: each formatted one in a
// text:span of its style, and inside it, for a hyperlink, a text:a.
// LibreOffice Impress drops the text of a text:a that holds a text:span,
// which Writer reads: this order suits both. Fields show 1 until the
// office suite fills them in.
func (s *Styles) WriteRuns(x *xmlx.Writer, runs []*model.Run) {
	afterSpace := true
	for _, r := range runs {
		if r.Field != model.NoField && s.fields {
			style := s.run(r)
			if style != "" {
				x.Start("text:span")
				x.Attr("text:style-name", style)
			}
			if r.Field == model.PageNumber {
				x.Start("text:page-number")
				x.Attr("text:select-page", "current")
			} else {
				x.Start("text:page-count")
			}
			x.Text("1")
			x.End()
			if style != "" {
				x.End()
			}
			afterSpace = false
			continue
		}
		if r.Text == "" {
			continue
		}
		style := s.run(r)
		if style != "" {
			x.Start("text:span")
			x.Attr("text:style-name", style)
		}
		if r.Link != "" {
			x.Start("text:a")
			x.Attr("xlink:type", "simple")
			x.Attr("xlink:href", Href(r.Link))
		}
		afterSpace = WriteText(x, r.Text, afterSpace)
		if r.Link != "" {
			x.End()
		}
		if style != "" {
			x.End()
		}
	}
}

// points returns emu in points, to the hundredth: "10.5pt".
func points(emu int64) string { return model.FormatPoints(emu) + "pt" }

// Color writes c as ODF writes colors: "#RRGGBB".
func Color(c model.Color) string { return "#" + c.Hex() }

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

// WriteTextProperties writes style:text-properties of f, in a file of theme t,
// with attrs, the names and values of other attributes.
func WriteTextProperties(x *xmlx.Writer, t *model.Theme, f model.RunFormat, attrs ...string) {
	x.Start("style:text-properties")
	if font := t.Font(f.Font); font != "" {
		x.Attr("style:font-name", font)
	}
	if font := t.Font(f.EastAsianFont); font != "" {
		x.Attr("style:font-name-asian", font)
	}
	if font := t.Font(f.ComplexFont); font != "" {
		x.Attr("style:font-name-complex", font)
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
	// LibreOffice takes the last of these two alone: capitals, when on.
	if !f.Caps.Value {
		onOff(x, f.Caps, "uppercase", "none", "fo:text-transform")
	}
	onOff(x, f.SmallCaps, "small-caps", "normal", "fo:font-variant")
	if f.Caps.Value {
		onOff(x, f.Caps, "uppercase", "none", "fo:text-transform")
	}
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
		x.Attr("fo:color", Color(f.Color.Value))
	}
	if f.Highlight.Set {
		x.Attr("fo:background-color", Color(f.Highlight.Value))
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
	onOff(x, f.Hidden, "none", "true", "text:display")
	if f.Language != "" {
		writeLanguage(x, f.Language)
	}
	for i := 0; i+1 < len(attrs); i += 2 {
		x.Attr(attrs[i], attrs[i+1])
	}
	if f.Color.Set {
		WriteLink(x, "char", f.Color.Value)
	}
	if f.Highlight.Set {
		WriteLink(x, "background", f.Highlight.Value)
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
	for i := range len(s) {
		if c := s[i] | 0x20; c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

var textAligns = [...]string{model.AlignLeft: "left", model.AlignCenter: "center", model.AlignRight: "right", model.AlignJustify: "justify"}

// WriteParagraphProperties writes style:paragraph-properties of f.
func WriteParagraphProperties(x *xmlx.Writer, f model.ParagraphFormat) {
	StartParagraphProperties(x, f)
	x.End()
}

// StartParagraphProperties starts style:paragraph-properties of f, with attrs,
// the names and values of other attributes.
func StartParagraphProperties(x *xmlx.Writer, f model.ParagraphFormat, attrs ...string) {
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
	onOff(x, f.KeepWithNext, "always", "auto", "fo:keep-with-next")
	onOff(x, f.KeepTogether, "always", "auto", "fo:keep-together")
	if f.BreakBefore.Set {
		x.Attr("fo:break-before", breaks[f.BreakBefore.Value])
	}
	for i := 0; i+1 < len(attrs); i += 2 {
		x.Attr(attrs[i], attrs[i+1])
	}
}

var breaks = [...]string{model.NoBreak: "auto", model.PageBreak: "page", model.ColumnBreak: "column"}

// ReadBreak returns the fo:break-before of se, the properties of a paragraph
// or a table.
func ReadBreak(se xml.StartElement) model.Opt[model.Break] {
	if i := slices.Index(breaks[:], attr(se, NSFO, "break-before")); i >= 0 {
		return model.Some(model.Break(i))
	}
	return model.Opt[model.Break]{}
}
