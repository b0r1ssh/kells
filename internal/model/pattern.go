package model

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
)

// Pattern is a preset pattern of Office: a tile of 8 by 8 pixels repeated
// over the shape, its pixels drawn in the foreground or the background of
// its fill. They are those of DrawingML, in its order.
type Pattern uint8

// The patterns. Office shows all but six of them: the plain horizontal,
// vertical and diagonal lines, the cross and the diagonal cross come from
// older versions.
const (
	Percent5Pattern Pattern = iota
	Percent10Pattern
	Percent20Pattern
	Percent25Pattern
	Percent30Pattern
	Percent40Pattern
	Percent50Pattern
	Percent60Pattern
	Percent70Pattern
	Percent75Pattern
	Percent80Pattern
	Percent90Pattern
	HorizontalPattern
	VerticalPattern
	LightHorizontalPattern
	LightVerticalPattern
	DarkHorizontalPattern
	DarkVerticalPattern
	NarrowHorizontalPattern
	NarrowVerticalPattern
	DashedHorizontalPattern
	DashedVerticalPattern
	CrossPattern
	DownwardDiagonalPattern
	UpwardDiagonalPattern
	LightDownwardDiagonalPattern
	LightUpwardDiagonalPattern
	DarkDownwardDiagonalPattern
	DarkUpwardDiagonalPattern
	WideDownwardDiagonalPattern
	WideUpwardDiagonalPattern
	DashedDownwardDiagonalPattern
	DashedUpwardDiagonalPattern
	DiagonalCrossPattern
	SmallCheckerBoardPattern
	LargeCheckerBoardPattern
	SmallGridPattern
	LargeGridPattern
	DottedGridPattern
	SmallConfettiPattern
	LargeConfettiPattern
	HorizontalBrickPattern
	DiagonalBrickPattern
	SolidDiamondPattern
	OutlinedDiamondPattern
	DottedDiamondPattern
	PlaidPattern
	SpherePattern
	WeavePattern
	DivotPattern
	ShinglePattern
	WavePattern
	TrellisPattern
	ZigZagPattern

	// Patterns is the number of patterns.
	Patterns int = iota
)

// patterns holds the name Office shows of each pattern and its pixels: a
// byte a row, from the top, its first pixel in its highest bit, a set bit
// drawn in the foreground. Those of the patterns Office shows are the
// bitmaps PowerPoint writes in .ppt files, but for the checker boards,
// grids, diamonds, sphere, shingle and trellis, which kells draws, as it
// does the six older patterns.
var patterns = [Patterns]struct {
	name string
	bits [8]uint8
}{
	{"5%", [8]uint8{0x80, 0x00, 0x00, 0x00, 0x08, 0x00, 0x00, 0x00}},
	{"10%", [8]uint8{0x80, 0x00, 0x08, 0x00, 0x80, 0x00, 0x08, 0x00}},
	{"20%", [8]uint8{0x88, 0x00, 0x22, 0x00, 0x88, 0x00, 0x22, 0x00}},
	{"25%", [8]uint8{0x88, 0x22, 0x88, 0x22, 0x88, 0x22, 0x88, 0x22}},
	{"30%", [8]uint8{0xAA, 0x44, 0xAA, 0x11, 0xAA, 0x44, 0xAA, 0x11}},
	{"40%", [8]uint8{0xAA, 0x55, 0xAA, 0x51, 0xAA, 0x55, 0xAA, 0x15}},
	{"50%", [8]uint8{0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55}},
	{"60%", [8]uint8{0xEE, 0x55, 0xBB, 0x55, 0xEE, 0x55, 0xBB, 0x55}},
	{"70%", [8]uint8{0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD, 0x77, 0xDD}},
	{"75%", [8]uint8{0x77, 0xFF, 0xDD, 0xFF, 0x77, 0xFF, 0xDD, 0xFF}},
	{"80%", [8]uint8{0xEF, 0xFF, 0xFE, 0xFF, 0xEF, 0xFF, 0xFE, 0xFF}},
	{"90%", [8]uint8{0xFF, 0xFF, 0xFF, 0xF7, 0xFF, 0xFF, 0xFF, 0x7F}},
	{"Horizontal", [8]uint8{0xFF, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}},
	{"Vertical", [8]uint8{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}},
	{"Light horizontal", [8]uint8{0xFF, 0x00, 0x00, 0x00, 0xFF, 0x00, 0x00, 0x00}},
	{"Light vertical", [8]uint8{0x88, 0x88, 0x88, 0x88, 0x88, 0x88, 0x88, 0x88}},
	{"Dark horizontal", [8]uint8{0xFF, 0xFF, 0x00, 0x00, 0xFF, 0xFF, 0x00, 0x00}},
	{"Dark vertical", [8]uint8{0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC, 0xCC}},
	{"Narrow horizontal", [8]uint8{0xFF, 0x00, 0xFF, 0x00, 0xFF, 0x00, 0xFF, 0x00}},
	{"Narrow vertical", [8]uint8{0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55}},
	{"Dashed horizontal", [8]uint8{0xF0, 0x00, 0x00, 0x00, 0x0F, 0x00, 0x00, 0x00}},
	{"Dashed vertical", [8]uint8{0x80, 0x80, 0x80, 0x80, 0x08, 0x08, 0x08, 0x08}},
	{"Cross", [8]uint8{0x08, 0x08, 0x08, 0xFF, 0x08, 0x08, 0x08, 0x08}},
	{"Downward diagonal", [8]uint8{0x80, 0x40, 0x20, 0x10, 0x08, 0x04, 0x02, 0x01}},
	{"Upward diagonal", [8]uint8{0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40, 0x80}},
	{"Light downward diagonal", [8]uint8{0x88, 0x44, 0x22, 0x11, 0x88, 0x44, 0x22, 0x11}},
	{"Light upward diagonal", [8]uint8{0x11, 0x22, 0x44, 0x88, 0x11, 0x22, 0x44, 0x88}},
	{"Dark downward diagonal", [8]uint8{0xCC, 0x66, 0x33, 0x99, 0xCC, 0x66, 0x33, 0x99}},
	{"Dark upward diagonal", [8]uint8{0x33, 0x66, 0xCC, 0x99, 0x33, 0x66, 0xCC, 0x99}},
	{"Wide downward diagonal", [8]uint8{0xC1, 0xE0, 0x70, 0x38, 0x1C, 0x0E, 0x07, 0x83}},
	{"Wide upward diagonal", [8]uint8{0x83, 0x07, 0x0E, 0x1C, 0x38, 0x70, 0xE0, 0xC1}},
	{"Dashed downward diagonal", [8]uint8{0x00, 0x00, 0x88, 0x44, 0x22, 0x11, 0x00, 0x00}},
	{"Dashed upward diagonal", [8]uint8{0x00, 0x00, 0x11, 0x22, 0x44, 0x88, 0x00, 0x00}},
	{"Diagonal cross", [8]uint8{0x81, 0x42, 0x24, 0x18, 0x18, 0x24, 0x42, 0x81}},
	{"Small checker board", [8]uint8{0xCC, 0xCC, 0x33, 0x33, 0xCC, 0xCC, 0x33, 0x33}},
	{"Large checker board", [8]uint8{0xF0, 0xF0, 0xF0, 0xF0, 0x0F, 0x0F, 0x0F, 0x0F}},
	{"Small grid", [8]uint8{0xFF, 0x88, 0x88, 0x88, 0xFF, 0x88, 0x88, 0x88}},
	{"Large grid", [8]uint8{0xFF, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80}},
	{"Dotted grid", [8]uint8{0xAA, 0x00, 0x80, 0x00, 0x80, 0x00, 0x80, 0x00}},
	{"Small confetti", [8]uint8{0x80, 0x08, 0x40, 0x02, 0x10, 0x01, 0x20, 0x04}},
	{"Large confetti", [8]uint8{0xB1, 0x30, 0x03, 0x1B, 0xD8, 0xC0, 0x0C, 0x8D}},
	{"Horizontal brick", [8]uint8{0xFF, 0x80, 0x80, 0x80, 0xFF, 0x08, 0x08, 0x08}},
	{"Diagonal brick", [8]uint8{0x01, 0x02, 0x04, 0x08, 0x18, 0x24, 0x42, 0x81}},
	{"Solid diamond", [8]uint8{0x10, 0x38, 0x7C, 0xFE, 0x7C, 0x38, 0x10, 0x00}},
	{"Outlined diamond", [8]uint8{0x80, 0x41, 0x22, 0x14, 0x08, 0x14, 0x22, 0x41}},
	{"Dotted diamond", [8]uint8{0x80, 0x00, 0x22, 0x00, 0x08, 0x00, 0x22, 0x00}},
	{"Plaid", [8]uint8{0xAA, 0x55, 0xAA, 0x55, 0xF0, 0xF0, 0xF0, 0xF0}},
	{"Sphere", [8]uint8{0x3C, 0x4E, 0x8F, 0x9F, 0xFF, 0xFF, 0x7E, 0x3C}},
	{"Weave", [8]uint8{0x88, 0x54, 0x22, 0x45, 0x88, 0x14, 0x22, 0x51}},
	{"Divot", [8]uint8{0x00, 0x10, 0x08, 0x10, 0x00, 0x80, 0x01, 0x80}},
	{"Shingle", [8]uint8{0x03, 0x84, 0x48, 0x30, 0x0C, 0x02, 0x01, 0x01}},
	{"Wave", [8]uint8{0x00, 0x18, 0x25, 0xC0, 0x00, 0x18, 0x25, 0xC0}},
	{"Trellis", [8]uint8{0x99, 0xFF, 0x66, 0xFF, 0x99, 0xFF, 0x66, 0xFF}},
	{"Zig zag", [8]uint8{0x81, 0x42, 0x24, 0x18, 0x81, 0x42, 0x24, 0x18}},
}

// String returns the name Office shows of the pattern: "5%", "Light
// horizontal"...
func (p Pattern) String() string {
	if int(p) >= Patterns {
		return "pattern"
	}
	return patterns[p].name
}

// Bits returns the pixels of the pattern: a byte a row, from the top, its
// first pixel in its highest bit, a set bit drawn in the foreground. Those
// of an unknown pattern are those of the first.
func (p Pattern) Bits() [8]uint8 {
	if int(p) >= Patterns {
		p = 0
	}
	return patterns[p].bits
}

// PatternOf returns the pattern whose pixels are bits, as Bits gives them.
func PatternOf(bits [8]uint8) (Pattern, bool) {
	for i, pt := range patterns {
		if pt.bits == bits {
			return Pattern(i), true
		}
	}
	return 0, false
}

// PatternNamed returns the pattern called name, as String gives it,
// whatever its case.
func PatternNamed(name string) (Pattern, bool) {
	for i, pt := range patterns {
		if strings.EqualFold(pt.name, name) {
			return Pattern(i), true
		}
	}
	return 0, false
}

// A PatternFill fills a shape with a pattern, its pixels in its foreground
// over its background.
type PatternFill struct {
	Pattern                Pattern
	Foreground, Background Color
}

// A PictureFill fills a shape with a picture, stretched over it, or tiled
// at its own size from its top left corner.
type PictureFill struct {
	Picture *Picture
	Tiled   bool
}

// FilledPicture returns the picture that fills f, nil for none.
func (f *Filling) FilledPicture() *Picture {
	if !f.HasFill || f.FillPicture == nil {
		return nil
	}
	return f.FillPicture.Picture
}

// Tile returns the tile of p, as LibreOffice writes a pattern of Office: a
// PNG picture of 8 by 8 pixels in its two colors.
func (p PatternFill) Tile() *Picture {
	rgb := func(c Color) color.RGBA { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xFF} }
	fg, bg := rgb(p.Foreground), rgb(p.Background)
	m := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y, row := range p.Pattern.Bits() {
		for x := range 8 {
			c := bg
			if row&(0x80>>x) != 0 {
				c = fg
			}
			m.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m) // to memory: it cannot fail
	return &Picture{Type: PNG, Data: b.Bytes(), PixelWidth: 8, PixelHeight: 8}
}

// PatternTile returns the pattern the picture pic paints when it is the
// tile of one: 8 by 8 opaque pixels of two colors, either of which may
// draw the pattern. The one that is fg goes first, linked as fg is, then the
// darker one, as patterns mostly are: a pattern and its negative look the same
// in swapped colors.
func PatternTile(pic *Picture, fg Opt[Color]) (*PatternFill, bool) {
	if pic == nil || pic.PixelWidth != 8 || pic.PixelHeight != 8 || pic.Type != PNG && pic.Type != BMP && pic.Type != GIF {
		return nil, false
	}
	m, _, err := image.Decode(bytes.NewReader(pic.Data))
	if err != nil {
		return nil, false
	}
	var colors []Color
	var bits [8]uint8 // the pixels of the first color
	b := m.Bounds()
	for y := range 8 {
		for x := range 8 {
			c := color.NRGBAModel.Convert(m.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A != 0xFF {
				return nil, false // a picture of transparent pixels, not a pattern kells writes back as one
			}
			v := Color(c.R)<<16 | Color(c.G)<<8 | Color(c.B)
			i := 0
			for i < len(colors) && colors[i] != v {
				i++
			}
			if i == len(colors) {
				if i == 2 {
					return nil, false
				}
				colors = append(colors, v)
			}
			if i == 0 {
				bits[y] |= 0x80 >> x
			}
		}
	}
	if len(colors) != 2 {
		return nil, false
	}
	luma := func(c Color) int { return 299*int(c>>16&0xFF) + 587*int(c>>8&0xFF) + 114*int(c&0xFF) }
	var best *PatternFill
	for i, c := range colors {
		on := bits
		if i == 1 {
			for y := range on {
				on[y] = ^on[y]
			}
		}
		p, ok := PatternOf(on)
		if !ok {
			continue
		}
		f := &PatternFill{Pattern: p, Foreground: c, Background: colors[1-i]}
		switch {
		case fg.Set && c == fg.Value.RGB():
			f.Foreground = fg.Value
			return f, true
		case best == nil, !fg.Set && luma(c) < luma(best.Foreground):
			best = f
		}
	}
	return best, best != nil
}
