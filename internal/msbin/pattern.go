package msbin

import (
	"bytes"
	"image"
	imagecolor "image/color"
	"image/png"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The fills of a picture: of a pattern, of PowerPoint's name, and the
// types of fills of patterns, of tiled pictures and of pictures.
const (
	PropFillBlipName = 0x0187 // PowerPoint names its patterns as it shows them: "5%"...
	fillPattern      = 1
	fillTexture      = 2
	fillPicture      = 3
)

// fillOf returns the fill of the picture of type typ the shape of props
// has, its picture from blip: a pattern in the color fill over the back
// color, or a picture, tiled or stretched; neither without a picture, or
// for a pattern kells does not know.
func fillOf(typ uint32, val func(uint16, uint32) uint32, props map[uint16]Prop, scheme []model.Color, fill model.Color,
	blip func(int) *model.Picture) (*model.PatternFill, *model.PictureFill) {
	var pic *model.Picture
	if p, ok := props[PropFillBlip]; ok && p.Complex == nil && blip != nil {
		pic = blip(int(p.Value))
	}
	if typ != fillPattern {
		if p, ok := model.PatternTile(pic, model.Opt[model.Color]{}); ok && typ == fillTexture {
			return p, nil // the tile of a pattern, as LibreOffice writes one
		}
		if pic == nil {
			return nil, nil
		}
		return nil, &model.PictureFill{Picture: pic, Tiled: typ == fillTexture}
	}
	named, isNamed := model.PatternNamed(props[PropFillBlipName].Text())
	pattern, ok := named, isNamed
	if bits, tile := PatternBits(pic); tile && (!isNamed || named.Bits() != bits) {
		pattern, ok = model.PatternOf(bits)
		if !ok && isNamed {
			pattern, ok = named, true
		}
	}
	if !ok {
		return nil, nil
	}
	return &model.PatternFill{Pattern: pattern, Foreground: fill, Background: Color(val(PropFillBackColor, 0xFFFFFF), props, scheme)}, nil
}

// PatternBits returns the pixels of the tile of a pattern, pic, of 8 by 8
// pixels, as model.Pattern.Bits gives them: as LibreOffice reads it, its
// black pixels show the background, the others the foreground.
func PatternBits(pic *model.Picture) (bits [8]uint8, ok bool) {
	if pic == nil || pic.PixelWidth != 8 || pic.PixelHeight != 8 {
		return bits, false
	}
	set := func(x, y int, on bool) {
		if on {
			bits[y] |= 0x80 >> x
		}
	}
	switch pic.Type {
	case model.PNG:
		m, err := png.Decode(bytes.NewReader(pic.Data))
		if err != nil {
			return bits, false
		}
		b := m.Bounds()
		for y := range 8 {
			for x := range 8 {
				r, g, bl, _ := m.At(b.Min.X+x, b.Min.Y+y).RGBA()
				set(x, y, r|g|bl != 0)
			}
		}
		return bits, true
	case model.BMP:
		return dibBits(pic.Data)
	}
	return bits, false
}

// PatternPicture returns the tile of the pattern p as PatternBits reads
// it, and as Word paints it in the colors of a VML fill: 8 by 8 pixels of
// one bit, white where the foreground shows, black where the background
// does.
func PatternPicture(p model.Pattern) *model.Picture {
	m := image.NewPaletted(image.Rect(0, 0, 8, 8), imagecolor.Palette{imagecolor.Black, imagecolor.White})
	for y, row := range p.Bits() {
		for x := range 8 {
			if row&(0x80>>x) != 0 {
				m.SetColorIndex(x, y, 1)
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m) // to memory: it cannot fail
	return &model.Picture{Type: model.PNG, Data: b.Bytes(), PixelWidth: 8, PixelHeight: 8}
}

// dibBits reads PatternBits from a .bmp file of an uncompressed bitmap of
// 8 by 8 pixels, of 1 to 8 bits a pixel with a palette, or of 24 or 32
// bits.
func dibBits(bmp []byte) (bits [8]uint8, ok bool) {
	const file = 14 // BITMAPFILEHEADER
	if len(bmp) < file+40 {
		return bits, false
	}
	d := bmp[file:]
	size, h := int(binx.U32(d, 0)), int(int32(binx.U32(d, 8)))
	depth, compression, used := int(binx.U16(d, 14)), binx.U32(d, 16), int(binx.U32(d, 32))
	topDown := h < 0
	if size < 40 || size > len(d) || compression != 0 || int32(binx.U32(d, 4)) != 8 || h != 8 && h != -8 {
		return bits, false
	}
	var palette [][3]byte
	switch depth {
	case 1, 2, 4, 8:
		n := used
		if n == 0 || n > 1<<depth {
			n = 1 << depth
		}
		if size+4*n > len(d) {
			return bits, false
		}
		for i := range n {
			e := d[size+4*i:]
			palette = append(palette, [3]byte{e[0], e[1], e[2]})
		}
	case 24, 32:
	default:
		return bits, false
	}
	stride := (8*depth + 31) / 32 * 4
	at := int(binx.U32(bmp, 10)) // where the pixels start in the file
	if at < file || at+stride*8 > len(bmp) {
		return bits, false
	}
	for y := range 8 {
		row := bmp[at+y*stride:]
		top := 7 - y // the rows go up
		if topDown {
			top = y
		}
		for x := range 8 {
			var c [3]byte
			if depth >= 24 {
				o := x * depth / 8
				c = [3]byte{row[o], row[o+1], row[o+2]}
			} else {
				bit := x * depth
				i := int(row[bit/8]>>(8-depth-bit%8)) & (1<<depth - 1)
				if i >= len(palette) {
					return bits, false
				}
				c = palette[i]
			}
			if c != ([3]byte{}) {
				bits[top] |= 0x80 >> x
			}
		}
	}
	return bits, true
}
