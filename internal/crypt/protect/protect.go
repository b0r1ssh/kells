// Package protect hashes the passwords that office suites ask before they
// let a file be changed, as each format keeps them: Office files a hash
// of SHA-512, salted and hashed again 100,000 times; ODF files a hash of
// PBKDF2, as LibreOffice computes it.
package protect

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/binary"
	"hash"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// Count is the number of iterations Office and LibreOffice hash with.
const Count = 100000

// maxCount bounds the iterations Check computes, as [MS-OFFCRYPTO] bounds
// the spin count.
const maxCount = 10_000_000

// Office returns the hash Office keeps of password: of the salt and the
// password in UTF-16, then of that hash and the number of each of count
// iterations ([MS-OFFCRYPTO] 2.4.2.4).
func Office(newHash func() hash.Hash, password string, salt []byte, count int) []byte {
	h := newHash()
	h.Write(salt)
	for _, u := range utf16.Encode([]rune(password)) {
		h.Write([]byte{byte(u), byte(u >> 8)})
	}
	sum := h.Sum(nil)
	var it [4]byte
	for i := range count {
		h.Reset()
		h.Write(sum)
		binary.LittleEndian.PutUint32(it[:], uint32(i))
		h.Write(it[:])
		sum = h.Sum(sum[:0])
	}
	return sum
}

// LibreOffice returns the hash LibreOffice keeps of password in ODF files:
// 16 bytes of PBKDF2 with HMAC-SHA1 of the password in UTF-8.
func LibreOffice(password string, salt []byte, count int) []byte {
	key, err := pbkdf2.Key(sha1.New, password, salt, count, 16)
	if err != nil {
		panic(err) // the key length is valid, which is all PBKDF2 checks
	}
	return key
}

// New returns the hashes of password that files keep, one for each family
// of formats, each with a salt of its own: SHA-512 for those of Office,
// PBKDF2 for those of LibreOffice.
func New(password string) []model.PasswordHash {
	office, odf := salt(), salt()
	return []model.PasswordHash{
		{Algorithm: model.HashSHA512, Salt: office, Count: Count, Hash: Office(sha512.New, password, office, Count)},
		{Algorithm: model.HashPBKDF2, Salt: odf, Count: Count, Hash: LibreOffice(password, odf, Count)},
	}
}

// salt returns 16 random bytes, as Office and LibreOffice salt with.
func salt() []byte {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // it never fails, and fills b
	return b
}

// newHash returns the hash function that the Office hash named algorithm
// uses, nil for one kells does not know.
func newHash(algorithm string) func() hash.Hash {
	switch algorithm {
	case model.HashSHA512:
		return sha512.New
	case model.HashSHA384:
		return sha512.New384
	case model.HashSHA256:
		return sha256.New
	case model.HashSHA1:
		return sha1.New
	}
	return nil
}

// Check reports whether h is a hash of password.
func Check(h model.PasswordHash, password string) bool {
	if h.Count < 0 || h.Count > maxCount {
		return false
	}
	var got []byte
	if h.Algorithm == model.HashPBKDF2 {
		if h.Count == 0 || len(h.Hash) == 0 || len(h.Hash) > sha1.Size*8 {
			return false
		}
		key, err := pbkdf2.Key(sha1.New, password, h.Salt, h.Count, len(h.Hash))
		if err != nil {
			return false
		}
		got = key
	} else {
		fn := newHash(h.Algorithm)
		if fn == nil {
			return false
		}
		got = Office(fn, password, h.Salt, h.Count)
	}
	return subtle.ConstantTimeCompare(got, h.Hash) == 1
}
