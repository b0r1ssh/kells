package msbin

import (
	"bytes"
	"compress/zlib"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// testWMF is a WMF picture of nothing, without placeable header: its
// header, then META_EOF.
var testWMF = []byte{1, 0, 9, 0, 0, 3, 12, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0}

// testEMF is an EMF picture of nothing, of the frame 2540 by 1270
// hundredths of a millimetre: 96 by 48 pixels.
func testEMF() []byte {
	b := make([]byte, 108)
	for i, v := range []uint32{1, 88, 0, 0, 9, 9, 0, 0, 2540, 1270} {
		le.PutUint32(b[4*i:], v)
	}
	copy(b[40:], " EMF")
	for i, v := range []uint32{14, 20, 0, 16, 20} {
		le.PutUint32(b[88+4*i:], v)
	}
	return b
}

// metafileBlip returns the body of an OfficeArtBlip record of the
// metafile data: its id, then its header, of the bounds w by h and the
// size w by h in EMU, then data, deflated when deflate.
func metafileBlip(t testing.TB, data []byte, w, h int32, emuW, emuH int32, deflate bool) []byte {
	t.Helper()
	stored := data
	if deflate {
		var b bytes.Buffer
		z := zlib.NewWriter(&b)
		_, _ = z.Write(data)
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		stored = b.Bytes()
	}
	h34 := make([]byte, metafileHeader)
	for i, v := range []int32{int32(len(data)), 0, 0, w, h, emuW, emuH, int32(len(stored))} {
		le.PutUint32(h34[4*i:], uint32(v))
	}
	h34[32], h34[33] = 0xFE, 0xFE // not compressed, no filter
	if deflate {
		h34[32] = 0
	}
	return slices.Concat(make([]byte, 16), h34, stored)
}

func TestBlipMetafile(t *testing.T) {
	t.Parallel()

	pict := slices.Concat([]byte{0, 0, 0, 0, 0, 0, 0, 72, 0, 144, 0x00, 0x11, 0x02, 0xFF, 0x0C, 0x00}, make([]byte, 26))
	for _, tt := range []struct {
		name string
		blip []byte
		typ  model.PictureType
		w, h int
	}{
		{"EMF deflated", rec(0x3D4, recBlipEMF, metafileBlip(t, testEMF(), 10, 10, 914400, 457200, true)), model.EMF, 96, 48},
		{"WMF", rec(0x216, recBlipWMF, metafileBlip(t, testWMF, 1440, 720, 914400, 457200, false)), model.WMF, 96, 48},
		{"WMF deflated, scaled down", rec(0x216, recBlipWMF, metafileBlip(t, testWMF, 144000, 72000, 914400, 457200, true)), model.WMF, 96, 48},
		{"PICT", rec(0x542, recBlipPICT, metafileBlip(t, pict, 144, 72, 0, 0, true)), model.PICT, 192, 96},
	} {
		r, _, _ := ReadRecord(tt.blip, 0)
		pic := Blip(r)
		if pic == nil || pic.Type != tt.typ || pic.PixelWidth != tt.w || pic.PixelHeight != tt.h {
			t.Errorf("%s: %+v", tt.name, pic)
		}
	}
	// A stream that does not inflate, and a header cut short.
	bad := metafileBlip(t, testEMF(), 10, 10, 1, 1, false)
	bad[16+32] = 0
	for _, blip := range [][]byte{rec(0x3D4, recBlipEMF, bad), rec(0x3D4, recBlipEMF, make([]byte, 40))} {
		r, _, _ := ReadRecord(blip, 0)
		if pic := Blip(r); pic != nil {
			t.Errorf("read %+v", pic)
		}
	}
}

func TestPlaceableTwips(t *testing.T) {
	t.Parallel()

	pic, err := model.DecodePicture(PlaceableTwips(testWMF, 2880, 1440))
	if err != nil || pic.Type != model.WMF || pic.PixelWidth != 192 || pic.PixelHeight != 96 {
		t.Errorf("%+v, %v", pic, err)
	}
	if got := PlaceableTwips(pic.Data, 1, 1); !bytes.Equal(got, pic.Data) {
		t.Error("a placeable header added twice")
	}
}
