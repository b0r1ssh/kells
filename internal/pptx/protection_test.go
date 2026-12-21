package pptx

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
)

// The modifyVerifier LibreOffice 26.8 wrote for the password "kells", the
// way of PowerPoint, and the same hash the way of ISO/IEC 29500 Strict.
func TestModifyVerifier(t *testing.T) {
	t.Parallel()
	const salt, hash = "AAECAwQFBgcICQoLDA0ODw==", "NG2Rvkme9a72YSzh8dO2yvBhWS4+XlpP6PgVMQXmnnNnI65itHB8G9oUidI/6Vmd/SYqwUo3H5DrO6hwu+XDKg=="
	for _, s := range []string{
		`<p:modifyVerifier xmlns:p="` + nsP + `" cryptProviderType="rsaAES" cryptAlgorithmClass="hash" cryptAlgorithmType="typeAny" cryptAlgorithmSid="14" spinCount="100000" saltData="` + salt + `" hashData="` + hash + `"/>`,
		`<p:modifyVerifier xmlns:p="` + nsP + `" algorithmName="SHA-512" hashValue="` + hash + `" saltValue="` + salt + `" spinValue="100000"/>`,
	} {
		d := xml.NewDecoder(strings.NewReader(s))
		tok, err := d.Token()
		if err != nil {
			t.Fatal(err)
		}
		h := modifyVerifier(tok.(xml.StartElement))
		if h == nil || !protect.Check(*h, "kells") {
			t.Errorf("%s: %+v", s, h)
		}
	}
}
