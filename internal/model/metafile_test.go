package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// testEMF returns an EMF picture of nothing, of the frame w by h, in
// hundredths of a millimetre, and of the bounds bw by bh, in pixels.
func testEMF(w, h, bw, bh int32) []byte {
	b := make([]byte, 108)
	put := func(at int, v ...int32) {
		for i, x := range v {
			le.PutUint32(b[at+4*i:], uint32(x))
		}
	}
	put(0, 1, 88, 0, 0, bw-1, bh-1, 0, 0, w, h)
	copy(b[40:], " EMF")
	put(44, 0x10000, 108, 2)
	put(88, 14, 20, 0, 16, 20) // EMR_EOF
	return b
}

// testWMF returns a WMF picture of nothing: with a placeable header of the
// bounds w by h, in units of which inch make an inch, when placeable, or
// else with the window w by h its records set.
func testWMF(w, h int16, inch uint16, placeable bool) []byte {
	var b bytes.Buffer
	put := func(v ...any) {
		for _, x := range v {
			_ = binary.Write(&b, le, x)
		}
	}
	if placeable {
		put(uint32(0x9AC6CDD7), uint16(0), int16(0), int16(0), w, h, inch, uint32(0), uint16(0))
	}
	put(uint16(1), uint16(9), uint16(0x0300), uint32(9+5+3), uint16(0), uint32(5), uint16(0))
	if !placeable {
		put(uint32(5), uint16(0x020C), h, w) // META_SETWINDOWEXT
	}
	put(uint32(3), uint16(0)) // META_EOF
	return b.Bytes()
}

// testPICT returns a PICT picture of version 2 of nothing, of the frame w
// by h points, without the 512 bytes of its file.
func testPICT(w, h int16) []byte {
	var b bytes.Buffer
	put := func(v ...any) {
		for _, x := range v {
			_ = binary.Write(&b, be, x)
		}
	}
	put(uint16(0), int16(0), int16(0), h, w, uint16(0x0011), uint16(0x02FF), uint16(0x0C00))
	b.Write(make([]byte, 24))
	put(uint16(0x00FF))
	return b.Bytes()
}

func TestDecodeMetafile(t *testing.T) {
	t.Parallel()

	pict := testPICT(144, 72)
	for _, tt := range []struct {
		name string
		data []byte
		t    PictureType
		w, h int
	}{
		{"EMF", testEMF(2540, 1270, 10, 10), EMF, 96, 48},
		{"EMF without frame", testEMF(0, 0, 30, 20), EMF, 30, 20},
		{"placeable WMF", testWMF(1440, 720, 1440, true), WMF, 96, 48},
		{"placeable WMF of no inch", testWMF(2880, 1440, 0, true), WMF, 192, 96},
		{"WMF", testWMF(720, 1440, 0, false), WMF, 48, 96},
		{"PICT", pict, PICT, 192, 96},
		{"PICT file", append(make([]byte, 512), pict...), PICT, 192, 96},
		{"WMF of no size", testWMF(0, 0, 1440, true), WMF, 96, 96},
	} {
		pic, err := DecodePicture(tt.data)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if pic.Type != tt.t || pic.PixelWidth != tt.w || pic.PixelHeight != tt.h {
			t.Errorf("%s: type %d of %d by %d, want %d of %d by %d", tt.name, pic.Type, pic.PixelWidth, pic.PixelHeight, tt.t, tt.w, tt.h)
		}
		if tt.t == PICT && (len(pic.Data) != 512+len(pict) || !bytes.Equal(pic.Data[512:], pict)) {
			t.Errorf("%s: %d bytes, want the 512 of the file then the picture", tt.name, len(pic.Data))
		}
	}
	for _, bad := range [][]byte{testEMF(10, 10, 1, 1)[:80], testWMF(1, 1, 1, true)[:30], pict[:20], []byte(" EMF")} {
		if _, err := DecodePicture(bad); err == nil {
			t.Errorf("% x read as a picture", bad[:min(len(bad), 16)])
		}
	}
}
