package xls

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
)

// The kinds of the workbooks a SUPBOOK record names.
const (
	bookSelf     = iota // this workbook
	bookAddIn           // the functions of add-ins
	bookExternal        // another workbook
	bookOther           // links by DDE and OLE
)

// supBook is a workbook references to other sheets name ([MS-XLS]
// 2.4.271): its kind, and the names of the EXTERNNAME records after it.
type supBook struct {
	kind  int
	names []string
}

// xti is an entry of the EXTERNSHEET record: a workbook, and the first and
// last of its sheets a reference spans.
type xti struct {
	book, first, last int
}

// name is a NAME record: a defined name, and its formula.
type name struct {
	text    string // as formulas show it
	sheet   int    // the index of the sheet it is of, -1 for the workbook
	hidden  bool
	skipped bool // a name the model does not hold: of a macro or of a newer function
	rgce    []byte
	extra   []byte
}

// readSupBook reads a SUPBOOK record.
func (rd *reader) readSupBook(r *record) supBook {
	switch cch := int(binx.U16(r.data, 2)); {
	case cch == 0x0401:
		return supBook{kind: bookSelf}
	case cch == 0x3A01:
		return supBook{kind: bookAddIn}
	case cch >= 1 && cch <= 0xFF:
		return supBook{kind: bookExternal}
	}
	return supBook{kind: bookOther}
}

// readExternSheet reads an EXTERNSHEET record: the entries of BIFF8, or
// the encoded name of a sheet of BIFF5.
func (rd *reader) readExternSheet(r *record) {
	if rd.biff >= 8 {
		n := int(binx.U16(r.data, 0))
		c := newCursor(r, 2)
		for i := 0; i < n && !c.bad; i++ {
			rd.xti = append(rd.xti, xti{book: c.u16(), first: int(int16(c.u16())), last: int(int16(c.u16()))})
		}
		return
	}
	c := newCursor(r, 0)
	rd.extern5 = append(rd.extern5, rd.decode(c.bytes(c.u8())))
}

// builtinNames are the names of the built-in names of Excel, by their
// number, the first character of their NAME record.
var builtinNames = []string{"Consolidate_Area", "Auto_Open", "Auto_Close", "Extract", "Database",
	"Criteria", "Print_Area", "Print_Titles", "Recorder", "Data_Form", "Auto_Activate",
	"Auto_Deactivate", "Sheet_Title", "_FilterDatabase"}

// readName reads a NAME record ([MS-XLS] 2.4.150).
func (rd *reader) readName(r *record) {
	d := r.data
	flags, cch, cce, itab := int(binx.U16(d, 0)), int(binx.U8(d, 3)), int(binx.U16(d, 4)), int(binx.U16(d, 8))
	c := newCursor(r, 14)
	var text string
	if rd.biff >= 8 {
		text = c.chars(cch, c.u8()&1 != 0)
	} else {
		text = rd.decode(c.bytes(cch))
	}
	n := name{text: text, sheet: itab - 1, hidden: flags&0x01 != 0,
		// The names of the procedures of macros have no formula.
		skipped: flags&0x0E != 0 && cce == 0}
	if flags&0x20 != 0 && text != "" { // a built-in name, of its number
		if i := int(text[0]); i < len(builtinNames) {
			n.text = "_xlnm." + builtinNames[i]
		}
	}
	// The names of functions newer than the file format, which formulas
	// call, are no names of the workbook.
	if u := formula.Unprefix(n.text); u != n.text {
		n.text, n.skipped = u, true
	}
	rest := c.bytes(c.left())
	cce = min(cce, len(rest))
	n.rgce, n.extra = rest[:cce], rest[cce:]
	rd.names = append(rd.names, n)
}

// readNameComment reads a NAMECMT record of Excel 2007: the comment of a
// name.
func (rd *reader) readNameComment(r *record) {
	d := r.data
	cchName, cchComment := int(binx.U16(d, 12)), int(binx.U16(d, 14))
	c := newCursor(r, 16)
	nm := c.chars(cchName, c.u8()&1 != 0)
	cm := c.chars(cchComment, c.u8()&1 != 0)
	if !c.bad {
		rd.comments[nm] = cm
	}
}

// readNames gives the workbook its names, their formulas decoded once the
// sheets are known; sheets are the sheets read, by the index of their
// BOUNDSHEET record, nil for those left out.
func (rd *reader) readNames(sheets []*model.Sheet) {
	for _, n := range rd.names {
		if n.skipped || n.text == "" {
			continue
		}
		f, ok := rd.formula(n.rgce, n.extra, n.sheet, 0, 0, false)
		if !ok {
			continue
		}
		nm := model.Name{Name: n.text, Formula: f, Hidden: n.hidden, Comment: rd.comments[n.text]}
		if n.sheet >= 0 {
			if n.sheet >= len(sheets) || sheets[n.sheet] == nil {
				continue // of a sheet left out
			}
			nm.Sheet = sheets[n.sheet]
		}
		rd.wb.Names = append(rd.wb.Names, nm)
	}
}

// sheetPrefix returns the sheets the entry ixti of the EXTERNSHEET record
// names, as formulas write them, "Sheet1!", "'My sheet'!", "Sheet1:Sheet3!",
// "" for the workbook itself; false for a sheet that is no more. A sheet
// of another workbook makes the formula one the model does not hold.
func (d *decoder) sheetPrefix(ixti int) (string, bool) {
	rd := d.rd
	if ixti < 0 || ixti >= len(rd.xti) {
		return "", false
	}
	x := rd.xti[ixti]
	if x.book < 0 || x.book >= len(rd.books) {
		return "", false
	}
	switch rd.books[x.book].kind {
	case bookSelf:
		if x.first == -2 {
			return "", true
		}
		if x.first < 0 || x.first >= len(rd.sheets) || x.last < 0 || x.last >= len(rd.sheets) {
			return "", false
		}
		return sheetsText(rd.sheets[x.first].name, rd.sheets[x.last].name), true
	case bookExternal:
		d.external = true
		return "", true
	}
	return "", false
}

// sheetPrefix5 returns the sheets a reference of BIFF5 names: sheets of
// this workbook for a negative ixals, by their indexes, else the encoded
// name of an EXTERNSHEET record.
func (d *decoder) sheetPrefix5(ixals, first, last int) (string, bool) {
	rd := d.rd
	if ixals < 0 {
		if first < 0 || first >= len(rd.sheets) || last < 0 || last >= len(rd.sheets) {
			return "", false
		}
		return sheetsText(rd.sheets[first].name, rd.sheets[last].name), true
	}
	if ixals == 0 || ixals > len(rd.extern5) {
		return "", false
	}
	s := rd.extern5[ixals-1]
	if s != "" && s[0] == 0x03 { // a sheet of this workbook
		return sheetsText(s[1:], s[1:]), true
	}
	d.external = true
	return "", true
}

// externName reads an EXTERNNAME record of BIFF8 into the workbook cur
// names: a name of another workbook, or a function of an add-in.
func (rd *reader) externName(r *record, cur *supBook) {
	if cur == nil {
		return
	}
	n := int(binx.U8(r.data, 6))
	c := newCursor(r, 7)
	cur.names = append(cur.names, strings.TrimSpace(c.chars(n, c.u8()&1 != 0)))
}
