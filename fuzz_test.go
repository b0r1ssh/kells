package kells

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/b0r1ssh/cfb"
)

// FuzzMetadata fuzzes the files Metadata reads: it may not panic or hang,
// whatever the file.
func FuzzMetadata(f *testing.F) {
	for _, format := range []Format{Odt, Docx, Odp, Pptx, Ods, Xlsx} {
		created, err := newFile(format.kind(), format)
		if err != nil {
			f.Fatal(err)
		}
		file := created.(propertied)
		check(f, file.SetProperties(fullProperties))
		for _, c := range fullCustom {
			check(f, file.SetCustomProperty(c.Name, c.Value))
		}
		var b bytes.Buffer
		if err := file.Write(&b); err == nil {
			f.Add(b.Bytes())
		}
	}
	f.Add(legacyDocument(f))
	f.Add(legacyFile(f, "WordDocument"))
	f.Add(encryptedSeed(f))
	f.Add(encryptedODFSeed(f))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = readMetadata(bytes.NewReader(data), int64(len(data)), options{}) // errors are expected: only panics and hangs fail
	})
}

// encryptedSeed returns a compound file that holds an encrypted package,
// whose key takes a single hash iteration and which no password opens:
// cheap to fuzz, where Office takes 100,000 iterations.
func encryptedSeed(t testing.TB) []byte {
	t.Helper()
	const p = `saltSize="16" blockSize="16" keyBits="256" hashSize="64" cipherAlgorithm="AES" ` +
		`cipherChaining="ChainingModeCBC" hashAlgorithm="SHA512" saltValue="AAAAAAAAAAAAAAAAAAAAAA=="`
	zeros := func(n int) string { return base64.StdEncoding.EncodeToString(make([]byte, n)) }
	info := strings.Join([]string{
		"\x04\x00\x04\x00\x40\x00\x00\x00",
		`<encryption xmlns="http://schemas.microsoft.com/office/2006/encryption" `,
		`xmlns:p="http://schemas.microsoft.com/office/2006/keyEncryptor/password">`,
		`<keyData ` + p + `/><keyEncryptors><keyEncryptor uri="http://schemas.microsoft.com/office/2006/keyEncryptor/password">`,
		`<p:encryptedKey spinCount="1" ` + p + ` encryptedVerifierHashInput="` + zeros(16),
		`" encryptedVerifierHashValue="` + zeros(64) + `" encryptedKeyValue="` + zeros(32) + `"/>`,
		`</keyEncryptor></keyEncryptors></encryption>`,
	}, "")
	root := cfb.NewRoot()
	check(t, root.AddStream("EncryptionInfo", []byte(info)))
	check(t, root.AddStream("EncryptedPackage", make([]byte, 8+16)))
	var b bytes.Buffer
	_, err := root.WriteTo(&b)
	check(t, err)
	return b.Bytes()
}

// encryptedODFSeed returns an odt package whose content is encrypted, with
// a key of a single iteration of PBKDF2 and which no password opens.
func encryptedODFSeed(t testing.TB) []byte {
	t.Helper()
	zeros := func(n int) string { return base64.StdEncoding.EncodeToString(make([]byte, n)) }
	return buildZip(t,
		"mimetype", "application/vnd.oasis.opendocument.text",
		"content.xml", string(make([]byte, 32)),
		"META-INF/manifest.xml", `<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0">`+
			`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml">`+
			`<manifest:encryption-data manifest:checksum-type="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0#sha256-1k" manifest:checksum="`+zeros(32)+`">`+
			`<manifest:algorithm manifest:algorithm-name="http://www.w3.org/2001/04/xmlenc#aes256-cbc" manifest:initialisation-vector="`+zeros(16)+`"/>`+
			`<manifest:start-key-generation manifest:start-key-generation-name="http://www.w3.org/2000/09/xmldsig#sha256" manifest:key-size="32"/>`+
			`<manifest:key-derivation manifest:key-derivation-name="PBKDF2" manifest:iteration-count="1" manifest:salt="`+zeros(16)+`" manifest:key-size="32"/>`+
			`</manifest:encryption-data></manifest:file-entry></manifest:manifest>`)
}
