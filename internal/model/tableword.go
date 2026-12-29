package model

import "strings"

// TableLookOf returns the look of bits, those Word keeps it as, in docx and
// in doc: the parts that show, then the bands that do not.
func TableLookOf(bits int64) TableLook {
	return TableLook{HeaderRow: bits&0x20 != 0, TotalRow: bits&0x40 != 0, FirstColumn: bits&0x80 != 0, LastColumn: bits&0x100 != 0,
		BandedRows: bits&0x200 == 0, BandedColumns: bits&0x400 == 0}
}

// Bits returns the bits of l: see TableLookOf.
func (l TableLook) Bits() int64 {
	bits := int64(0)
	for i, on := range [...]bool{l.HeaderRow, l.TotalRow, l.FirstColumn, l.LastColumn, !l.BandedRows, !l.BandedColumns} {
		if on {
			bits |= 0x20 << i
		}
	}
	return bits
}

// WordTableStyle is a table style as Word keeps it, in docx and in doc.
type WordTableStyle struct {
	TableStyle
	// Bands are how many rows, then how many columns, its bands have, 0
	// when it does not say.
	Bands [2]int
	// Auto tells the parts whose text has the automatic color: black or
	// white, whichever shows on their fill.
	Auto [TableParts]bool
}

// TableStylesOf returns the table styles that Word keeps as styles. Bands
// without a size, of their style or of one it is based on, do not show: their
// formats go.
func TableStylesOf(styles []*WordTableStyle) TableStyles {
	byName := make(map[string]*WordTableStyle, len(styles))
	for _, s := range styles {
		if name := strings.ToLower(s.Name); byName[name] == nil {
			byName[name] = s
		}
	}
	ts := make(TableStyles, len(styles))
	for i, s := range styles {
		for k, odd := range [...]TablePart{OddRows, OddColumns} {
			size := 0
			for base, n := s, 0; base != nil && size == 0 && n < maxBasedOn; n++ {
				size, base = base.Bands[k], byName[strings.ToLower(base.BasedOn)]
			}
			for part := odd; part <= odd+1; part++ {
				if size == 0 {
					s.Parts[part], s.Auto[part] = PartFormat{}, false
				} else if n := s.Bands[k]; n > 1 || s.BasedOn != "" {
					s.Parts[part].Band = n
				}
			}
		}
		whole := s.Parts[WholeTable].filling()
		for part, auto := range s.Auto {
			if f := &s.Parts[part]; auto {
				f.Run.Color = Some(AutoColor(f.filling(), whole))
			}
		}
		ts[i] = &s.TableStyle
	}
	return ts
}

// filling returns the fill of f as that of a shape.
func (f *PartFormat) filling() Filling {
	return Filling{Fill: f.Fill.Value.Color, HasFill: f.Fill.Value.Filled}
}
