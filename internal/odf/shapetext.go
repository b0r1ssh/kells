package odf

import (
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// ShapeTexts are the texts of the shapes of a presentation or of a workbook as ODF
// has them: it names the automatic styles of their paragraphs and of their runs, and
// those of the lists that give them their bullets and their numbers, which are those
// of the paragraphs in the model.
type ShapeTexts struct {
	*Styles
	pictures *Pictures    // of bullets
	page     *model.Theme // that of the page of the shapes, nil when it is that of the file
	// written are the paragraphs as they are written, by those they are.
	written map[*model.Paragraph]*model.Paragraph
	// lists are the lists, each once, in their order, and named by their place.
	lists []*model.List
	index map[model.List]int
}

// NewShapeTexts returns the texts of shapes, of the automatic styles styles and with
// the pictures of their bullets among pictures.
func NewShapeTexts(styles *Styles, pictures *Pictures) *ShapeTexts {
	return &ShapeTexts{Styles: styles, pictures: pictures, written: map[*model.Paragraph]*model.Paragraph{}, index: map[model.List]int{}}
}

// On makes the shapes whose text is then added those of a page of theme th.
func (t *ShapeTexts) On(th *model.Theme) {
	if t.page = nil; *th.OrDefault() != *t.theme.OrDefault() {
		t.page = th
	}
}

// Inherited gives the formats that the paragraphs of a level, from 0, take where they
// set none, and of those the ones that the named style of their shape gives them.
type Inherited func(level int) (all, styled model.TextLevel)

// PlainText are those of the text of a shape or of a cell: half an inch for each
// level, as Office indents it.
func PlainText(level int) (all, styled model.TextLevel) {
	if level > 0 {
		all.Paragraph.IndentLeft = model.Some(int64(level) * model.Inch / 2)
	}
	return all, styled
}

// AddShape names the styles of the text of sh, which takes what from gives.
func (t *ShapeTexts) AddShape(sh *model.Shape, from Inherited) {
	t.add(sh.Paragraphs, from, func(p *model.Paragraph) *model.Paragraph { return model.ShapeParagraph(sh, p) })
}

// AddText names those of ps, the paragraphs of a cell or of notes.
func (t *ShapeTexts) AddText(ps []*model.Paragraph, from Inherited) {
	t.add(ps, from, func(p *model.Paragraph) *model.Paragraph { return p })
}

// add names the styles of ps, each as shown returns it. ODF gives bullets and numbers
// to the items of lists alone: those of a paragraph are the ones that the levels of its
// list give, their indents with them.
func (t *ShapeTexts) add(ps []*model.Paragraph, from Inherited, shown func(p *model.Paragraph) *model.Paragraph) {
	if len(ps) == 0 {
		return
	}
	page := t.page
	if page == nil {
		page = t.theme.OrDefault()
	}
	plain := *Labels(page, func(level int) model.TextLevel { all, _ := from(level); return all })
	// The items next to each other are of one list, as long as those of a level have
	// the same label.
	list, set := plain, [model.ListLevels]bool{}
	var items []*model.Paragraph
	end := func() {
		if len(items) > 0 {
			l := t.list(list)
			for _, q := range items {
				q.List = l
			}
		}
		list, set, items = plain, [model.ListLevels]bool{}, nil
	}
	for _, p := range ps {
		q := shown(p).Copy()
		all, styled := from(p.ListLevel)
		level := all
		level.Paragraph = level.Paragraph.Overlay(p.Format)
		if p.Label != nil {
			level.Label = model.Some(*p.Label)
		}
		q.Format = all.Paragraph.Minus(styled.Paragraph).Overlay(q.Format)
		if !level.Run.Color.Set {
			level.Run.Color = model.Some(page.At(model.Text1))
		}
		for i, r := range q.Runs {
			if i == 0 { // its label is of the size and of the color of its first run
				level.Run = level.Run.Overlay(model.RunFormat{Size: r.Format.Size, Color: r.Format.Color})
			}
			r.Format = all.Run.Unlike(styled.Run).Overlay(r.Format)
			if t.page != nil {
				r.Format.Font, r.Format.EastAsianFont = t.page.Font(r.Format.Font), t.page.Font(r.Format.EastAsianFont)
				r.Format.ComplexFont = t.page.Font(r.Format.ComplexFont)
			}
		}
		q.Label, q.List = nil, nil
		if own := listLevel(page, level); own.Style == model.NoLabel && p.ListLevel == 0 {
			end()
			if q.Format.IndentLeft.Set || q.Format.FirstLine.Set {
				q.Format.IndentLeft, q.Format.FirstLine = level.Paragraph.IndentLeft, level.Paragraph.FirstLine
			}
		} else {
			first := model.Some[int64](0) // the list has that of a label
			if own.Style == model.NoLabel {
				first.Value = level.Paragraph.FirstLine.Value
			}
			q.Format.IndentLeft, q.Format.FirstLine = model.Opt[int64]{}, model.Opt[int64]{}
			if first.Value != styled.Paragraph.FirstLine.Value {
				q.Format.FirstLine = first
			}
			if i := p.ListLevel; set[i] && list.Levels[i] != own {
				end()
			}
			list.Levels[p.ListLevel], set[p.ListLevel] = own, true
			items = append(items, q)
		}
		t.written[p] = q
		t.Add(q)
	}
	end()
}

// Labels returns the list that shows the labels of the levels that levels gives, from 0,
// on a page of theme t.
func Labels(t *model.Theme, levels func(level int) model.TextLevel) *model.List {
	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = listLevel(t, levels(i))
	}
	return l
}

// textSize is the size of the text of shapes that sets none.
const textSize = 18 * model.Point

// listLevel returns the level of a list that shows the label of l, at its indents, on a
// page of theme t: in the color of the text where it has none, which LibreOffice does not
// give it; a bullet that is a picture as high as its size says, of that of the text.
func listLevel(t *model.Theme, l model.TextLevel) model.ListLevel {
	lv := model.ListLevel{Style: model.NoLabel}
	if l.Label.Set {
		lv = l.Label.Value
	}
	left, first := l.Paragraph.IndentLeft.Value, l.Paragraph.FirstLine.Value
	lv.Indent, lv.Hanging = left, 0
	if lv.Style != model.NoLabel {
		// The text after the label, which starts where the first line does.
		lv.Indent, lv.Hanging, lv.Font = left+max(first, 0), max(-first, 0), t.Font(lv.Font)
		if !lv.Color.Set {
			lv.Color = l.Run.Color
		}
	}
	if lv.Picture != nil {
		size := int64(textSize)
		if l.Run.Size.Set {
			size = l.Run.Size.Value
		}
		if lv.Size > 0 {
			size = size * int64(lv.Size) / 100
		}
		lv.Size = int(size)
	}
	return lv
}

// list returns the list like l, the same one for those alike.
func (t *ShapeTexts) list(l model.List) *model.List {
	i, ok := t.index[l]
	if !ok {
		i = len(t.lists)
		t.index[l] = i
		t.lists = append(t.lists, &l)
		for _, lv := range l.Levels {
			if lv.Picture != nil {
				t.pictures.Name(lv.Picture)
			}
		}
	}
	return t.lists[i]
}

// listName returns the name of the style of l, a list of t.
func (t *ShapeTexts) listName(l *model.List) string {
	return t.prefix + "L" + strconv.Itoa(t.index[*l]+1)
}

// WriteListStyles writes the styles of the lists, automatic styles.
func (t *ShapeTexts) WriteListStyles(x *xmlx.Writer) {
	for _, l := range t.lists {
		WriteListStyle(x, t.listName(l), l, t.pictures, false)
	}
}

// WriteText writes ps, the paragraphs of a shape, of a cell or of notes, which
// AddShape or AddText named the styles of.
func (t *ShapeTexts) WriteText(x *xmlx.Writer, ps []*model.Paragraph) {
	w := ListWriter{X: x, Name: t.listName}
	for _, p := range ps {
		q := t.written[p]
		w.Item(q)
		x.Start("text:p")
		if name := t.Paragraph(q); name != "" {
			x.Attr("text:style-name", name)
		}
		t.WriteRuns(x, q.Runs)
		x.End()
	}
	w.Close()
}

// WriteField writes p, a paragraph of one run that AddText named the styles of, with the
// element field, one that a slide shows a value in place of, for its text.
func (t *ShapeTexts) WriteField(x *xmlx.Writer, p *model.Paragraph, field string) {
	q := t.written[p]
	x.Start("text:p")
	if name := t.Paragraph(q); name != "" {
		x.Attr("text:style-name", name)
	}
	x.Start("text:span")
	if name := t.run(q.Runs[0]); name != "" {
		x.Attr("text:style-name", name)
	}
	x.Raw("<" + field + "/>")
	x.End()
	x.End()
}

// labelSize returns the size in percent of a picture bullet height EMU high beside a
// text of size, 0 for the same.
func labelSize(height int, size int64) int {
	percent := int(math.Round(float64(height) * 100 / float64(max(size, 1))))
	if percent = min(max(percent, 25), 400); percent == 100 {
		return 0
	}
	return percent
}
