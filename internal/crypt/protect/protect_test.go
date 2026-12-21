package protect

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// The hashes LibreOffice 26.8 wrote of "kells" with the salt 0, 1, … 15,
// in the docx, xlsx and pptx files and in the ODF files.
func TestKnownHashes(t *testing.T) {
	t.Parallel()
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i)
	}
	office := base64.StdEncoding.EncodeToString(Office(sha512.New, "kells", salt, Count))
	if want := "NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg=="; office != want {
		t.Errorf("Office = %s, want %s", office, want)
	}
	if odf := hex.EncodeToString(LibreOffice("kells", salt, Count)); odf != "875e908f7534ffeb1d4d52783a25dea7" {
		t.Errorf("LibreOffice = %s", odf)
	}
}

func TestNewAndCheck(t *testing.T) {
	t.Parallel()
	hs := New("pässwörd 😀")
	if len(hs) != 2 || model.OfficeHash(hs) == nil || model.ODFHash(hs).Algorithm != model.HashPBKDF2 {
		t.Fatalf("New = %+v", hs)
	}
	for _, h := range hs {
		if len(h.Salt) != 16 || h.Count != Count {
			t.Errorf("%s: salt of %d bytes, %d iterations", h.Algorithm, len(h.Salt), h.Count)
		}
		if !Check(h, "pässwörd 😀") || Check(h, "pässwörd") {
			t.Errorf("%s: Check accepts the wrong password or refuses the right one", h.Algorithm)
		}
	}
	if string(hs[0].Salt) == string(New("pässwörd 😀")[0].Salt) {
		t.Error("two hashes have the same salt")
	}
	for _, h := range []model.PasswordHash{
		{Algorithm: "MD4", Count: 1},
		{Algorithm: model.HashSHA512, Count: maxCount + 1},
		{Algorithm: model.HashPBKDF2, Count: 0, Hash: []byte{1}},
		{Algorithm: model.HashPBKDF2, Count: 1},
	} {
		if Check(h, "x") {
			t.Errorf("Check accepts %+v", h)
		}
	}
}
