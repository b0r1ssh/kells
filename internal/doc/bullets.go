package doc

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The structures of the table stream of the bookmarks.
const (
	fcSttbfBkmk = 21 // their names
	fcPlcfBkf   = 22 // where they start
	fcPlcfBkl   = 23 // where they end
)

// pictureBullets is the bookmark of the characters of the main text that
// hold the pictures of the picture bullets, in a hidden paragraph.
const pictureBullets = "_PictureBullets"

// bookmark returns where the bookmark called name starts and ends, and
// whether the document has it ([MS-DOC] 2.9.278, 2.8.10).
func (rd *reader) bookmark(name string) (start, end int, ok bool) {
	names := rd.fib.get(rd.tbl, fcSttbfBkmk)
	if binx.U16(names, 0) != 0xFFFF { // the names of an extended STTB, in UTF-16
		return 0, 0, false
	}
	starts, ends := newPLC(rd.fib.get(rd.tbl, fcPlcfBkf), 4), newPLC(rd.fib.get(rd.tbl, fcPlcfBkl), 0)
	n, extra := int(binx.U16(names, 2)), int(binx.U16(names, 4))
	for i, off := 0, 6; i < n && off+2 <= len(names); i++ {
		cch := int(binx.U16(names, off))
		if i < starts.n && binx.UTF16(binx.Bytes(names, off+2, 2*cch)) == name {
			if bkl := int(binx.U16(starts.data(i), 0)); bkl < ends.n {
				return starts.cp(i), ends.cp(bkl), true
			}
		}
		off += 2 + 2*cch + extra
	}
	return 0, 0, false
}

// readBullets reads the pictures of the picture bullets: those in the
// line of the text of the characters of the bookmark _PictureBullets, in
// their order, which the levels of lists name by their index.
func (rd *reader) readBullets() {
	start, end, ok := rd.bookmark(pictureBullets)
	if !ok {
		return
	}
	end = min(end, len(rd.text.chars))
	rd.bulletFrom, rd.bulletTo = start, end
	for cp := max(start, 0); cp < end; cp++ {
		if rd.text.chars[cp] != 0x01 {
			continue
		}
		x := rd.charState(cp)
		if !x.spec {
			continue
		}
		if sh := rd.inlinePicture(&x, ""); sh != nil && sh.Picture != nil {
			rd.bullets = append(rd.bullets, sh.Picture)
		}
	}
}

// charState returns what the sprms of the character at cp say beyond its
// format.
func (rd *reader) charState(cp int) charState {
	x := newCharState()
	var f model.RunFormat
	for _, g := range [][]byte{props(rd.chpx, rd.text.fc(cp)), rd.text.prm(cp)} {
		eachSprm(g, func(op uint16, arg []byte) { rd.applyChar(&f, &x, op, arg, &f) })
	}
	return x
}

// hidden reports whether the character at cp of the main text is no text
// of the document: one of the pictures of the picture bullets.
func (rd *reader) hidden(cp int) bool { return cp >= rd.bulletFrom && cp < rd.bulletTo }
