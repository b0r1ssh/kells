package msbin

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"

	"github.com/b0r1ssh/kells/internal/binx"
)

// The OfficeArtBlip records of metafiles.
const (
	recBlipEMF  = 0xF01A
	recBlipWMF  = 0xF01B
	recBlipPICT = 0xF01C
)

// maxMetafile is the size of the largest metafile inflated, far more than
// the pictures of office files hold.
const maxMetafile = 64 << 20

// metafileHeader is the size of an OfficeArtMetafileHeader.
const metafileHeader = 34

// metafile returns the metafile of the OfficeArtBlip record b of an EMF,
// WMF or PICT picture: after its ids, two when its instance is odd, its
// header, then its bytes, deflated unless the header says otherwise; a WMF
// picture with the placeable header OfficeArt drops. Nil for a metafile
// that does not inflate ([MS-ODRAW] 2.2.24 to 2.2.26, 2.2.31).
func metafile(b Record) []byte {
	ids := 16 * (1 + int(b.Instance&1))
	if len(b.Data) < ids+metafileHeader {
		return nil
	}
	h, data := b.Data[ids:ids+metafileHeader], b.Data[ids+metafileHeader:]
	if n := int64(binx.U32(h, 28)); n < int64(len(data)) { // cbSave
		data = data[:n]
	}
	if h[32] == 0 { // DEFLATE
		if data = inflate(data, int64(binx.U32(h, 0))); data == nil {
			return nil
		}
	}
	if b.Type == recBlipWMF {
		data = placeable(data, h)
	}
	return data
}

// inflate returns the zlib data b inflated, of size bytes as its header
// says, nil for data that does not inflate. A stream cut short once it
// gave the bytes it states, as some files hold, is whole enough.
func inflate(b []byte, size int64) []byte {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	defer func() { _ = r.Close() }() // a reader of memory has nothing to report
	limit := int64(maxMetafile)
	if size > 0 {
		limit = min(size, limit)
	}
	out, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil && int64(len(out)) != size || len(out) == 0 {
		return nil
	}
	return out
}

// placeable returns the WMF picture data with a placeable header, built
// from the bounds of the metafile header h and its size in EMU, unless it
// has one: without it, office suites do not know how large it is.
func placeable(data, h []byte) []byte {
	if len(data) >= 4 && binx.U32(data, 0) == 0x9AC6CDD7 {
		return data
	}
	l, t, r, b := int64(binx.I32(h, 4)), int64(binx.I32(h, 8)), int64(binx.I32(h, 12)), int64(binx.I32(h, 16))
	inch := int64(1440)
	if w, emu := r-l, int64(binx.I32(h, 20)); w > 0 && emu > 0 {
		inch = int64(math.Round(float64(w) * 914400 / float64(emu)))
	}
	// The header holds 16-bit values: large bounds are scaled down.
	k := int64(1)
	for _, v := range []int64{l, t, r, b, inch} {
		if a := max(v, -v); a > 0x7FFF {
			k = max(k, (a+0x7FFE)/0x7FFF)
		}
	}
	hdr := make([]byte, 22, 22+len(data))
	le.PutUint32(hdr, 0x9AC6CDD7)
	for i, v := range []int64{l, t, r, b} {
		le.PutUint16(hdr[6+2*i:], uint16(int16(v/k)))
	}
	le.PutUint16(hdr[14:], uint16(min(max(inch/k, 1), 0xFFFF)))
	var sum uint16
	for i := 0; i < 20; i += 2 {
		sum ^= le.Uint16(hdr[i:])
	}
	le.PutUint16(hdr[20:], sum)
	return append(hdr, data...)
}

// PlaceableTwips returns the WMF picture data with a placeable header, of
// width w and height h in twips, unless it has one.
func PlaceableTwips(data []byte, w, h int64) []byte {
	hdr := make([]byte, metafileHeader)
	le.PutUint32(hdr[12:], uint32(int32(w)))
	le.PutUint32(hdr[16:], uint32(int32(h)))
	le.PutUint32(hdr[20:], uint32(int32(w*635))) // in EMU
	le.PutUint32(hdr[24:], uint32(int32(h*635)))
	return placeable(data, hdr)
}
