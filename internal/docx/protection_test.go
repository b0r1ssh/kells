package docx

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
)

// startOf returns the first element of the XML s.
func startOf(t *testing.T, s string) xml.StartElement {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		tok, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se
		}
	}
}

// The writeProtection LibreOffice 26.8 wrote for the password "kells",
// the way of Word, and the same hash the way of ISO/IEC 29500 Strict.
func TestWriteProtection(t *testing.T) {
	t.Parallel()
	const salt, hash = "AAECAwQFBgcICQoLDA0ODw==", "NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg=="
	for _, s := range []string{
		`<w:writeProtection xmlns:w="` + nsW + `" w:cryptProviderType="rsaAES" w:cryptAlgorithmClass="hash" w:cryptAlgorithmType="typeAny" w:cryptAlgorithmSid="14" w:cryptSpinCount="100000" w:hash="` + hash + `" w:salt="` + salt + `"/>`,
		`<w:writeProtection xmlns:w="` + nsW + `" w:algorithmName="SHA-512" w:hashValue="` + hash + `" w:saltValue="` + salt + `" w:spinCount="100000"/>`,
	} {
		h := writeProtection(startOf(t, s))
		if h == nil || !protect.Check(*h, "kells") {
			t.Errorf("%s: %+v", s, h)
		}
	}
	if h := writeProtection(startOf(t, `<w:writeProtection xmlns:w="`+nsW+`" w:recommended="1"/>`)); h != nil {
		t.Errorf("a recommendation of reading only: %+v", h)
	}
}
