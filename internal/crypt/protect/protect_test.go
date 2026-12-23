package protect

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestKnownHashes(t *testing.T) {
	t.Parallel()

	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i)
	}

	office := base64.StdEncoding.EncodeToString(office(sha512.New, "kells", salt, count))
	if want := "NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg=="; office != want {
		t.Errorf("Office = %s, want %s", office, want)
	}

	lo, err := libreOffice("kells", salt, count)
	if odf := hex.EncodeToString(lo); err != nil || odf != "875e908f7534ffeb1d4d52783a25dea7" {
		t.Errorf("LibreOffice = %s, %v", odf, err)
	}
}
