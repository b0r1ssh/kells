package kells

import "github.com/b0r1ssh/kells/internal/model"

// Color is a color of red, green and blue. One that the ThemeColor of a file
// returns, or that is read where the file takes it from its theme, is linked to
// that color of the theme: what it is set to follows SetThemeColor. In a file
// whose theme gives another color for its link, it is set as it shows, without
// it. Two colors that show alike differ when they are not linked alike: compare
// their Hex.
type Color struct {
	R, G, B uint8
	linked  model.Color // the color with its link, 0 for none
}

// RGB returns the color of red r, green g and blue b, from 0 to 255.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

// colorOf returns c, a color of a model.
func colorOf(c model.Color) Color {
	rgb := RGB(uint8(c>>16), uint8(c>>8), uint8(c))
	if _, linked := c.Link(); linked {
		rgb.linked = c
	}
	return rgb
}

// model returns c as a color of a model, linked unless its parts were changed.
func (c Color) model() model.Color {
	rgb := model.Color(c.R)<<16 | model.Color(c.G)<<8 | model.Color(c.B)
	if c.linked.RGB() == rgb {
		return c.linked
	}
	return rgb
}

// Hex returns the color in hexadecimal, as the files write colors:
// "C00000".
func (c Color) Hex() string { return c.model().Hex() }

// Lighter returns the color made lighter by the part by of the way to white,
// from 0 to 1, as the menus of Office do: 0.4 for "Lighter 40%". A color
// linked to the theme stays linked, as this variant of it.
func (c Color) Lighter(by float64) Color { return colorOf(c.model().Vary(max(by, 0))) }

// Darker returns the color made darker by the part by of the way to black, as
// Lighter makes it lighter: 0.25 for "Darker 25%".
func (c Color) Darker(by float64) Color { return colorOf(c.model().Vary(-max(by, 0))) }

// Theme returns the color of the theme that c is linked to, as it is or as a
// variant of it, and false for a color that is not linked.
func (c Color) Theme() (ThemeColor, bool) {
	l, linked := c.model().Link()
	return ThemeColor(l.To), linked
}
