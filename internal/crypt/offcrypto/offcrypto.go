// Package offcrypto encrypts and decrypts the docx, pptx and xlsx files
// that Office protects with a password, after [MS-OFFCRYPTO]. Such a file
// is not a ZIP archive but a compound file, which holds the package
// encrypted and the information needed to decrypt it. It reads the
// Standard encryption of Office 2007 and the Agile encryption of Office
// 2010 and later, and writes Agile encryption as Office 2013 and later do.
//
// [MS-OFFCRYPTO]: https://learn.microsoft.com/en-us/openspecs/office_file_formats/ms-offcrypto/
package offcrypto

import (
	"bytes"
	"crypto/aes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// DefaultPassword is the password Office encrypts a file with when it
// protects it without one, as it may a workbook whose structure is
// protected: Office opens such a file without asking.
const DefaultPassword = "VelvetSweatshop"

// The streams and the storage of the compound file of an encrypted
// package.
const (
	streamInfo    = "EncryptionInfo"
	streamPackage = "EncryptedPackage"
	dataSpaces    = "\x06DataSpaces"
)

// maxInfoSize bounds the EncryptionInfo stream: Office writes about a
// kilobyte, or a few with certificates.
const maxInfoSize = 1 << 20

// IsEncrypted reports whether the compound file f holds an encrypted
// package.
func IsEncrypted(f *cfb.Reader) bool {
	e := f.Root.Find(streamPackage)
	return e != nil && e.Kind == cfb.KindStream
}

// Decrypt returns the package that the compound file f holds, encrypted
// with password. A password that does not open it gives an error matching
// errs.ErrPassword; maxSize bounds the size of the package.
func Decrypt(f *cfb.Reader, password string, maxSize int64) ([]byte, error) {
	if ds := f.Root.Find(dataSpaces); ds != nil {
		if ti := ds.Find("TransformInfo"); ti != nil {
			for _, t := range ti.Children {
				if t.Name != "StrongEncryptionTransform" {
					return nil, fmt.Errorf("%s (rights management): %w", t.Name, errs.ErrUnsupported)
				}
			}
		}
	}
	ie := f.Root.Find(streamInfo)
	if ie == nil || ie.Kind != cfb.KindStream {
		return nil, fmt.Errorf("an encrypted package without its encryption information: %w", errs.ErrCorrupt)
	}
	if ie.Size > maxInfoSize {
		return nil, fmt.Errorf("encryption information of %d bytes: %w", ie.Size, errs.ErrTooLarge)
	}
	b, err := ie.Bytes()
	if err != nil {
		return nil, err
	}
	in, err := parseInfo(b)
	if err != nil {
		return nil, err
	}
	key, err := in.key(password)
	if err != nil {
		return nil, err
	}
	pe := f.Root.Find(streamPackage)
	if pe == nil || pe.Kind != cfb.KindStream {
		return nil, fmt.Errorf("no encrypted package: %w", errs.ErrCorrupt)
	}
	if pe.Size > uint64(maxSize) {
		return nil, fmt.Errorf("encrypted package of %d bytes: %w", pe.Size, errs.ErrTooLarge)
	}
	stream, err := pe.Bytes()
	if err != nil {
		return nil, err
	}
	return in.decryptPackage(key, stream)
}

// spinCount is the number of hash iterations Office writes.
const spinCount = 100000

// Encrypt writes to w the compound file of the package pkg encrypted with
// password, as Office 2013 and later do: Agile encryption with AES-256,
// SHA-512 and 100,000 hash iterations, and an HMAC of the package.
func Encrypt(w io.Writer, pkg []byte, password string) error {
	return encrypt(w, pkg, password, rand.Reader, spinCount)
}

// encrypt is Encrypt with its random bytes read from rnd and count hash
// iterations, which tests make deterministic and cheap.
func encrypt(w io.Writer, pkg []byte, password string, rnd io.Reader, count int) error {
	const keyBits = 256
	newHash := sha512.New
	hashSize := sha512.Size
	random := func(n int) ([]byte, error) {
		b := make([]byte, n)
		_, err := io.ReadFull(rnd, b)
		return b, err
	}
	var keySalt, pwSalt, secret, verifier, hmacKey []byte
	for _, f := range []struct {
		dst *[]byte
		n   int
	}{{&keySalt, 16}, {&pwSalt, 16}, {&secret, keyBits / 8}, {&verifier, 16}, {&hmacKey, hashSize}} {
		var err error
		if *f.dst, err = random(f.n); err != nil {
			return err
		}
	}

	// The package, in segments.
	stream := binary.LittleEndian.AppendUint64(make([]byte, 0, 8+len(pkg)+aes.BlockSize), uint64(len(pkg)))
	for i, off := 0, 0; off < len(pkg); i, off = i+1, off+segmentSize {
		seg := padBlock(pkg[off:min(off+segmentSize, len(pkg))])
		enc, err := cbc(secret, fit(digest(newHash, keySalt, le32(uint32(i))), aes.BlockSize), seg, true)
		if err != nil {
			return err
		}
		stream = append(stream, enc...)
	}

	// The integrity of the package.
	ivFor := func(block []byte) []byte { return fit(digest(newHash, keySalt, block), aes.BlockSize) }
	mac := hmac.New(newHash, hmacKey)
	mac.Write(stream)
	encHmacKey, err := cbc(secret, ivFor(blockHmacKey), padBlock(hmacKey), true)
	if err != nil {
		return err
	}
	encHmacValue, err := cbc(secret, ivFor(blockHmacValue), padBlock(mac.Sum(nil)), true)
	if err != nil {
		return err
	}

	// The key of the package, and its verifier, encrypted with keys from
	// the password.
	h := spin(newHash, pwSalt, msbin.EncodeUTF16(password), count)
	keyFor := func(block []byte) []byte { return fit(digest(newHash, h, block), keyBits/8) }
	encInput, err := cbc(keyFor(blockVerifierInput), pwSalt, verifier, true)
	if err != nil {
		return err
	}
	encValue, err := cbc(keyFor(blockVerifierValue), pwSalt, padBlock(digest(newHash, verifier)), true)
	if err != nil {
		return err
	}
	encKey, err := cbc(keyFor(blockKeyValue), pwSalt, padBlock(secret), true)
	if err != nil {
		return err
	}

	b64 := base64.StdEncoding.EncodeToString
	common := fmt.Sprintf(`saltSize="16" blockSize="16" keyBits="%d" hashSize="%d" cipherAlgorithm="AES" cipherChaining="ChainingModeCBC" hashAlgorithm="SHA512"`, keyBits, hashSize)
	var info bytes.Buffer
	info.Write([]byte{4, 0, 4, 0, 0x40, 0, 0, 0}) // version 4.4, reserved 0x40
	fmt.Fprintf(&info, "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\r\n"+
		`<encryption xmlns="http://schemas.microsoft.com/office/2006/encryption" xmlns:p="%s" xmlns:c="http://schemas.microsoft.com/office/2006/keyEncryptor/certificate">`+
		`<keyData %s saltValue="%s"/>`+
		`<dataIntegrity encryptedHmacKey="%s" encryptedHmacValue="%s"/>`+
		`<keyEncryptors><keyEncryptor uri="%s"><p:encryptedKey spinCount="%d" %s saltValue="%s" encryptedVerifierHashInput="%s" encryptedVerifierHashValue="%s" encryptedKeyValue="%s"/></keyEncryptor></keyEncryptors>`+
		`</encryption>`,
		nsPassword, common, b64(keySalt), b64(encHmacKey), b64(encHmacValue),
		nsPassword, count, common, b64(pwSalt), b64(encInput), b64(encValue), b64(encKey))

	root := cfb.NewRoot()
	if err := addDataSpaces(root); err != nil {
		return err
	}
	if err := root.AddStream(streamInfo, info.Bytes()); err != nil {
		return err
	}
	if err := root.AddStream(streamPackage, stream); err != nil {
		return err
	}
	_, err = root.WriteTo(w)
	return err
}

// addDataSpaces adds to root the \x06DataSpaces storage, which tells that
// the EncryptedPackage stream is transformed by encryption ([MS-OFFCRYPTO]
// 2.1, 2.2).
func addDataSpaces(root *cfb.Storage) error {
	var version, dsMap, dsInfo, primary bytes.Buffer
	u32 := func(b *bytes.Buffer, v uint32) { b.Write(le32(v)) }
	str := func(b *bytes.Buffer, s string) { // a UNICODE-LP-P4, padded to 4 bytes
		u := msbin.EncodeUTF16(s)
		u32(b, uint32(len(u)))
		b.Write(u)
		if len(u)%4 != 0 {
			b.Write([]byte{0, 0})
		}
	}
	versions := func(b *bytes.Buffer) { // reader, updater and writer 1.0
		for range 3 {
			b.Write([]byte{1, 0, 0, 0})
		}
	}

	str(&version, "Microsoft.Container.DataSpaces")
	versions(&version)

	var entry bytes.Buffer
	u32(&entry, 1) // one reference component
	u32(&entry, 0) // a stream
	str(&entry, streamPackage)
	str(&entry, "StrongEncryptionDataSpace")
	u32(&dsMap, 8) // the length of the header
	u32(&dsMap, 1) // one entry
	u32(&dsMap, uint32(4+entry.Len()))
	dsMap.Write(entry.Bytes())

	u32(&dsInfo, 8)
	u32(&dsInfo, 1)
	str(&dsInfo, "StrongEncryptionTransform")

	var id bytes.Buffer
	str(&id, "{FF9A3F03-56EF-4613-BDD5-5A41C1D07246}")
	u32(&primary, uint32(8+id.Len())) // the header, up to the name of the transform
	u32(&primary, 1)                  // a password transform
	primary.Write(id.Bytes())
	str(&primary, "Microsoft.Container.EncryptionTransform")
	versions(&primary)
	u32(&primary, 0) // no name of encryption
	u32(&primary, 0) // block size
	u32(&primary, 0) // cipher mode
	u32(&primary, 4) // reserved

	ds, err := root.AddStorage(dataSpaces)
	if err != nil {
		return err
	}
	dsi, err := ds.AddStorage("DataSpaceInfo")
	if err != nil {
		return err
	}
	ti, err := ds.AddStorage("TransformInfo")
	if err != nil {
		return err
	}
	set, err := ti.AddStorage("StrongEncryptionTransform")
	if err != nil {
		return err
	}
	for _, s := range []struct {
		dir  *cfb.Storage
		name string
		data []byte
	}{
		{ds, "Version", version.Bytes()},
		{ds, "DataSpaceMap", dsMap.Bytes()},
		{dsi, "StrongEncryptionDataSpace", dsInfo.Bytes()},
		{set, "\x06Primary", primary.Bytes()},
	} {
		if err := s.dir.AddStream(s.name, s.data); err != nil {
			return err
		}
	}
	return nil
}
