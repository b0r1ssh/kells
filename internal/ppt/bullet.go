package ppt

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// PowerPoint 2000 and later keep the numbers of paragraphs, and the pictures that are their
// bullets, which PowerPoint 97 does not know, in records of their own: those of the tags of
// the document, of a master or of a shape.

// The masks of a TextPFException9.
const (
	pf9Blip      = 1 << 23
	pf9Scheme    = 1 << 24
	pf9HasNumber = 1 << 25
	pf9PP10Ext   = 1 << 26
)

// maxBulletPictures bounds the pictures of bullets read.
const maxBulletPictures = 1 << 12

// pf9Run is what PowerPoint 2000 and later add to the format of a paragraph.
type pf9Run struct {
	mask     uint32
	blip     int16  // the picture that is its bullet, from 0 in those of the document
	numbered bool   // whether it has a number in place of a bullet
	scheme   uint16 // of its number, a TextAutoNumberSchemeEnum
	start    int16  // the first number
}

// tagged returns the records of the tags of the container r.
func tagged(r record) []record {
	var recs []record
	for _, tags := range r.Children() {
		if tags.Type != rtProgTags {
			continue
		}
		for _, tag := range tags.Children() {
			if data, ok := tag.Child(rtBinaryTagDataBlob); ok {
				recs = append(recs, data.Children()...)
			}
		}
	}
	return recs
}

// ofType returns the first of recs of type typ and instance inst.
func ofType(recs []record, typ, inst uint16) (record, bool) {
	for _, r := range recs {
		if r.Type == typ && r.Instance == inst {
			return r, true
		}
	}
	return record{}, false
}

// readPF9 reads what the TextPFException9 at off of b sets into r, and returns where the
// TextCFException9 after it ends.
func readPF9(b []byte, off int, r *pf9Run) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
	r.mask |= m
	if m&pf9Blip != 0 {
		r.blip = binx.I16(b, off)
		off += 2
	}
	if m&pf9HasNumber != 0 {
		r.numbered = binx.U16(b, off) != 0
		off += 2
	}
	if m&pf9Scheme != 0 {
		r.scheme, r.start = binx.U16(b, off), binx.I16(b, off+2)
		off += 4
	}
	if m&pf9PP10Ext != 0 {
		off += 4
	}
	if m&^(pf9Blip|pf9Scheme|pf9HasNumber|pf9PP10Ext) != 0 || off > len(b)-4 {
		return off, false
	}
	cf := binx.U32(b, off)
	off += 4
	if cf&cfPP10Ext != 0 {
		off += 4
	}
	return off, off <= len(b) && cf&^cfPP10Ext == 0
}

// prop9Of returns, for each of the runs of characters cfs, where the item of the
// StyleTextProp9Atom b that is of it starts: each item is of the runs that follow each other
// of the same pp9rt, the four bits of their style that count these modulo 16. The items of a
// count that is not that of the next runs are of none.
func prop9Of(b []byte, cfs []cfRun) []int {
	var items []int
	for off, ok := 0, true; ok && off <= len(b)-12; {
		items = append(items, off)
		if off, ok = readPF9(b, off, &pf9Run{}); ok {
			off, ok = readSI(b, off, &siRun{})
		}
	}
	at := make([]int, max(len(cfs), 1))
	next, last := 0, uint16(0)
	for i := range at {
		var count uint16
		if i < len(cfs) {
			count = cfs[i].style & uint16(cfs[i].mask) >> 10 & 0xF
		}
		if i > 0 && count != last {
			next++
		}
		for next < len(items) && uint16(next%16) != count {
			next++
		}
		if last, at[i] = count, len(b); next < len(items) {
			at[i] = items[next]
		}
	}
	return at
}

// readTags reads the tags of the document, of its DocInfoList: the pictures of bullets, and
// what they add to the text of the placeholders of the slides.
func (rd *reader) readTags(list record, slides []listEntry) {
	rd.tags = tagged(list)
	if c, ok := ofType(rd.tags, rtBlipCollection9, 0); ok {
		for _, e := range c.Children() {
			if e.Type != rtBlipEntityAtom || len(rd.bullets) == maxBulletPictures {
				continue
			}
			var pic *model.Picture
			if blip, _, ok := readRecord(e.Data, 2); ok { // after its type, and a byte unused
				pic = msbin.Blip(blip)
			}
			rd.bullets = append(rd.bullets, pic)
		}
	}
	// Those of the texts of a slide of one type follow each other.
	type key struct{ slide, typ uint32 }
	added := map[key][][]byte{}
	if c, ok := ofType(rd.tags, rtOutlineTextProps9, 0); ok {
		var of key
		for _, r := range c.Children() {
			switch r.Type {
			case rtOutlineTextPropsHeader:
				of = key{binx.U32(r.Data, 0), binx.U32(r.Data, 4)}
			case rtStyleTextProp9Atom:
				added[of] = append(added[of], r.Data)
			}
		}
	}
	for _, e := range slides {
		for i := range e.texts {
			of := key{e.slideID, uint32(e.texts[i].typ)}
			if all := added[of]; len(all) > 0 {
				e.texts[i].prop9, added[of] = all[0], all[1:]
			}
		}
	}
}

// numberTypes are the types that the numbers of paragraphs have in DrawingML, by their
// scheme: numbers of other schemes, those of East Asian and other scripts, read as 1., 2., 3.
var numberTypes = [...]string{"alphaLcPeriod", "alphaUcPeriod", "arabicParenR", "arabicPeriod",
	"romanLcParenBoth", "romanLcParenR", "romanLcPeriod", "romanUcPeriod",
	"alphaLcParenBoth", "alphaLcParenR", "alphaUcParenBoth", "alphaUcParenR",
	"arabicParenBoth", "arabicPlain", "romanUcParenBoth", "romanUcParenR"}

// label returns the label of the paragraphs of level, from 0, of format s, before text of
// the font and of the size of text.
func (lk *look) label(s *levelStyle, level int, text model.RunFormat) model.ListLevel {
	pf, pf9 := &s.pf, &s.pf9
	if pf.bullet&pfHasBullet == 0 {
		return model.ListLevel{Style: model.NoLabel}
	}
	l := model.ListLevel{Style: model.NumBullet, Text: "•"}
	if pf.bullet&pfBulletHasFont != 0 && pf.mask&pfBulletFont != 0 {
		l.Font = lk.rd.font(pf.font)
	}
	if pf.bullet&pfBulletHasColor != 0 && pf.mask&pfBulletColor != 0 {
		if c, ok := lk.color(pf.color); ok {
			l.Color = model.Some(c)
		}
	}
	if pf.bullet&pfBulletHasSize != 0 && pf.mask&pfBulletSize != 0 {
		size := int64(pf.size)
		if size < 0 && text.Size.Set {
			size = -size * model.Point * 100 / text.Size.Value
		}
		if size = min(size, 400); size >= 25 && size != 100 {
			l.Size = int(size)
		}
	}
	symbols := model.SymbolFont(l.Font) || l.Font == "" && model.SymbolFont(text.Font)
	switch {
	case pf9.numbered:
		typ := ""
		if pf9.mask&pf9Scheme != 0 && int(pf9.scheme) < len(numberTypes) {
			typ = numberTypes[pf9.scheme]
		}
		l.Style, l.Text = dml.AutoNumber(typ, level)
		l.Start = max(int(pf9.start), 1)
		if symbols {
			l.Font = "" // that of the bullet it takes the place of
		}
	case pf9.mask&pf9Blip != 0 && pf9.blip >= 0 && int(pf9.blip) < len(lk.rd.bullets) && lk.rd.bullets[pf9.blip] != nil:
		l.Picture = lk.rd.bullets[pf9.blip]
	case pf.mask&pfBulletChar != 0 && pf.char != 0:
		if l.Text = string(rune(pf.char)); symbols {
			l.Text = model.SymbolChar(l.Text)
		}
	}
	return l
}
