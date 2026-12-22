package doc

import (
	"encoding/binary"

	"github.com/b0r1ssh/kells/internal/binx"
)

var le = binary.LittleEndian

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
func (p plc) cp(i int) int { return int(binx.I32(p.b, 4*i)) }

// data returns the data i, from 0 to n-1.
func (p plc) data(i int) []byte { return binx.Bytes(p.b, 4*(p.n+1)+p.size*i, p.size) }
