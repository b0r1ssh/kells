package doc

import (
	"encoding/binary"
	"unicode/utf16"
)

var le = binary.LittleEndian

// The reads of little-endian integers, checked: out of b they give 0, so
// that a damaged file gives what it holds.

func u8(b []byte, off int) uint8 {
	if off < 0 || off >= len(b) {
		return 0
	}
	return b[off]
}

func u16(b []byte, off int) uint16 {
	if off < 0 || off > len(b)-2 {
		return 0
	}
	return le.Uint16(b[off:])
}

func u32(b []byte, off int) uint32 {
	if off < 0 || off > len(b)-4 {
		return 0
	}
	return le.Uint32(b[off:])
}

func i16(b []byte, off int) int16 { return int16(u16(b, off)) }
func i32(b []byte, off int) int32 { return int32(u32(b, off)) }

// slice returns the n bytes of b at off, those of them b holds.
func slice(b []byte, off, n int) []byte {
	if off < 0 || n <= 0 || off >= len(b) {
		return nil
	}
	return b[off:min(len(b), off+n)]
}

// utf16At returns the text of the n code units of UTF-16 at off of b, those
// of them b holds.
func utf16At(b []byte, off, n int) string {
	if n <= 0 || off < 0 {
		return ""
	}
	n = min(n, (len(b)-off)/2)
	u := make([]uint16, max(n, 0))
	for i := range u {
		u[i] = le.Uint16(b[off+2*i:])
	}
	return string(utf16.Decode(u))
}

// plc is a PLC ([MS-DOC] 2.2.2): n+1 character positions, then n data of
// size bytes each.
type plc struct {
	b    []byte
	n    int
	size int
}

// newPLC returns the PLC b, whose data are of size bytes.
func newPLC(b []byte, size int) plc {
	if len(b) < 4 {
		return plc{}
	}
	return plc{b: b, n: (len(b) - 4) / (4 + size), size: size}
}

// cp returns the character position i, from 0 to n.
func (p plc) cp(i int) int { return int(i32(p.b, 4*i)) }

// data returns the data i, from 0 to n-1.
func (p plc) data(i int) []byte { return slice(p.b, 4*(p.n+1)+p.size*i, p.size) }
