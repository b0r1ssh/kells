package offcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"hash"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/errs"
)

// The block keys of Agile encryption ([MS-OFFCRYPTO] 2.3.4.11 to
// 2.3.4.14), which make the keys and initialization vectors of its parts
// differ.
var (
	blockVerifierInput = []byte{0xfe, 0xa7, 0xd2, 0x76, 0x3b, 0x4b, 0x9e, 0x79}
	blockVerifierValue = []byte{0xd7, 0xaa, 0x0f, 0x6d, 0x30, 0x61, 0x34, 0x4e}
	blockKeyValue      = []byte{0x14, 0x6e, 0x0b, 0xe7, 0xab, 0xac, 0xd0, 0xd6}
	blockHmacKey       = []byte{0x5f, 0xb2, 0xad, 0x01, 0x0c, 0xb9, 0xe1, 0xf6}
	blockHmacValue     = []byte{0xa0, 0x67, 0x7f, 0x02, 0xb2, 0x2c, 0x84, 0x33}
)

// segmentSize is the size of the segments a package is encrypted in by
// Agile encryption, each with its own initialization vector.
const segmentSize = 4096

// errIntegrity reports an Agile package whose HMAC does not match.
var errIntegrity = fmt.Errorf("the encrypted package fails its integrity check: %w", errs.ErrCorrupt)

// errShort reports an encrypted package shorter than its size says.
var errShort = fmt.Errorf("encrypted package cut short: %w", errs.ErrCorrupt)

// utf16le returns the password as Office hashes it.
func utf16le(password string) []byte {
	u := utf16.Encode([]rune(password))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return b
}

func le32(v uint32) []byte {
	return binary.LittleEndian.AppendUint32(nil, v)
}

func digest(h func() hash.Hash, parts ...[]byte) []byte {
	d := h()
	for _, p := range parts {
		d.Write(p)
	}
	return d.Sum(nil)
}

// fit truncates b to n bytes, or pads it with 0x36.
func fit(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out, b)
	for i := len(b); i < n; i++ {
		out[i] = 0x36
	}
	return out
}

// spin hashes the salt and the password, then hashes the result count
// times again, each time after the number of the iteration.
func spin(h func() hash.Hash, salt, password []byte, count int) []byte {
	d := h()
	d.Write(salt)
	d.Write(password)
	sum := d.Sum(nil)
	var it [4]byte
	for i := range count {
		binary.LittleEndian.PutUint32(it[:], uint32(i))
		d.Reset()
		d.Write(it[:])
		d.Write(sum)
		sum = d.Sum(sum[:0])
	}
	return sum
}

// cbc encrypts or decrypts data with AES in CBC mode.
func cbc(key, iv, data []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("encrypted data of %d bytes: %w", len(data), errInfo)
	}
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	} else {
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	}
	return out, nil
}

// padBlock pads b with zeros to a whole number of AES blocks.
func padBlock(b []byte) []byte {
	if r := len(b) % aes.BlockSize; r != 0 {
		b = append(append([]byte(nil), b...), make([]byte, aes.BlockSize-r)...)
	}
	return b
}

// key returns the AES key of the package, after checking password against
// the verifier of the file: a password that does not open it gives an
// error matching errs.ErrPassword.
func (in *info) key(password string) ([]byte, error) {
	pw := utf16le(password)
	if in.kind == agile {
		return in.agileKey(pw)
	}
	key := standardKey(in.salt, pw, in.keyBits/8)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	verifier := make([]byte, aes.BlockSize)
	block.Decrypt(verifier, in.encVerifier)
	sum := make([]byte, len(in.encVerifierHash))
	for i := 0; i+aes.BlockSize <= len(sum); i += aes.BlockSize {
		block.Decrypt(sum[i:], in.encVerifierHash[i:])
	}
	if subtle.ConstantTimeCompare(digest(sha1.New, verifier), sum[:sha1.Size]) != 1 {
		return nil, errs.ErrPassword
	}
	return key, nil
}

// standardKey derives the AES key of Standard encryption ([MS-OFFCRYPTO]
// 2.3.4.7).
func standardKey(salt, password []byte, size int) []byte {
	h := spin(sha1.New, salt, password, 50000)
	h = digest(sha1.New, h, le32(0))
	x := func(fill byte) []byte {
		buf := make([]byte, 64)
		for i := range buf {
			buf[i] = fill
		}
		for i, b := range h {
			buf[i] ^= b
		}
		return digest(sha1.New, buf)
	}
	return append(x(0x36), x(0x5C)...)[:size]
}

// agileKey checks the password, as UTF-16, against the verifier of Agile
// encryption, and decrypts the key of the package with it ([MS-OFFCRYPTO]
// 2.3.4.13).
func (in *info) agileKey(pw []byte) ([]byte, error) {
	a := in.agile
	p := a.password
	h := spin(p.newHash, p.salt, pw, a.spinCount)
	keyFor := func(block []byte) []byte { return fit(digest(p.newHash, h, block), p.keyBits/8) }
	iv := fit(p.salt, p.blockSize)
	input, err := cbc(keyFor(blockVerifierInput), iv, a.verifierInput, false)
	if err != nil {
		return nil, err
	}
	value, err := cbc(keyFor(blockVerifierValue), iv, a.verifierValue, false)
	if err != nil {
		return nil, err
	}
	want := digest(p.newHash, input[:min(p.saltSize, len(input))])
	if len(value) < len(want) || subtle.ConstantTimeCompare(want, value[:len(want)]) != 1 {
		return nil, errs.ErrPassword
	}
	secret, err := cbc(keyFor(blockKeyValue), iv, a.keyValue, false)
	if err != nil {
		return nil, err
	}
	if len(secret) < a.keyData.keyBits/8 {
		return nil, errInfo
	}
	return secret[:a.keyData.keyBits/8], nil
}

// decryptPackage decrypts the EncryptedPackage stream of a compound file
// with key: the size of the package on 8 bytes, then the package
// encrypted, a ZIP archive.
func (in *info) decryptPackage(key, stream []byte) ([]byte, error) {
	if len(stream) < 8 {
		return nil, errShort
	}
	size := binary.LittleEndian.Uint64(stream)
	body := stream[8:]
	if size > uint64(len(body)) && uint64(uint32(size)) <= uint64(len(body)) {
		size = uint64(uint32(size)) // some writers leave garbage in the high half
	}
	if size > uint64(len(body)) {
		return nil, errShort
	}
	if in.kind == standard {
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		n := (int(size) + aes.BlockSize - 1) / aes.BlockSize * aes.BlockSize
		if n > len(body) {
			return nil, errShort
		}
		out := make([]byte, n)
		for i := 0; i < n; i += aes.BlockSize {
			block.Decrypt(out[i:], body[i:])
		}
		return out[:size], nil
	}
	a := in.agile
	kd := a.keyData
	if a.hmacKey != nil {
		if err := in.checkIntegrity(key, stream); err != nil {
			return nil, err
		}
	}
	out := make([]byte, 0, len(body))
	for i, off := 0, 0; off < int(size); i, off = i+1, off+segmentSize {
		seg := body[off:min(off+segmentSize, len(body))]
		seg = seg[:len(seg)/aes.BlockSize*aes.BlockSize]
		iv := fit(digest(kd.newHash, kd.salt, le32(uint32(i))), kd.blockSize)
		plain, err := cbc(key, iv, seg, false)
		if err != nil {
			return nil, err
		}
		out = append(out, plain...)
	}
	if uint64(len(out)) < size {
		return nil, errShort
	}
	return out[:size], nil
}

// checkIntegrity checks the HMAC of the EncryptedPackage stream of Agile
// encryption, taken whole, its size included ([MS-OFFCRYPTO] 2.3.4.14).
func (in *info) checkIntegrity(key, stream []byte) error {
	kd := in.agile.keyData
	ivFor := func(block []byte) []byte { return fit(digest(kd.newHash, kd.salt, block), kd.blockSize) }
	hmacKey, err := cbc(key, ivFor(blockHmacKey), in.agile.hmacKey, false)
	if err != nil {
		return err
	}
	value, err := cbc(key, ivFor(blockHmacValue), in.agile.hmacValue, false)
	if err != nil {
		return err
	}
	if len(hmacKey) < kd.hashSize || len(value) < kd.hashSize {
		return errInfo
	}
	mac := hmac.New(kd.newHash, hmacKey[:kd.hashSize])
	mac.Write(stream)
	if !hmac.Equal(mac.Sum(nil), value[:kd.hashSize]) {
		return errIntegrity
	}
	return nil
}
