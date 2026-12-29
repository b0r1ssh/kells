package xls

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// sharedTable is the kind of the shared features that are tables, as FEATURE11
// and FEATURE12 records number them.
const sharedTable = 5

// The sources of tables other than the cells of their sheet (SourceType).
const (
	fromSharePoint = 1
	fromQuery      = 3
)

// The flags of a table (TableFeatureType) and of its columns
// (Feat11FieldDataItem).
const (
	tableFilter   = 1 << 1
	tableCell     = 1 << 9 // a cell of an XML map, not a table
	tableProvider = 1 << 14
	tableEntryID  = 1 << 20

	columnButtonHidden = 1 << 1
	columnXMLMap       = 1 << 2
	columnFormula      = 1 << 3
	columnTotal        = 1 << 7
	columnTotalArray   = 1 << 8
	columnStyleName    = 1 << 9
	columnTotalText    = 1 << 10
)

// readTable reads a FEATURE11 or FEATURE12 record: a table of the sheet
// ([MS-XLS] 2.4.111 and 2.5.266).
func (sr *sheetReader) readTable(r *record) {
	sr.table = nil
	c := bytesCursor(r.all(), frtHeader)
	if c.u16() != sharedTable {
		return
	}
	c.skip(5)
	ranges := c.u16()
	c.skip(6)
	var rng model.CellRange
	rng.Top, rng.Bottom, rng.Left, rng.Right = c.u16(), c.u16(), c.u16(), c.u16()
	c.skip(8 * (ranges - 1))
	t := &model.SheetTable{Range: rng}
	source := c.u32()
	c.skip(4) // its number in the sheet
	t.Look.HeaderRow, t.Look.TotalRow = c.u32() != 0, c.u32() != 0
	c.skip(12)
	flags := c.u32()
	c.skip(32)
	t.Name = sr.string16(c)
	columns := c.u16()
	if ranges == 0 || flags&tableCell != 0 || c.bad {
		return
	}
	sr.table, sr.sh.Tables = t, append(sr.sh.Tables, t)
	if flags&tableProvider != 0 {
		sr.string16(c)
	}
	if flags&tableEntryID != 0 {
		sr.string16(c)
	}
	hidden := 0 // the columns whose buttons are
	for range columns {
		c.skip(16)
		total := c.u32()
		c.skip(4)
		has := c.u32()
		insert := c.u32()
		c.skip(4)
		sr.string16(c) // its name in its source
		name := sr.string16(c)
		if c.bad {
			break
		}
		t.Columns = append(t.Columns, model.SheetColumn{Name: name})
		if has&columnButtonHidden != 0 {
			hidden++
		}
		if source == fromSharePoint || has&columnTotalArray != 0 {
			break // the sizes of what follows are not stated
		}
		c.skip(int(total) + int(insert)) // the formats of its cells in these rows
		if flags&tableFilter != 0 {
			size := c.u32()
			c.skip(2 + int(size))
		}
		if has&columnXMLMap != 0 && c.u16() > 0 {
			c.skip(8)
			sr.string16(c)
		}
		if has&columnFormula != 0 {
			c.skip(c.u16())
		}
		if has&columnTotal != 0 {
			c.skip(c.u16())
		}
		if has&columnTotalText != 0 {
			sr.string16(c)
		}
		if source == fromQuery {
			c.skip(4)
		}
		if !t.Look.HeaderRow {
			c.skip(int(c.u32())) // the format of its cell in a header row
			if has&columnStyleName != 0 {
				sr.string16(c)
			}
		}
	}
	t.Filter = flags&tableFilter != 0 && (hidden == 0 || hidden < columns)
}

// readTableInfo reads the LIST12 record d, which tells more of the table before
// it: its look, or its name when it is not the one of its source ([MS-XLS]
// 2.4.157).
func (sr *sheetReader) readTableInfo(d []byte) {
	if sr.table == nil {
		return
	}
	c := bytesCursor(d, frtHeader)
	kind := c.u16()
	c.skip(4)
	switch kind {
	case 1:
		flags := c.u16()
		l := &sr.table.Look
		l.FirstColumn, l.LastColumn, l.BandedRows, l.BandedColumns = flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&8 != 0
		sr.table.Style = sr.string16(c)
	case 2:
		if name := sr.string16(c); name != "" {
			sr.table.Name = name
		}
	}
}

// styleParts are the parts of a table the elements of a style format, by the
// number of their type; those after them are of pivot tables.
var styleParts = [...]model.TablePart{model.WholeTable, model.HeaderRow, model.TotalRow, model.FirstColumn, model.LastColumn,
	model.OddRows, model.EvenRows, model.OddColumns, model.EvenColumns,
	model.TopLeftCell, model.TopRightCell, model.BottomLeftCell, model.BottomRightCell}

// readTableStyles reads the table styles the workbook defines from their
// records, once the globals are read: a TABLESTYLE for each, then a
// TABLESTYLEELEMENT for each part they format, which gives the DXF record of its
// format. Excel shows its own styles whatever a file defines under their names.
func (rd *reader) readTableStyles() {
	var s *model.TableStyle // nil for a style no table shows, as those of pivot tables
	for _, r := range rd.styles {
		c := bytesCursor(r.data, frtHeader)
		if r.typ == recTableStyle {
			flags := c.u16()
			c.skip(4)
			name := c.chars(c.u16(), true)
			if s = nil; flags&4 != 0 && len(rd.wb.TableStyles) < model.MaxSheetStyles && !model.IsExcelTableStyle(name) {
				s = &model.TableStyle{Name: name}
				rd.wb.TableStyles = append(rd.wb.TableStyles, s)
			}
			continue
		}
		kind, band, dxf := c.u32(), c.u32(), c.u32()
		if s == nil || c.bad || kind >= uint32(len(styleParts)) {
			continue
		}
		f := &s.Parts[styleParts[kind]]
		if dxf < uint32(len(rd.dxfs)) {
			*f = rd.partFormat(rd.dxfs[dxf])
		}
		if band > 1 {
			f.Band = int(min(band, model.MaxSheetBand))
		}
	}
}

// The types of the properties of DXF records (XFProp) that a table style takes,
// beside the lines, those of partLines.
const (
	propPattern   = 0x00
	propFore      = 0x01
	propBack      = 0x02
	propStop      = 0x04 // of a gradient
	propText      = 0x05
	propAlign     = 0x0F
	propFont      = 0x18
	propBold      = 0x19
	propUnderline = 0x1A
	propItalic    = 0x1C
	propStrike    = 0x1D
	propSize      = 0x24
	propScheme    = 0x25
)

// partLines are the lines of a part of a table, by the types of their properties.
var partLines = map[int]int{0x06: model.TopLine, 0x07: model.BottomLine, 0x08: model.LeftLine, 0x09: model.RightLine,
	0x0B: model.ColumnLine, 0x0C: model.RowLine}

// partFormat returns what the DXF record d sets of a part of a table: the fill,
// the lines, and the font and the alignment of the text.
func (rd *reader) partFormat(d []byte) model.PartFormat {
	var f model.PartFormat
	var fore, back model.Opt[model.Color]
	var stops []model.Color
	pattern, scheme := -1, 0
	c := bytesCursor(d, frtHeader+4)
	for range c.u16() {
		kind, size := c.u16(), c.u16()
		v := c.bytes(size - 4)
		if c.bad {
			break
		}
		on := binx.U8(v, 0) != 0
		switch kind {
		case propPattern:
			pattern = int(binx.U8(v, 0))
		case propFore:
			fore = rd.propColor(v)
		case propBack:
			back = rd.propColor(v)
		case propStop:
			if color := rd.propColor(v[min(10, len(v)):]); color.Set {
				stops = append(stops, color.Value)
			}
		case propText:
			f.Run.Color = rd.propColor(v)
		case propAlign:
			if a := int(binx.U8(v, 0)); a < len(horizontals) {
				f.Paragraph.Align = horizontals[a]
			}
		case propFont:
			name := bytesCursor(v, 0)
			f.Run.Font = name.chars(name.u16(), true)
		case propScheme:
			scheme = int(binx.U8(v, 0))
		case propSize:
			if size := int64(binx.U32(v, 0)); size > 0 {
				f.Run.Size = model.Some(size * model.Twip)
			}
		case propBold:
			f.Run.Bold = model.Some(binx.U16(v, 0) >= 700)
		case propUnderline:
			f.Run.Underline = model.Some(underline(int(binx.U16(v, 0))))
		case propItalic:
			f.Run.Italic = model.Some(on)
		case propStrike:
			f.Run.Strike = model.Some(on)
		default:
			line, ok := partLines[kind]
			if s := int(binx.U16(v, 8)); ok && s < len(borderStyles) {
				b := model.Border{Style: borderStyles[s]}
				if s > 0 {
					b.Color = rd.propColor(v).Value
				}
				f.Lines[line] = model.Some(b)
			}
		}
	}
	f.Run.Font = rd.schemeFont(f.Run.Font, scheme)
	switch {
	case len(stops) > 0:
		f.Fill = model.FillOf(model.Some(model.Average(stops)))
	case pattern == 0:
		f.Fill = model.Some(model.CellFill{})
	case pattern == 1 || pattern < 0: // solid, of the color of its background
		if !back.Set {
			back = fore
		}
		f.Fill = model.FillOf(back)
	case pattern > 1 && pattern < len(patternCovers):
		if !back.Set {
			back.Value = 0xFFFFFF
		}
		f.Fill = model.FillOf(model.Some(model.Mix(fore.Value, back.Value, patternCovers[pattern])))
	}
	return f
}

// propColor returns the color of the property v (XFPropColor), which Excel works
// out whatever says it, linked to the theme when it is one of its colors: unset
// for an automatic one.
func (rd *reader) propColor(v []byte) model.Opt[model.Color] {
	kind := binx.U8(v, 0) >> 1
	if binx.U8(v, 0)&1 == 0 || kind == 0 || kind > 3 || len(v) < 7 {
		return model.Opt[model.Color]{}
	}
	c := model.Color(v[4])<<16 | model.Color(v[5])<<8 | model.Color(v[6])
	if kind == 3 {
		themed, _ := rd.themeColor(uint32(v[1]), float64(int16(binx.U16(v, 2)))/maxTint)
		if link, ok := themed.Link(); ok {
			c = rd.wb.Theme.Own(c.Linked(link))
		}
	}
	return model.Some(c)
}
