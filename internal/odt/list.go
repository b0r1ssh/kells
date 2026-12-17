package odt

import (
	"bytes"
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const nsLoext = "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"

// bulletHeight is the height of picture bullets, 0.279 cm in EMU: the one
// LibreOffice gives those of Word, which Word sizes from the text.
const bulletHeight = 100440

// lists names the list styles of the lists of a document, L1, L2..., and
// the pictures of their bullets, Pictures/image1.png...
type lists struct {
	order    []*model.List
	names    map[*model.List]string
	pictures []*model.Picture
}

func listsOf(d *model.Document) *lists {
	ls := &lists{names: map[*model.List]string{}}
	add := func(l *model.List) {
		if ls.names[l] != "" {
			return
		}
		ls.order = append(ls.order, l)
		ls.names[l] = "L" + strconv.Itoa(len(ls.order))
		for _, lv := range l.Levels {
			if lv.Picture != nil && ls.picture(lv.Picture) == "" {
				ls.pictures = append(ls.pictures, lv.Picture)
			}
		}
	}
	for _, l := range d.Lists {
		add(l)
	}
	d.Paragraphs(func(p *model.Paragraph) {
		if p.List != nil {
			add(p.List)
		}
	})
	return ls
}

// picture returns the path of pic in the package, "" when it has none.
func (ls *lists) picture(pic *model.Picture) string {
	for i, p := range ls.pictures {
		if p == pic || bytes.Equal(p.Data, pic.Data) {
			return "Pictures/image" + strconv.Itoa(i+1) + "." + p.Type.Extension()
		}
	}
	return ""
}

// parts returns the pictures of the bullets.
func (ls *lists) parts() []odf.Part {
	parts := make([]odf.Part, len(ls.pictures))
	for i, p := range ls.pictures {
		data := p.Data
		parts[i] = odf.Part{Name: ls.picture(p), MediaType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

var numFormats = [...]string{
	model.NumDecimal: "1", model.NumLowerLetter: "a", model.NumUpperLetter: "A",
	model.NumLowerRoman: "i", model.NumUpperRoman: "I",
}

// write writes the list styles.
func (ls *lists) write(x *xmlx.Writer) {
	for _, l := range ls.order {
		x.Start("text:list-style")
		x.Attr("style:name", ls.names[l])
		for i, lv := range l.Levels {
			ls.writeLevel(x, i+1, lv)
		}
		x.End()
	}
}

func (ls *lists) writeLevel(x *xmlx.Writer, level int, lv model.ListLevel) {
	switch {
	case lv.Picture != nil:
		x.Start("text:list-level-style-image")
		x.Attr("text:level", strconv.Itoa(level))
		x.Attr("xlink:href", ls.picture(lv.Picture))
		x.Attr("xlink:type", "simple")
		x.Attr("xlink:show", "embed")
		x.Attr("xlink:actuate", "onLoad")
	case lv.Style == model.NumBullet:
		x.Start("text:list-level-style-bullet")
		x.Attr("text:level", strconv.Itoa(level))
		x.Attr("text:bullet-char", lv.Text)
	default:
		x.Start("text:list-level-style-number")
		x.Attr("text:level", strconv.Itoa(level))
		prefix, suffix, first, format := template(lv.Text)
		if prefix != "" {
			x.Attr("style:num-prefix", prefix)
		}
		if suffix != "" {
			x.Attr("style:num-suffix", suffix)
		}
		x.Attr("style:num-format", numFormats[lv.Style])
		if first < level {
			x.Attr("text:display-levels", strconv.Itoa(level-first+1))
		}
		if lv.Start > 1 {
			x.Attr("text:start-value", strconv.Itoa(lv.Start))
		}
		x.Attr("loext:num-list-format", format)
	}
	x.Start("style:list-level-properties")
	x.Attr("text:list-level-position-and-space-mode", "label-alignment")
	if pic := lv.Picture; pic != nil {
		x.Attr("fo:width", odf.Length(bulletHeight*int64(pic.PixelWidth)/int64(max(pic.PixelHeight, 1))))
		x.Attr("fo:height", odf.Length(bulletHeight))
		x.Attr("style:vertical-pos", "middle")
		x.Attr("style:vertical-rel", "line")
	}
	x.Start("style:list-level-label-alignment")
	x.Attr("text:label-followed-by", "listtab")
	x.Attr("text:list-tab-stop-position", odf.Length(lv.Indent))
	x.Attr("fo:text-indent", odf.Length(-lv.Hanging))
	x.Attr("fo:margin-left", odf.Length(lv.Indent))
	x.End()
	x.End()
	x.End()
}

// template returns what a number template of Word, such as "(%1.%2)",
// writes in ODF: the text before the numbers, the text after them, the
// first level whose number it shows, and the template as LibreOffice
// writes it, "(%1%.%2%)".
func template(t string) (prefix, suffix string, first int, format string) {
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

// listWriter writes the paragraphs that are list items in text:list
// elements, one inside another down their levels: a text:list per level,
// each item a text:list-item. The pieces of a list apart from each other
// continue its numbering.
type listWriter struct {
	x     *xmlx.Writer
	ls    *lists
	list  *model.List // the list open, nil for none
	depth int         // the text:list open
	item  [model.ListLevels + 1]bool
	ids   map[*model.List]string // the xml:id of the last piece of each list
	n     *int                   // the pieces of lists written, shared by the writers of a document
}

// inside returns a writer of the lists of a table cell, which continue
// those of w.
func (w *listWriter) inside() *listWriter {
	return &listWriter{x: w.x, ls: w.ls, ids: w.ids, n: w.n}
}

// open opens the elements of the item p, after closing those of the item
// before that it is not inside.
func (w *listWriter) open(p *model.Paragraph) {
	if p.List != w.list {
		w.close()
		w.list = p.List
	}
	level := p.ListLevel + 1
	for w.depth > level {
		w.pop()
	}
	if w.depth == level && w.item[level] {
		w.x.End()
		w.item[level] = false
	}
	for w.depth < level {
		if w.depth > 0 && !w.item[w.depth] {
			w.x.Start("text:list-item")
			w.item[w.depth] = true
		}
		w.x.Start("text:list")
		if w.depth == 0 {
			*w.n++
			id := "list" + strconv.Itoa(*w.n)
			w.x.Attr("xml:id", id)
			w.x.Attr("text:style-name", w.ls.names[p.List])
			if prev := w.ids[p.List]; prev != "" {
				w.x.Attr("text:continue-list", prev)
			}
			w.ids[p.List] = id
		}
		w.depth++
	}
	w.x.Start("text:list-item")
	if p.Restart > 0 {
		w.x.Attr("text:start-value", strconv.Itoa(p.Restart))
	}
	w.item[level] = true
}

// pop closes the innermost text:list, and its item open.
func (w *listWriter) pop() {
	if w.item[w.depth] {
		w.x.End()
		w.item[w.depth] = false
	}
	w.x.End()
	w.depth--
}

// close closes the list open.
func (w *listWriter) close() {
	for w.depth > 0 {
		w.pop()
	}
	w.list = nil
}
