package odf

import (
	"cmp"

	"github.com/b0r1ssh/kells/internal/model"
)

// TextLook is what the styles of a shape give its text.
type TextLook struct {
	Paragraph model.ParagraphFormat
	Run       model.RunFormat
	// Auto is whether its color is automatic, black or white, whichever shows; that of
	// Run is not set then.
	Auto bool
	// List has the labels of the items of the lists that name no style, nil for none.
	List *model.List
}

// inherit gives t what base sets where t sets nothing.
func (t *TextLook) inherit(base TextLook) {
	if !t.Auto && !t.Run.Color.Set {
		t.Auto, t.Run.Color = base.Auto, base.Run.Color
	}
	color := t.Run.Color
	t.Paragraph, t.Run = base.Paragraph.Overlay(t.Paragraph), base.Run.Overlay(t.Run)
	t.Run.Color = color
	t.List = cmp.Or(t.List, base.List)
}

// Level returns the whole format that t gives the paragraphs of a level, from 0, but for
// the size and the fonts that it does not set, on a page of theme th: automatic is the
// color of an automatic one, and labeled whether they are items of its list, which has
// their label and their indents.
func (t TextLook) Level(level int, th *model.Theme, automatic model.Color, labeled bool) model.TextLevel {
	l := model.TextLevel{Paragraph: t.Paragraph, Run: t.Run}.Whole()
	if !l.Run.Color.Set {
		l.Run.Color = model.Some(automatic)
		if text := th.At(model.Text1); text.RGB() == automatic {
			l.Run.Color.Value = text
		}
	}
	lv := model.ListLevel{Style: model.NoLabel}
	if labeled && t.List != nil {
		lv = t.List.Levels[level]
	}
	left, first := indents(lv, l.Paragraph)
	l.Paragraph.IndentLeft, l.Paragraph.FirstLine = model.Some(left), model.Some(first)
	l.Label = model.Some(labelOf(lv, l.Run, th, automatic))
	return l
}

// Beyond returns what l, a whole format, sets that text over which under is does not have.
func Beyond(l, under model.TextLevel) model.TextLevel {
	own := l.Beyond(under)
	settleIndents(&own.Paragraph, l.Paragraph.IndentLeft.Value, l.Paragraph.FirstLine.Value, under.Paragraph)
	return own
}

// indents returns where the text of a paragraph of format f starts, and how much further
// its first line does, that of an item of level lv: with its label, which has one hang.
func indents(lv model.ListLevel, f model.ParagraphFormat) (left, first int64) {
	left, first = f.IndentLeft.Value+lv.Indent, f.FirstLine.Value
	if lv.Style != model.NoLabel {
		first -= lv.Hanging
	}
	return left, first
}

// settleIndents gives f the indents left and first, those of under left out: within two
// hundredths of a millimetre, as LibreOffice rounds the two lengths that each adds up.
func settleIndents(f *model.ParagraphFormat, left, first int64, under model.ParagraphFormat) {
	settle := func(v int64, under model.Opt[int64]) model.Opt[int64] {
		if d := v - under.Value; under.Set && d >= -720 && d <= 720 {
			return model.Opt[int64]{}
		}
		return model.Some(v)
	}
	f.IndentLeft, f.FirstLine = settle(left, under.IndentLeft), settle(first, under.FirstLine)
}

// labelOf returns the label of lv, a level of a list as read, beside a text of format f, on
// a page of theme t: its color and its size not set when they are those of the text,
// automatic the color that LibreOffice gives a label which sets none.
func labelOf(lv model.ListLevel, f model.RunFormat, t *model.Theme, automatic model.Color) model.ListLevel {
	if lv.Style == model.NoLabel || lv.Style == model.NumBullet && lv.Text == "" && lv.Picture == nil {
		return model.ListLevel{Style: model.NoLabel}
	}
	lv.Indent, lv.Hanging = 0, 0
	if lv.Style == model.NumBullet {
		lv.Start = 0
	}
	if lv.Font == f.Font {
		lv.Font = ""
	}
	if lv.Picture != nil {
		size := int64(textSize)
		if f.Size.Set {
			size = f.Size.Value
		}
		if lv.Size > 0 {
			lv.Size = labelSize(lv.Size, size)
		}
		lv.Color = model.Opt[model.Color]{}
		return lv
	}
	if !lv.Color.Set {
		lv.Color = model.Some(automatic)
	}
	SettleLink(t, &lv.Color.Value)
	if lv.Color.Value.RGB() == f.Color.Value.RGB() {
		lv.Color = model.Opt[model.Color]{}
	}
	return lv
}

// Levels gives, for the paragraphs of a level, from 0, what the styles of their shape
// set, and what the model has for them where they set nothing.
type Levels func(level int) (style TextLook, under model.TextLevel)

// settledLevel is a level of the paragraphs that SettleText settles.
type settledLevel struct {
	known  bool
	list   *model.List           // of the items of lists of no style, nil for that of base
	indent model.ParagraphFormat // the indents that the styles set
	base   model.TextLevel       // what the model shows of a paragraph that sets nothing
	gap    model.TextLevel       // what the styles set beyond it
}

// settledLevelOf returns the level that levels gives, nil for text whose shape gives it
// nothing that the model has not, that of cells and of notes: see SettleText.
func settledLevelOf(level int, t *model.Theme, automatic model.Color, levels Levels) settledLevel {
	l := settledLevel{known: true}
	plain, _ := PlainText(level)
	l.base = plain.Whole()
	var style TextLook
	if levels != nil {
		var under model.TextLevel
		style, under = levels(level)
		l.base = l.base.Overlay(under)
		l.list = style.List
		l.indent = model.ParagraphFormat{IndentLeft: style.Paragraph.IndentLeft, FirstLine: style.Paragraph.FirstLine}
	}
	f := &l.base.Run
	f.Font = t.Font(f.Font)
	f.EastAsianFont, f.ComplexFont = cmp.Or(t.Font(f.EastAsianFont), f.Font), cmp.Or(t.Font(f.ComplexFont), f.Font)
	if !f.Color.Set {
		f.Color = model.Some(t.At(model.Text1))
	}
	if levels != nil {
		whole := model.TextLevel{Paragraph: style.Paragraph, Run: style.Run}.Whole()
		if !whole.Run.Color.Set {
			whole.Run.Color = model.Some(automatic)
		}
		if whole.Run.Color.Value == f.Color.Value.RGB() {
			whole.Run.Color = f.Color // the one that the model links to the theme
		}
		l.gap = whole.Minus(l.base)
		l.gap.Paragraph.IndentLeft, l.gap.Paragraph.FirstLine = model.Opt[int64]{}, model.Opt[int64]{}
	}
	return l
}

// SettleText gives ps, paragraphs read of a page of theme t, what the styles of their
// shape give them that the model does not, as levels says, nil for those of cells and of
// notes, and the labels and the indents that their lists do: automatic is the color of
// text of an automatic one.
func SettleText(ps []*model.Paragraph, t *model.Theme, automatic model.Color, levels Levels) {
	var known [model.ListLevels]settledLevel
	var list *model.List
	var started [model.ListLevels]int // the number that the items of each level start again from, 0 for none
	for _, p := range ps {
		l := &known[p.ListLevel]
		if !l.known {
			*l = settledLevelOf(p.ListLevel, t, automatic, levels)
		}
		if p.List != list {
			list, started = p.List, [model.ListLevels]int{}
		}
		if p.Restart > 0 {
			started[p.ListLevel] = p.Restart
		}
		header := p.Label != nil
		p.List, p.Label, p.Restart = nil, nil, 0
		own := l.indent.Overlay(p.Format)
		p.Format = l.gap.Paragraph.Overlay(p.Format)
		for _, r := range p.Runs {
			r.Format = l.gap.Run.Overlay(r.Format)
		}
		of := list
		if of == unstyled {
			if of = l.list; of == nil {
				continue // of the label and the indents of the model
			}
		}
		lv := model.ListLevel{Style: model.NoLabel}
		if of != nil {
			if lv = of.Levels[p.ListLevel]; header {
				lv.Style = model.NoLabel
			}
		}
		left, first := indents(lv, own)
		settleIndents(&p.Format, left, first, l.base.Paragraph)
		run := l.base.Run
		if len(p.Runs) > 0 {
			run = run.Overlay(p.Runs[0].Format)
		}
		label := labelOf(lv, run, t, automatic)
		if n := started[p.ListLevel]; n > 0 && label.Style != model.NoLabel && label.Style != model.NumBullet {
			label.Start = n
		}
		if under := l.base.Label; label != under.Value && (under.Set || label.Style != model.NoLabel) {
			p.Label = &label
		}
	}
}

// SettleShapeText gives the paragraphs of sh, a shape that is no placeholder, on a page of
// theme t and of the given background, what its styles do where they set nothing, as words
// says by level, but for what every such text shows: the format text, a text box the color
// of the text of the theme, another shape white, centered.
func SettleShapeText(sh *model.Shape, t *model.Theme, background model.Filling, text model.RunFormat, words func(level int) TextLook) {
	under := model.TextLevel{Run: text}
	under.Run.Color = model.Some(t.At(model.Text1))
	if sh.Kind == model.DrawnShape {
		under.Paragraph.Align, under.Run.Color = model.Some(model.AlignCenter), model.Some[model.Color](0xFFFFFF)
	}
	SettleText(sh.Paragraphs, t, model.AutoColor(sh.Filling, background), func(level int) (TextLook, model.TextLevel) { return words(level), under })
}
