package doc

import (
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// lfo is a list format override, which paragraphs name by its index from
// 1: a list, and the numbers its levels restart at.
type lfo struct {
	list     *model.List
	restarts map[int]int // by level
}

// numberStyles are the number styles of the values of nfc ([MS-OSHARED]
// 2.2.1.3): those kells has not are decimal, as the docx reader reads
// them.
var numberStyles = map[byte]model.NumberStyle{
	0: model.NumDecimal, 1: model.NumUpperRoman, 2: model.NumLowerRoman,
	3: model.NumUpperLetter, 4: model.NumLowerLetter, 23: model.NumBullet, 255: model.NoLabel,
}

// readLevel reads the LVL at off of b, and returns it with where it ends
// ([MS-DOC] 2.9.150). A bullet of a picture takes one of the pictures of
// the picture bullets.
func (rd *reader) readLevel(b []byte, off int) (model.ListLevel, int) {
	lv := model.ListLevel{Start: int(binx.I32(b, off)), Style: model.NumDecimal}
	if s, ok := numberStyles[binx.U8(b, off+4)]; ok {
		lv.Style = s
	}
	cbChpx, cbPapx := int(binx.U8(b, off+24)), int(binx.U8(b, off+25))
	off += 28
	var f model.ParagraphFormat
	var x paraState
	eachSprm(binx.Bytes(b, off, cbPapx), func(op uint16, arg []byte) { applyPara(&f, &x, op, arg) })
	lv.Indent = f.IndentLeft.Value
	if f.FirstLine.Value < 0 {
		lv.Hanging = -f.FirstLine.Value
	}
	off += cbPapx
	pic, picture := -1, false
	var cf model.RunFormat
	state := newCharState()
	eachSprm(binx.Bytes(b, off, cbChpx), func(op uint16, arg []byte) {
		rd.applyChar(&cf, &state, op, arg, &model.RunFormat{})
		switch op {
		case sprmCPbiIBullet:
			pic = int(binx.I32(arg, 0))
		case sprmCPbiGrf:
			picture = binx.U16(arg, 0)&1 != 0 // fPicBullet
		}
	})
	lv.Font, lv.Color = cf.Font, cf.Color
	if picture && lv.Style == model.NumBullet && pic >= 0 && pic < len(rd.bullets) {
		lv.Picture = rd.bullets[pic]
	}
	off += cbChpx
	// The label: the characters 0 to 8 stand for the numbers of the levels.
	n := int(binx.U16(b, off))
	var label strings.Builder
	for i := range n {
		if c := binx.U16(b, off+2+2*i); c <= 8 {
			label.WriteString("%" + strconv.Itoa(int(c)+1))
		} else {
			label.WriteString(binx.UTF16(binx.Bytes(b, off+2+2*i, 2)))
		}
	}
	lv.Text = label.String()
	if lv.Style == model.NoLabel {
		lv.Unnumbered()
	}
	return lv, off + 2 + 2*n
}

// readLists reads the list definitions, the PlfLst and the LVLs after it,
// each a list of the document, then the list format overrides, the PlfLfo
// and its LFOData, which name them by their lsid ([MS-DOC] 2.9.147,
// 2.9.192).
func (rd *reader) readLists() {
	byID := map[int32]*model.List{}
	if b := rd.fib.from(rd.tbl, fcPlfLst); b != nil {
		n := int(binx.U16(b, 0))
		off := 2 + 28*n
		for i := 0; i < n && 2+28*i+28 <= len(b); i++ {
			lstf := b[2+28*i:]
			l := &model.List{}
			count := model.ListLevels
			if binx.U8(lstf, 26)&1 != 0 { // fSimpleList
				count = 1
			}
			for j := 0; j < count && off < len(b); j++ {
				l.Levels[j], off = rd.readLevel(b, off)
			}
			if id := binx.I32(lstf, 0); byID[id] == nil {
				byID[id] = l
			}
			rd.d.Lists = append(rd.d.Lists, l)
		}
	}
	b := rd.fib.from(rd.tbl, fcPlfLfo)
	if b == nil {
		return
	}
	n := min(int(binx.U32(b, 0)), (len(b)-4)/16)
	off := 4 + 16*n // the LFOData, one an LFO
	for i := range max(n, 0) {
		f := b[4+16*i:]
		o := lfo{list: byID[binx.I32(f, 0)], restarts: map[int]int{}}
		off += 4 // its cp
		for range int(binx.U8(f, 12)) {
			if off+8 > len(b) {
				break
			}
			start, flags := int(binx.I32(b, off)), binx.U32(b, off+4)
			level := int(flags & 0xF)
			off += 8
			if flags&0x20 != 0 { // fFormatting: a level of its own, whose first number counts
				var lv model.ListLevel
				lv, off = rd.readLevel(b, off)
				start = lv.Start
			}
			if flags&0x10 != 0 { // fStartAt
				o.restarts[level] = start
			}
		}
		rd.lfos = append(rd.lfos, o)
	}
}

// setList makes p an item of the list of the list format override ilfo,
// from 1, at level, restarting its numbering at the first item of an
// override that restarts it; out of lists for none, as for a level past
// the ninth, which Word does not number.
func (rd *reader) setList(p *model.Paragraph, ilfo, level int) {
	if ilfo < 1 || ilfo > len(rd.lfos) || level < 0 || level >= model.ListLevels {
		return
	}
	o := rd.lfos[ilfo-1]
	if o.list == nil {
		return
	}
	p.List, p.ListLevel = o.list, level
	if start, ok := o.restarts[level]; ok && !rd.started[ilfo] {
		p.Restart = start
	}
	rd.started[ilfo] = true
}
