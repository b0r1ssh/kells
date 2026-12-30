package ppt

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The types of texts (TextTypeEnum), each of its master style. The last
// ones are variants of titles and bodies, whose styles set what they
// change.
const (
	txTitle       = 0
	txBody        = 1
	txOther       = 4 // the text of shapes
	txCenterBody  = 5
	txCenterTitle = 6
	txHalfBody    = 7
	txQuarterBody = 8
)

// masterStyle calls fn with what the master style of the texts of type
// typ, a TxMasterStyleAtom of the container r, sets at each level.
func masterStyle(r record, typ uint16, fn func(level int, pf pfRun, cf cfRun)) {
	a, _ := childInstance(r, rtTxMasterStyleAtom, typ)
	off := 2
	for level := range min(int(binx.U16(a.Data, 0)), 5) {
		if typ >= txCenterBody {
			off += 2 // the level
		}
		var pf pfRun
		var cf cfRun
		var ok bool
		if off, ok = readPF(a.Data, off, &pf); !ok {
			return
		}
		if off, ok = readCF(a.Data, off, &cf); !ok {
			return
		}
		fn(level, pf, cf)
	}
}

// textStyle is what the master styles give the paragraphs of each level of
// a type of texts: their alignment, and the color of their text.
type textStyle [5]struct {
	align model.Align
	color model.Color
}

// textStyle returns the style of the texts of type typ, read once: what its
// master style sets at each level or, where it sets nothing, at the level
// before; else what that of the type it is a variant of does; else left, in
// the color of text of the scheme.
func (sc *scope) textStyle(typ uint16) *textStyle {
	if ts, ok := sc.styles[typ]; ok {
		return ts
	}
	ts := &textStyle{}
	switch typ {
	case txCenterBody, txHalfBody, txQuarterBody:
		*ts = *sc.textStyle(txBody)
	case txCenterTitle:
		*ts = *sc.textStyle(txTitle)
	default:
		for i := range ts {
			ts[i].color, _ = sc.color([4]byte{3: 1})
		}
	}
	from := sc.rd.env
	if typ != txOther {
		from, _ = sc.rd.mainMaster(sc.master)
	}
	masterStyle(from, typ, func(level int, pf pfRun, cf cfRun) {
		for i := level; i < len(ts); i++ {
			if pf.mask&pfAlign != 0 && int(pf.align) < len(aligns) {
				ts[i].align = aligns[pf.align]
			}
			if c, ok := sc.color(cf.color); ok && cf.mask&cfColor != 0 {
				ts[i].color = c
			}
		}
	})
	if sc.styles == nil {
		sc.styles = map[uint16]*textStyle{}
	}
	sc.styles[typ] = ts
	return ts
}

// ownColor sets in ps, paragraphs of a text of type typ, the color their style
// gives them where they set none, on a slide whose scheme has another color of
// text than the theme, which they would show in.
func (sc *scope) ownColor(ps []*model.Paragraph, typ uint16) {
	if _, linked := sc.scheme[1].Link(); linked {
		return
	}
	for _, p := range ps {
		for i := range p.Runs {
			if c := &p.Runs[i].Format.Color; !c.Set {
				*c = model.Some(sc.textStyle(typ)[min(p.ListLevel, 4)].color)
			}
		}
	}
}
