package kells

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// file is what the three kinds of file have in common.
type file interface {
	Format() Format
	Save(path string) error
	Write(w io.Writer) error
}

// newFile creates a file of kind k in format f.
func newFile(k kind, f Format) (file, error) {
	switch k {
	case document:
		return NewDocument(f)
	case presentation:
		return NewPresentation(f)
	}
	return NewWorkbook(f)
}

func TestNew(t *testing.T) {
	for k := document; k <= workbook; k++ {
		for f := Format(0); f <= Xls+1; f++ {
			file, err := newFile(k, f)
			ok := f.kind() == k && f.IsWritable()
			if ok != (err == nil) {
				t.Errorf("new %v in %v: %v", k, f, err)
				continue
			}
			if !ok {
				if f.kind() == k && !errors.Is(err, ErrUnsupported) {
					t.Errorf("new %v in %v: %v, want ErrUnsupported", k, f, err)
				}
				continue
			}
			if file.Format() != f {
				t.Errorf("new %v in %v has format %v", k, f, file.Format())
			}
		}
	}
}

// entries returns the names of the files in dir.
func entries(t *testing.T, dir string) string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, de := range des {
		names = append(names, de.Name())
	}
	return strings.Join(names, " ")
}

// TestSaveRefused checks the paths a file cannot be saved to, nor written
// yet, and that a refused Save leaves no file.
func TestSaveRefused(t *testing.T) {
	dir := t.TempDir()
	doc, _ := NewDocument(Docx)
	pres, _ := NewPresentation(Odp)
	book, _ := NewWorkbook(Xlsx)
	tests := []struct {
		f    file
		path string
		want error // nil: any error
	}{
		{doc, "a.txt", ErrUnsupported},
		{doc, "a", ErrUnsupported},
		{doc, "a.doc", ErrUnsupported},
		{pres, "a.ppt", ErrUnsupported},
		{book, "a.xls", ErrUnsupported},
		{doc, "a.pptx", nil},
		{pres, "a.ods", nil},
		{book, "a.odt", nil},
		{doc, "a.odt", ErrUnsupported}, // not written yet
		{pres, "a.pptx", ErrUnsupported},
		{book, "a.ods", ErrUnsupported},
	}
	for _, tt := range tests {
		err := tt.f.Save(filepath.Join(dir, tt.path))
		if err == nil || (tt.want != nil && !errors.Is(err, tt.want)) {
			t.Errorf("save %v as %s: %v, want %v", tt.f.Format(), tt.path, err, tt.want)
		}
		if err != nil && !strings.HasPrefix(err.Error(), "kells: ") {
			t.Errorf("error without prefix: %v", err)
		}
	}
	if got := entries(t, dir); got != "" {
		t.Errorf("files left: %s", got)
	}
	for _, f := range []file{doc, pres, book} {
		var b bytes.Buffer
		if err := f.Write(&b); !errors.Is(err, ErrUnsupported) || b.Len() > 0 {
			t.Errorf("write %v: %v, %d bytes", f.Format(), err, b.Len())
		}
	}
}

func TestSaveFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.docx")
	content := func(s string) func(io.Writer) error {
		return func(w io.Writer) error {
			_, err := io.WriteString(w, s)
			return err
		}
	}
	for _, s := range []string{"v1", "v2"} {
		if err := saveFile(path, content(s)); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "v2" {
		t.Fatalf("file holds %q, %v", b, err)
	}
	if got := entries(t, dir); got != "report.docx" {
		t.Errorf("files: %s", got)
	}
	if runtime.GOOS == "windows" {
		return // no Unix permissions
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, %v", fi.Mode(), err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := saveFile(path, content("v3")); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v after replacing a 0600 file, %v", fi.Mode(), err)
	}
}

// TestSaveFileFailure checks that a write that fails halfway leaves the
// file already there as it was, and no temporary file.
func TestSaveFileFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.docx")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err := saveFile(path, func(w io.Writer) error {
		io.WriteString(w, "partial")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("saveFile = %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "old" {
		t.Errorf("file holds %q, %v", b, err)
	}
	if got := entries(t, dir); got != "a.docx" {
		t.Errorf("files: %s", got)
	}
	if err := saveFile(filepath.Join(dir, "missing", "a.docx"), func(io.Writer) error { return nil }); err == nil {
		t.Error("saving into a missing directory succeeded")
	}
}
