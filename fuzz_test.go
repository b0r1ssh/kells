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
	f.Add(encryptedSeed(f))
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
