package odf

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// ReadXML reads the XML file called name of zr with fn, inside its root
// element.
func ReadXML(zr *zipx.Reader, name string, fn func(x *xmlx.Reader) error) error {
	rc, err := zr.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := fn(x); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// maxLength is the longest length read, in EMU: some 27,000 km.
const maxLength = 1e15

// ParseLength returns the length s, as "1.5cm" or "12pt", in EMU, and
// whether it is one.
func ParseLength(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	i := len(s)
	for i > 0 && (s[i-1] >= 'a' && s[i-1] <= 'z' || s[i-1] >= 'A' && s[i-1] <= 'Z') {
		i--
	}
	f, ok := model.Units[strings.ToLower(s[i:])]
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v*f) > maxLength {
		return 0, false
	}
	return int64(math.Round(v * f)), true
}

// DisplayName returns the name of a style that ODF calls name, undoing
// StyleName: Standard is Normal, and _20_ a space.
func DisplayName(name string) string {
	if name == "Standard" {
		return model.NormalStyle
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] == '_' {
			if j := strings.IndexByte(name[i+1:], '_'); j > 0 {
				if v, err := strconv.ParseUint(name[i+1:i+1+j], 16, 32); err == nil && utf8.ValidRune(rune(v)) {
					b.WriteRune(rune(v))
					i += j + 1
					continue
				}
			}
		}
		b.WriteByte(name[i])
	}
	return b.String()
}

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return v
}

// length returns the attribute space:local of se as a length, and whether
// it is one.
func length(se xml.StartElement, space, local string) (model.Opt[int64], bool) {
	v, ok := ParseLength(attr(se, space, local))
	if !ok {
		return model.Opt[int64]{}, false
	}
	return model.Some(v), true
}

var textAlignments = map[string]model.Align{
	"left": model.AlignLeft, "start": model.AlignLeft, "center": model.AlignCenter,
	"right": model.AlignRight, "end": model.AlignRight, "justify": model.AlignJustify,
}

// ReadParagraphProperties reads the attributes of a
// style:paragraph-properties into f, over what it sets.
func ReadParagraphProperties(se xml.StartElement, f *model.ParagraphFormat) {
	if a, ok := textAlignments[attr(se, NSFO, "text-align")]; ok {
		f.Align = model.Some(a)
	}
	for _, m := range []struct {
		o    *model.Opt[int64]
		name string
	}{
		{&f.IndentLeft, "margin-left"}, {&f.IndentRight, "margin-right"}, {&f.FirstLine, "text-indent"},
		{&f.SpaceBefore, "margin-top"}, {&f.SpaceAfter, "margin-bottom"},
	} {
		if v, ok := length(se, NSFO, m.name); ok {
			*m.o = v
		}
	}
	if lh := attr(se, NSFO, "line-height"); strings.HasSuffix(lh, "%") {
		if v, err := strconv.ParseFloat(strings.TrimSuffix(lh, "%"), 64); err == nil && v > 0 && v < 1e6 {
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: v / 100})
		}
	} else if v, ok := ParseLength(lh); ok {
		f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: v})
	}
	if v, ok := ParseLength(attr(se, NSStyle, "line-height-at-least")); ok {
		f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineAtLeast, Height: v})
	}
	switch attr(se, NSStyle, "writing-mode") {
	case "rl-tb", "rl":
		f.RightToLeft = model.Some(true)
	case "lr-tb", "lr":
		f.RightToLeft = model.Some(false)
	}
	switch attr(se, NSFO, "keep-with-next") {
	case "always":
		f.KeepWithNext = model.Some(true)
	case "auto":
		f.KeepWithNext = model.Some(false)
	}
	switch attr(se, NSFO, "keep-together") {
	case "always":
		f.KeepTogether = model.Some(true)
	case "auto":
		f.KeepTogether = model.Some(false)
	}
	switch attr(se, NSFO, "break-before") {
	case "page":
		f.BreakBefore = model.Some(model.PageBreak)
	case "column":
		f.BreakBefore = model.Some(model.ColumnBreak)
	case "auto":
		f.BreakBefore = model.Some(model.NoBreak)
	}
}

// ParseColor returns the color of #RRGGBB, and whether it is one.
func ParseColor(s string) (model.Color, bool) {
	digits, ok := strings.CutPrefix(s, "#")
	if !ok {
		return 0, false
	}
	return model.ParseHex(digits)
}

var underlineStyles = map[string]model.Underline{
	"none": model.UnderlineNone, "solid": model.UnderlineSingle, "dotted": model.UnderlineDotted,
	"dash": model.UnderlineDashed, "long-dash": model.UnderlineDashed, "dot-dash": model.UnderlineDashed,
	"dot-dot-dash": model.UnderlineDotted, "wave": model.UnderlineWavy,
}

// ReadTextProperties reads the style:text-properties se into f, over what it
// sets. fonts gives the family of each font face by its name.
func ReadTextProperties(x *xmlx.Reader, se xml.StartElement, fonts map[string]string, f *model.RunFormat) error {
	font := func(name, family string) string {
		if n := attr(se, NSStyle, name); n != "" {
			if fam, ok := fonts[n]; ok {
				return fam
			}
			return n
		}
		return unquote(attr(se, NSFO, family))
	}
	if v := font("font-name", "font-family"); v != "" {
		f.Font = v
	}
	if n := attr(se, NSStyle, "font-name-asian"); n != "" {
		f.EastAsianFont = font("font-name-asian", "")
	} else if v := unquote(attr(se, NSStyle, "font-family-asian")); v != "" {
		f.EastAsianFont = v
	}
	if n := attr(se, NSStyle, "font-name-complex"); n != "" {
		f.ComplexFont = font("font-name-complex", "")
	} else if v := unquote(attr(se, NSStyle, "font-family-complex")); v != "" {
		f.ComplexFont = v
	}
	if v, ok := length(se, NSFO, "font-size"); ok && v.Value > 0 {
		f.Size = v
	}
	switch w := attr(se, NSFO, "font-weight"); w {
	case "":
	case "bold":
		f.Bold = model.Some(true)
	case "normal":
		f.Bold = model.Some(false)
	default:
		if n, err := strconv.Atoi(w); err == nil {
			f.Bold = model.Some(n >= 600)
		}
	}
	switch attr(se, NSFO, "font-style") {
	case "italic", "oblique":
		f.Italic = model.Some(true)
	case "normal":
		f.Italic = model.Some(false)
	}
	if v := attr(se, NSStyle, "text-line-through-style"); v != "" {
		f.Strike = model.Some(v != "none")
	}
	// The capitals and the small capitals are one property for LibreOffice, by which a text
	// has one or the other.
	caps, small := attr(se, NSFO, "text-transform"), attr(se, NSFO, "font-variant")
	if caps != "" || small == "small-caps" {
		f.Caps = model.Some(caps == "uppercase")
	}
	if small != "" || caps == "uppercase" {
		f.SmallCaps = model.Some(small == "small-caps")
	}
	if v := attr(se, NSStyle, "text-underline-style"); v != "" {
		u, ok := underlineStyles[v]
		if !ok {
			u = model.UnderlineSingle
		}
		if u == model.UnderlineSingle {
			switch {
			case attr(se, NSStyle, "text-underline-type") == "double":
				u = model.UnderlineDouble
			case attr(se, NSStyle, "text-underline-width") == "bold":
				u = model.UnderlineThick
			}
		}
		f.Underline = model.Some(u)
	}
	if c, ok := ParseColor(attr(se, NSFO, "color")); ok {
		f.Color = model.Some(c)
	}
	if c, ok := ParseColor(attr(se, NSFO, "background-color")); ok {
		f.Highlight = model.Some(c)
	}
	if p := strings.Fields(attr(se, NSStyle, "text-position")); len(p) > 0 {
		switch first := p[0]; {
		case first == "super" || strings.HasSuffix(first, "%") && !strings.HasPrefix(first, "-") && first != "0%":
			f.VertAlign = model.Some(model.Superscript)
		case first == "sub" || strings.HasPrefix(first, "-"):
			f.VertAlign = model.Some(model.Subscript)
		default:
			f.VertAlign = model.Some(model.Baseline)
		}
	}
	if ls := attr(se, NSFO, "letter-spacing"); ls == "normal" {
		f.LetterSpacing = model.Some[int64](0)
	} else if v, ok := ParseLength(ls); ok {
		f.LetterSpacing = model.Some(v)
	}
	if lang := attr(se, NSFO, "language"); lang != "" && lang != "none" && lang != "zxx" {
		tag := lang
		if s := attr(se, NSFO, "script"); s != "" {
			tag += "-" + s
		}
		if c := attr(se, NSFO, "country"); c != "" && c != "none" {
			tag += "-" + c
		}
		f.Language = tag
	}
	return x.Children(func(se xml.StartElement) error {
		return ReadLink(x, se, func(name string) *model.Color {
			switch {
			case name == "char" && f.Color.Set:
				return &f.Color.Value
			case name == "background" && f.Highlight.Set:
				return &f.Highlight.Value
			}
			return nil
		})
	})
}

// unquote returns a CSS font family without its quotes.
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// ReadFontFaces reads the font faces of an office:font-face-decls into
// fonts: the family of each by its name.
func ReadFontFaces(x *xmlx.Reader, fonts map[string]string) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name.Local == "font-face" {
			name := attr(se, NSStyle, "name")
			if fam := unquote(attr(se, NSSVG, "font-family")); name != "" && fam != "" {
				fonts[name] = fam
			} else if name != "" {
				fonts[name] = name
			}
		}
		return nil
	})
}

// Unhref returns the target of a link of ODF, undoing Href: a relative one
// loses the ../ that takes it out of the package.
func Unhref(href string) string {
	if strings.HasPrefix(href, "../") {
		return href[3:]
	}
	return href
}

// Text collects the text of a paragraph from its character data and its
// spaces, tabs and line breaks, as ODF keeps white space: a run of white
// space in the data stands for one space, none at the start of the
// paragraph or after another, as WriteText writes it.
type Text struct {
	b          strings.Builder
	afterSpace bool
}

// NewText returns the text of a paragraph, empty.
func NewText() *Text { return &Text{afterSpace: true} }

// Data adds character data.
func (t *Text) Data(s string) {
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r':
			if !t.afterSpace {
				t.b.WriteByte(' ')
				t.afterSpace = true
			}
		default:
			t.b.WriteRune(r)
			t.afterSpace = false
		}
	}
}

// Spaces adds n spaces, which text:s writes.
func (t *Text) Spaces(n int) {
	for range n {
		t.b.WriteByte(' ')
	}
	t.afterSpace = true
}

// Field marks a field read, after which a space is kept, as WriteRuns
// writes one after a field.
func (t *Text) Field() { t.afterSpace = false }

// Special adds a tab or a line break.
func (t *Text) Special(c byte) {
	t.b.WriteByte(c)
	t.afterSpace = true
}

// Take returns the text added since the last call.
func (t *Text) Take() string {
	s := t.b.String()
	t.b.Reset()
	return s
}

// ParseBorder returns the border of a fo:border, as "0.5pt solid #000000",
// and whether it is one: a solid line thin up to 0.75 point, medium up to
// 1.75, thick beyond, as the writers write them.
func ParseBorder(s string) (model.Border, bool) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return model.Border{}, false
	}
	var b model.Border
	width, style := int64(0), ""
	for _, f := range fields {
		switch {
		case strings.HasPrefix(f, "#"):
			if c, ok := ParseColor(f); ok {
				b.Color = c
			}
		default:
			if v, ok := ParseLength(f); ok {
				width = v
			} else {
				style = f
			}
		}
	}
	switch style {
	case "none", "hidden":
		return model.Border{}, true
	case "double":
		b.Style = model.BorderDouble
	case "dashed", "long-dash", "dash-dot", "dash-dot-dot", "dot-dash":
		b.Style = model.BorderDashed
	case "dotted", "fine-dashed":
		b.Style = model.BorderDotted
	default:
		switch {
		case width <= model.Pixel:
			b.Style = model.BorderThin
		case width <= 7*model.Point/4:
			b.Style = model.BorderMedium
		default:
			b.Style = model.BorderThick
		}
	}
	return b, true
}
