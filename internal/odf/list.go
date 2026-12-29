package odf

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// bulletHeight is the height of picture bullets in text documents, 0.279 cm in
// EMU: the one LibreOffice gives those of Word, which Word sizes from the text.
const bulletHeight = 100440

// numFormats are the style:num-format of the numbers of each style, "" for no
// label.
var numFormats = [...]string{
	model.NumBullet: "", model.NumDecimal: "1", model.NumLowerLetter: "a", model.NumUpperLetter: "A",
	model.NumLowerRoman: "i", model.NumUpperRoman: "I", model.NoLabel: "",
}

// WriteListStyle writes the list style called name of l, the pictures of its
// bullets those of pics: for the lists of a text document when inText, or else
// for those of shapes, whose picture bullets have their height, in EMU, as Size.
func WriteListStyle(x *xmlx.Writer, name string, l *model.List, pics *Pictures, inText bool) {
	x.Start("text:list-style")
	x.Attr("style:name", name)
	for i, lv := range l.Levels {
		writeListLevel(x, i+1, lv, pics, inText)
	}
	x.End()
}

func writeListLevel(x *xmlx.Writer, level int, lv model.ListLevel, pics *Pictures, inText bool) {
	switch {
	case lv.Picture != nil:
		x.Start("text:list-level-style-image")
		x.AttrInt("text:level", int64(level))
		x.Attr("xlink:href", pics.Name(lv.Picture))
		x.Attr("xlink:type", "simple")
		x.Attr("xlink:show", "embed")
		x.Attr("xlink:actuate", "onLoad")
	case lv.Style == model.NumBullet:
		x.Start("text:list-level-style-bullet")
		x.AttrInt("text:level", int64(level))
		x.Attr("text:bullet-char", lv.Text)
	case lv.Style == model.NoLabel:
		x.Start("text:list-level-style-number")
		x.AttrInt("text:level", int64(level))
		x.Attr("style:num-format", "")
	default:
		x.Start("text:list-level-style-number")
		x.AttrInt("text:level", int64(level))
		prefix, suffix, first, format := numberTemplate(lv.Text)
		if prefix != "" {
			x.Attr("style:num-prefix", prefix)
		}
		if suffix != "" {
			x.Attr("style:num-suffix", suffix)
		}
		x.Attr("style:num-format", numFormats[lv.Style])
		if first < level {
			x.AttrInt("text:display-levels", int64(level-first+1))
		}
		if lv.Start > 1 {
			x.AttrInt("text:start-value", int64(lv.Start))
		}
		x.Attr("loext:num-list-format", format)
	}
	x.Start("style:list-level-properties")
	if inText {
		x.Attr("text:list-level-position-and-space-mode", "label-alignment")
	} else {
		x.Attr("text:space-before", Length(lv.Indent-lv.Hanging))
		x.Attr("text:min-label-width", Length(lv.Hanging))
	}
	if pic := lv.Picture; pic != nil {
		height := int64(bulletHeight)
		if !inText {
			height = int64(lv.Size)
		}
		x.Attr("fo:width", Length(height*int64(pic.PixelWidth)/int64(max(pic.PixelHeight, 1))))
		x.Attr("fo:height", Length(height))
		x.Attr("style:vertical-pos", "middle")
		x.Attr("style:vertical-rel", "line")
	}
	if inText {
		x.Start("style:list-level-label-alignment")
		x.Attr("text:label-followed-by", "listtab")
		x.Attr("text:list-tab-stop-position", Length(lv.Indent))
		x.Attr("fo:text-indent", Length(-lv.Hanging))
		x.Attr("fo:margin-left", Length(lv.Indent))
		x.End()
	}
	x.End()
	if lv.Picture == nil && (!inText || lv.Font != "" || lv.Color.Set || lv.Size > 0) {
		writeLabelLook(x, lv, inText)
	}
	x.End()
}

// writeLabelLook writes the font, the color and the size of the label of lv: in a
// shape told to be those of the text where it has none, for it not to take those of
// LibreOffice.
func writeLabelLook(x *xmlx.Writer, lv model.ListLevel, inText bool) {
	x.Start("style:text-properties")
	if lv.Font != "" {
		x.Attr("fo:font-family", FontFamily(lv.Font))
		if r, _ := utf8.DecodeRuneInString(lv.Text); unicode.Is(unicode.Co, r) {
			x.Attr("style:font-charset", "x-symbol") // a character of private use, which LibreOffice draws in no other font
		}
	}
	if lv.Color.Set {
		x.Attr("fo:color", Color(lv.Color.Value))
	} else if !inText {
		x.Attr("style:use-window-font-color", "true")
	}
	if lv.Size > 0 {
		x.Attr("fo:font-size", strconv.Itoa(lv.Size)+"%")
	} else if !inText {
		x.Attr("fo:font-size", "100%")
	}
	if lv.Color.Set {
		WriteLink(x, "char", lv.Color.Value)
	}
	x.End()
}

// numberTemplate returns what a number template of Word, such as "(%1.%2)",
// writes in ODF: the text before the numbers, the text after them, the first level
// whose number it shows, and the template as LibreOffice writes it, "(%1%.%2%)".
func numberTemplate(t string) (prefix, suffix string, first int, format string) {
	start, end := strings.IndexByte(t, '%'), strings.LastIndexByte(t, '%')
	if start < 0 || end+1 >= len(t) {
		return t, "", 1, t
	}
	first = int(t[start+1] - '0')
	var b strings.Builder
	for i := 0; i < len(t); i++ {
		b.WriteByte(t[i])
		if t[i] == '%' && i+1 < len(t) {
			b.WriteByte(t[i+1])
			b.WriteByte('%')
			i++
		}
	}
	return t[:start], t[end+2:], first, b.String()
}

// numberStyles are the styles of numbers of the values of style:num-format.
var numberStyles = map[string]model.NumberStyle{
	"1": model.NumDecimal, "a": model.NumLowerLetter, "A": model.NumUpperLetter, "i": model.NumLowerRoman, "I": model.NumUpperRoman,
	"": model.NoLabel,
}

// ReadListStyle reads a text:list-style: its labels, a number of a style kells has
// not as decimal, and their indents; the height of a picture bullet, in EMU, as its
// Size. fonts gives the family of each font face by its name, picture the picture
// at an xlink:href.
func ReadListStyle(x *xmlx.Reader, fonts map[string]string, picture func(href string) *model.Picture) (*model.List, error) {
	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i].Style = model.NoLabel
	}
	err := x.Children(func(se xml.StartElement) error {
		level, _ := strconv.Atoi(attr(se, NSText, "level")) // 0 when it is none
		if level < 1 || level > model.ListLevels {
			return nil
		}
		lv := &l.Levels[level-1]
		lv.Start = 1
		switch se.Name.Local {
		case "list-level-style-bullet":
			lv.Style, lv.Text = model.NumBullet, attr(se, NSText, "bullet-char")
		case "list-level-style-image":
			lv.Style, lv.Text = model.NumBullet, "•" // the bullet of kells, which ODF does not keep
			lv.Picture = picture(attr(se, NSXLink, "href"))
		case "list-level-style-number":
			style, ok := numberStyles[attr(se, NSStyle, "num-format")]
			if !ok {
				style = model.NumDecimal
			}
			lv.Style = style
			if v, err := strconv.Atoi(attr(se, NSText, "start-value")); err == nil {
				lv.Start = min(max(v, 0), math.MaxInt16)
			}
			lv.Text = numberText(se, level)
			if style == model.NoLabel {
				lv.Unnumbered()
			}
		default:
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case xml.Name{Space: NSStyle, Local: "text-properties"}:
				var f model.RunFormat
				size, percent := strings.CutSuffix(attr(se, NSFO, "font-size"), "%")
				if v, err := strconv.ParseFloat(size, 64); err == nil && percent && lv.Picture == nil && v >= 1 && v <= 400 && math.Round(v) != 100 {
					lv.Size = int(math.Round(v))
				}
				err := ReadTextProperties(x, se, fonts, &f)
				lv.Font, lv.Color = f.Font, f.Color
				return err
			case xml.Name{Space: NSStyle, Local: "list-level-properties"}:
				before, _ := ParseLength(attr(se, NSText, "space-before"))
				width, _ := ParseLength(attr(se, NSText, "min-label-width"))
				lv.Indent, lv.Hanging = before+width, width
				if v, ok := ParseLength(attr(se, NSFO, "height")); ok && lv.Picture != nil {
					lv.Size = int(max(v, 0))
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name == (xml.Name{Space: NSStyle, Local: "list-level-label-alignment"}) {
						margin, _ := ParseLength(attr(se, NSFO, "margin-left"))
						indent, _ := ParseLength(attr(se, NSFO, "text-indent"))
						lv.Indent, lv.Hanging = margin, -indent
					}
					return nil
				})
			}
			return nil
		})
	})
	return l, err
}

// numberText returns the template of the number of a level of a list, as
// "%1.%2.": that LibreOffice writes, or one made of its prefix, the numbers of the
// levels it displays and its suffix.
func numberText(se xml.StartElement, level int) string {
	if f := attr(se, NSLoext, "num-list-format"); f != "" {
		var b strings.Builder
		for i := 0; i < len(f); i++ {
			b.WriteByte(f[i])
			if f[i] == '%' && i+2 < len(f) && f[i+1] >= '1' && f[i+1] <= '9' && f[i+2] == '%' {
				b.WriteByte(f[i+1])
				i += 2
			}
		}
		return b.String()
	}
	shown := 1
	if v, err := strconv.Atoi(attr(se, NSText, "display-levels")); err == nil && v > 1 {
		shown = min(v, level)
	}
	var b strings.Builder
	b.WriteString(attr(se, NSStyle, "num-prefix"))
	for l := level - shown + 1; l <= level; l++ {
		if l > level-shown+1 {
			b.WriteByte('.')
		}
		b.WriteString("%" + strconv.Itoa(l))
	}
	b.WriteString(attr(se, NSStyle, "num-suffix"))
	return b.String()
}

// ListWriter writes the paragraphs that are list items in text:list elements, one
// inside another down their levels: a text:list per level, each item a
// text:list-item.
type ListWriter struct {
	X    *xmlx.Writer
	Name func(l *model.List) string // of its list style
	// Pieces, when not nil, makes the pieces of a list apart from each other
	// continue its numbering.
	Pieces *ListPieces
	list   *model.List // the list open, nil for none
	depth  int         // the text:list open
	item   [model.ListLevels + 1]bool
}

// ListPieces are the pieces of the lists of a document, written apart: Last gives
// the xml:id of the last one of each list, and Count is how many were written.
type ListPieces struct {
	Last  map[*model.List]string
	Count *int
}

// Inside returns a writer of the lists inside an item of w, those of a table cell or
// of a shape, which continue those of w.
func (w *ListWriter) Inside() *ListWriter { return &ListWriter{X: w.X, Name: w.Name, Pieces: w.Pieces} }

// Item opens the elements of the item p of a list, after closing those of the item
// before that it is not inside; it closes the list open for a p of none.
func (w *ListWriter) Item(p *model.Paragraph) {
	if p.List != w.list {
		w.Close()
		w.list = p.List
	}
	if p.List == nil {
		return
	}
	level := p.ListLevel + 1
	for w.depth > level {
		w.pop()
	}
	if w.depth == level && w.item[level] {
		w.X.End()
		w.item[level] = false
	}
	for w.depth < level {
		if w.depth > 0 && !w.item[w.depth] {
			w.X.Start("text:list-item")
			w.item[w.depth] = true
		}
		w.X.Start("text:list")
		if w.depth == 0 {
			w.start(p.List)
		}
		w.depth++
	}
	w.X.Start("text:list-item")
	if p.Restart > 0 {
		w.X.AttrInt("text:start-value", int64(p.Restart))
	}
	w.item[level] = true
}

// start writes the attributes of the outermost text:list of l.
func (w *ListWriter) start(l *model.List) {
	if w.Pieces == nil {
		w.X.Attr("text:style-name", w.Name(l))
		return
	}
	*w.Pieces.Count++
	id := "list" + strconv.Itoa(*w.Pieces.Count)
	w.X.Attr("xml:id", id)
	w.X.Attr("text:style-name", w.Name(l))
	if last := w.Pieces.Last[l]; last != "" {
		w.X.Attr("text:continue-list", last)
	}
	w.Pieces.Last[l] = id
}

// pop closes the innermost text:list, and its item open.
func (w *ListWriter) pop() {
	if w.item[w.depth] {
		w.X.End()
		w.item[w.depth] = false
	}
	w.X.End()
	w.depth--
}

// Close closes the list open.
func (w *ListWriter) Close() {
	for w.depth > 0 {
		w.pop()
	}
	w.list = nil
}
