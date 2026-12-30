package kells

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
)

// legacyDocument returns a compound file that holds a Word 97 document, as
// far as its streams tell.
func legacyDocument(t testing.TB) []byte {
	t.Helper()
	root := cfb.NewRoot()
	check(t, root.AddStream("WordDocument", make([]byte, 64)))
	var b bytes.Buffer
	_, err := root.WriteTo(&b)
	check(t, err)
	return b.Bytes()
}

// bytesOf returns f as Write writes it.
func bytesOf(t testing.TB, f File, opts ...Option) []byte {
	t.Helper()
	var b bytes.Buffer
	check(t, f.Write(&b, opts...))
	return b.Bytes()
}

// encrypted reports whether b is an encrypted file: a compound file for
// OOXML, a package whose manifest encrypts parts for ODF.
func encrypted(t *testing.T, b []byte) bool {
	t.Helper()
	if bytes.HasPrefix(b, compoundSignature) {
		return true
	}
	parts, _ := readZip(t, b)
	return bytes.Contains(parts["META-INF/manifest.xml"], []byte("<manifest:encryption-data"))
}

// readFrom reads a file of kind k from b, with opts.
func readFrom(k kind, b []byte, opts ...Option) (File, error) {
	r, size := bytes.NewReader(b), int64(len(b))
	var f File
	var err error
	switch k {
	case document:
		var d *Document
		d, err = ReadDocument(r, size, opts...)
		f = d
	case presentation:
		var pres *Presentation
		pres, err = ReadPresentation(r, size, opts...)
		f = pres
	default:
		var book *Workbook
		book, err = ReadWorkbook(r, size, opts...)
		f = book
	}
	if err != nil {
		return nil, err
	}
	return f, nil
}

// TestPassword saves a file of each format with a password, and reads it
// again: with that password only, which the file keeps when it is saved
// again, but for a save that gives another, WithPassword, or none,
// WithoutPassword.
func TestPassword(t *testing.T) {
	t.Parallel()
	const password = "pässwörd 😀"
	for _, format := range []Format{Docx, Pptx, Xlsx, Odt, Odp, Ods} {
		t.Run(format.String(), func(t *testing.T) {
			t.Parallel()
			created, err := newFile(format.kind(), format)
			check(t, err)
			check(t, created.(propertied).SetProperties(Properties{Title: "Secret"}))
			b := bytesOf(t, created, WithPassword(password))
			if !encrypted(t, b) {
				t.Fatal("the file is not encrypted")
			}
			for _, opts := range [][]Option{nil, {WithPassword("pässwörd")}, {WithPassword("PÄSSWÖRD 😀")}} {
				if _, err := readFrom(format.kind(), b, opts...); !errors.Is(err, ErrPassword) {
					t.Errorf("%d options: %v, want ErrPassword", len(opts), err)
				}
			}
			opened, err := readFrom(format.kind(), b, WithPassword(password))
			check(t, err)
			if opened.Format() != format || opened.(propertied).Properties().Title != "Secret" {
				t.Errorf("read: %v, %q", opened.Format(), opened.(propertied).Properties().Title)
			}

			again := bytesOf(t, opened)
			if !encrypted(t, again) {
				t.Fatal("saved again, the file is no longer encrypted")
			}
			if _, err := readFrom(format.kind(), again, WithPassword(password)); err != nil {
				t.Errorf("saved again: %v", err)
			}

			if _, err := readFrom(format.kind(), bytesOf(t, opened, WithPassword("bonjour")), WithPassword("bonjour")); err != nil {
				t.Errorf("another password: %v", err)
			}
			plain := bytesOf(t, opened, WithoutPassword())
			if encrypted(t, plain) {
				t.Fatal("without a password, the file is still encrypted")
			}
			if f, err := readFrom(format.kind(), plain); err != nil || f.(propertied).Properties().Title != "Secret" {
				t.Errorf("without a password: %v", err)
			}
			// The options of a save are for that save alone.
			if _, err := readFrom(format.kind(), bytesOf(t, opened), WithPassword(password)); err != nil {
				t.Errorf("saved once more without options: %v", err)
			}
		})
	}
}

// TestPasswordFiles saves a protected file, and opens it by its path: with
// Open, the opener of its kind and Metadata.
func TestPasswordFiles(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "deck.pptx")
	pres, err := NewPresentation(Pptx)
	check(t, err)
	check(t, pres.SetProperties(Properties{Title: "Secret"}))
	check(t, pres.Save(path, WithPassword("hello")))

	if _, err := OpenPresentation(path); !errors.Is(err, ErrPassword) {
		t.Errorf("OpenPresentation without the password: %v", err)
	}
	if f, err := Open(path); !errors.Is(err, ErrPassword) || f != nil {
		t.Errorf("Open without the password: %v, %v", f, err)
	}
	if _, err := Metadata(path); !errors.Is(err, ErrPassword) {
		t.Errorf("Metadata without the password: %v", err)
	}
	md, err := Metadata(path, WithPassword("hello"))
	if err != nil || md.Format != Pptx || md.Properties.Title != "Secret" {
		t.Errorf("Metadata: %+v, %v", md, err)
	}
	f, err := Open(path, WithPassword("hello"))
	check(t, err)
	if _, ok := f.(*Presentation); !ok {
		t.Fatalf("Open gave a %T", f)
	}
	check(t, f.Save(path))
	if _, err := OpenPresentation(path, WithPassword("hello")); err != nil {
		t.Errorf("saved again: %v", err)
	}
}

// A file without a password ignores the one it is opened with.
func TestPasswordIgnored(t *testing.T) {
	t.Parallel()
	doc, err := NewDocument(Docx)
	check(t, err)
	opened, err := readFrom(document, bytesOf(t, doc), WithPassword("hello"))
	check(t, err)
	if !bytes.HasPrefix(bytesOf(t, opened), zipSignature) {
		t.Error("a file without a password got one")
	}
}

// An empty password, as that of a setting left out, protects no file: it opens those
// that need none, but writes none.
func TestPasswordEmpty(t *testing.T) {
	t.Parallel()
	doc, err := NewDocument(Docx)
	check(t, err)
	opened, err := readFrom(document, bytesOf(t, doc), WithPassword(""))
	check(t, err)
	dir := t.TempDir()
	path := filepath.Join(dir, "a.docx")
	for name, err := range map[string]error{
		"Save":         doc.Save(path, WithPassword("")),
		"Save as read": opened.Save(path, WithoutPassword(), WithPassword("")),
		"Write":        doc.Write(io.Discard, WithPassword("")),
	} {
		if err == nil || !strings.HasPrefix(err.Error(), "kells: ") || !strings.Contains(err.Error(), "an empty password") {
			t.Errorf("%s with an empty password: %v", name, err)
		}
	}
	if got := entries(t, dir); got != "" {
		t.Errorf("files left: %s", got)
	}
}

// A file Office protects without a password, with the password it uses
// then, opens without one and is saved again so.
func TestPasswordDefault(t *testing.T) {
	t.Parallel()
	book, err := NewWorkbook(Xlsx)
	check(t, err)
	opened, err := readFrom(workbook, bytesOf(t, book, WithPassword(offcrypto.DefaultPassword)))
	check(t, err)
	again := bytesOf(t, opened)
	if !bytes.HasPrefix(again, compoundSignature) {
		t.Error("saved again, the workbook is no longer protected")
	}
	if _, err := readFrom(workbook, again); err != nil {
		t.Error(err)
	}
}

// An ODF file is encrypted whole by default, part by part when asked: it
// keeps the encryption it was read with, and the file converted gets the
// encryption of its new format.
func TestPasswordODF(t *testing.T) {
	t.Parallel()
	whole := func(b []byte) bool {
		parts, _ := readZip(t, b)
		return parts["encrypted-package"] != nil && parts["content.xml"] == nil
	}
	doc, err := NewDocument(Odt)
	check(t, err)
	doc.AddParagraph("Secret")
	b := bytesOf(t, doc, WithPassword("hello"))
	if !whole(b) {
		t.Error("by default, the package is not encrypted whole")
	}
	b = bytesOf(t, doc, WithPassword("hello"), WithEncryption(ODFAES256CBC))
	if whole(b) || !encrypted(t, b) {
		t.Error("ODFAES256CBC did not encrypt each part")
	}
	opened, err := readFrom(document, b, WithPassword("hello"))
	check(t, err)
	again := bytesOf(t, opened)
	if whole(again) || !encrypted(t, again) {
		t.Error("saved again, the document lost the encryption it was read with")
	}
	if b := bytesOf(t, opened, WithPassword("bonjour")); whole(b) || !encrypted(t, b) {
		t.Error("with another password, the document lost the encryption it was read with")
	}
	if !whole(bytesOf(t, opened, WithPassword("bonjour"), WithEncryption(ODFAES256GCM))) {
		t.Error("ODFAES256GCM did not encrypt the package whole")
	}

	// Converted, a file keeps its password, with the encryption of its new
	// format.
	dir := t.TempDir()
	docx, err := NewDocument(Docx)
	check(t, err)
	opts := []Option{WithPassword("hello"), WithEncryption(ODFAES256CBC)}
	check(t, docx.Save(filepath.Join(dir, "a.odt"), opts...))
	check(t, docx.Save(filepath.Join(dir, "a.docx"), opts...))
	for _, name := range []string{"a.odt", "a.docx"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		check(t, err)
		if !encrypted(t, b) {
			t.Errorf("%s is not encrypted", name)
		}
		if _, err := OpenDocument(filepath.Join(dir, name), WithPassword("hello")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	b, err = os.ReadFile(filepath.Join(dir, "a.odt"))
	check(t, err)
	if whole(b) {
		t.Error("a.odt is not encrypted part by part, as WithEncryption chose")
	}
}

// Presentations LibreOffice 26.8 saved with a password, in each of the
// ways it encrypts, open with it and are saved again the same way.
func TestPasswordLibreOffice(t *testing.T) {
	t.Parallel()
	for _, v := range []struct {
		file, password string
		whole          bool
	}{
		{"wholesome-kells.odp", "kells", true},
		{"blowfish-kells.odp", "kells", false},
		{"aes-kells.odp", "kells", false},
		{"aes-unicode.odp", "pässwörd€", false},
	} {
		b, err := os.ReadFile("internal/crypt/odfcrypto/testdata/" + v.file)
		check(t, err)
		if _, err := readFrom(presentation, b); !errors.Is(err, ErrPassword) {
			t.Errorf("%s without its password: %v", v.file, err)
		}
		f, err := readFrom(presentation, b, WithPassword(v.password))
		if err != nil {
			t.Errorf("%s: %v", v.file, err)
			continue
		}
		if n := len(f.(*Presentation).Slides()); n != 2 {
			t.Errorf("%s: %d slides, want 2", v.file, n)
		}
		again := bytesOf(t, f)
		parts, _ := readZip(t, again)
		if whole := parts["encrypted-package"] != nil; whole != v.whole || !encrypted(t, again) {
			t.Errorf("%s saved again: encrypted whole %v, want %v", v.file, whole, v.whole)
		}
		if _, err := readFrom(presentation, again, WithPassword(v.password)); err != nil {
			t.Errorf("%s saved again: %v", v.file, err)
		}
	}
}

// WithEncryption takes the encryptions kells writes, and refuses others
// when the file is saved with a password.
func TestEncryption(t *testing.T) {
	t.Parallel()
	doc, err := NewDocument(Docx)
	check(t, err)
	if _, err := readFrom(document, bytesOf(t, doc, WithPassword("hello"), WithEncryption(AgileAES256)), WithPassword("hello")); err != nil {
		t.Errorf("AgileAES256: %v", err)
	}
	// An encryption of another family does not apply.
	if b := bytesOf(t, doc, WithPassword("hello"), WithEncryption(ODFAES256CBC)); !bytes.HasPrefix(b, compoundSignature) {
		t.Error("ODFAES256CBC applied to a docx file")
	}
	if err := doc.Write(io.Discard, WithPassword("hello"), WithEncryption(Encryption(99))); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown encryption: %v, want ErrUnsupported", err)
	}
	check(t, doc.Write(io.Discard, WithEncryption(Encryption(99))))
}

// A pptx file LibreOffice encrypted with the Standard encryption of Office
// 2007 opens, and is saved again with Agile encryption.
func TestPasswordStandard(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("internal/crypt/offcrypto/testdata/standard-kells.pptx")
	check(t, err)
	if _, err := readFrom(presentation, b, WithPassword("kell")); !errors.Is(err, ErrPassword) {
		t.Errorf("a wrong password: %v", err)
	}
	f, err := readFrom(presentation, b, WithPassword("kells"))
	check(t, err)
	if n := len(f.(*Presentation).Slides()); n != 2 {
		t.Errorf("%d slides, want 2", n)
	}
	again, err := readFrom(presentation, bytesOf(t, f), WithPassword("kells"))
	check(t, err)
	if n := len(again.(*Presentation).Slides()); n != 2 {
		t.Errorf("saved again: %d slides, want 2", n)
	}
}

func TestPasswordErrors(t *testing.T) {
	t.Parallel()
	if _, err := readFrom(document, legacyDocument(t), WithPassword("hello")); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a Word 97 document of no FIB: %v, want ErrCorrupt", err)
	}
	odt, err := NewDocument(Odt)
	check(t, err)
	var b bytes.Buffer
	check(t, offcrypto.Encrypt(&b, bytesOf(t, odt), "hello"))
	if _, err := readFrom(document, b.Bytes(), WithPassword("hello")); !errors.Is(err, ErrCorrupt) {
		t.Errorf("an odt file in an encrypted package: %v, want ErrCorrupt", err)
	}
	pres, err := NewPresentation(Pptx)
	check(t, err)
	if _, err := readFrom(document, bytesOf(t, pres, WithPassword("hello")), WithPassword("hello")); err == nil {
		t.Error("a presentation read as a document")
	}
}
