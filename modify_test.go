package kells

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
	"github.com/b0r1ssh/kells/internal/model"
)

// modifyHashes returns the hashes of the password to modify of f.
// setModify sets the password asked before f is changed, as kells hashes
// it: none for an empty password.
func setModify(t testing.TB, f File, password string) {
	t.Helper()
	var hs []model.PasswordHash
	if password != "" {
		var err error
		hs, err = protect.New(password)
		check(t, err)
	}
	switch f := f.(type) {
	case *Document:
		f.model.ModifyPassword = hs
	case *Presentation:
		f.model.ModifyPassword = hs
	case *Workbook:
		f.model.ModifyPassword = hs
	}
}

func modifyHashes(f File) []model.PasswordHash {
	switch f := f.(type) {
	case *Document:
		return f.model.ModifyPassword
	case *Presentation:
		return f.model.ModifyPassword
	case *Workbook:
		return f.model.ModifyPassword
	}
	return nil
}

// modifyPart is where each format keeps the hash of the password to
// modify, and what tells it there.
var modifyPart = map[Format][2]string{
	Docx: {"word/settings.xml", "<w:writeProtection "},
	Pptx: {"ppt/presentation.xml", "<p:modifyVerifier "},
	Xlsx: {"xl/workbook.xml", "<fileSharing "},
	Odt:  {"settings.xml", `config:name="ModifyPasswordInfo"`},
	Odp:  {"settings.xml", `config:name="ModifyPasswordInfo"`},
	Ods:  {"settings.xml", `config:name="ModifyPasswordInfo"`},
}

// TestModifyPassword sets a password to modify in each format, reads it
// back and saves it again, then removes it.
func TestModifyPassword(t *testing.T) {
	t.Parallel()
	for format, where := range modifyPart {
		t.Run(format.String(), func(t *testing.T) {
			t.Parallel()
			f, err := newFile(format.kind(), format)
			check(t, err)
			if len(modifyHashes(f)) > 0 {
				t.Fatal("a new file asks a password to modify")
			}
			setModify(t, f, "kells")
			b := bytesOf(t, f)
			parts, _ := readZip(t, b)
			if !bytes.Contains(parts[where[0]], []byte(where[1])) {
				t.Fatalf("%s holds no %s:\n%s", where[0], where[1], parts[where[0]])
			}
			read, err := readFrom(format.kind(), b)
			check(t, err)
			hs := modifyHashes(read)
			if len(hs) != 1 {
				t.Fatalf("read back: %+v", hs)
			}

			// Saved again, the file keeps the same hash.
			again, err := readFrom(format.kind(), bytesOf(t, read))
			check(t, err)
			if got := modifyHashes(again); len(got) != 1 || !bytes.Equal(got[0].Hash, hs[0].Hash) || !bytes.Equal(got[0].Salt, hs[0].Salt) {
				t.Errorf("saved again: %+v, want %+v", got, hs)
			}

			setModify(t, again, "")
			b = bytesOf(t, again)
			parts, _ = readZip(t, b)
			if bytes.Contains(parts[where[0]], []byte(where[1])) {
				t.Errorf("without a password, %s still holds %s", where[0], where[1])
			}
			if f, err := readFrom(format.kind(), b); err != nil || len(modifyHashes(f)) > 0 {
				t.Errorf("without a password, read back: %v", err)
			}
		})
	}
}

// A password to modify set by kells follows a file into the other family
// of formats; one read from a file does not, as its hash would differ.
func TestModifyPasswordConverted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	doc, err := NewDocument(Docx)
	check(t, err)
	setModify(t, doc, "kells")
	check(t, doc.Save(filepath.Join(dir, "set.odt")))
	check(t, doc.Save(filepath.Join(dir, "set.docx")))
	odt, err := OpenDocument(filepath.Join(dir, "set.odt"))
	check(t, err)
	if hs := odt.model.ModifyPassword; len(hs) != 1 || hs[0].Algorithm != model.HashPBKDF2 {
		t.Errorf("odt: %+v", hs)
	}
	docx, err := OpenDocument(filepath.Join(dir, "set.docx"))
	check(t, err)
	check(t, docx.Save(filepath.Join(dir, "read.odt")))
	read, err := OpenDocument(filepath.Join(dir, "read.odt"))
	check(t, err)
	if len(read.model.ModifyPassword) > 0 {
		t.Error("the hash of Office read from a docx file went into an odt file")
	}
}

// A file may have a password to open and a password to modify.
func TestModifyAndOpenPasswords(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "both.xlsx")
	wb, err := NewWorkbook(Xlsx)
	check(t, err)
	setModify(t, wb, "modify")
	check(t, wb.Save(path, WithPassword("open")))
	b, err := os.ReadFile(path)
	check(t, err)
	if !bytes.HasPrefix(b, compoundSignature) {
		t.Fatal("the workbook is not encrypted")
	}
	read, err := OpenWorkbook(path, WithPassword("open"))
	check(t, err)
	if hs := read.model.ModifyPassword; len(hs) != 1 {
		t.Errorf("read: %+v", hs)
	}
}
