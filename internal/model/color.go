package model

import (
	"math"
	"strconv"
)

// Color is a color as 0xRRGGBB.
type Color uint32

// Hex returns c as RRGGBB, in hexadecimal digits.
func (c Color) Hex() string {
	const digits = "0123456789ABCDEF"
	var b [6]byte
	for i := 5; i >= 0; i-- {
		b[i] = digits[c&0xF]
		c >>= 4
	}
	return string(b[:])
}

// ParseHex returns the color RRGGBB, in hexadecimal digits, and whether s is
// one.
func ParseHex(s string) (Color, bool) {
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	return Color(v), err == nil
}

// Linear returns v, a part of a color from 0 to 1, in linear light: sRGB
// decoded.
func Linear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// luminance returns how light c is, from 0 for black to 1 for white.
func (c Color) luminance() float64 {
	part := func(shift int) float64 { return Linear(float64(c>>shift&0xFF) / 255) }
	return 0.2126*part(16) + 0.7152*part(8) + 0.0722*part(0)
}

// Tint lightens c toward white by t, from 0 to 1, or darkens it toward
// black by -t, as SpreadsheetML tints colors ([ECMA-376] Part 1, 18.8.19):
// it scales the luminance of the color in HLS space, whose values Excel
// rounds to 240ths.
func Tint(c Color, t float64) Color {
	if t == 0 || math.IsNaN(t) {
		return c
	}
	const hlsMax = 240
	t = max(-1, min(1, t))
	h, l, s := toHLS(c)
	h, l, s = math.Round(h*hlsMax), math.Round(l*hlsMax), math.Round(s*hlsMax)
	if t < 0 {
		l = math.Round(l * (1 + t))
	} else {
		l = math.Round(l*(1-t) + hlsMax*t)
	}
	return fromHLS(h/hlsMax, l/hlsMax, s/hlsMax)
}

// toHLS returns the hue, from 0 to 1, the luminance and the saturation of
// c.
func toHLS(c Color) (h, l, s float64) {
	r, g, b := float64(c>>16&0xFF)/255, float64(c>>8&0xFF)/255, float64(c&0xFF)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	if hi == lo {
		return 0, l, 0
	}
	d := hi - lo
	if l < 0.5 {
		s = d / (hi + lo)
	} else {
		s = d / (2 - hi - lo)
	}
	switch hi {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, l, s
}

// fromHLS returns the color of hue h, luminance l and saturation s.
func fromHLS(h, l, s float64) Color {
	scale := func(v float64) Color { return Color(math.Round(max(0, min(1, v)) * 255)) }
	if s == 0 {
		v := scale(l)
		return v<<16 | v<<8 | v
	}
	q := l + s - l*s
	if l < 0.5 {
		q = l * (1 + s)
	}
	p := 2*l - q
	channel := func(t float64) Color {
		switch {
		case t < 0:
			t++
		case t > 1:
			t--
		}
		switch {
		case t < 1.0/6:
			return scale(p + (q-p)*6*t)
		case t < 0.5:
			return scale(q)
		case t < 2.0/3:
			return scale(p + (q-p)*(2.0/3-t)*6)
		}
		return scale(p)
	}
	return channel(h+1.0/3)<<16 | channel(h)<<8 | channel(h-1.0/3)
}

// Mix returns the color a pattern of fg over bg shows from afar, fg
// covering the part cover of the area.
func Mix(fg, bg Color, cover float64) Color {
	var c Color
	for shift := 0; shift <= 16; shift += 8 {
		f, b := float64(fg>>shift&0xFF), float64(bg>>shift&0xFF)
		c |= Color(math.Round(f*cover+b*(1-cover))) << shift
	}
	return c
}
