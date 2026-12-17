package kells

import (
	"fmt"
	"io"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/ods"
	"github.com/b0r1ssh/kells/internal/xlsx"
)

// Workbook is a spreadsheet: Ods or Xlsx, which kells writes and reads,
// or Xls, which it reads.
type Workbook struct {
	format Format
	model  model.Workbook
}

// NewWorkbook returns an empty workbook in format, Ods or Xlsx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application.
func NewWorkbook(format Format) (*Workbook, error) {
	if err := checkNew(format, workbook); err != nil {
		return nil, err
	}
	return &Workbook{format: format, model: model.Workbook{Meta: newMeta()}}, nil
}

// Format returns the format of the workbook, the one it was created in.
func (wb *Workbook) Format() Format { return wb.format }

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
	return &Sheet{model: s}, nil
}

// Sheets returns the sheets of the workbook, in order.
func (wb *Workbook) Sheets() []*Sheet {
	sheets := make([]*Sheet, len(wb.model.Sheets))
	for i, s := range wb.model.Sheets {
		sheets[i] = &Sheet{model: s}
	}
	return sheets
}

// Sheet returns the sheet called name, whatever the case, and whether the
// workbook has one.
func (wb *Workbook) Sheet(name string) (*Sheet, bool) {
	for _, s := range wb.model.Sheets {
		if strings.EqualFold(s.Name, name) {
			return &Sheet{model: s}, true
		}
	}
	return nil, false
}

// SetProperties replaces the properties of the workbook by p, after
// checking them: a field left empty is cleared. To change one property,
// read them with Properties, change it, then set them back.
func (wb *Workbook) SetProperties(p Properties) error { return setProperties(&wb.model.Meta, p) }

// Properties returns the properties of the workbook.
func (wb *Workbook) Properties() Properties { return propertiesOf(&wb.model.Meta) }

// SetCustomProperty sets the custom property name to value, which is a
// string, an integer, a float, a bool or a time.Time. A property of that
// name keeps its place; a new one goes after the others.
func (wb *Workbook) SetCustomProperty(name string, value any) error {
	return setCustom(&wb.model.Meta, name, value)
}

// DeleteCustomProperty removes the custom property name. It fails when the
// workbook has no custom property of that name.
func (wb *Workbook) DeleteCustomProperty(name string) error {
	return deleteCustom(&wb.model.Meta, name)
}

// CustomProperties returns the custom properties of the workbook, in their
// order. Integers come as int64, floats as float64.
func (wb *Workbook) CustomProperties() []CustomProperty { return customOf(&wb.model.Meta) }

// Touch records a save of the workbook by the person called by, as office
// suites do on each save: the date of modification becomes now, the
// revision goes up by one and, when by is not empty, by becomes the last
// author. Save does not call it.
func (wb *Workbook) Touch(by string) { touch(&wb.model.Meta, by) }

// Save writes the workbook to the file at path, in the format its
// extension names: .ods or .xlsx. When that format is not the format of
// the workbook, Save converts the workbook; the workbook keeps its format.
func (wb *Workbook) Save(path string) error {
	f, err := saveFormat(path, workbook)
	if err != nil {
		return err
	}
	if err := saveFile(path, func(w io.Writer) error { return writeWorkbook(w, &wb.model, f) }); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the workbook to w, in its format.
func (wb *Workbook) Write(w io.Writer) error {
	if err := writeWorkbook(w, &wb.model, wb.format); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writeWorkbook writes m to w in f, a format kells writes workbooks in.
func writeWorkbook(w io.Writer, m *model.Workbook, f Format) error {
	switch f {
	case Xlsx:
		return xlsx.Write(w, m)
	case Ods:
		return ods.Write(w, m)
	}
	return fmt.Errorf("writing %v: %w", f, ErrUnsupported)
}
