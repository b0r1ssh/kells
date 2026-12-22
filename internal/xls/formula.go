package xls

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/formula"
)

// Tokens of parsed formulas ([MS-XLS] 2.5.198). The tokens of operands
// come in three classes, which only change what they compute: their low
// five bits name them.
const (
	ptgExp      = 0x01
	ptgTbl      = 0x02
	ptgParen    = 0x15
	ptgMissArg  = 0x16
	ptgStr      = 0x17
	ptgAttr     = 0x19
	ptgErr      = 0x1C
	ptgBool     = 0x1D
	ptgInt      = 0x1E
	ptgNum      = 0x1F
	ptgArray    = 0x00 // classified tokens, by their low five bits
	ptgFunc     = 0x01
	ptgFuncVar  = 0x02
	ptgName     = 0x03
	ptgRef      = 0x04
	ptgArea     = 0x05
	ptgMemArea  = 0x06
	ptgMemErr   = 0x07
	ptgMemNoMem = 0x08
	ptgMemFunc  = 0x09
	ptgRefErr   = 0x0A
	ptgAreaErr  = 0x0B
	ptgRefN     = 0x0C
	ptgAreaN    = 0x0D
	ptgMemAreaN = 0x0E
	ptgMemNoMN  = 0x0F
	ptgNameX    = 0x19
	ptgRef3d    = 0x1A
	ptgArea3d   = 0x1B
	ptgRefErr3d = 0x1C
	ptgAreaEr3d = 0x1D
)

// The operators of formulas, by their token.
var binaryOps = map[byte]string{
	0x03: "+", 0x04: "-", 0x05: "*", 0x06: "/", 0x07: "^", 0x08: "&",
	0x09: "<", 0x0A: "<=", 0x0B: "=", 0x0C: ">=", 0x0D: ">", 0x0E: "<>",
	0x0F: " ", 0x10: ",", 0x11: ":",
}

// operand is a part of a formula being decoded.
type operand struct {
	text string
	// union marks a union of references not in parentheses, which a
	// function argument needs them around.
	union bool
}

// formula decodes the parsed formula rgce, with its extra data, into the
// syntax of Excel the model holds, for the cell at row and col of the
// sheet of the BOUNDSHEET record sheet, from which the relative references
// of shared formulas count; names count them from A1, and give the sheet
// they are of, -1 for the workbook. False when it cannot be decoded, or
// names another workbook, whose link the model does not hold.
func (rd *reader) formula(rgce, extra []byte, sheet, row, col int, shared bool) (string, bool) {
	d := decoder{rd: rd, rgce: rgce, extra: bytesCursor(extra, 0), sheet: sheet, row: row, col: col, shared: shared}
	f, ok := d.decode()
	if !ok || d.external {
		return "", false
	}
	if f, err := formula.Check(f); err == nil {
		return f, true
	}
	return "", false
}

// decoder decodes one parsed formula.
type decoder struct {
	rd       *reader
	rgce     []byte
	i        int
	extra    *cursor
	sheet    int // of the formula, by its BOUNDSHEET record, -1 for the workbook
	row, col int
	st       []operand
	// shared marks a shared formula, whose references to other sheets
	// count their relative parts from the cell too.
	shared bool
	// external marks a formula that names another workbook, which the
	// model does not hold.
	external bool
	// lead, open and close are the spaces and line breaks the next token
	// has before it, before its opening parenthesis and before its
	// closing one.
	lead, open, close string
}

func (d *decoder) push(s string) {
	d.st = append(d.st, operand{text: d.lead + s})
	d.lead = ""
}

func (d *decoder) pop() (operand, bool) {
	n := len(d.st)
	if n == 0 {
		return operand{}, false
	}
	o := d.st[n-1]
	d.st = d.st[:n-1]
	return o, true
}

// take returns the next n bytes of the formula, nil when there are not
// that many.
func (d *decoder) take(n int) []byte {
	if n < 0 || d.i+n > len(d.rgce) {
		d.i = len(d.rgce) + 1
		return nil
	}
	b := d.rgce[d.i : d.i+n]
	d.i += n
	return b
}

func (d *decoder) decode() (string, bool) {
	b8 := d.rd.biff >= 8
	for d.i < len(d.rgce) {
		ptg := d.rgce[d.i]
		d.i++
		if op, ok := binaryOps[ptg]; ok {
			r, ok1 := d.pop()
			l, ok2 := d.pop()
			if !ok1 || !ok2 {
				return "", false
			}
			o := operand{text: l.text + d.lead + op + r.text, union: ptg == 0x10}
			d.lead = ""
			d.st = append(d.st, o)
			continue
		}
		if ptg >= 0x20 && ptg < 0x80 {
			if !d.operand(ptg&0x1F, b8) {
				return "", false
			}
			continue
		}
		switch ptg {
		case 0x12, 0x13: // unary plus and minus
			x, ok := d.pop()
			if !ok {
				return "", false
			}
			sign := "+"
			if ptg == 0x13 {
				sign = "-"
			}
			d.push(sign + x.text)
		case 0x14: // percent
			x, ok := d.pop()
			if !ok {
				return "", false
			}
			d.st = append(d.st, operand{text: x.text + d.lead + "%"})
			d.lead = ""
		case ptgParen:
			x, ok := d.pop()
			if !ok {
				return "", false
			}
			d.push(d.open + "(" + x.text + d.close + ")")
			d.open, d.close = "", ""
		case ptgMissArg:
			d.push("")
		case ptgStr:
			s, ok := d.shortString()
			if !ok {
				return "", false
			}
			d.push(`"` + strings.ReplaceAll(s, `"`, `""`) + `"`)
		case ptgAttr:
			if !d.attr() {
				return "", false
			}
		case ptgErr:
			b := d.take(1)
			if b == nil {
				return "", false
			}
			d.push(errorText(b[0]))
		case ptgBool:
			b := d.take(1)
			if b == nil {
				return "", false
			}
			if b[0] != 0 {
				d.push("TRUE")
			} else {
				d.push("FALSE")
			}
		case ptgInt:
			b := d.take(2)
			if b == nil {
				return "", false
			}
			d.push(strconv.Itoa(int(binx.U16(b, 0))))
		case ptgNum:
			b := d.take(8)
			if b == nil {
				return "", false
			}
			d.push(numberText(binx.F64(b, 0)))
		default:
			// ptgExp and ptgTbl only start formulas, which the cells read;
			// the extended tokens of formulas of labels, of Excel 97, are
			// not read.
			return "", false
		}
	}
	if len(d.st) != 1 || d.i > len(d.rgce) {
		return "", false
	}
	return d.st[0].text, true
}

// attr reads a ptgAttr token: the sum of one argument, the spaces before
// the next token, and the jumps of IF and CHOOSE, which change nothing of
// the text.
func (d *decoder) attr() bool {
	b := d.take(3)
	if b == nil {
		return false
	}
	flags, data := b[0], int(binx.U16(b, 1))
	if flags&0x04 != 0 { // tAttrChoose: the offsets of its choices
		if d.take(2*(data+1)) == nil {
			return false
		}
	}
	if flags&0x10 != 0 { // tAttrSum
		x, ok := d.pop()
		if !ok {
			return false
		}
		d.push("SUM(" + arg(x) + d.close + ")")
		d.close = ""
	}
	if flags&0x40 != 0 { // tAttrSpace
		n := int(b[2])
		switch b[1] {
		case 0:
			d.lead += strings.Repeat(" ", n)
		case 1:
			d.lead += strings.Repeat("\n", n)
		case 2:
			d.open += strings.Repeat(" ", n)
		case 3:
			d.open += strings.Repeat("\n", n)
		case 4:
			d.close += strings.Repeat(" ", n)
		case 5:
			d.close += strings.Repeat("\n", n)
		}
	}
	return true
}

// operand reads a classified token, of base number base.
func (d *decoder) operand(base byte, b8 bool) bool {
	rd := d.rd
	switch base {
	case ptgArray:
		if d.take(7) == nil {
			return false
		}
		s, ok := d.array()
		if !ok {
			return false
		}
		d.push(s)
	case ptgFunc:
		b := d.take(2)
		if b == nil {
			return false
		}
		f, ok := functions[int(binx.U16(b, 0))]
		if !ok || f.args < 0 {
			return false
		}
		return d.call(f.name, f.args)
	case ptgFuncVar:
		b := d.take(3)
		if b == nil {
			return false
		}
		n, tab := int(b[0]&0x7F), int(binx.U16(b, 1))
		if tab&0x8000 != 0 {
			return false // a command of a macro sheet
		}
		if tab == udfFunction {
			args := make([]operand, n)
			for k := n - 1; k >= 0; k-- {
				var ok bool
				if args[k], ok = d.pop(); !ok {
					return false
				}
			}
			if n == 0 {
				return false
			}
			d.push(strings.TrimSpace(formula.Unprefix(args[0].text)) + "(" + d.join(args[1:]) + d.close + ")")
			d.close = ""
			return true
		}
		f, ok := functions[tab]
		if !ok {
			return false
		}
		return d.call(f.name, n)
	case ptgName:
		var idx int
		if b8 {
			b := d.take(4)
			if b == nil {
				return false
			}
			idx = int(binx.U32(b, 0))
		} else {
			b := d.take(14)
			if b == nil {
				return false
			}
			idx = int(binx.U16(b, 0))
		}
		if idx < 1 || idx > len(rd.names) {
			d.push("#NAME?")
			return true
		}
		d.push(d.nameText(&rd.names[idx-1]))
	case ptgNameX:
		s, ok := d.nameX(b8)
		if !ok {
			return false
		}
		d.push(s)
	case ptgRef, ptgRefN:
		r, c, rr, cr, ok := d.cell(b8, base == ptgRefN)
		if !ok {
			return false
		}
		d.push(cellText(r, c, rr, cr))
	case ptgArea, ptgAreaN:
		s, ok := d.area(b8, base == ptgAreaN)
		if !ok {
			return false
		}
		d.push(s)
	case ptgMemArea, ptgMemErr, ptgMemNoMem:
		if d.take(6) == nil {
			return false
		}
		if base == ptgMemArea {
			// The areas it holds, in the extra data, which the next tokens
			// compute again.
			n := d.extra.u16()
			size := 6
			if b8 {
				size = 8
			}
			d.extra.skip(n * size)
		}
	case ptgMemFunc, ptgMemAreaN, ptgMemNoMN:
		if d.take(2) == nil {
			return false
		}
	case ptgRefErr:
		if d.take(pick(b8, 4, 3)) == nil {
			return false
		}
		d.push("#REF!")
	case ptgAreaErr:
		if d.take(pick(b8, 8, 6)) == nil {
			return false
		}
		d.push("#REF!")
	case ptgRef3d, ptgArea3d, ptgRefErr3d, ptgAreaEr3d:
		return d.ref3d(base, b8)
	default:
		return false
	}
	return true
}

// call applies the function name to its last n operands.
func (d *decoder) call(name string, n int) bool {
	if n > len(d.st) {
		return false
	}
	args := slices.Clone(d.st[len(d.st)-n:])
	d.st = d.st[:len(d.st)-n]
	d.push(d.open + name + "(" + d.join(args) + d.close + ")")
	d.open, d.close = "", ""
	return true
}

// pick returns the size of a token in BIFF8, a, or in BIFF5, b.
func pick(b8 bool, a, b int) int {
	if b8 {
		return a
	}
	return b
}

// join joins the arguments of a function.
func (d *decoder) join(args []operand) string {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = arg(a)
	}
	return strings.Join(parts, ",")
}

// arg returns an argument of a function: a union in parentheses.
func arg(o operand) string {
	if o.union {
		return "(" + o.text + ")"
	}
	return o.text
}

// shortString reads the string of a ptgStr token.
func (d *decoder) shortString() (string, bool) {
	b := d.take(1)
	if b == nil {
		return "", false
	}
	n := int(b[0])
	if d.rd.biff < 8 {
		s := d.take(n)
		if s == nil {
			return "", false
		}
		return d.rd.decode(s), true
	}
	f := d.take(1)
	if f == nil {
		return "", false
	}
	size := n
	if f[0]&1 != 0 {
		size *= 2
	}
	s := d.take(size)
	if s == nil {
		return "", false
	}
	return bytesCursor(s, 0).chars(n, f[0]&1 != 0), true
}

// array reads the values of a constant array from the extra data:
// {1,2;3,4}.
func (d *decoder) array() (string, bool) {
	x := d.extra
	cols, rows := x.u8()+1, x.u16()+1
	if x.bad || cols*rows > x.left() {
		return "", false
	}
	var b strings.Builder
	b.WriteByte('{')
	for r := range rows {
		if r > 0 {
			b.WriteByte(';')
		}
		for c := range cols {
			if c > 0 {
				b.WriteByte(',')
			}
			switch x.u8() {
			case 0x00:
				x.skip(8)
			case 0x01:
				b.WriteString(numberText(binx.F64(x.bytes(8), 0)))
			case 0x02:
				var s string
				if d.rd.biff >= 8 {
					n := x.u16()
					s = x.chars(n, x.u8()&1 != 0)
				} else {
					s = d.rd.decode(x.bytes(x.u8()))
				}
				b.WriteString(`"` + strings.ReplaceAll(s, `"`, `""`) + `"`)
			case 0x04:
				if x.u8() != 0 {
					b.WriteString("TRUE")
				} else {
					b.WriteString("FALSE")
				}
				x.skip(7)
			case 0x10:
				b.WriteString(errorText(byte(x.u8())))
				x.skip(7)
			default:
				return "", false
			}
			if x.bad {
				return "", false
			}
		}
	}
	b.WriteByte('}')
	return b.String(), true
}

// cell reads the place of a cell of a ptgRef or ptgRefN token: its row
// and column, and whether each is relative.
func (d *decoder) cell(b8, rel bool) (r, c int, rowRel, colRel, ok bool) {
	if b8 {
		b := d.take(4)
		if b == nil {
			return 0, 0, false, false, false
		}
		r, c, rowRel, colRel = d.loc8(int(binx.U16(b, 0)), int(binx.U16(b, 2)), rel)
		return r, c, rowRel, colRel, true
	}
	b := d.take(3)
	if b == nil {
		return 0, 0, false, false, false
	}
	r, c, rowRel, colRel = d.loc5(int(binx.U16(b, 0)), int(b[2]), rel)
	return r, c, rowRel, colRel, true
}

// loc8 decodes the row rw and the column field cf of a BIFF8 reference,
// whose relative parts are offsets from the cell of the formula when rel.
func (d *decoder) loc8(rw, cf int, rel bool) (r, c int, rowRel, colRel bool) {
	r, c = rw, cf&0x3FFF
	rowRel, colRel = cf&0x8000 != 0, cf&0x4000 != 0
	if rel {
		if rowRel {
			r = (d.row + rw) & 0xFFFF
		}
		if colRel {
			c = (d.col + cf) & 0xFF
		}
	}
	return r, c, rowRel, colRel
}

// loc5 decodes the row field rf and the column col of a BIFF5 reference.
func (d *decoder) loc5(rf, col int, rel bool) (r, c int, rowRel, colRel bool) {
	r, c = rf&0x3FFF, col
	rowRel, colRel = rf&0x8000 != 0, rf&0x4000 != 0
	if rel {
		if rowRel {
			r = (d.row + rf) & 0x3FFF
		}
		if colRel {
			c = (d.col + col) & 0xFF
		}
	}
	return r, c, rowRel, colRel
}

// area reads the area of a ptgArea or ptgAreaN token.
func (d *decoder) area(b8, rel bool) (string, bool) {
	var r0, c0, r1, c1 int
	var rr0, cr0, rr1, cr1 bool
	if b8 {
		b := d.take(8)
		if b == nil {
			return "", false
		}
		r0, c0, rr0, cr0 = d.loc8(int(binx.U16(b, 0)), int(binx.U16(b, 4)), rel)
		r1, c1, rr1, cr1 = d.loc8(int(binx.U16(b, 2)), int(binx.U16(b, 6)), rel)
	} else {
		b := d.take(6)
		if b == nil {
			return "", false
		}
		r0, c0, rr0, cr0 = d.loc5(int(binx.U16(b, 0)), int(b[4]), rel)
		r1, c1, rr1, cr1 = d.loc5(int(binx.U16(b, 2)), int(b[5]), rel)
	}
	return d.areaText(r0, c0, r1, c1, rr0, cr0, rr1, cr1), true
}

// areaText writes an area: whole columns as "A:B", whole rows as "1:3".
func (d *decoder) areaText(r0, c0, r1, c1 int, rr0, cr0, rr1, cr1 bool) string {
	lastRow := 0xFFFF
	if d.rd.biff < 8 {
		lastRow = 0x3FFF
	}
	switch {
	case r0 == 0 && r1 == lastRow:
		return colText(c0, cr0) + ":" + colText(c1, cr1)
	case c0 == 0 && c1 == 0xFF:
		return rowText(r0, rr0) + ":" + rowText(r1, rr1)
	}
	return cellText(r0, c0, rr0, cr0) + ":" + cellText(r1, c1, rr1, cr1)
}

// ref3d reads a reference to other sheets.
func (d *decoder) ref3d(base byte, b8 bool) bool {
	var prefix string
	var ok bool
	if b8 {
		b := d.take(2)
		if b == nil {
			return false
		}
		prefix, ok = d.sheetPrefix(int(binx.U16(b, 0)))
	} else {
		b := d.take(14)
		if b == nil {
			return false
		}
		prefix, ok = d.sheetPrefix5(int(int16(int(binx.U16(b, 0)))), int(int16(int(binx.U16(b, 10)))), int(int16(int(binx.U16(b, 12)))))
	}
	var text string
	switch base {
	case ptgRef3d:
		r, c, rr, cr, good := d.cell(b8, d.rel3d())
		if !good {
			return false
		}
		text = cellText(r, c, rr, cr)
	case ptgArea3d:
		s, good := d.area(b8, d.rel3d())
		if !good {
			return false
		}
		text = s
	case ptgRefErr3d:
		if d.take(pick(b8, 4, 3)) == nil {
			return false
		}
		text = "#REF!"
	case ptgAreaEr3d:
		if d.take(pick(b8, 8, 6)) == nil {
			return false
		}
		text = "#REF!"
	}
	switch {
	case ok:
		d.push(prefix + text)
	case text == "#REF!":
		d.push(text)
	default:
		d.push("#REF!" + text) // of a sheet deleted, as Excel shows it
	}
	return true
}

// rel3d reports whether the references to other sheets are relative to
// the cell of the formula: those of shared formulas are.
func (d *decoder) rel3d() bool { return d.shared }

// nameText returns the name n as the formula writes it: with the sheet it
// is of when that is another one, "Sheet1!Total".
func (d *decoder) nameText(n *name) string {
	if n.sheet < 0 || n.sheet == d.sheet || n.sheet >= len(d.rd.sheets) {
		return n.text
	}
	s := d.rd.sheets[n.sheet].name
	return sheetsText(s, s) + n.text
}

// nameX reads a ptgNameX token: a name of another workbook, or of an
// add-in, such as a function the file format does not know.
func (d *decoder) nameX(b8 bool) (string, bool) {
	rd := d.rd
	if !b8 {
		b := d.take(24)
		if b == nil {
			return "", false
		}
		idx := int(binx.U16(b, 10))
		if idx >= 1 && idx <= len(rd.names) {
			return rd.names[idx-1].text, true
		}
		return "#NAME?", true
	}
	b := d.take(6)
	if b == nil {
		return "", false
	}
	ixti, idx := int(binx.U16(b, 0)), int(binx.U16(b, 2))
	if ixti >= len(rd.xti) {
		return "#NAME?", true
	}
	x := rd.xti[ixti]
	if x.book < 0 || x.book >= len(rd.books) {
		return "#NAME?", true
	}
	sb := rd.books[x.book]
	switch {
	case sb.kind == bookSelf:
		if idx >= 1 && idx <= len(rd.names) {
			return d.nameText(&rd.names[idx-1]), true
		}
	case idx >= 1 && idx <= len(sb.names):
		if sb.kind == bookExternal {
			d.external = true
		}
		return formula.Unprefix(sb.names[idx-1]), true
	}
	return "#NAME?", true
}

// cellText writes the reference of a cell, "$" before its absolute parts.
func cellText(r, c int, rowRel, colRel bool) string { return colText(c, colRel) + rowText(r, rowRel) }

func colText(c int, rel bool) string {
	if rel {
		return formula.ColName(c)
	}
	return "$" + formula.ColName(c)
}

func rowText(r int, rel bool) string {
	if rel {
		return strconv.Itoa(r + 1)
	}
	return "$" + strconv.Itoa(r+1)
}

// sheetsText writes the sheets a reference names, and the "!" after
// them: in quotes when their names need them.
func sheetsText(first, last string) string {
	s := first
	quote := formula.QuoteSheet(first) != first
	if last != "" && last != first {
		s += ":" + last
		quote = quote || formula.QuoteSheet(last) != last
	}
	if quote {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'!"
	}
	return s + "!"
}

// errorText returns the text of an error value.
func errorText(e byte) string {
	if s, ok := errorTexts[e]; ok {
		return s
	}
	return "#N/A"
}

// numberText writes a number of a formula as Excel shows it: of 15
// significant digits at most, with an exponent when it is very small or
// very large.
func numberText(v float64) string {
	v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	if a := math.Abs(v); a != 0 && (a < 1e-9 || a >= 1e15) {
		return strconv.FormatFloat(v, 'E', -1, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
