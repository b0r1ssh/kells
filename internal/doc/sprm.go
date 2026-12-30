package doc

import "github.com/b0r1ssh/kells/internal/binx"

// A grpprl is a run of property modifiers, sprms: each an opcode of two
// bytes, then an operand whose size the opcode gives ([MS-DOC] 2.2.5.1).

// sprmSize returns where the operand of the sprm op at off of b starts and
// its size, past the bytes that give its size.
func sprmSize(op uint16, b []byte, off int) (data, size int) {
	switch op >> 13 { // spra
	case 0, 1:
		return off, 1
	case 2, 4, 5:
		return off, 2
	case 3:
		return off, 4
	case 7:
		return off, 3
	}
	switch op {
	case sprmTDefTable, sprmTDefTable10:
		// A size of two bytes, which counts a byte more than follow.
		return off + 2, max(int(binx.U16(b, off))-1, 0)
	case sprmPChgTabs:
		if n := int(binx.U8(b, off)); n != 255 {
			return off + 1, n
		}
		del := int(binx.U8(b, off+1))
		add := int(binx.U8(b, off+2+4*del))
		return off + 1, 1 + 4*del + 1 + 3*add
	}
	return off + 1, int(binx.U8(b, off))
}

// eachSprm calls fn on each sprm of grpprl, with its operand.
func eachSprm(grpprl []byte, fn func(op uint16, arg []byte)) {
	for off := 0; off+2 <= len(grpprl); {
		op := le.Uint16(grpprl[off:])
		data, size := sprmSize(op, grpprl, off+2)
		if data+size > len(grpprl) {
			return
		}
		fn(op, grpprl[data:data+size])
		off = data + size
	}
}

// prm0Sprms are the sprms a Prm0 names by its index, each of an operand
// of a byte ([MS-DOC] 2.2.5.2).
var prm0Sprms = map[uint16]uint16{
	0x00: 0x2879, 0x04: 0x2602, 0x05: 0x2403, 0x07: 0x2405, 0x08: 0x2406, 0x09: 0x2407,
	0x0C: 0x260A, 0x0D: 0x2470, 0x0E: 0x240C, 0x0F: 0x2471, 0x18: 0x2416, 0x19: 0x2417,
	0x1D: 0x261B, 0x25: 0x2423, 0x2C: 0x242A, 0x32: 0x2430, 0x33: 0x2431, 0x35: 0x2433,
	0x36: 0x2434, 0x37: 0x2435, 0x38: 0x2436, 0x39: 0x2437, 0x3A: 0x2438, 0x41: 0x0800,
	0x42: 0x0801, 0x43: 0x0802, 0x47: 0x0806, 0x4B: 0x080A, 0x4D: 0x2A0C, 0x4E: 0x0858,
	0x4F: 0x2859, 0x50: 0x0811, 0x51: 0x0818, 0x53: 0x2A33, 0x55: 0x0835, 0x56: 0x0836,
	0x57: 0x0837, 0x58: 0x0838, 0x59: 0x0839, 0x5A: 0x083A, 0x5B: 0x083B, 0x5C: 0x083C,
	0x5E: 0x2A3E, 0x62: 0x2A42, 0x68: 0x2A48, 0x73: 0x2A53, 0x74: 0x0854, 0x75: 0x0855,
	0x76: 0x0856, 0x78: 0x2640, 0x7B: 0x2A90, 0x7C: 0x2A86, 0x7E: 0x2443,
}

// prm0 returns the grpprl of the sprm of the Prm0 prm, nil for none.
func prm0(prm uint16) []byte {
	isprm, val := (prm>>1)&0x7F, byte(prm>>8)
	op, ok := prm0Sprms[isprm]
	if !ok || isprm == 0 && val == 0 {
		return nil
	}
	return []byte{byte(op), byte(op >> 8), val}
}

// The sprms read.
const (
	// Of paragraphs.
	sprmPIstd             = 0x4600
	sprmPJc80             = 0x2403
	sprmPFKeep            = 0x2405
	sprmPFKeepFollow      = 0x2406
	sprmPFPageBreakBefore = 0x2407
	sprmPIlvl             = 0x260A
	sprmPIlfo             = 0x460B
	sprmPDxaRight80       = 0x840E
	sprmPDxaLeft80        = 0x840F
	sprmPDxaLeft180       = 0x8411
	sprmPDyaLine          = 0x6412
	sprmPDyaBefore        = 0xA413
	sprmPDyaAfter         = 0xA414
	sprmPChgTabs          = 0xC615
	sprmPFInTable         = 0x2416
	sprmPFTtp             = 0x2417
	sprmPOutLvl           = 0x2640
	sprmPFBiDi            = 0x2441
	sprmPItap             = 0x6649
	sprmPDtap             = 0x664A
	sprmPFInnerTtp        = 0x244C
	sprmPDxaRight         = 0x845D
	sprmPDxaLeft          = 0x845E
	sprmPDxaLeft1         = 0x8460
	sprmPJc               = 0x2461
	sprmPHugePapx         = 0x6646
	sprmPTableProps       = 0x646B

	// Of characters.
	sprmCFRMarkDel   = 0x0800
	sprmCPicLocation = 0x6A03
	sprmCFData       = 0x0806
	sprmCFOle2       = 0x080A
	sprmCPbiIBullet  = 0x6887
	sprmCPbiGrf      = 0x4888
	sprmCFSpec       = 0x0855
	sprmCSymbol      = 0x6A09
	sprmCHighlight   = 0x2A0C
	sprmCPlain       = 0x2A33
	sprmCIstd        = 0x4A30
	sprmCFBold       = 0x0835
	sprmCFItalic     = 0x0836
	sprmCFStrike     = 0x0837
	sprmCFSmallCaps  = 0x083A
	sprmCFCaps       = 0x083B
	sprmCFVanish     = 0x083C
	sprmCKul         = 0x2A3E
	sprmCDxaSpace    = 0x8840
	sprmCIco         = 0x2A42
	sprmCHps         = 0x4A43
	sprmCIss         = 0x2A48
	sprmCRgFtc0      = 0x4A4F
	sprmCRgFtc1      = 0x4A50
	sprmCRgFtc2      = 0x4A51
	sprmCFDStrike    = 0x2A53
	sprmCFtcBi       = 0x4A5E
	sprmCRgLid0_80   = 0x486D
	sprmCRgLid0      = 0x4873
	sprmCCv          = 0x6870
	sprmCShd80       = 0x4866
	sprmCShd         = 0xCA71

	// Of tables.
	sprmTTableHeader    = 0x3404
	sprmTIstd           = 0x563A
	sprmTTlp            = 0x740A
	sprmTDxaLeft        = 0x9601
	sprmTDxaGapHalf     = 0x9602
	sprmTTableBorders80 = 0xD605
	sprmTDefTable10     = 0xD606 // of an operand of a size of its own
	sprmTDefTable       = 0xD608 // the same
	sprmTDefTableShd80  = 0xD609
	sprmTDefTableShd3rd = 0xD60C
	sprmTDefTableShd    = 0xD612
	sprmTTableBorders   = 0xD613
	sprmTDefTableShd2nd = 0xD616
	sprmTBrcTopCv       = 0xD61A // then those of the left, bottom and right sides
	sprmTBrcRightCv     = 0xD61D
	sprmTSetBrc80       = 0xD620
	sprmTVertMerge      = 0xD62B
	sprmTSetShd         = 0xD62D
	sprmTSetBrc         = 0xD62F
	sprmTSetShdTable    = 0xD660

	// Of table styles, the last ones of the sides of a part and of the
	// lines inside it.
	sprmTCHorzBands          = 0x3488
	sprmTCVertBands          = 0x3489
	sprmPCnf                 = 0xC666
	sprmCCnf                 = 0xCA85
	sprmTCnf                 = 0xD66A
	sprmTCellShdStyle        = 0xD687
	sprmTCellBrcTopStyle     = 0xD47F
	sprmTCellBrcBottomStyle  = 0xD680
	sprmTCellBrcLeftStyle    = 0xD681
	sprmTCellBrcRightStyle   = 0xD682
	sprmTCellBrcInsideHStyle = 0xD683
	sprmTCellBrcInsideVStyle = 0xD684
)
