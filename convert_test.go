package kells

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// textsOf returns the texts of f: the paragraphs of a document, the shapes
// of the slides of a presentation, the cell A1 of each sheet of a workbook.
func textsOf(t *testing.T, f File) string {
	t.Helper()
	var out []string
	switch v := f.(type) {
	case *Document:
		for _, p := range v.Paragraphs() {
			out = append(out, p.Text())
		}
	case *Presentation:
		for _, s := range v.Slides() {
			for _, sh := range s.Shapes() {
				out = append(out, sh.Text())
			}
		}
	case *Workbook:
		for _, sh := range v.Sheets() {
			text, err := sh.CellText("A1")
			check(t, err)
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n")
}

// sources saves in dir a file of each kind in each format kells writes,
// and returns them with the files of the legacy formats of testdata, each
// with a text it holds.
func sources(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{
		"internal/doc/testdata/text.doc":   "Café au lait",
		"internal/ppt/testdata/text.ppt":   "Box",
		"internal/xls/testdata/values.xls": "Café",
	}
	for _, format := range []Format{Docx, Odt, Pptx, Odp, Xlsx, Ods} {
		path := filepath.Join(dir, "source"+format.Extension())
		switch {
		case format.IsDocument():
			doc, err := NewDocument(format)
			check(t, err)
			doc.AddParagraph("Bonjour " + format.String())
			check(t, doc.Save(path))
		case format.IsPresentation():
			pres, err := NewPresentation(format)
			check(t, err)
			pres.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "Bonjour "+format.String())
			check(t, pres.Save(path))
		default:
			wb, err := NewWorkbook(format)
			check(t, err)
			sh, err := wb.AddSheet("Feuille")
			check(t, err)
			check(t, sh.SetCellText("A1", "Bonjour "+format.String()))
			check(t, wb.Save(path))
		}
		files[path] = "Bonjour " + format.String()
	}
	return files
}

// TestConvert converts each file to each format of its kind, the XML
// formats each way and the legacy formats to the XML ones: the file kells
// reads back is of that format, and holds the text of the source.
func TestConvert(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for src, want := range sources(t, dir) {
		kind := FormatOf(src).kind()
		for _, format := range []Format{Docx, Odt, Pptx, Odp, Xlsx, Ods} {
			if format.kind() != kind {
				continue
			}
			dst := filepath.Join(dir, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))+"-"+FormatOf(src).String()+format.Extension())
			if err := Convert(src, dst); err != nil {
				t.Errorf("%s to %v: %v", src, format, err)
				continue
			}
			f, err := Open(dst)
			check(t, err)
			if f.Format() != format || !strings.Contains(textsOf(t, f), want) {
				t.Errorf("%s to %v: read back as %v, of the texts %q", src, format, f.Format(), textsOf(t, f))
			}
		}
	}
}

func TestConvertErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcs := sources(t, dir)
	docx := filepath.Join(dir, "source.docx")
	if _, ok := srcs[docx]; !ok {
		t.Fatal("no docx source")
	}
	missing := filepath.Join(dir, "missing.docx")
	for _, tt := range []struct {
		name, src, dst string
		want           error  // nil for another error
		msg            string // in the error
	}{
		{"of another kind", docx, filepath.Join(dir, "out.pptx"), nil, "cannot be saved as pptx"},
		{"of a legacy format", docx, filepath.Join(dir, "out.doc"), ErrUnsupported, "read only"},
		// The extension of dst is checked first: src is not even read.
		{"of an unknown extension", missing, filepath.Join(dir, "out.txt"), ErrUnsupported, `extension ".txt"`},
		{"of no extension", missing, filepath.Join(dir, "out"), ErrUnsupported, "extension"},
		{"of no source", missing, filepath.Join(dir, "out.odt"), fs.ErrNotExist, "missing.docx"},
		{"of a password not given", "internal/xls/testdata/password.xls", filepath.Join(dir, "out.xlsx"), ErrPassword, "password"},
	} {
		err := Convert(tt.src, tt.dst)
		switch {
		case err == nil:
			t.Errorf("%s: no error", tt.name)
		case tt.want != nil && !errors.Is(err, tt.want), !strings.Contains(err.Error(), tt.msg):
			t.Errorf("%s: %v, want %v, %q", tt.name, err, tt.want, tt.msg)
		}
		if _, err := os.Stat(tt.dst); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %s written: %v", tt.name, tt.dst, err)
		}
	}
}

// TestConvertPassword converts files protected by a password: dst keeps
// it, but for a file of the default password of Office, which needs none.
func TestConvertPassword(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dst := filepath.Join(dir, "password.ods")
	check(t, Convert("internal/xls/testdata/password.xls", dst, WithPassword("kells")))
	if enc, err := IsEncrypted(dst); !enc || err != nil {
		t.Errorf("converted with its password: encrypted %v, %v", enc, err)
	}
	if _, err := OpenWorkbook(dst); !errors.Is(err, ErrPassword) {
		t.Errorf("opened without its password: %v", err)
	}
	wb, err := OpenWorkbook(dst, WithPassword("kells"))
	check(t, err)
	if text, _ := wb.Sheets()[0].CellText("A1"); text != "Café" {
		t.Errorf("A1 %q", text)
	}

	plain := filepath.Join(dir, "default.xlsx")
	check(t, Convert("internal/xls/testdata/default.xls", plain))
	if enc, err := IsEncrypted(plain); enc || err != nil {
		t.Errorf("of the default password: encrypted %v, %v", enc, err)
	}
	check(t, Convert("internal/xls/testdata/password.xls", dst, WithPassword("kells"), WithoutPassword()))
	if enc, err := IsEncrypted(dst); enc || err != nil {
		t.Errorf("converted without its password: encrypted %v, %v", enc, err)
	}
}

// TestConvertInPlace converts a file to the format it is in, at the same
// path.
func TestConvertInPlace(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := filepath.Join(dir, "source.odt")
	if _, ok := sources(t, dir)[src]; !ok {
		t.Fatal("no odt source")
	}
	check(t, Convert(src, src))
	doc, err := OpenDocument(src)
	check(t, err)
	if doc.Format() != Odt || doc.Paragraphs()[0].Text() != "Bonjour odt" {
		t.Errorf("%v, %q", doc.Format(), doc.Paragraphs()[0].Text())
	}
}
