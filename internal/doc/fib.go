package doc

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/errs"
)

// The indexes, in FibRgFcLcb, of the structures of the table stream read:
// the offset and the size of each ([MS-DOC] 2.5.6).
const (
	fcStshf       = 1
	fcPlcfSed     = 6
	fcPlcfHdd     = 11
	fcPlcfBteChpx = 12
	fcPlcfBtePapx = 13
	fcSttbfFfn    = 15
	fcPlcfFldMom  = 16
	fcDop         = 31
	fcClx         = 33
	fcPlfLst      = 73
	fcPlfLfo      = 74
)

// The nFib of Word 97, the first .doc files kells reads.
const nFibWord97 = 0x00C1

// fib is the File Information Block that starts the WordDocument stream.
type fib struct {
	nFib uint16
	// The flags of FibBase.
	encrypted, obfuscated bool
	table1                bool // the table stream is 1Table, not 0Table
	// lKey is the verifier of the password of an obfuscated file, the
	// size of the encryption header of an encrypted one.
	lKey uint32
	// ccpText and ccpFtn are the lengths of the main text and of the
	// footnotes, in characters: the text of the headers comes after them.
	ccpText, ccpFtn int
	// The lengths of the stories after them: the headers, the macros, the
	// comments, the endnotes, then the text boxes of the main text, before
	// those of the headers.
	ccpHdd, ccpMcr, ccpAtn, ccpEdn, ccpTxbx int
	// fcLcb are the offsets and sizes of the structures of the table
	// stream.
	fcLcb [][2]uint32
}

// readFIB reads the FIB at the start of the WordDocument stream b.
func readFIB(b []byte) (*fib, error) {
	switch {
	case len(b) >= 4 && (binx.U16(b, 0) == 0xA5DC || binx.U16(b, 0) == 0xA699):
		return nil, fmt.Errorf("documents of Word 6 and 95: %w", errs.ErrUnsupported)
	case len(b) < 34 || binx.U16(b, 0) != 0xA5EC:
		return nil, fmt.Errorf("no Word document: %w", errs.ErrCorrupt)
	}
	f := &fib{nFib: binx.U16(b, 2)}
	flags := binx.U16(b, 10)
	f.encrypted = flags&0x0100 != 0
	f.table1 = flags&0x0200 != 0
	f.obfuscated = flags&0x8000 != 0
	f.lKey = binx.U32(b, 14)
	if f.nFib < nFibWord97 {
		return nil, fmt.Errorf("documents of Word 6 and 95: %w", errs.ErrUnsupported)
	}
	// FibRgW97, then FibRgLw97, then FibRgFcLcb, each after its count.
	off := 32
	off += 2 + 2*int(binx.U16(b, off))
	cslw := int(binx.U16(b, off))
	lw := off + 2
	off = lw + 4*cslw
	if cslw > 3 {
		f.ccpText = max(0, int(binx.I32(b, lw+4*3)))
	}
	if cslw > 4 {
		f.ccpFtn = max(0, int(binx.I32(b, lw+4*4)))
	}
	for i, n := range []*int{&f.ccpHdd, &f.ccpMcr, &f.ccpAtn, &f.ccpEdn, &f.ccpTxbx} {
		if cslw > 5+i {
			*n = max(0, int(binx.I32(b, lw+4*(5+i))))
		}
	}
	n := int(binx.U16(b, off))
	off += 2
	for i := 0; i < n && off+8*i+8 <= len(b); i++ {
		f.fcLcb = append(f.fcLcb, [2]uint32{binx.U32(b, off+8*i), binx.U32(b, off+8*i+4)})
	}
	return f, nil
}

// get returns the structure of index i of the table stream tbl, what it
// holds of it; nil when the file has none.
func (f *fib) get(tbl []byte, i int) []byte {
	if i >= len(f.fcLcb) {
		return nil
	}
	fc, lcb := int64(f.fcLcb[i][0]), int64(f.fcLcb[i][1])
	if lcb == 0 || fc >= int64(len(tbl)) {
		return nil
	}
	return tbl[fc:min(fc+lcb, int64(len(tbl)))]
}

// from returns the table stream tbl from the structure of index i, past
// its size: a list definition is followed by its levels. Nil when the file
// has none.
func (f *fib) from(tbl []byte, i int) []byte {
	if i >= len(f.fcLcb) || f.fcLcb[i][1] == 0 || int64(f.fcLcb[i][0]) >= int64(len(tbl)) {
		return nil
	}
	return tbl[f.fcLcb[i][0]:]
}
