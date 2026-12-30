package xls

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"unicode/utf16"
)

// The types of the records read ([MS-XLS] 2.3).
const (
	recFormula         = 0x0006
	recFormula4        = 0x0406 // the type of Excel 4, which some writers give BIFF8 formulas
	recEOF             = 0x000A
	recCalcCount       = 0x000C
	recPrecision       = 0x000E
	recDelta           = 0x0010
	recIteration       = 0x0011
	recExternSh        = 0x0017
	recName            = 0x0018
	recDateMode        = 0x0022
	recExternNm        = 0x0023
	recFilePass        = 0x002F
	recFont            = 0x0031
	recContinue        = 0x003C
	recObj             = 0x005D
	recMsoDrawingGroup = 0x00EB
	recMsoDrawing      = 0x00EC
	recTxo             = 0x01B6
	recWindow1         = 0x003D
	recPane            = 0x0041
	recCodePage        = 0x0042
	recDefColW         = 0x0055
	recColInfo         = 0x007D
	recBoundSht        = 0x0085
	recPalette         = 0x0092
	recStdWidth        = 0x0099
	recMulRK           = 0x00BD
	recMulBlank        = 0x00BE
	recRString         = 0x00D6
	recXF              = 0x00E0
	recMerge           = 0x00E5
	recSST             = 0x00FC
	recLabelSST        = 0x00FD
	recSupBook         = 0x01AE
	recHLink           = 0x01B8
	recBlank           = 0x0201
	recNumber          = 0x0203
	recLabel           = 0x0204
	recBoolErr         = 0x0205
	recString          = 0x0207
	recRow             = 0x0208
	recArray           = 0x0221
	recDefRowH         = 0x0225
	recTable           = 0x0236
	recWindow2         = 0x023E
	recRK              = 0x027E
	recFormat          = 0x041E
	recShrFmla         = 0x04BC
	recXFExt           = 0x087D
	recNameCmt         = 0x0894
	recBOF             = 0x0809
	recSheetExt        = 0x0862
	recTable11         = 0x0872 // FEATURE11
	recContinue11      = 0x0875 // CONTINUEFRT11
	recTableInfo       = 0x0877 // LIST12
	recTable12         = 0x0878 // FEATURE12
	recContinue12      = 0x087F // CONTINUEFRT12
	recDXF             = 0x088D
	recTableStyle      = 0x088F
	recStyleElement    = 0x0890 // TABLESTYLEELEMENT
	recTheme           = 0x0896

	// The BOF records of Excel 2, 3 and 4, whose files kells does not read.
	recBOF2 = 0x0009
	recBOF3 = 0x0209
	recBOF4 = 0x0409
)

// frtHeader is the size of what the records of Excel 2007 start with: their
// type again, flags and cells.
const frtHeader = 12

// maxChars bounds the strings read; Excel holds 32,767 characters in a
// cell.
const maxChars = 1 << 16

// errorTexts are the texts of the error values of cells and formulas
// ([MS-XLS] 2.5.10), which cells hold as text, as the xlsx reader reads
// them.
var errorTexts = map[byte]string{
	0x00: "#NULL!", 0x07: "#DIV/0!", 0x0F: "#VALUE!", 0x17: "#REF!",
	0x1D: "#NAME?", 0x24: "#NUM!", 0x2A: "#N/A", 0x2B: "#GETTING_DATA",
}

// record is a record of a workbook stream, with the CONTINUE records that
// follow it.
type record struct {
	typ  uint16
	pos  int // where its header is in the stream
	data []byte
	more [][]byte
}

// all returns the data of r and of the records that continue it as one run of
// bytes.
func (r *record) all() []byte {
	if len(r.more) == 0 {
		return r.data
	}
	return append(slices.Clip(r.data), bytes.Join(r.more, nil)...)
}

// records calls each with the records of the stream b from off, those that
// continue another joined to it, until each returns false or the stream ends.
// It returns where the record each stopped at starts, or the end of the
// stream.
func records(b []byte, off int, each func(r *record) bool) int {
	var cur *record
	for off >= 0 && off+4 <= len(b) {
		typ, size := binary.LittleEndian.Uint16(b[off:]), int(binary.LittleEndian.Uint16(b[off+2:]))
		size = min(size, len(b)-off-4) // a stream cut short
		data := b[off+4 : off+4+size]
		if cur != nil && (typ == recContinue || typ == recContinue11 || typ == recContinue12) {
			if typ != recContinue {
				data = data[min(frtHeader, len(data)):]
			}
			cur.more = append(cur.more, data)
			off += 4 + size
			continue
		}
		if cur != nil && !each(cur) {
			return cur.pos
		}
		cur = &record{typ: typ, pos: off, data: data}
		off += 4 + size
	}
	if cur != nil && !each(cur) {
		return cur.pos
	}
	return max(off, 0)
}

// rk returns the number of the RK value v ([MS-XLS] 2.5.217): a float of
// which only the high 30 bits are kept, or an integer, divided by 100 when
// its lowest bit is set.
func rk(v uint32) float64 {
	var f float64
	if v&2 != 0 {
		f = float64(int32(v) >> 2)
	} else {
		f = math.Float64frombits(uint64(v&^3) << 32)
	}
	if v&1 != 0 {
		f /= 100
	}
	return f
}

// cursor reads a record and the CONTINUE records that follow it as one
// run of bytes, but for the characters of strings: a CONTINUE record that
// splits them starts with a byte that says how the rest are stored.
type cursor struct {
	segs [][]byte
	i    int
	off  int
	bad  bool // a read went past the end
}

// bytesCursor returns a cursor on b alone, at off.
func bytesCursor(b []byte, off int) *cursor { return &cursor{segs: [][]byte{b}, off: off} }

// newCursor returns a cursor on r and its CONTINUE records, at off.
func newCursor(r *record, off int) *cursor {
	return &cursor{segs: append([][]byte{r.data}, r.more...), off: off}
}

// next moves to the next part when the current one is read, and reports
// whether there is more to read.
func (c *cursor) next() bool {
	for c.i < len(c.segs) && c.off >= len(c.segs[c.i]) {
		c.i++
		c.off = 0
	}
	return c.i < len(c.segs)
}

func (c *cursor) u8() int {
	if !c.next() {
		c.bad = true
		return 0
	}
	v := c.segs[c.i][c.off]
	c.off++
	return int(v)
}

func (c *cursor) u16() int { return c.u8() | c.u8()<<8 }

func (c *cursor) u32() uint32 { return uint32(c.u16()) | uint32(c.u16())<<16 }

// skip skips n bytes.
func (c *cursor) skip(n int) {
	for n > 0 && c.next() {
		k := min(n, len(c.segs[c.i])-c.off)
		c.off += k
		n -= k
	}
	if n > 0 {
		c.bad = true
	}
}

// bytes returns the next n bytes, fewer at the end, none for a negative n.
func (c *cursor) bytes(n int) []byte {
	out := make([]byte, 0, max(min(n, c.left()), 0))
	for n > 0 && c.next() {
		k := min(n, len(c.segs[c.i])-c.off)
		out = append(out, c.segs[c.i][c.off:c.off+k]...)
		c.off += k
		n -= k
	}
	if n > 0 {
		c.bad = true
	}
	return out
}

// left returns the number of bytes left to read.
func (c *cursor) left() int {
	n := 0
	for i := c.i; i < len(c.segs); i++ {
		n += len(c.segs[i])
		if i == c.i {
			n -= min(c.off, len(c.segs[i]))
		}
	}
	return n
}

// chars reads n characters of UTF-16, of a byte each unless high: those of
// a byte are the low bytes of code units, Latin-1. A CONTINUE record that
// splits them starts with a byte that says how the rest are stored.
func (c *cursor) chars(n int, high bool) string {
	n = min(n, maxChars)
	u := make([]uint16, 0, min(n, c.left()))
	for len(u) < n && !c.bad {
		if c.i < len(c.segs) && c.off >= len(c.segs[c.i]) {
			if !c.next() {
				c.bad = true
				break
			}
			high = c.u8()&1 != 0
			continue
		}
		if c.i >= len(c.segs) {
			c.bad = true
			break
		}
		if high {
			u = append(u, uint16(c.u16()))
		} else {
			u = append(u, uint16(c.u8()))
		}
	}
	return string(utf16.Decode(u))
}
