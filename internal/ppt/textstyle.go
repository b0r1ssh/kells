package ppt

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The types of texts (TextTypeEnum), each of its style in a master. The last ones are
// variants of titles and bodies, whose styles set what they change.
const (
	txTitle       = 0
	txBody        = 1
	txOther       = 4 // the text of shapes
	txCenterBody  = 5
	txCenterTitle = 6
	txHalfBody    = 7
	txQuarterBody = 8

	textTypes = 9
)

// maxLevels is how many levels a style has.
const maxLevels = 5

// levelStyle is the format of a level of a text, as its records state it: that of its
// paragraphs, what PowerPoint 2000 and later add to it, and that of its characters.
type levelStyle struct {
	pf  pfRun
	pf9 pf9Run
	cf  cfRun
}

// textStyles are the formats that a master gives its texts, by their type and their level.
type textStyles [textTypes][maxLevels]levelStyle

// readDefaults reads the formats that the environment env gives the text of the document
// where no style does.
func (rd *reader) readDefaults(env record) {
	if c, ok := env.Child(rtTextCFExceptionAtom); ok {
		readCF(c.Data, 0, &rd.defaults.cf)
	}
	if p, ok := env.Child(rtTextPFExceptionAtom); ok {
		readPF(p.Data, 2, &rd.defaults.pf) // after 2 bytes that are reserved
	}
}

// textStyles reads the formats of the texts of the main master rec: what the style of their
// type sets at each level or, where it sets nothing, at the levels before; else what that of
// the type it is a variant of does, or the defaults of the document. That of the text of
// shapes is the one of the document, if it has any.
func (rd *reader) textStyles(rec record) *textStyles {
	ts, tags := &textStyles{}, tagged(rec)
	for typ := range ts {
		of := uint16(typ)
		atom, _ := childInstance(rec, rtTxMasterStyleAtom, of)
		atom9, _ := ofType(tags, rtTxMasterStyle9Atom, of)
		if other, ok := childInstance(rd.env, rtTxMasterStyleAtom, of); ok && typ == txOther {
			atom = other
			atom9, _ = ofType(rd.tags, rtTxMasterStyle9Atom, of)
		}
		for level := range ts[typ] {
			s := &ts[typ][level]
			switch typ {
			case txCenterBody, txHalfBody, txQuarterBody:
				*s = ts[txBody][level]
			case txCenterTitle:
				*s = ts[txTitle][level]
			default:
				*s = rd.defaults
			}
			s.add(atom, atom9, level)
		}
	}
	return ts
}

// add gives s, the format of level, from 0, what the style atom, a TxMasterStyleAtom, and
// atom9, what PowerPoint 2000 and later add to it, set at that level or at those before.
func (s *levelStyle) add(atom, atom9 record, level int) {
	off := 2
	for i := range min(int(binx.U16(atom.Data, 0)), maxLevels) {
		of, next := i, *s
		if atom.Instance >= txCenterBody {
			of = int(binx.U16(atom.Data, off))
			off += 2
		}
		var ok bool
		if off, ok = readPF(atom.Data, off, &next.pf); ok {
			off, ok = readCF(atom.Data, off, &next.cf)
		}
		if !ok {
			break
		}
		if of <= level {
			*s = next
		}
	}
	off = 2
	for range min(int(binx.U16(atom9.Data, 0)), level+1) {
		next, ok := s.pf9, false
		if off, ok = readPF9(atom9.Data, off, &next); !ok {
			break
		}
		s.pf9 = next
	}
}

// styleType returns the type of the style of the texts of type typ: that of the text of
// shapes for one unknown.
func styleType(typ uint16) uint16 {
	if typ < textTypes && typ != 3 {
		return typ
	}
	return txOther
}

// levels returns the formats that the master gives the texts of type typ, by level: whole,
// in the colors and the fonts of the page, its text color where none is set. Those past the
// levels of the format are as its last one.
func (lk *look) levels(typ uint16) model.TextLevels {
	typ = styleType(typ)
	if ls := lk.known[typ]; ls != nil {
		return ls
	}
	first := model.BodyFont
	if typ == txTitle || typ == txCenterTitle {
		first = model.HeadingFont
	}
	ls := make(model.TextLevels, model.ListLevels)
	for i := range ls {
		s := &lk.styles[typ][min(i, maxLevels-1)]
		l := model.TextLevel{Run: model.RunFormat{Color: model.Some(lk.theme.At(model.Text1))}.Overlay(lk.runFormat(&s.cf))}
		l.Paragraph = paragraphFormat(&s.pf, s.pf.mask, l.Run.Size.Value)
		l.Label = model.Some(lk.label(s, i, l.Run))
		lk.theme.LinkText(&l.Run, first)
		ls[i] = l.Whole()
	}
	lk.known[typ] = ls
	return ls
}

// settle gives ps, the paragraphs of a text of type typ, what the master gives them that
// kells, which gives them under by level, does not, and leaves out the labels that it does.
func (lk *look) settle(ps []*model.Paragraph, typ uint16, under func(level int) model.TextLevel) {
	var known [model.ListLevels]bool
	var gaps [model.ListLevels]model.TextLevel
	var labels [model.ListLevels]model.ListLevel
	for _, p := range ps {
		i := p.ListLevel
		if !known[i] {
			u := under(i).Whole()
			known[i], gaps[i], labels[i] = true, lk.levels(typ).At(i).Beyond(u), u.Label.Value
		}
		if p.Label != nil && *p.Label == labels[i] {
			p.Label = nil
		}
		p.Format = gaps[i].Paragraph.Overlay(p.Format)
		for _, r := range p.Runs {
			r.Format = gaps[i].Run.Overlay(r.Format)
		}
	}
}

// shapeText returns the format that kells gives the text of a shape of kind, no placeholder,
// or of the cells of a table, where it sets none, at any level.
func (lk *look) shapeText(kind model.ShapeKind) func(level int) model.TextLevel {
	text := model.SlideTableText(lk.theme)
	l := model.TextLevel{Paragraph: text.Paragraph, Run: text.Run}
	if kind == model.DrawnShape {
		l.Paragraph.Align, l.Run.Color = model.Some(model.AlignCenter), model.Some[model.Color](0xFFFFFF)
	}
	return func(int) model.TextLevel { return l }
}
