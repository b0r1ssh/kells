// Package protect hashes the passwords that office suites ask before they
// let a file be changed, as each format keeps them: Office files a hash
// of SHA-512, salted and hashed again 100,000 times; ODF files a hash of
// PBKDF2, as LibreOffice computes it.
package protect

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/binary"
	"hash"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

const (
	count    = 100_000
	maxCount = 10_000_000
)

// office returns the hash Office keeps of password: of the salt and the
// password in UTF-16, then of that hash and the number of each of count
// iterations ([MS-OFFCRYPTO] 2.4.2.4).
func office(newHash func() hash.Hash, password string, salt []byte, count int) []byte {
	h := newHash()
	h.Write(salt)
	h.Write(binx.EncodeUTF16(password))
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

// libreOffice returns the hash LibreOffice keeps of password in ODF files:
// 16 bytes of PBKDF2 with HMAC-SHA1 of the password in UTF-8. It fails
// where PBKDF2 refuses SHA-1, in the FIPS 140-only mode of Go.
func libreOffice(password string, salt []byte, count int) ([]byte, error) {
	return pbkdf2.Key(sha1.New, password, salt, count, 16)
}

// New returns the hashes of password that files keep, one for each family
// of formats, each with a salt of its own: SHA-512 for those of Office,
// PBKDF2 for those of LibreOffice. It fails as LibreOffice does.
func New(password string) ([]model.PasswordHash, error) {
	saltOffice, saltODF := salt(), salt()

	lo, err := libreOffice(password, saltODF, count)
	if err != nil {
		return nil, err
	}

	office := office(sha512.New, password, saltOffice, count)

	return []model.PasswordHash{
		{Algorithm: model.HashSHA512, Salt: saltOffice, Count: count, Hash: office},
		{Algorithm: model.HashPBKDF2, Salt: saltODF, Count: count, Hash: lo},
	}, nil
}

// salt returns 16 random bytes, as Office and LibreOffice salt with.
func salt() []byte {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // it never fails, and fills b
	return b
}
