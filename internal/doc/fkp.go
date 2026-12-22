package doc

import (
	"slices"
	"sort"

	"github.com/b0r1ssh/kells/internal/binx"
)

// fkpRange is a stretch of the WordDocument stream, fc to fcEnd, of one
// formatting: the grpprl of a CHPX, or the istd and grpprl of a PAPX.
type fkpRange struct {
	fc, fcEnd int
	props     []byte
}

// readFKPs reads the formatted disk pages of the WordDocument stream doc
// that the bin table btb names: PAPX pages when para, else CHPX pages, as
// ranges by fc ([MS-DOC] 2.9.62, 2.9.180).
func readFKPs(doc, btb []byte, para bool) []fkpRange {
	p := newPLC(btb, 4)
	var out []fkpRange
	seen := map[int]bool{}
	for i := range p.n {
		pn := int(binx.U32(p.data(i), 0) & 0x3FFFFF)
		if seen[pn] {
			continue
		}
		seen[pn] = true
		page := binx.Bytes(doc, pn*512, 512)
		if len(page) < 512 {
			continue
		}
		// The fcs, then a byte for each run of a CHPX page, a BxPap of 13
		// bytes for each of a PAPX page.
		crun, size := int(page[511]), 1
		if para {
			size = 13
		}
		if 4*(crun+1)+size*crun > 511 {
			continue
		}
		for j := range crun {
			r := fkpRange{fc: int(binx.U32(page, 4*j)), fcEnd: int(binx.U32(page, 4*j+4))}
			off := 2 * int(page[4*(crun+1)+size*j])
			switch {
			case off == 0 || off >= 511:
			case para:
				// A PAPX: its size in words, less one when its first byte
				// is not 0, else the second byte.
				cb, start := 2*int(page[off])-1, off+1
				if page[off] == 0 {
					cb, start = 2*int(binx.U8(page, off+1)), off+2
				}
				r.props = binx.Bytes(page, start, cb)
			default:
				r.props = binx.Bytes(page, off+1, int(page[off]))
			}
			if r.fcEnd > r.fc {
				out = append(out, r)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b fkpRange) int { return a.fc - b.fc })
	return out
}

// findRange returns the index of the range of ranges that holds fc, -1 for
// none.
func findRange(ranges []fkpRange, fc int) int {
	if fc < 0 {
		return -1
	}
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].fcEnd > fc })
	if i < len(ranges) && ranges[i].fc <= fc {
		return i
	}
	return -1
}

// props returns the formatting of the range of ranges that holds fc, nil
// for none.
func props(ranges []fkpRange, fc int) []byte {
	if i := findRange(ranges, fc); i >= 0 {
		return ranges[i].props
	}
	return nil
}
