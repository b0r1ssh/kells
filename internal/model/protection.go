package model

// The algorithms of the hashes of passwords.
const (
	// HashPBKDF2 is the hash LibreOffice keeps in ODF files: PBKDF2 with
	// HMAC-SHA1 of the password in UTF-8.
	HashPBKDF2 = "PBKDF2"
	// HashSHA512 is the hash Office keeps: SHA-512 of a salt and of the
	// password in UTF-16, hashed again with the number of each iteration.
	HashSHA512 = "SHA-512"
	// HashSHA384, HashSHA256 and HashSHA1 are hashed the same way, as
	// Office did before: kells reads them, and writes HashSHA512.
	HashSHA384 = "SHA-384"
	HashSHA256 = "SHA-256"
	HashSHA1   = "SHA-1"
)

// PasswordHash is the hash of a password that a file keeps, for office
// suites to check against it the password typed: never the password.
type PasswordHash struct {
	// Algorithm names the hash: HashSHA512, HashSHA384, HashSHA256 or
	// HashSHA1, as Office hashes passwords; or HashPBKDF2.
	Algorithm string
	Salt      []byte
	Count     int // the iterations
	Hash      []byte
}

// Office reports whether h is a hash of Office, which docx, pptx and xlsx
// files keep.
func (h *PasswordHash) Office() bool {
	switch h.Algorithm {
	case HashSHA512, HashSHA384, HashSHA256, HashSHA1:
		return true
	}
	return false
}

func (h *PasswordHash) ODF() bool {
	return h.Algorithm == HashPBKDF2
}

// OfficeHash returns the first hash of hs that docx, pptx and xlsx files
// keep, nil for none.
func OfficeHash(hs []PasswordHash) *PasswordHash {
	for i := range hs {
		if hs[i].Office() {
			return &hs[i]
		}
	}
	return nil
}

// ODFHash returns the first hash of hs that odt, odp and ods files keep,
// of PBKDF2, nil for none. LibreOffice keeps no hash of Office in them: a
// file converted loses one.
func ODFHash(hs []PasswordHash) *PasswordHash {
	for i := range hs {
		if hs[i].ODF() {
			return &hs[i]
		}
	}
	return nil
}
