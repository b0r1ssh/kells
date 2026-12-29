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
// it scales the luminance of the color in HLS space, whose values are whole
// numbers of 0 to 240 in Windows, and in Excel.
func Tint(c Color, t float64) Color {
	if t == 0 || math.IsNaN(t) {
		return c
	}
	t = max(-1, min(1, t))
	h, l, s := toHLS(c)
	if t < 0 {
		l = int(float64(l) * (1 + t))
	} else {
		l = int(float64(l)*(1-t)) + hlsMax - int(hlsMax*(1-t))
	}
	return fromHLS(h, l, s)
}

const hlsMax = 240

// toHLS returns the hue, the luminance and the saturation of c, from 0 to
// hlsMax, as ColorRGBToHLS of Windows rounds them.
func toHLS(c Color) (h, l, s int) {
	r, g, b := int(c>>16&0xFF), int(c>>8&0xFF), int(c&0xFF)
	hi, lo := max(r, g, b), min(r, g, b)
	sum, d := hi+lo, hi-lo
	l = (sum*hlsMax + 255) / (2 * 255)
	if d == 0 {
		return 0, l, 0
	}
	if l > hlsMax/2 {
		sum = 2*255 - sum
	}
	s = (d*hlsMax + sum/2) / sum
	from := func(v int) int { return ((hi-v)*(hlsMax/6) + d/2) / d }
	switch hi {
	case r:
		h = from(b) - from(g)
	case g:
		h = hlsMax/3 + from(r) - from(b)
	default:
		h = 2*hlsMax/3 + from(g) - from(r)
	}
	return (h + hlsMax) % hlsMax, l, s
}

// fromHLS returns the color of hue h, luminance l and saturation s, as
// ColorHLSToRGB of Windows.
func fromHLS(h, l, s int) Color {
	scale := func(v int) Color { return Color((v*255 + hlsMax/2) / hlsMax) }
	if s == 0 {
		return scale(l) * 0x010101
	}
	high := (l*(hlsMax+s) + hlsMax/2) / hlsMax
	if l > hlsMax/2 {
		high = l + s - (l*s+hlsMax/2)/hlsMax
	}
	low := 2*l - high
	between := func(h int) Color { return scale(low + ((high-low)*h+hlsMax/12)/(hlsMax/6)) }
	channel := func(h int) Color {
		switch h = (h + hlsMax) % hlsMax; {
		case h < hlsMax/6:
			return between(h)
		case h < hlsMax/2:
			return scale(high)
		case h < 2*hlsMax/3:
			return between(2*hlsMax/3 - h)
		}
		return scale(low)
	}
	return channel(h+hlsMax/3)<<16 | channel(h)<<8 | channel(h-hlsMax/3)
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

// Average returns the color between those of colors, which a gradient of them
// shows from afar.
func Average(colors []Color) Color {
	var avg Color
	for shift := 0; shift <= 16; shift += 8 {
		sum := len(colors) / 2
		for _, c := range colors {
			sum += int(c >> shift & 0xFF)
		}
		avg |= Color(sum/max(len(colors), 1)) << shift
	}
	return avg
}
