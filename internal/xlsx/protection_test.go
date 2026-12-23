package xlsx

import (
	"bytes"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The fileSharing LibreOffice 26.8 wrote for the password "kells".
const loSharing = `<fileSharing userName="Calc" algorithmName="SHA-512" hashValue="NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg==" saltValue="AAECAwQFBgcICQoLDA0ODw==" spinCount="100000"/>`

func sharing(t *testing.T, kept string, hs []model.PasswordHash) string {
	t.Helper()
	var b bytes.Buffer
	x := xmlx.NewWriter(&b)
	var k []byte
	if kept != "" {
		k = []byte(kept)
	}
	author := "Ada"
	if kept == "anonymous" {
		k, author = nil, ""
	}
	writeFileSharing(x, k, &model.Workbook{File: model.File{Meta: model.Meta{Author: author}, ModifyPassword: hs}})
	if err := x.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The fileSharing of the file read stays as it was while its hash is the
// one of the workbook, or neither has one; it is written again from the
// hash of the workbook otherwise.
func TestFileSharing(t *testing.T) {
	t.Parallel()
	lo, _ := keptFileSharing([]byte(loSharing))
	if lo == nil {
		t.Fatalf("the hash of LibreOffice: %+v", lo)
	}
	other, err := protect.New("bonjour")
	if err != nil {
		t.Fatal(err)
	}
	readOnly := `<fileSharing readOnlyRecommended="1"/>`
	for _, c := range []struct {
		name, kept string
		hs         []model.PasswordHash
		want       string
	}{
		{"unchanged", loSharing, []model.PasswordHash{*lo}, loSharing},
		{"changed", loSharing, other, `<fileSharing userName="Ada" algorithmName="SHA-512" hashValue=`},
		{"removed", loSharing, nil, ""},
		{"read-only recommended", readOnly, nil, readOnly},
		{"new", "", other, `<fileSharing userName="Ada" algorithmName="SHA-512"`},
		{"none", "", nil, ""},
		{"without an author", "anonymous", other, `<fileSharing userName="kells" algorithmName="SHA-512"`},
	} {
		got := sharing(t, c.kept, c.hs)
		if c.want == "" && got != "" || c.want != "" && !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if h := opc.PasswordHash("SHA-512", "", "", "1"); h != nil {
		t.Errorf("a hash without its value: %+v", h)
	}
}
