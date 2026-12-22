package xls

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/model"
)

// The records of the Workbook streams the tests build.

// rec returns a record of type typ, its body the concatenation of data.
func rec(typ uint16, data ...[]byte) []byte {
	body := bytes.Join(data, nil)
	b := binary.LittleEndian.AppendUint16(nil, typ)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(body)))
	return append(b, body...)
}

func le16(vs ...int) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint16(b, uint16(v))
	}
	return b
}

func le32(vs ...uint32) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

func float(v float64) []byte { return binary.LittleEndian.AppendUint64(nil, math.Float64bits(v)) }

// bof returns a BOF record of the version of BIFF biff, 8 or 5, of a
// substream of the kind dt: 0x0005 the globals, 0x0010 a worksheet, 0x0020
// a chart.
func bof(biff, dt int) []byte {
	v := 0x0600
	if biff == 5 {
		v = 0x0500
	}
	return rec(recBOF, le16(v, dt), make([]byte, 12))
}

func eof() []byte { return rec(recEOF) }

// str8 returns a ShortXLUnicodeString of BIFF8 of the Latin-1 text s.
func str8(s string) []byte { return append([]byte{byte(len(s)), 0}, s...) }

// xlstr returns an XLUnicodeString of BIFF8 of the Latin-1 text s.
func xlstr(s string) []byte { return append(le16(len(s)), append([]byte{0}, s...)...) }

// boundSheetRec returns a BOUNDSHEET record of BIFF8 of a sheet at pos, of
// state and kind, named name.
func boundSheetRec(pos uint32, state, kind byte, name string) []byte {
	return rec(recBoundSht, le32(pos), []byte{state, kind}, str8(name))
}

// cell returns the place and the XF that start the record of a cell.
func cell(row, col, xf int) []byte { return le16(row, col, xf) }

// workbook returns a Workbook stream of the globals, then of the sheets,
// each a substream whose BOUNDSHEET record the globals hold first, at
// its place: boundSheets returns them, given where each sheet starts.
func workbook(biff int, globals [][]byte, boundSheets func(pos []uint32) [][]byte, sheets ...[]byte) []byte {
	head := bytes.Join(append([][]byte{bof(biff, 0x0005)}, globals...), nil)
	// The BOUNDSHEET records come before the sheets, whose places they
	// give: their size does not depend on the places.
	size := len(bytes.Join(boundSheets(make([]uint32, len(sheets))), nil))
	pos := make([]uint32, len(sheets))
	at := len(head) + size + len(eof())
	for i, s := range sheets {
		pos[i] = uint32(at)
		at += len(s)
	}
	b := append(head, bytes.Join(boundSheets(pos), nil)...)
	b = append(b, eof()...)
	return append(b, bytes.Join(sheets, nil)...)
}

// readStream reads the workbook of the Workbook stream b, of no password.
func readStream(b []byte) (*model.Workbook, error) {
	wb, _, _, err := read(b, "")
	return wb, err
}

// compound returns the compound file of the streams, by their names.
func compound(t testing.TB, streams map[string][]byte) *cfb.Reader {
	t.Helper()
	root := cfb.NewRoot()
	names := make([]string, 0, len(streams))
	for name := range streams {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := root.AddStream(name, streams[name]); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// fontRec returns a FONT record of BIFF8 of the font name, of a size in
// twentieths of a point, bold or not, italic or not, of the color icv.
func fontRec(name string, size int, bold, italic bool, icv int) []byte {
	weight, flags := 400, 0
	if bold {
		weight = 700
	}
	if italic {
		flags = 0x02
	}
	return rec(recFont, le16(size, flags, icv, weight, 0), []byte{0, 0, 0, 0}, str8(name))
}

// xf8 returns an XF record of BIFF8 of the font, of the number format
// General, of the alignment byte, and of the words of borders and fills
// at 10, 14 and 18.
func xf8(font int, align byte, w10, w14 uint32, w18 int) []byte {
	return rec(recXF, le16(font, 0, 0), []byte{align, 0, 0, 0}, le32(w10, w14), le16(w18))
}

// xfExt returns an XFEXT record of the XF i, of the colors given as their
// type of property, their kind of color, their value and their tint.
func xfExt(i int, colors ...[4]uint32) []byte {
	b := append(make([]byte, 12), le16(0, i, 0, len(colors))...)
	for _, c := range colors {
		b = append(b, le16(int(c[0]), 20, int(c[1]), int(c[3]))...)
		b = append(b, le32(c[2])...)
		b = append(b, make([]byte, 8)...)
	}
	return rec(recXFExt, b)
}
