// Package kells writes, then reads, LibreOffice and Microsoft Office files:
// text documents (odt, docx), presentations (odp, pptx) and spreadsheets
// (ods, xlsx). The legacy binary formats (doc, ppt, xls) are read only.
//
// A file is created in a format, then built with methods that say what
// they do, and saved:
//
//	doc, err := kells.NewDocument(kells.Docx)
//	if err != nil {
//		return err
//	}
//	err = doc.Save("report.docx")
//
// Save picks the format from the extension of the file: saving a document
// created as Docx to "report.odt" converts it.
//
// A file is opened, edited and saved again the same way:
//
//	doc, err := kells.OpenDocument("report.docx")
//	if err != nil {
//		return err
//	}
//	first := doc.Paragraphs()[0]
//	if _, err := doc.InsertParagraphAfter(first, "Sales rose by 12%."); err != nil {
//		return err
//	}
//	err = doc.Save("report.docx")
//
// Saved in the format it was read from, a file keeps the parts kells does
// not model, such as the font table of a docx file or the settings of an odt
// file.
//
// The files of every kind have a theme: twelve colors and two fonts, which
// their text, their fills and their lines take, and follow as it changes:
//
//	accent := doc.ThemeColor(kells.Accent1)
//	shape.SetFillColor(accent.Lighter(0.6))
//	err = doc.SetThemeColor(kells.Accent1, kells.RGB(0xC0, 0, 0))
//	err = doc.SetThemeFonts("Georgia", "Verdana")
//
// The slides of a presentation take their look from a layout, and a layout from its
// master, which has the theme, the background, the shapes and the text styles that
// they share:
//
//	master := pres.Masters()[0]
//	master.SetBackgroundColor(accent.Lighter(0.8))
//	titles, _ := master.Placeholder(kells.TitlePlaceholder)
//	style, err := titles.TextStyle(1)
//	if err != nil {
//		return err
//	}
//	style.SetBold(true)
//	slide, err := pres.AddSlideWithLayout(kells.TitleContentLayout)
//
// Convert opens a file and saves it in another format at once, whatever
// its kind, the legacy binary formats included:
//
//	err := kells.Convert("old.doc", "new.docx")
//
// A file protected by a password opens with it, and is saved again with
// it, unless WithPassword gives Save another or WithoutPassword none:
//
//	pres, err := kells.OpenPresentation("deck.pptx", kells.WithPassword("hello"))
//	if err != nil {
//		return err
//	}
//	err = pres.Save("deck.pptx", kells.WithPassword("bonjour"))
package kells

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/b0r1ssh/kells/internal/errs"
)

// Errors returned by kells. The errors returned wrap them with their
// details: test them with errors.Is.
var (
	// ErrUnsupported is returned for a format kells does not read or
	// write, or not yet.
	ErrUnsupported = errs.ErrUnsupported
	// ErrCorrupt is returned for a file that is damaged or breaks the rules
	// of its format.
	ErrCorrupt = errs.ErrCorrupt
	// ErrTooLarge is returned for a file that exceeds the limits kells
	// reads files with, such as a ZIP bomb.
	ErrTooLarge = errs.ErrTooLarge
	// ErrPassword is returned for a file protected by a password, opened
	// without it or with a wrong one: see WithPassword.
	ErrPassword = errs.ErrPassword
)

// checkNew checks that a file of kind k can be created in format f.
func checkNew(f Format, k kind) error {
	switch {
	case f.kind() != k:
		return fmt.Errorf("kells: %v is not a %s format", f, k)
	case !f.IsWritable():
		return fmt.Errorf("kells: %v is read only: %w", f, ErrUnsupported)
	}
	return nil
}

// saveFormat returns the format a file of kind k is saved in at path.
func saveFormat(path string, k kind) (Format, error) {
	f := FormatOf(path)
	switch {
	case f == 0:
		return 0, fmt.Errorf("kells: saving %s: extension %q: %w", path, filepath.Ext(path), ErrUnsupported)
	case f.kind() != k:
		return 0, fmt.Errorf("kells: saving %s: a %s cannot be saved as %v", path, k, f)
	case !f.IsWritable():
		return 0, fmt.Errorf("kells: saving %s: %v is read only: %w", path, f, ErrUnsupported)
	}
	return f, nil
}

// saveDir returns the folder of the file at path, in full, or "" when the
// working directory is unknown.
func saveDir(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return filepath.Dir(abs)
}

// saveFile writes the file at path with write, to a temporary file next to
// it, then renamed: a save that fails leaves no partial file, and any file
// already at path as it was. A file replaced keeps its permissions, and the
// symbolic link that path may be to it.
func saveFile(path string, write func(io.Writer) error) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	err = write(tmp)
	if err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync() // on disk before it takes the place of the file
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name()) // the error that stopped the save matters more
	}
	return err
}
