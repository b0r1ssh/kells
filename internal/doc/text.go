package doc

import (
	"slices"
	"sort"

	"golang.org/x/text/encoding/charmap"

	"github.com/b0r1ssh/kells/internal/binx"
)

// piece is a piece of the piece table: the characters cp to cpEnd, stored
// from fc of the WordDocument stream, a byte each when compressed, else
// two; prm modifies their formatting.
type piece struct {
	cp, cpEnd  int
	fc         int
	compressed bool
	prm        uint16
}

// text is the text of a document, by character position, and where its
// pieces are stored.
type text struct {
	chars  []uint16 // 0 where no piece puts a character
	pieces []piece  // by position, none overlapping another
	// grpprls are the property modifiers of the Clx, which the prms of the
	// pieces name by index.
	grpprls [][]byte
}

// cp1252 decodes the compressed characters: Windows-1252, a byte it leaves
// out being the character of the same number ([MS-DOC] 2.4.1).
var cp1252 = func() (t [256]uint16) {
	for i := range t {
		t[i] = uint16(charmap.Windows1252.DecodeByte(byte(i)))
	}
	return t
}()

// readText reads the Clx, the piece table, and the characters it places in
// the WordDocument stream doc. A document has no more characters than the
// bytes of doc, which bound what a damaged one claims.
func readText(clx, doc []byte) *text {
	t := &text{}
	var plcPcd []byte
	for off := 0; off < len(clx); {
		if clx[off] == 1 { // a Prc: its grpprl after its size
			n := max(int(binx.I16(clx, off+1)), 0)
			t.grpprls = append(t.grpprls, binx.Bytes(clx, off+3, n))
			off += 3 + n
			continue
		}
		if clx[off] == 2 { // the Pcdt
			plcPcd = binx.Bytes(clx, off+5, int(binx.U32(clx, off+1)))
		}
		break
	}
	p := newPLC(plcPcd, 8)
	for i := range p.n {
		d := p.data(i)
		fc := binx.U32(d, 2)
		pc := piece{cp: p.cp(i), cpEnd: p.cp(i + 1), fc: int(fc & 0x3FFFFFFF), compressed: fc&0x40000000 != 0, prm: binx.U16(d, 6)}
		width := 2
		if pc.compressed {
			pc.fc, width = pc.fc/2, 1
		}
		// What the stream holds of the piece.
		pc.cpEnd = min(pc.cpEnd, pc.cp+max(len(doc)-pc.fc, 0)/width, len(doc))
		if pc.cp >= 0 && pc.cpEnd > pc.cp {
			t.pieces = append(t.pieces, pc)
		}
	}
	slices.SortStableFunc(t.pieces, func(a, b piece) int { return a.cp - b.cp })
	kept := t.pieces[:0]
	for _, pc := range t.pieces {
		if len(kept) == 0 || pc.cp >= kept[len(kept)-1].cpEnd {
			kept = append(kept, pc)
		}
	}
	t.pieces = kept
	if len(t.pieces) == 0 {
		return t
	}
	t.chars = make([]uint16, t.pieces[len(t.pieces)-1].cpEnd)
	for _, pc := range t.pieces {
		for cp := pc.cp; cp < pc.cpEnd; cp++ {
			if pc.compressed {
				t.chars[cp] = cp1252[doc[pc.fc+cp-pc.cp]]
			} else {
				t.chars[cp] = le.Uint16(doc[pc.fc+2*(cp-pc.cp):])
			}
		}
	}
	return t
}

// holds reports whether the pieces give each of the first n characters.
func (t *text) holds(n int) bool {
	end := 0
	for _, pc := range t.pieces {
		if pc.cp > end {
			break
		}
		end = pc.cpEnd
	}
	return end >= n
}

// at returns the character at cp, 0 out of the text.
func (t *text) at(cp int) uint16 {
	if cp < 0 || cp >= len(t.chars) {
		return 0
	}
	return t.chars[cp]
}

// piece returns the index of the piece that holds the character at cp, -1
// for none.
func (t *text) piece(cp int) int {
	i := sort.Search(len(t.pieces), func(i int) bool { return t.pieces[i].cpEnd > cp })
	if i < len(t.pieces) && t.pieces[i].cp <= cp {
		return i
	}
	return -1
}

// fc returns where the character at cp is stored, -1 for nowhere.
func (t *text) fc(cp int) int {
	i := t.piece(cp)
	if i < 0 {
		return -1
	}
	pc := &t.pieces[i]
	if pc.compressed {
		return pc.fc + cp - pc.cp
	}
	return pc.fc + 2*(cp-pc.cp)
}

// prm returns the sprms the piece of the character at cp adds to its
// formatting, nil for none.
func (t *text) prm(cp int) []byte {
	i := t.piece(cp)
	if i < 0 {
		return nil
	}
	prm := t.pieces[i].prm
	if prm&1 != 0 { // a Prm1: a grpprl of the Clx
		if j := int(prm >> 1); j < len(t.grpprls) {
			return t.grpprls[j]
		}
		return nil
	}
	return prm0(prm)
}
