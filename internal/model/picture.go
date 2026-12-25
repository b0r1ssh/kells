package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// PictureType is the format of a picture.
type PictureType uint8

// The picture types.
const (
	PNG PictureType = iota
	JPEG
	GIF
	TIFF
	BMP
	WebP
	EMF // the metafile of Windows
	WMF // the older metafile of Windows
	// PICT is the metafile of the Mac, after the 512 bytes its file starts
	// with, which LibreOffice shows and Office no longer does: it leaves
	// the frame of the picture empty.
	PICT
)

// Extension returns the file extension of the pictures of type t.
func (t PictureType) Extension() string {
	switch t {
	case JPEG:
		return "jpeg"
	case GIF:
		return "gif"
	case TIFF:
		return "tiff"
	case BMP:
		return "bmp"
	case WebP:
		return "webp"
	case EMF:
		return "emf"
	case WMF:
		return "wmf"
	case PICT:
		return "pict"
	}
	return "png"
}

// MediaType returns the media type of the pictures of type t, as Office
// names those of metafiles.
func (t PictureType) MediaType() string {
	switch t {
	case EMF, WMF:
		return "image/x-" + t.Extension()
	}
	return "image/" + t.Extension()
}

// pictureTypes are the picture formats kells takes, by the name package
// image gives them.
var pictureTypes = map[string]PictureType{"png": PNG, "jpeg": JPEG, "gif": GIF, "tiff": TIFF, "bmp": BMP, "webp": WebP}

// ErrNotPicture is the error of data that is no picture of a format kells
// takes: PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT.
var ErrNotPicture = errors.New("not a PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT picture")

// Picture is a picture a file holds: its bytes, its type, and its size in
// pixels.
type Picture struct {
	Data                    []byte
	Type                    PictureType
	PixelWidth, PixelHeight int
}

// DecodePicture returns a copy of data, a PNG, JPEG, GIF, TIFF, BMP,
// WebP, EMF, WMF or PICT picture, with its type and its size in pixels,
// those of a metafile 96 an inch. A PICT picture takes the 512 bytes its
// file starts with, when it lacks them.
func DecodePicture(data []byte) (*Picture, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		if pic, ok := decodeMetafile(data); ok {
			return pic, nil
		}
		return nil, ErrNotPicture
	}
	t, ok := pictureTypes[kind]
	if !ok {
		return nil, fmt.Errorf("a %s picture: %w", kind, ErrNotPicture)
	}
	return &Picture{Data: bytes.Clone(data), Type: t, PixelWidth: cfg.Width, PixelHeight: cfg.Height}, nil
}

// Crop is how much of each edge of a picture its frame cuts off, in
// proportion to the width or the height of the picture: 0.1 cuts a tenth.
// A negative value adds an empty margin to that side.
type Crop struct {
	Left, Top, Right, Bottom float64
}

// MaxCrop bounds the margins of a crop readers keep, past which a picture
// shows no more: ten times its size.
const MaxCrop = 10

// SettleCrop leaves c as readers keep it: each side from -MaxCrop to 1,
// of a picture of which some shows, as Office shows it.
func SettleCrop(c *Crop) {
	for _, v := range []*float64{&c.Left, &c.Top, &c.Right, &c.Bottom} {
		if math.IsNaN(*v) {
			*v = 0
		}
		*v = min(max(*v, -MaxCrop), 1)
	}
	if c.Left+c.Right >= 1 {
		c.Left, c.Right = 0, 0
	}
	if c.Top+c.Bottom >= 1 {
		c.Top, c.Bottom = 0, 0
	}
}

// Transparency returns v, read from a file, as a transparency kept: from
// 0 to 1.
func Transparency(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	return min(max(v, 0), 1)
}

// NaturalSize returns the size of the picture as its file states it, in
// EMU: its pixels at the resolution of its file, 96 an inch when it states
// none, the bounds of an EMF picture in pixels at 96 an inch, the box of a
// placeable WMF one. The formats that crop a picture by lengths measure
// them on it, as LibreOffice does.
func (p *Picture) NaturalSize() (width, height int64) {
	dx, dy, ok := 96.0, 96.0, false
	d := p.Data
	switch p.Type {
	case EMF:
		// Its bounds, inclusive, in pixels 96 an inch, as LibreOffice
		// measures it.
		if len(d) >= 24 {
			l, t := int32(binary.LittleEndian.Uint32(d[8:])), int32(binary.LittleEndian.Uint32(d[12:]))
			r, b := int32(binary.LittleEndian.Uint32(d[16:])), int32(binary.LittleEndian.Uint32(d[20:]))
			if r >= l && b >= t {
				return int64(r-l+1) * Pixel, int64(b-t+1) * Pixel
			}
		}
	case WMF:
		// The box of a placeable metafile, in units of its own, so many an
		// inch.
		if len(d) >= 22 && bytes.HasPrefix(d, []byte{0xD7, 0xCD, 0xC6, 0x9A}) {
			l, t := int16(binary.LittleEndian.Uint16(d[6:])), int16(binary.LittleEndian.Uint16(d[8:]))
			r, b := int16(binary.LittleEndian.Uint16(d[10:])), int16(binary.LittleEndian.Uint16(d[12:]))
			if unit := float64(binary.LittleEndian.Uint16(d[14:])); unit > 0 && r != l && b != t {
				return int64(math.Round(math.Abs(float64(r-l)) / unit * Inch)), int64(math.Round(math.Abs(float64(b-t)) / unit * Inch))
			}
		}
	case PNG:
		var x, y float64
		if x, y, ok = pngDPI(d); ok {
			dx, dy = x, y
		}
	case JPEG:
		var x, y float64
		if x, y, ok = jfifDPI(d); ok {
			dx, dy = x, y
		}
	case BMP:
		if len(d) >= 14+40 {
			if px, py := int32(binary.LittleEndian.Uint32(d[38:])), int32(binary.LittleEndian.Uint32(d[42:])); px > 0 && py > 0 {
				dx, dy = float64(px)*0.0254, float64(py)*0.0254
			}
		}
	}
	return int64(math.Round(float64(p.PixelWidth) / dx * Inch)), int64(math.Round(float64(p.PixelHeight) / dy * Inch))
}

// pngDPI returns the resolution the pHYs chunk of the PNG picture d
// states, in pixels an inch.
func pngDPI(d []byte) (x, y float64, ok bool) {
	for off := 8; off+12 <= len(d); {
		n := int(binary.BigEndian.Uint32(d[off:]))
		typ := string(d[off+4 : off+8])
		if n < 0 || off+12+n > len(d) || typ == "IDAT" {
			return 0, 0, false
		}
		if typ == "pHYs" && n >= 9 {
			px, py := binary.BigEndian.Uint32(d[off+8:]), binary.BigEndian.Uint32(d[off+12:])
			if d[off+16] != 1 || px == 0 || py == 0 {
				return 0, 0, false // an aspect ratio only
			}
			return float64(px) * 0.0254, float64(py) * 0.0254, true
		}
		off += 12 + n
	}
	return 0, 0, false
}

// jfifDPI returns the resolution the JFIF header of the JPEG picture d
// states, in pixels an inch.
func jfifDPI(d []byte) (x, y float64, ok bool) {
	if len(d) < 18 || d[2] != 0xFF || d[3] != 0xE0 || string(d[6:11]) != "JFIF\x00" {
		return 0, 0, false
	}
	px, py := float64(binary.BigEndian.Uint16(d[14:])), float64(binary.BigEndian.Uint16(d[16:]))
	if px == 0 || py == 0 {
		return 0, 0, false
	}
	switch d[13] {
	case 1:
		return px, py, true
	case 2:
		return px * 2.54, py * 2.54, true
	}
	return 0, 0, false
}
