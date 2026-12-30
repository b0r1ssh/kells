package doc

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/lcid"
	"github.com/b0r1ssh/kells/internal/model"
)

// twips returns v twips as a length of the model.
func twips(v int) model.Opt[int64] { return model.Some(int64(v) * model.Twip) }

// icoColors are the colors of the ico indexes of Word 97, from 1: 0 is
// the automatic color.
var icoColors = [...]model.Color{
	0x000000, 0x0000FF, 0x00FFFF, 0x00FF00, 0xFF00FF, 0xFF0000, 0xFFFF00, 0xFFFFFF,
	0x000080, 0x008080, 0x008000, 0x800080, 0x800000, 0x808000, 0x808080, 0xC0C0C0,
}

// ico returns the color of the ico index i, not set for the automatic
// color and out of range.
func ico(i int) model.Opt[model.Color] {
	if i < 1 || i > len(icoColors) {
		return model.Opt[model.Color]{}
	}
	return model.Some(icoColors[i-1])
}

// colorRef returns the COLORREF at off of b, not set for the automatic
// color.
func colorRef(b []byte, off int) model.Opt[model.Color] {
	if len(b) < off+4 || b[off+3] == 0xFF {
		return model.Opt[model.Color]{}
	}
	return model.Some(model.Color(b[off])<<16 | model.Color(b[off+1])<<8 | model.Color(b[off+2]))
}

// paraState is what the sprms of a paragraph say beyond its format: its
// list, its heading level, and its place in tables.
type paraState struct {
	ilfo, ilvl       int
	hasIlfo, hasIlvl bool
	outline          int // 1 to 9; 0 for none
	inTable          bool
	itap             int // how deep in tables, when hasItap
	hasItap          bool
	ttp, innerTtp    bool // the mark of the end of a row, of a nested table for innerTtp
}

// depth returns how deep in tables the paragraph is, 0 out of them.
func (x *paraState) depth() int {
	switch {
	case x.hasItap:
		return max(x.itap, 0)
	case x.inTable:
		return 1
	}
	return 0
}

// applyPara applies the paragraph sprm op of operand arg to f and x.
func applyPara(f *model.ParagraphFormat, x *paraState, op uint16, arg []byte) {
	switch op {
	case sprmPJc80, sprmPJc:
		switch binx.U8(arg, 0) {
		case 0:
			f.Align = model.Some(model.AlignLeft)
		case 1:
			f.Align = model.Some(model.AlignCenter)
		case 2:
			f.Align = model.Some(model.AlignRight)
		default: // justified, distributed and the kashidas
			f.Align = model.Some(model.AlignJustify)
		}
	case sprmPDxaLeft, sprmPDxaLeft80:
		f.IndentLeft = twips(int(binx.I16(arg, 0)))
	case sprmPDxaRight, sprmPDxaRight80:
		f.IndentRight = twips(int(binx.I16(arg, 0)))
	case sprmPDxaLeft1, sprmPDxaLeft180:
		f.FirstLine = twips(int(binx.I16(arg, 0)))
	case sprmPDyaBefore:
		f.SpaceBefore = twips(int(binx.U16(arg, 0)))
	case sprmPDyaAfter:
		f.SpaceAfter = twips(int(binx.U16(arg, 0)))
	case sprmPDyaLine:
		// An LSPD: a multiple of a 240th of a line, or a height in twips,
		// exact when negative.
		v := int(binx.I16(arg, 0))
		switch {
		case binx.I16(arg, 2) != 0:
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: float64(max(v, 0)) / 240})
		case v < 0:
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: int64(-v) * model.Twip})
		default:
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineAtLeast, Height: int64(v) * model.Twip})
		}
	case sprmPFKeep:
		f.KeepTogether = model.Some(binx.U8(arg, 0) != 0)
	case sprmPFKeepFollow:
		f.KeepWithNext = model.Some(binx.U8(arg, 0) != 0)
	case sprmPFPageBreakBefore:
		if binx.U8(arg, 0) != 0 {
			f.BreakBefore = model.Some(model.PageBreak)
		} else {
			f.BreakBefore = model.Some(model.NoBreak)
		}
	case sprmPFBiDi:
		f.RightToLeft = model.Some(binx.U8(arg, 0) != 0)
	case sprmPOutLvl:
		x.outline = 0
		if v := int(binx.U8(arg, 0)); v <= 8 {
			x.outline = v + 1
		}
	case sprmPIlfo:
		x.ilfo, x.hasIlfo = int(binx.I16(arg, 0)), true
	case sprmPIlvl:
		x.ilvl, x.hasIlvl = int(binx.U8(arg, 0)), true
	case sprmPFInTable:
		x.inTable = binx.U8(arg, 0) != 0
	case sprmPItap:
		x.itap, x.hasItap = int(binx.I32(arg, 0)), true
	case sprmPDtap:
		x.itap += int(binx.I32(arg, 0))
		x.hasItap = true
	case sprmPFTtp:
		x.ttp = binx.U8(arg, 0) != 0
	case sprmPFInnerTtp:
		x.innerTtp = binx.U8(arg, 0) != 0
	}
}

// charState is what the sprms of characters say beyond their format.
type charState struct {
	istd    int // the character style, -1 for none
	spec    bool
	deleted bool // a deletion tracked, which kells leaves out
	// symFont and symChar are the font and the character of a symbol,
	// symFont -1 for none.
	symFont int
	symChar uint16
	shading model.Opt[model.Color] // read as a highlight when the text has none
	ftc0    bool                   // the font of Latin text is set
	// picLoc is where the Data stream keeps the picture of the text, -1
	// for nowhere; data tells the data of a form field there, ole2 an
	// OLE object, which kells does not read yet.
	picLoc     int
	data, ole2 bool
}

func newCharState() charState { return charState{istd: -1, symFont: -1, picLoc: -1} }

// toggle returns the value of the toggle operand v: off, on, as its style
// says (0x80), or the reverse of what it says (0x81), styled.
func toggle(v byte, styled model.Opt[bool]) model.Opt[bool] {
	switch v {
	case 0:
		return model.Some(false)
	case 0x80:
		return model.Opt[bool]{}
	case 0x81:
		return model.Some(!styled.Value)
	}
	return model.Some(true)
}

// underlines are the underlines of the values of kul, those kells has not
// as the nearest; an unknown one is single.
var underlines = map[byte]model.Underline{
	0: model.UnderlineNone, 1: model.UnderlineSingle, 2: model.UnderlineSingle, 3: model.UnderlineDouble,
	4: model.UnderlineDotted, 6: model.UnderlineThick, 7: model.UnderlineDashed, 9: model.UnderlineDashed,
	10: model.UnderlineDotted, 11: model.UnderlineWavy, 20: model.UnderlineDotted, 23: model.UnderlineDashed,
	25: model.UnderlineDashed, 26: model.UnderlineDotted, 27: model.UnderlineWavy, 39: model.UnderlineDashed,
	43: model.UnderlineWavy, 55: model.UnderlineDashed,
}

// applyChar applies the character sprm op of operand arg to f and x;
// styled is the format the styles give the text, which toggles reverse.
func (rd *reader) applyChar(f *model.RunFormat, x *charState, op uint16, arg []byte, styled *model.RunFormat) {
	v := binx.U8(arg, 0)
	switch op {
	case sprmCFBold:
		f.Bold = toggle(v, styled.Bold)
	case sprmCFItalic:
		f.Italic = toggle(v, styled.Italic)
	case sprmCFStrike, sprmCFDStrike:
		if t := toggle(v, styled.Strike); t.Value || !f.Strike.Set {
			f.Strike = t
		}
	case sprmCFCaps:
		f.Caps = toggle(v, styled.Caps)
	case sprmCFSmallCaps:
		f.SmallCaps = toggle(v, styled.SmallCaps)
	case sprmCFVanish:
		f.Hidden = toggle(v, styled.Hidden)
	case sprmCKul:
		u, ok := underlines[v]
		if !ok {
			u = model.UnderlineSingle
		}
		f.Underline = model.Some(u)
	case sprmCHps:
		if hps := int64(binx.U16(arg, 0)); hps > 0 {
			f.Size = model.Some(hps * model.HalfPoint)
		}
	case sprmCIco:
		f.Color = ico(int(v))
	case sprmCCv:
		f.Color = colorRef(arg, 0)
	case sprmCHighlight:
		f.Highlight = ico(int(v))
	case sprmCShd80:
		x.shading = shd80(binx.U16(arg, 0))
	case sprmCShd:
		x.shading = shd(arg)
	case sprmCIss:
		switch v {
		case 1:
			f.VertAlign = model.Some(model.Superscript)
		case 2:
			f.VertAlign = model.Some(model.Subscript)
		default:
			f.VertAlign = model.Some(model.Baseline)
		}
	case sprmCDxaSpace:
		f.LetterSpacing = twips(int(binx.I16(arg, 0)))
	case sprmCRgFtc0:
		f.Font, x.ftc0 = rd.fontName(int(binx.U16(arg, 0))), true
	case sprmCRgFtc1:
		f.EastAsianFont = rd.fontName(int(binx.U16(arg, 0)))
	case sprmCRgFtc2:
		if !x.ftc0 {
			f.Font = rd.fontName(int(binx.U16(arg, 0)))
		}
	case sprmCFtcBi:
		f.ComplexFont = rd.fontName(int(binx.U16(arg, 0)))
	case sprmCRgLid0_80, sprmCRgLid0:
		if id := binx.U16(arg, 0); id != 0 && id != 0x0400 {
			f.Language = lcid.Tag(id)
		}
	case sprmCIstd:
		x.istd = int(binx.U16(arg, 0))
	case sprmCSymbol:
		x.symFont, x.symChar = int(binx.U16(arg, 0)), binx.U16(arg, 2)
	case sprmCFSpec:
		x.spec = v != 0
	case sprmCFRMarkDel:
		x.deleted = v != 0
	case sprmCPicLocation:
		x.picLoc = int(min(int64(binx.U32(arg, 0)), 1<<31-1))
	case sprmCFData:
		x.data = v != 0
	case sprmCFOle2:
		x.ole2 = v != 0
	case sprmCPlain:
		// The format of the styles alone.
		*f, x.ftc0 = model.RunFormat{}, false
	}
}

// patternCovers is the part of a cell the front color of each pattern of
// shading covers, by its ipat: none for a clear one.
var patternCovers = [...]float64{
	1: 1, 0.05, 0.1, 0.2, 0.25, 0.3, 0.4, 0.5, 0.6, 0.7, 0.75, 0.8, 0.9,
	14: 0.5, 0.5, 0.5, 0.5, 0.75, 0.75, 0.25, 0.25, 0.25, 0.25, 0.4375, 0.375, // stripes and crosses, the dark ones first
	35: 0.025, 0.075, 0.125, 0.15, 0.175, 0.225, 0.275, 0.325, 0.35, 0.375, 0.425, 0.45, 0.475, 0.525, 0.55, 0.575, 0.625, 0.65,
	0.675, 0.725, 0.775, 0.825, 0.85, 0.875, 0.925, 0.95, 0.975, 0.97,
}

// shade returns the color of a shade of the pattern ipat from afar, as the
// docx reader reads it: that of front over that of back, white and black
// when automatic; not set for none.
func shade(front, back model.Opt[model.Color], ipat uint16) model.Opt[model.Color] {
	if int(ipat) >= len(patternCovers) || patternCovers[ipat] == 0 {
		return back
	}
	if !back.Set {
		back.Value = 0xFFFFFF
	}
	return model.Some(model.Mix(front.Value, back.Value, patternCovers[ipat]))
}

// shd80 returns the color behind text of a Shd80, not set for none.
func shd80(v uint16) model.Opt[model.Color] {
	if v == 0xFFFF {
		return model.Opt[model.Color]{}
	}
	return shade(ico(int(v&0x1F)), ico(int(v>>5&0x1F)), v>>10)
}

// shd returns the color behind text of a SHDOperand, not set for none.
func shd(arg []byte) model.Opt[model.Color] {
	if len(arg) >= 11 && arg[0] == 10 {
		arg = arg[1:]
	}
	if len(arg) < 10 {
		return model.Opt[model.Color]{}
	}
	return shade(colorRef(arg, 0), colorRef(arg, 4), binx.U16(arg, 8))
}
