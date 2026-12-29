package model

// Workbook is a spreadsheet.
type Workbook struct {
	File
	Sheets []*Sheet
	// Date1904 counts dates from 1904, as Excel for the Mac did, rather
	// than from 1900.
	Date1904 bool
	// Calculation is how its formulas are computed.
	Calculation Calculation
	// Formats are the formats of the cells, each once: format n of a
	// cell is Formats[n-1]. FormatID adds them.
	Formats   []CellFormat
	formatIDs map[CellFormat]uint32
	// Font is the text formatting of the cells, which their formats change:
	// what it leaves unset is that of Calibri of 11 points, black.
	Font RunFormat
	// Active is the sheet shown when the workbook opens, from 0.
	Active int
	// Names are the names its formulas may refer to.
	Names []Name
}

// Calculation is how the formulas of a workbook are computed.
type Calculation struct {
	// Iterate computes the cells that refer to each other in a loop again
	// and again, where they are otherwise an error: MaxIterations times at
	// most, 100 when not set, or until they change by MaxChange at most,
	// 0.001 when not set.
	Iterate       bool
	MaxIterations Opt[int]
	MaxChange     Opt[float64]
	// AsDisplayed computes with numbers rounded as their cells show them.
	AsDisplayed bool
}

// DefaultSheetName is the name of the sheet a workbook without sheets gets
// when written: office suites open no workbook without one.
const DefaultSheetName = "Sheet1"

// ActiveSheet returns the sheet of sheets, those wb writes, shown when the
// workbook opens: the active one, unless it is out of sheets or hidden, then
// the first one shown.
func (wb *Workbook) ActiveSheet(sheets []*Sheet) int {
	if a := wb.Active; a >= 0 && a < len(sheets) && !sheets[a].Hidden {
		return a
	}
	for i, sh := range sheets {
		if !sh.Hidden {
			return i
		}
	}
	return 0
}

// HasFormulas reports whether a cell of sheets holds a formula.
func HasFormulas(sheets []*Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == FormulaCell {
					return true
				}
			}
		}
	}
	return false
}

// Format returns format id of the cells of wb, the default one for 0.
func (wb *Workbook) Format(id uint32) CellFormat {
	if id == 0 {
		return CellFormat{}
	}
	return wb.Formats[id-1]
}

// FormatID returns the id of format f in wb, adding f to wb.Formats the
// first time; the default format is 0.
func (wb *Workbook) FormatID(f CellFormat) uint32 {
	if f == (CellFormat{}) {
		return 0
	}
	if wb.formatIDs == nil {
		wb.formatIDs = make(map[CellFormat]uint32, len(wb.Formats))
		for i, g := range wb.Formats {
			if _, ok := wb.formatIDs[g]; !ok {
				wb.formatIDs[g] = uint32(i + 1)
			}
		}
	}
	if id, ok := wb.formatIDs[f]; ok {
		return id
	}
	wb.Formats = append(wb.Formats, f)
	id := uint32(len(wb.Formats))
	wb.formatIDs[f] = id
	return id
}

// Shown returns the format c is shown with: its format in wb, a date that
// sets no number format shown as ISO. Two cells of the same Format and
// ISOCode are shown alike.
func (wb *Workbook) Shown(c *Cell) CellFormat {
	f := wb.Format(c.Format)
	if f.NumFmt == "" {
		f.NumFmt = c.ISOCode()
	}
	return f
}

// The font of the cells of a workbook that sets none, that of Excel.
const (
	DefaultCellFont = "Calibri"
	DefaultCellSize = 11 * Point
)

// SetFont makes f the text formatting of the cells of wb, leaving unset
// what is that of a workbook that sets none.
func (wb *Workbook) SetFont(f RunFormat) {
	if f.Font == DefaultCellFont {
		f.Font = ""
	}
	if f.Size.Value == DefaultCellSize {
		f.Size = Opt[int64]{}
	}
	off := func(o *Opt[bool]) {
		if !o.Value {
			*o = Opt[bool]{}
		}
	}
	off(&f.Bold)
	off(&f.Italic)
	off(&f.Strike)
	if f.Underline.Value == UnderlineNone {
		f.Underline = Opt[Underline]{}
	}
	if f.Color.Value == 0 {
		f.Color = Opt[Color]{}
	}
	wb.Font = RunFormat{Font: f.Font, Size: f.Size, Bold: f.Bold, Italic: f.Italic, Strike: f.Strike, Underline: f.Underline, Color: f.Color}
}

// CellText returns the text formatting f of a cell over that of the cells
// of wb: whole, its font and its size always set.
func (wb *Workbook) CellText(f RunFormat) RunFormat {
	d := wb.Font
	if f.Font == "" {
		f.Font = d.Font
	}
	if f.Font == "" {
		f.Font = DefaultCellFont
	}
	if !f.Size.Set {
		f.Size = d.Size
	}
	if !f.Size.Set {
		f.Size = Some[int64](DefaultCellSize)
	}
	if !f.Bold.Set {
		f.Bold = d.Bold
	}
	if !f.Italic.Set {
		f.Italic = d.Italic
	}
	if !f.Strike.Set {
		f.Strike = d.Strike
	}
	if !f.Underline.Set {
		f.Underline = d.Underline
	}
	if !f.Color.Set {
		f.Color = d.Color
	}
	return f
}

// Name is a name given to cells or to a formula.
type Name struct {
	Name string
	// Sheet is the sheet whose formulas alone may use it, nil for a name of
	// the whole workbook.
	Sheet *Sheet
	// Formula is in the syntax of Excel, without "=", its relative
	// references seen from A1.
	Formula string
	Comment string
	Hidden  bool
}
