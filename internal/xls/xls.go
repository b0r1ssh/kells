// Package xls reads the workbooks of .xls files, those of Excel 97 to
// 2003 (BIFF8) and of Excel 5 and 95 (BIFF5 and BIFF7), into the workbook
// model ([MS-XLS]). kells does not write them.
//
// The Workbook stream of a .xls file, Book for Excel 5 and 95, is a
// sequence of records: the globals of the workbook, then the substream of
// each sheet, each from its BOF record to its EOF record. A record holds
// at most 8,224 bytes, the CONTINUE records after it the rest.
//
// Every offset and size read is checked, since the files are untrusted:
// what a file damages is left out, never a panic.
//
// A file protected by a password is obfuscated with XOR, or encrypted with
// RC4 or RC4 CryptoAPI, past the FILEPASS record of its globals: the
// stream is decrypted before it is read.
package xls

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
	"github.com/b0r1ssh/kells/internal/numfmt"
)

// The kinds of sheets of a BOUNDSHEET record.
const (
	sheetWorksheet = 0 // or a dialog sheet
	sheetMacro     = 1
	sheetChart     = 2
	sheetModule    = 6 // of Visual Basic
)

// boundSheet is a sheet as the globals of the workbook list it.
type boundSheet struct {
	pos    int // where its substream starts
	name   string
	hidden bool
	kind   int
}

// reader reads the Workbook stream of a .xls file.
type reader struct {
	b        []byte
	biff     int // 8 for Excel 97 and later, 5 for Excel 5 and 95
	codepage int
	wb       *model.Workbook
	// strings are the strings the cells share, formats the number formats
	// of the workbook by their id, xfs the formats of the cells, fonts their
	// fonts and palette the colors 8 to 63 the workbook states; defaultFont
	// is that of the cells of no other.
	strings     []string
	formats     map[int]string
	xfs         []xf
	fonts       []font
	palette     []model.Color
	defaultFont model.RunFormat
	// packedTheme is the package of the theme, nil for that of Office 2007,
	// dxfs are the DXF records, and styles the records of the table styles,
	// which take the formats of their parts from these.
	packedTheme []byte
	dxfs        [][]byte
	styles      []*record
	sheets      []boundSheet
	active      int
	// names are the defined names, comments their comments, by name;
	// books, xti and extern5 the workbooks and sheets references to other
	// sheets name, in BIFF8 and in BIFF5.
	names    []name
	comments map[string]string
	books    []supBook
	xti      []xti
	extern5  []string
	// budget is the most bytes of shared formulas still to write out for
	// cells, and columns the most columns still to read, as in xlsx.
	budget, columns int
	// art is the OfficeArt drawing group of the workbook, which holds the
	// pictures of its drawings.
	art []byte
}

// The bounds of what a workbook makes of its records, as in xlsx: a record
// of a few bytes may make formulas or columns by the thousand.
const (
	maxShared  = 1 << 28
	maxColumns = 1 << 22
)

// Read reads the workbook of the compound file of src, a .xls file: its
// properties, its sheets, in order, and their cells, decrypted with
// src.Password when it is protected, which it reports in src.Protected. A
// password that does not open it gives an error matching
// errs.ErrPassword.
func (Codec) Read(src *codec.Source) (*model.Workbook, error) {
	c, password := src.CFB, src.Password
	b, err := workbookStream(c)
	if err != nil {
		return nil, err
	}
	wb, key, protected, err := read(b, password)
	if err != nil {
		return nil, err
	}
	wb.Meta = key.Meta(c)
	// LibreOffice may state 0 for a text, as others do for all the results.
	wb.Calculated = wb.Calculated && strings.Contains(wb.Meta.Application, "Excel")
	src.Protected = protected
	return wb, nil
}

// Codec reads xls files, which kells does not write: see [codec.Reader].
type Codec struct{}

// workbookStream returns the Workbook stream of c, or else its Book
// stream, which Excel 5 and 95 write.
func workbookStream(c *cfb.Reader) ([]byte, error) {
	for _, name := range []string{"Workbook", "Book"} {
		e := c.Root.Find(name)
		if e == nil || e.Kind != cfb.KindStream {
			continue
		}
		b, err := e.Bytes()
		if err != nil {
			return nil, fmt.Errorf("stream %s: %w: %w", name, errs.ErrCorrupt, err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("no Workbook stream: %w", errs.ErrCorrupt)
}

// IsEncrypted reports whether the .xls file of the compound file c is
// encrypted: whether its globals hold a FILEPASS record.
func IsEncrypted(c *cfb.Reader) (bool, error) {
	b, err := workbookStream(c)
	if err != nil {
		return false, err
	}
	if _, err := version(b); err != nil {
		return false, err
	}
	encrypted := false
	records(b, 0, func(r *record) bool {
		encrypted = r.typ == recFilePass
		return !encrypted && r.typ != recEOF
	})
	return encrypted, nil
}

// version returns the version of BIFF of the Workbook stream b, from its
// first BOF record: 8, or 5 for Excel 5 and 95.
func version(b []byte) (int, error) {
	switch int(binx.U16(b, 0)) {
	case recBOF:
		if v := int(binx.U16(b, 4)); v >= 0x0600 || v == 0 {
			return 8, nil
		} else if v >= 0x0500 {
			return 5, nil
		}
	case recBOF2, recBOF3, recBOF4:
	default:
		return 0, fmt.Errorf("a Workbook stream without BOF record: %w", errs.ErrCorrupt)
	}
	return 0, fmt.Errorf("files of Excel 4 and older: %w", errs.ErrUnsupported)
}

// read reads the workbook of the Workbook stream b: its globals, the
// formats of its cells among them, then its sheets. A stream protected by
// a password is decrypted with password, in a copy: read returns the key
// of RC4, nil for XOR or none, and whether the file needs the password.
func read(b []byte, password string) (*model.Workbook, *offcrypto.BinaryKey, bool, error) {
	biff, err := version(b)
	if err != nil {
		return nil, nil, false, err
	}
	var key *offcrypto.BinaryKey
	var protected bool
	if fp := filePass(b); fp != nil {
		b = bytes.Clone(b) // the compound file may share it
		if key, protected, err = decrypt(b, fp, biff, password); err != nil {
			return nil, nil, false, err
		}
	}
	rd := &reader{b: b, biff: biff, codepage: 1252, wb: &model.Workbook{Calculated: true}, formats: map[int]string{}, comments: map[string]string{},
		budget: maxShared, columns: maxColumns}
	end := rd.globals()
	end += 4 + int(binx.U16(b, end+2)) // past the EOF record of the globals
	if end > len(b) {
		return nil, nil, false, fmt.Errorf("%w: the workbook is cut short", errs.ErrCorrupt)
	}
	rd.wb.SetTheme(officeTheme)
	if rd.packedTheme != nil {
		rd.readTheme()
	}
	rd.readDefaultFont()
	rd.readTableStyles()
	// The sheets, where their BOUNDSHEET records say they start, or one
	// after the other after the globals when they say none.
	next := end
	read := map[int]bool{}
	active := rd.active
	byIndex := make([]*model.Sheet, len(rd.sheets)) // the sheets read, nil for those left out
	for i, bs := range rd.sheets {
		if bs.kind != sheetWorksheet {
			continue // a chart, macros or Visual Basic, which kells does not read
		}
		pos := bs.pos
		if pos <= 0 || int(binx.U16(b, pos)) != recBOF {
			pos = next
		}
		// A substream is that of one sheet.
		if int(binx.U16(b, pos)) != recBOF || read[pos] {
			return nil, nil, false, fmt.Errorf("%w: the sheet %q is missing", errs.ErrCorrupt, bs.name)
		}
		read[pos] = true
		sh := &model.Sheet{Name: bs.name, Hidden: bs.hidden}
		var chart bool
		next, chart = rd.readSheet(sh, i, pos)
		if next > len(b) {
			return nil, nil, false, fmt.Errorf("%w: the sheet %q is cut short", errs.ErrCorrupt, bs.name)
		}
		if chart {
			continue // a chart sheet its BOUNDSHEET record calls a worksheet
		}
		if i == active {
			rd.wb.Active = len(rd.wb.Sheets)
		}
		rd.wb.Sheets = append(rd.wb.Sheets, sh)
		byIndex[i] = sh
	}
	rd.readNames(byIndex)
	formula.FreeNames(rd.wb)
	formula.SettleTables(rd.wb)
	return rd.wb, key, protected, nil
}

// globals reads the records of the globals of the workbook. It returns
// where their EOF record starts.
func (rd *reader) globals() int {
	var cur *supBook
	return records(rd.b, 0, func(r *record) bool {
		d := r.data
		switch r.typ {
		case recEOF:
			return false
		case recMsoDrawingGroup:
			rd.art = append(rd.art, r.all()...)
		case recCodePage:
			rd.codepage = codePage(int(binx.U16(d, 0)))
		case recDateMode:
			rd.wb.Date1904 = int(binx.U16(d, 0)) != 0
		case recPrecision:
			rd.wb.Calculation.AsDisplayed = len(d) >= 2 && binx.U16(d, 0) == 0
		case recWindow1:
			rd.active = int(binx.U16(d, 10))
		case recBoundSht:
			bs := boundSheet{pos: int(binx.U32(d, 0)), hidden: int(binx.U8(d, 4))&3 != 0, kind: int(binx.U8(d, 5))}
			bs.name = rd.shortString(newCursor(r, 6))
			rd.sheets = append(rd.sheets, bs)
		case recSST:
			rd.readSST(r)
		case recFormat:
			rd.readFormat(r)
		case recXF:
			rd.xfs = append(rd.xfs, rd.readXF(d))
		case recXFExt:
			rd.readXFExt(d)
		case recFont:
			rd.fonts = append(rd.fonts, rd.readFont(r))
		case recPalette:
			rd.readPalette(d)
		case recSupBook:
			rd.books = append(rd.books, rd.readSupBook(r))
			cur = &rd.books[len(rd.books)-1]
		case recExternSh:
			rd.readExternSheet(r)
		case recExternNm:
			if rd.biff >= 8 {
				rd.externName(r, cur)
			}
		case recName:
			rd.readName(r)
		case recNameCmt:
			rd.readNameComment(r)
		case recDXF:
			rd.dxfs = append(rd.dxfs, r.data)
		case recTableStyle, recStyleElement:
			rd.styles = append(rd.styles, r)
		case recTheme:
			if b := r.all(); len(b) > frtHeader+4 {
				rd.packedTheme = b[frtHeader+4:]
			}
		}
		return true
	})
}

// codePage returns the code page of Windows of the value of a CODEPAGE
// record: those of Excel for the Mac and for Windows that Excel 5 writes
// apart.
func codePage(v int) int {
	switch v {
	case 0x8000:
		return 10000 // Mac Roman
	case 0x8001:
		return 1252
	}
	return v
}

// decode returns the text of the bytes b of a file of Excel 5 or 95, in
// its code page.
func (rd *reader) decode(b []byte) string { return msbin.Decode(b, rd.codepage) }

// shortString reads a string whose count of characters is a byte, as the
// names of sheets are: a ShortXLUnicodeString in BIFF8.
func (rd *reader) shortString(c *cursor) string {
	n := c.u8()
	if rd.biff < 8 {
		return rd.decode(c.bytes(n))
	}
	return c.chars(n, c.u8()&1 != 0)
}

// string16 reads a string whose count of characters is a word: an
// XLUnicodeString in BIFF8, the runs of formatting and the phonetic data
// of a rich one skipped.
func (rd *reader) string16(c *cursor) string {
	n := c.u16()
	if rd.biff < 8 {
		return rd.decode(c.bytes(n))
	}
	return richString(c, n)
}

// richString reads the flags and the characters of an
// XLUnicodeRichExtendedString of n characters, its runs of formatting and
// its phonetic data skipped.
func richString(c *cursor, n int) string {
	flags := c.u8()
	runs, ext := 0, 0
	if flags&0x08 != 0 {
		runs = c.u16()
	}
	if flags&0x04 != 0 {
		ext = int(int32(c.u32()))
	}
	s := c.chars(n, flags&1 != 0)
	c.skip(4*runs + max(ext, 0))
	return s
}

// readSST reads the table of the strings the cells share ([MS-XLS]
// 2.4.265).
func (rd *reader) readSST(r *record) {
	c := newCursor(r, 8)
	n := int(binx.U32(r.data, 4))
	n = min(n, c.left()/3+1) // a string takes three bytes at least
	rd.strings = make([]string, 0, max(n, 0))
	for i := 0; i < n && !c.bad; i++ {
		rd.strings = append(rd.strings, richString(c, c.u16()))
	}
}

// readFormat reads a FORMAT record: a number format and its id.
func (rd *reader) readFormat(r *record) {
	id := int(binx.U16(r.data, 0))
	c := newCursor(r, 2)
	if rd.biff < 8 {
		rd.formats[id] = rd.decode(c.bytes(c.u8()))
		return
	}
	rd.formats[id] = rd.string16(c)
}

// isDate reports whether the cells of the XF of index i show dates: the
// number format of the XF is one of dates.
func (rd *reader) isDate(i int) bool {
	if i < 0 || i >= len(rd.xfs) {
		return false
	}
	id := rd.xfs[i].format
	code, ok := rd.formats[id]
	if !ok {
		code = numfmt.Builtin(id)
	}
	return numfmt.IsDate(code)
}
