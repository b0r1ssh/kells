package doc

import (
	"math/bits"
	"slices"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// tableStyle returns the table style istd, nil for none and for Table
// Normal, which only sets the margins of cells.
func (rd *reader) tableStyle(istd int) *style {
	if s := rd.style(istd); s != nil && s.table && istd != istdTableNormal {
		return s
	}
	return nil
}

// tableParts are the parts of a table that the bits of a cnfc stand for,
// from the lowest.
var tableParts = [...]model.TablePart{
	model.HeaderRow, model.TotalRow, model.FirstColumn, model.LastColumn, model.OddColumns, model.EvenColumns,
	model.OddRows, model.EvenRows, model.TopRightCell, model.TopLeftCell, model.BottomRightCell, model.BottomLeftCell,
}

// partLines are the sprms of the lines of a part of a table.
var partLines = [model.PartLines]uint16{
	model.TopLine: sprmTCellBrcTopStyle, model.LeftLine: sprmTCellBrcLeftStyle, model.BottomLine: sprmTCellBrcBottomStyle,
	model.RightLine: sprmTCellBrcRightStyle, model.RowLine: sprmTCellBrcInsideHStyle, model.ColumnLine: sprmTCellBrcInsideVStyle,
}

// readTableStyle reads the table style s: the sprms of the whole table, and
// among them those of its parts, each time in a CNFOperand, a cnfc, the bit
// of the part, then its sprms ([MS-DOC] 2.9.42).
func (rd *reader) readTableStyle(s *style) *model.WordTableStyle {
	ts := &model.WordTableStyle{TableStyle: model.TableStyle{Name: s.name}}
	if b := rd.tableStyle(s.base); b != nil && b != s {
		ts.BasedOn = b.name
	}
	var para paraState // which a table style has not
	var chars [model.TableParts]charState
	for i := range chars {
		chars[i] = newCharState()
	}
	apply := func(part model.TablePart, op uint16, arg []byte) {
		f := &ts.Parts[part]
		switch op {
		case sprmTCHorzBands, sprmTCVertBands:
			ts.Bands[op-sprmTCHorzBands] = int(binx.U8(arg, 0))
		case sprmTTableBorders80, sprmTTableBorders:
			f.Lines = tableLines(op, arg)
		case sprmTSetShdTable, sprmTCellShdStyle:
			f.Fill = model.Some(model.FillOf(shd(arg)).Value) // none too, which it takes off
		case sprmCIco:
			ts.Auto[part] = binx.U8(arg, 0) == 0
		case sprmCCv:
			ts.Auto[part] = !colorRef(arg, 0).Set
		default:
			if i := slices.Index(partLines[:], op); i >= 0 {
				f.Lines[i] = model.Some(brc(arg).Value) // none too, which it takes off
			}
		}
		applyPara(&f.Paragraph, &para, op, arg)
		rd.applyChar(&f.Run, &chars[part], op, arg, &model.RunFormat{})
	}
	for _, g := range [...][]byte{s.tapx, s.papx, s.chpx} {
		eachSprm(g, func(op uint16, arg []byte) {
			if op != sprmTCnf && op != sprmPCnf && op != sprmCCnf {
				apply(model.WholeTable, op, arg)
			} else if i := bits.TrailingZeros16(binx.U16(arg, 0)); i < len(tableParts) {
				eachSprm(arg[2:], func(op uint16, arg []byte) { apply(tableParts[i], op, arg) })
			}
		})
	}
	for part, x := range chars {
		if f := &ts.Parts[part].Run; !f.Highlight.Set {
			f.Highlight = x.shading
		}
	}
	return ts
}

// tableLines returns the lines that sprmTTableBorders80 or sprmTTableBorders,
// op, of operand arg, sets for a table.
func tableLines(op uint16, arg []byte) (lines [model.PartLines]model.Opt[model.Border]) {
	for i := range lines {
		if op == sprmTTableBorders80 {
			lines[i] = brc80(binx.Bytes(arg, 4*i, 4))
		} else {
			lines[i] = brc(binx.Bytes(arg, 8*i, 8))
		}
	}
	return lines
}
