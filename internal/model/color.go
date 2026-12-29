package model

import (
	"math"
	"strconv"
)

// Color is a color as it shows, 0xRRGGBB, and above it the link it may have
// to a color of the theme of its file: see Link. Two colors that show alike
// differ when only one of them is linked, or by their links.
type Color uint64

// ColorLink links a color to one of the theme of its file: it is that color,
// or a variant of it, and changes with it.
type ColorLink struct {
	To     ThemeColor
	Change ColorChange
	Amount int // of the change, in 100,000ths
}

// ColorChange is how the variant of a color is made of it.
type ColorChange uint8

// The changes. Lighter and Darker are those of the menus of Office, in the
// luminance of the color: Lighter brings it nearer to that of white by the
// amount, Darker nearer to that of black. Tinted and Shaded are those of
// DrawingML, which the outlines of new shapes have, in the light the color
// gives off: a part of it, the amount, mixed with white or with black.
const (
	Unchanged ColorChange = iota
	Lighter
	Darker
	Tinted
	Shaded
)

// Whole is the amount of a change that is all of it.
const Whole = 100000

// Where a Color holds its link, above its 24 bits of red, green and blue: the
// color of the theme, from 1, in 4 bits; the change, in 3; its amount, in 17.
const (
	rgbBits     = 24
	changeShift = rgbBits + 4
	amountShift = changeShift + 3
)

// RGB returns c as it shows, without its link.
func (c Color) RGB() Color { return c & (1<<rgbBits - 1) }

// Linked returns c as it shows, linked by l.
func (c Color) Linked(l ColorLink) Color {
	if l.Change == Unchanged {
		l.Amount = 0
	}
	return c.RGB() | Color(l.To+1)<<rgbBits | Color(l.Change)<<changeShift | Color(l.Amount)<<amountShift
}

// Link returns the link of c, and whether it has one.
func (c Color) Link() (ColorLink, bool) {
	if c == c.RGB() {
		return ColorLink{}, false
	}
	return ColorLink{To: ThemeColor(c>>rgbBits&0xF) - 1, Change: ColorChange(c >> changeShift & 7), Amount: int(c >> amountShift)}, true
}

// nearness is how far apart, in each of the red, the green and the blue, office
// suites round the variant of a color: Excel, whose arithmetic is in whole
// numbers, strays the most.
const nearness = 6

// Near reports whether c shows as to, but for how office suites round the
// variants of a color.
func (c Color) Near(to Color) bool {
	for shift := 0; shift <= 16; shift += 8 {
		if d := int(to>>shift&0xFF) - int(c>>shift&0xFF); max(d, -d) > nearness {
			return false
		}
	}
	return true
}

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

// gamma is Linear the other way: it returns v, in linear light, as a part of
// an sRGB color.
func gamma(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// Parts are the red, the green and the blue of a color, from 0 to 1.
type Parts [3]float64

// Parts returns those of c.
func (c Color) Parts() Parts {
	return Parts{float64(c>>16&0xFF) / 255, float64(c>>8&0xFF) / 255, float64(c&0xFF) / 255}
}

// Color returns the color of p, its parts brought between 0 and 1.
func (p Parts) Color() Color {
	to := func(v float64) Color { return Color(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return to(p[0])<<16 | to(p[1])<<8 | to(p[2])
}

// Tint mixes p with white, p being the part f of the light, and Shade with
// black, as DrawingML does.
func (p Parts) Tint(f float64) Parts {
	for i, v := range p {
		p[i] = gamma(1 - (1-Linear(v))*f)
	}
	return p
}

// Shade is Tint with black.
func (p Parts) Shade(f float64) Parts {
	for i, v := range p {
		p[i] = gamma(Linear(v) * f)
	}
	return p
}

// HSL returns the hue of p, from 0 to 360, its saturation and its luminance.
func (p Parts) HSL() (h, s, l float64) {
	r, g, b := p[0], p[1], p[2]
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d <= 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

// FromHSL returns the parts of the color of hue h, saturation s and luminance
// l, those two brought between 0 and 1.
func FromHSL(h, s, l float64) Parts {
	s, l = math.Max(0, math.Min(1, s)), math.Max(0, math.Min(1, l))
	ch := (1 - math.Abs(2*l-1)) * s
	xc := ch * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - ch/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = ch, xc
	case h < 120:
		r, g = xc, ch
	case h < 180:
		g, b = ch, xc
	case h < 240:
		g, b = xc, ch
	case h < 300:
		r, b = xc, ch
	default:
		r, b = ch, xc
	}
	return Parts{r + m, g + m, b + m}
}

// Changed returns c changed by amount, in 100,000ths, as PowerPoint rounds it:
// Word is up to a unit apart, and Excel a few, see Tint. A color linked to one
// of the theme, but not to a variant of it, stays linked as this variant.
func (c Color) Changed(change ColorChange, amount int) Color {
	if change <= Darker && amount == 0 || change > Darker && amount == Whole {
		return c // all of it
	}
	f, p := float64(amount)/Whole, c.Parts()
	switch change {
	case Lighter, Darker:
		h, s, l := p.HSL()
		l *= 1 - f
		if change == Lighter {
			l += f
		}
		p = FromHSL(h, s, l)
	case Tinted:
		p = p.Tint(f)
	case Shaded:
		p = p.Shade(f)
	}
	if l, linked := c.Link(); linked && l.Change == Unchanged {
		return p.Color().Linked(ColorLink{To: l.To, Change: change, Amount: amount})
	}
	return p.Color()
}

// Vary returns c made lighter by the part by of the way to white, from 0 to
// 1, or darker by -by of the way to black. A linked color stays linked, as a
// variant of the color of the theme, unless it is one already of another kind.
func (c Color) Vary(by float64) Color {
	if math.IsNaN(by) {
		return c
	}
	change, amount := Lighter, int(math.Round(math.Min(1, math.Abs(by))*Whole))
	if by < 0 {
		change = Darker
	}
	if amount == 0 {
		return c
	}
	v := c.Changed(change, amount)
	if l, linked := c.Link(); linked && l.Change == change {
		// A part of the way, then a part of what is left of it.
		l.Amount = Whole - int(math.Round(float64(Whole-l.Amount)*float64(Whole-amount)/Whole))
		return v.Linked(l)
	}
	return v
}

// luminance returns how light c is, from 0 for black to 1 for white.
func (c Color) luminance() float64 {
	p := c.Parts()
	return 0.2126*Linear(p[0]) + 0.7152*Linear(p[1]) + 0.0722*Linear(p[2])
}

// Tint lightens c toward white by t, from 0 to 1, or darkens it toward
// black by -t, as SpreadsheetML tints colors ([ECMA-376] Part 1, 18.8.19):
// it scales the luminance of the color in HLS space, whose values are whole
// numbers of 0 to 240 in Windows, and in Excel. A color of the theme stays
// linked to it.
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
	tinted := fromHLS(h, l, s)
	if link, linked := c.Link(); linked && link.Change == Unchanged {
		link.Change = Lighter
		if t < 0 {
			link.Change = Darker
		}
		link.Amount = amountOf(math.Abs(t))
		tinted = tinted.Linked(link)
	}
	return tinted
}

// tintSteps are the steps of the tints of Excel from 0 to 1.
const tintSteps = 32767

// amountOf returns the amount that tintOf gives the tint t for, from 0 to 1: a
// whole percentage when t is one that Excel cut to a step.
func amountOf(t float64) int {
	if percent := int(math.Round(t*100)) * (Whole / 100); tintOf(percent) == t {
		return percent
	}
	amount := int(math.Round(t * Whole))
	if step := math.Round(t * tintSteps); step/tintSteps == t && tintOf(amount) != t {
		amount++ // the step after that of a whole percentage
	}
	return amount
}

// tintOf returns the tint of Excel that lightens by amount: a whole
// percentage cut to a step, another amount rounded to one.
func tintOf(amount int) float64 {
	steps := float64(amount) / Whole * tintSteps
	if amount%(Whole/100) == 0 {
		return math.Floor(steps) / tintSteps
	}
	return math.Round(steps) / tintSteps
}

// Tint returns the tint of SpreadsheetML that changes the color l links to as
// l does, and whether it has one.
func (l ColorLink) Tint() (float64, bool) {
	switch l.Change {
	case Unchanged:
		return 0, true
	case Lighter:
		return tintOf(l.Amount), true
	case Darker:
		return -tintOf(l.Amount), true
	}
	return 0, false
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
