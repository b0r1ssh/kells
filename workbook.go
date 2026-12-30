package kells

import (
	"fmt"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
)

// Workbook is a spreadsheet: Ods or Xlsx, which kells writes and reads,
// or Xls, which it reads.
type Workbook struct {
	file
	model *model.Workbook
}

// newWorkbook returns the workbook of the model m, of a file in format saved
// again with the protection prot.
func newWorkbook(format Format, m *model.Workbook, prot protection) *Workbook {
	return &Workbook{file: file{format: format, protection: prot, anyModel: m}, model: m}
}

// NewWorkbook returns an empty workbook in format, Ods or Xlsx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application.
func NewWorkbook(format Format) (*Workbook, error) {
	if err := checkNew(format, workbook); err != nil {
		return nil, err
	}
	return newWorkbook(format, &model.Workbook{File: model.File{Meta: newMeta()}}, protection{}), nil
}

// AddSheet adds an empty sheet called name after the others. The name
// follows the rules of Excel: 31 characters at most, none of
// : \ / ? * [ ], no apostrophe at either end, and no other sheet of that
// name, whatever the case. A workbook saved without sheets gets an empty
// one, called Sheet1, which office suites need.
func (wb *Workbook) AddSheet(name string) (*Sheet, error) {
	if err := checkSheetName(name, wb.model.Sheets); err != nil {
		return nil, err
	}
	s := &model.Sheet{Name: name}
	wb.model.Sheets = append(wb.model.Sheets, s)
	wb.model.Calculated = false
	return &Sheet{model: s, book: wb.model}, nil
}

// Sheets returns the sheets of the workbook, in order.
func (wb *Workbook) Sheets() []*Sheet {
	sheets := make([]*Sheet, len(wb.model.Sheets))
	for i, s := range wb.model.Sheets {
		sheets[i] = &Sheet{model: s, book: wb.model}
	}
	return sheets
}

// Sheet returns the sheet called name, whatever the case, and whether the
// workbook has one.
func (wb *Workbook) Sheet(name string) (*Sheet, bool) {
	for _, s := range wb.model.Sheets {
		if strings.EqualFold(s.Name, name) {
			return &Sheet{model: s, book: wb.model}, true
		}
	}
	return nil, false
}

// SetDate1904 makes the workbook count dates from 1904-01-01, as Excel for
// the Mac did, or from 1900-01-01, as it does now. The dates of the cells
// stay the same; formulas that compute with dates as numbers may not. It
// fails when a cell holds a date before 1904 and on is true.
func (wb *Workbook) SetDate1904(on bool) error {
	if on {
		first := firstDate(true)
		for _, sh := range wb.model.Sheets {
			for _, r := range sh.Rows {
				for _, c := range r.Cells {
					if c.Type == model.DateCell && c.Time.Before(first) {
						return fmt.Errorf("kells: sheet %s holds the date %s, before 1904", sh.Name, c.Time.Format(time.DateOnly))
					}
				}
			}
		}
	}
	if on != wb.model.Date1904 {
		wb.model.Date1904, wb.model.Calculated = on, false
	}
	return nil
}

// Date1904 reports whether the workbook counts dates from 1904.
func (wb *Workbook) Date1904() bool { return wb.model.Date1904 }

// SetDefaultFont sets the font of the cells whose formats set none, and its
// size, from 1 to 409 points: in a new workbook, that of the body of its
// theme, Calibri, of 11 points.
func (wb *Workbook) SetDefaultFont(name string, size Length) error {
	if name == "" {
		return fmt.Errorf("kells: a default font without name")
	}
	if size < Pt(1) || size > Pt(409) {
		return fmt.Errorf("kells: font size %v out of the range of 1 to 409 points", size)
	}
	f := wb.model.CellText(model.RunFormat{})
	f.Font, f.Size = name, model.Some(int64(size))
	wb.model.SetFont(f)
	return nil
}

// DefaultFont returns the font of the cells whose formats set none, and its
// size.
func (wb *Workbook) DefaultFont() (name string, size Length) {
	f := wb.model.CellText(model.RunFormat{})
	return wb.model.Theme.Font(f.Font), Length(f.Size.Value)
}
