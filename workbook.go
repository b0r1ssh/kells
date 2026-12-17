package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/model"
)

// Workbook is a spreadsheet: Ods or Xlsx, which kells writes and reads,
// or Xls, which it reads.
type Workbook struct {
	format Format
	model  model.Workbook
}

// NewWorkbook returns an empty workbook in format, Ods or Xlsx.
func NewWorkbook(format Format) (*Workbook, error) {
	if err := checkNew(format, workbook); err != nil {
		return nil, err
	}
	return &Workbook{format: format}, nil
}

// Format returns the format of the workbook, the one it was created in.
func (wb *Workbook) Format() Format { return wb.format }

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
	return notWritten(f)
}
