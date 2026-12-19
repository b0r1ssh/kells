package kells

import "github.com/b0r1ssh/kells/internal/model"

// Color is a color of red, green and blue.
type Color struct {
	R, G, B uint8
}

// RGB returns the color of red r, green g and blue b, from 0 to 255.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

// Hex returns the color in hexadecimal, as the files write colors:
// "C00000".
func (c Color) Hex() string { return model.Color(c.rgb()).Hex() }

// rgb returns c as 0xRRGGBB.
func (c Color) rgb() uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }
