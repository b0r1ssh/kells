package kells

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestEncryptFiles encrypts a file of each format, opens it with its
// password and decrypts it again: an OOXML file comes back as it was, an
// ODF file with the same parts.
func TestEncryptFiles(t *testing.T) {
	t.Parallel()
	for _, format := range []Format{Docx, Pptx, Xlsx, Odt, Odp, Ods} {
		t.Run(format.String(), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			plain := filepath.Join(dir, "plain."+format.String())
			locked := filepath.Join(dir, "locked."+format.String())
			unlocked := filepath.Join(dir, "unlocked."+format.String())
			f, err := newFile(format.kind(), format)
			check(t, err)
			check(t, f.(propertied).SetProperties(Properties{Title: "Secret"}))
			check(t, f.Save(plain))

			if enc, err := IsEncrypted(plain); err != nil || enc {
				t.Fatalf("IsEncrypted of the plain file = %v, %v", enc, err)
			}
			check(t, Encrypt(plain, locked, "pässwörd"))
			if enc, err := IsEncrypted(locked); err != nil || !enc {
				t.Fatalf("IsEncrypted of the encrypted file = %v, %v", enc, err)
			}
			if _, err := Open(locked); !errors.Is(err, ErrPassword) {
				t.Errorf("Open without the password: %v", err)
			}
			opened, err := Open(locked, WithPassword("pässwörd"))
			check(t, err)
			if title := opened.(propertied).Properties().Title; title != "Secret" {
				t.Errorf("title %q", title)
			}
			if err := Encrypt(locked, filepath.Join(dir, "twice"), "x"); err == nil {
				t.Error("an encrypted file was encrypted again")
			}

			if err := Decrypt(locked, unlocked, "wrong"); !errors.Is(err, ErrPassword) {
				t.Errorf("a wrong password: %v", err)
			}
			check(t, Decrypt(locked, unlocked, "pässwörd"))
			if enc, err := IsEncrypted(unlocked); err != nil || enc {
				t.Errorf("IsEncrypted of the decrypted file = %v, %v", enc, err)
			}
			want, err := os.ReadFile(plain)
			check(t, err)
			got, err := os.ReadFile(unlocked)
			check(t, err)
			if isODF(format) {
				wantParts, wantNames := readZip(t, want)
				gotParts, gotNames := readZip(t, got)
				if len(gotNames) != len(wantNames) {
					t.Errorf("parts %v, want %v", gotNames, wantNames)
				}
				for name, b := range wantParts {
					if !bytes.Equal(gotParts[name], b) {
						t.Errorf("%s differs", name)
					}
				}
			} else if !bytes.Equal(got, want) {
				t.Error("the file decrypted differs from the file encrypted")
			}

			// A file that is not encrypted is copied as it is.
			check(t, Decrypt(plain, unlocked, "x"))
			if got, err := os.ReadFile(unlocked); err != nil || !bytes.Equal(got, want) {
				t.Errorf("a plain file decrypted differs: %v", err)
			}
		})
	}
}

// Encrypt takes the encryptions of WithEncryption, each for its family, and
// may write over the file it encrypts.
func TestEncryptChoices(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.odt")
	doc, err := NewDocument(Odt)
	check(t, err)
	check(t, doc.Save(path))
	check(t, Encrypt(path, path, "hello", AgileAES256, ODFAES256CBC))
	b, err := os.ReadFile(path)
	check(t, err)
	parts, _ := readZip(t, b)
	if parts["encrypted-package"] != nil || !bytes.Contains(parts["META-INF/manifest.xml"], []byte("aes256-cbc")) {
		t.Error("ODFAES256CBC was not used")
	}
	if _, err := OpenDocument(path, WithPassword("hello")); err != nil {
		t.Error(err)
	}
	if err := Encrypt(path, path, ""); err == nil {
		t.Error("an empty password was taken")
	}
}

func TestEncryptErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		check(t, os.WriteFile(path, b, 0o644))
		return path
	}
	doc, err := os.ReadFile("internal/doc/testdata/text.doc")
	check(t, err)
	legacy := write("legacy.doc", doc)
	text := write("text.docx", []byte("plain text"))
	if enc, err := IsEncrypted(legacy); enc || err != nil {
		t.Errorf("IsEncrypted of a Word 97 document: %v, %v", enc, err)
	}
	if _, err := IsEncrypted(write("damaged.doc", legacyDocument(t))); !errors.Is(err, ErrCorrupt) {
		t.Errorf("IsEncrypted of a Word 97 document of no FIB: %v, want ErrCorrupt", err)
	}
	if _, err := IsEncrypted(text); !errors.Is(err, ErrUnsupported) {
		t.Errorf("IsEncrypted of text: %v, want ErrUnsupported", err)
	}
	for name, path := range map[string]string{"a Word 97 document": legacy, "text": text} {
		if err := Encrypt(path, filepath.Join(dir, "out"), "x"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("Encrypt of %s: %v, want ErrUnsupported", name, err)
		}
		if err := Decrypt(path, filepath.Join(dir, "out"), "x"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("Decrypt of %s: %v, want ErrUnsupported", name, err)
		}
	}
	if _, err := IsEncrypted(filepath.Join(dir, "missing.docx")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	std, err := os.ReadFile("internal/crypt/offcrypto/testdata/standard-kells.pptx")
	check(t, err)
	if enc, err := IsEncrypted(write("standard.pptx", std)); err != nil || !enc {
		t.Errorf("IsEncrypted of a pptx file of Standard encryption = %v, %v", enc, err)
	}
	odp, err := os.ReadFile("internal/crypt/odfcrypto/testdata/wholesome-kells.odp")
	check(t, err)
	if enc, err := IsEncrypted(write("whole.odp", odp)); err != nil || !enc {
		t.Errorf("IsEncrypted of an odp file encrypted whole = %v, %v", enc, err)
	}
}
