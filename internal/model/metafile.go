package model

import (
	"bytes"
	"encoding/binary"
	"math"
)

var le, be = binary.LittleEndian, binary.BigEndian

// decodeMetafile returns a copy of data, an EMF, WMF or PICT picture, with
// its type and its size in pixels, 96 an inch; false for data of none of
// them.
func decodeMetafile(data []byte) (*Picture, bool) {
	var (
		t    PictureType
		w, h float64
		ok   bool
	)
	switch {
	case len(data) >= 88 && le.Uint32(data) == 1 && string(data[40:44]) == " EMF":
		t, ok = EMF, true
		w, h = emfSize(data)
	case len(data) >= 40 && le.Uint32(data) == wmfPlaceable:
		t, ok = WMF, wmfHeader(data[22:])
		w, h = placeableSize(data)
	case wmfHeader(data):
		t, ok = WMF, true
		w, h = windowSize(data)
	case pictAt(data):
		t, ok, data = PICT, true, append(make([]byte, pictHeader), data...)
		w, h = pictSize(data[pictHeader:])
	case len(data) > pictHeader && pictAt(data[pictHeader:]):
		t, ok = PICT, true
		w, h = pictSize(data[pictHeader:])
	}
	if !ok {
		return nil, false
	}
	px := func(v float64) int {
		if math.IsNaN(v) || v < 1 {
			return 96 // an inch, for a metafile that does not say its size
		}
		return int(math.Round(min(v, 1<<20)))
	}
	return &Picture{Data: bytes.Clone(data), Type: t, PixelWidth: px(w), PixelHeight: px(h)}, true
}

// emfSize returns the size of the EMF picture b: that of the frame of its
// header, in hundredths of a millimetre, or else of its bounds, in pixels
// ([MS-EMF] 2.2.9).
func emfSize(b []byte) (w, h float64) {
	frame := func(at int) float64 { return float64(int32(le.Uint32(b[at+8:]))) - float64(int32(le.Uint32(b[at:]))) }
	w, h = frame(24)*Millimeter/(100*Pixel), frame(28)*Millimeter/(100*Pixel)
	if w < 1 || h < 1 {
		w, h = frame(8)+1, frame(12)+1
	}
	return w, h
}

// wmfPlaceable is the key a WMF picture with a placeable header starts
// with: its bounds and how many of their units an inch holds.
const wmfPlaceable = 0x9AC6CDD7

// wmfHeader reports whether b starts with the header of a WMF picture: in
// memory or on disk, of 9 words, of version 1 or 3 ([MS-WMF] 2.3.2.2).
func wmfHeader(b []byte) bool {
	if len(b) < 18 {
		return false
	}
	v := le.Uint16(b[4:])
	return (le.Uint16(b) == 1 || le.Uint16(b) == 2) && le.Uint16(b[2:]) == 9 && (v == 0x0100 || v == 0x0300)
}

// placeableSize returns the size of the WMF picture b, from the bounds of
// its placeable header and the units an inch holds.
func placeableSize(b []byte) (w, h float64) {
	inch := float64(le.Uint16(b[14:]))
	if inch == 0 {
		inch = 1440
	}
	side := func(at int) float64 {
		return math.Abs(float64(int16(le.Uint16(b[at+4:]))) - float64(int16(le.Uint16(b[at:]))))
	}
	return side(6) * 96 / inch, side(8) * 96 / inch
}

// windowSize returns the size of the WMF picture b without placeable
// header: that of the window its records set, in twips as Word takes it;
// nothing when they set none.
func windowSize(b []byte) (w, h float64) {
	const setWindowExt = 0x020C
	for at, n := 18, 0; at+10 <= len(b) && n < 1000; n++ {
		size := int(le.Uint32(b[at:]))
		if le.Uint16(b[at+4:]) == setWindowExt {
			return math.Abs(float64(int16(le.Uint16(b[at+8:])))) * 96 / 1440, math.Abs(float64(int16(le.Uint16(b[at+6:])))) * 96 / 1440
		}
		if size < 3 || size > (len(b)-at)/2 {
			break
		}
		at += 2 * size
	}
	return 0, 0
}

// pictHeader is the number of bytes a PICT file starts with, which
// programs use as they please.
const pictHeader = 512

// pictAt reports whether b starts with a PICT picture: its size and its
// frame, then the opcode of its version, 1, or 2 and that of its header.
func pictAt(b []byte) bool {
	return len(b) >= 40 && (bytes.Equal(b[10:16], []byte{0x00, 0x11, 0x02, 0xFF, 0x0C, 0x00}) || b[10] == 0x11 && b[11] == 0x01)
}

// pictSize returns the size of the PICT picture b, its frame, 72 points an
// inch.
func pictSize(b []byte) (w, h float64) {
	side := func(at int) float64 {
		return math.Abs(float64(int16(be.Uint16(b[at+4:]))) - float64(int16(be.Uint16(b[at:]))))
	}
	return side(4) * 96 / 72, side(2) * 96 / 72
}
