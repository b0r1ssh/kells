package xls

import (
	"crypto/rc4"
	"errors"
	"fmt"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// rc4Block is the size of the blocks of the Workbook stream RC4 encrypts,
// each with a key of its own, numbered from the start of the stream
// ([MS-XLS] 2.2.10).
const rc4Block = 1024

// The types of the records encryption leaves plain, besides BOF and
// FILEPASS ([MS-XLS] 2.2.10).
const (
	recInterfaceHdr = 0x00E1
	recRRDHead      = 0x0138
	recUsrExcl      = 0x0194
	recFileLock     = 0x0195
	recRRDInfo      = 0x0196
)

// plainRecord reports whether encryption leaves the data of a record of
// type typ plain.
func plainRecord(typ uint16) bool {
	switch typ {
	case recBOF, recFilePass, recInterfaceHdr, recRRDHead, recUsrExcl, recFileLock, recRRDInfo:
		return true
	}
	return false
}

// filePass returns the FILEPASS record of the globals of the Workbook
// stream b, nil for none.
func filePass(b []byte) *record {
	var fp *record
	records(b, 0, func(r *record) bool {
		if r.typ == recFilePass {
			fp = r
		}
		return fp == nil && r.typ != recEOF
	})
	return fp
}

// decrypt decrypts the Workbook stream b, of the version biff, whose
// FILEPASS record is fp, with password, in place: obfuscated with XOR, or
// encrypted with RC4 or RC4 CryptoAPI. A file Excel protected with its
// default password, as it protects a workbook whose structure alone is
// protected, opens with any. It returns the key of RC4, nil for XOR, and
// whether the file needs the password.
func decrypt(b []byte, fp *record, biff int, password string) (*offcrypto.BinaryKey, bool, error) {
	from := fp.pos + 4 + len(fp.data) // the records past FILEPASS
	d := fp.data
	if biff < 8 || int(binx.U16(d, 0)) == 0 { // XOR obfuscation
		if biff >= 8 {
			d = d[min(2, len(d)):]
		}
		if len(d) < 4 {
			return nil, false, fmt.Errorf("FILEPASS record too short: %w", errs.ErrCorrupt)
		}
		key, verifier := uint16(int(binx.U16(d, 0))), uint16(int(binx.U16(d, 2)))
		for _, pw := range tries(password) {
			if a, ok := offcrypto.ExcelXOR(pw, key, verifier); ok {
				deobfuscate(b, from, a)
				return nil, pw != offcrypto.DefaultPassword, nil
			}
		}
		return nil, false, passwordError(password)
	}
	for _, pw := range tries(password) {
		key, err := offcrypto.NewBinaryKey(d[2:], pw)
		if errors.Is(err, errs.ErrPassword) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if err := decryptRC4(b, from, key); err != nil {
			return nil, false, err
		}
		return key, pw != offcrypto.DefaultPassword, nil
	}
	return nil, false, passwordError(password)
}

// tries returns the passwords to try, in turn: password, then the default
// one of Excel.
func tries(password string) []string {
	if password == "" || password == offcrypto.DefaultPassword {
		return []string{offcrypto.DefaultPassword}
	}
	return []string{password, offcrypto.DefaultPassword}
}

// passwordError returns the error of a file password does not open.
func passwordError(password string) error {
	if password == "" {
		return fmt.Errorf("the file is protected by a password: %w", errs.ErrPassword)
	}
	return fmt.Errorf("wrong password: %w", errs.ErrPassword)
}

// encrypted calls each with the bounds of the data of each record of b
// from from, and where its encrypted bytes start: all of the data of all
// but the records left plain, but the place of its sheet a BOUNDSHEET
// record starts with.
func encrypted(b []byte, from int, each func(start, first, end int)) {
	for p := from; p+4 <= len(b); {
		typ, n := uint16(int(binx.U16(b, p))), int(binx.U16(b, p+2))
		start, end := p+4, min(len(b), p+4+n)
		switch {
		case plainRecord(typ):
		case typ == recBoundSht:
			each(start, min(start+4, end), end)
		default:
			each(start, start, end)
		}
		p = end
	}
}

// decryptRC4 decrypts the records of b from from with key: each byte with
// the key stream of its block, at its place in it. The headers of the
// records stay plain, but take their place in the key stream.
func decryptRC4(b []byte, from int, key *offcrypto.BinaryKey) error {
	var stream [rc4Block]byte
	block := -1
	var err error
	encrypted(b, from, func(_, first, end int) {
		for i := first; i < end && err == nil; {
			if blk := i / rc4Block; blk != block {
				var c *rc4.Cipher
				if c, err = key.Cipher(uint32(blk)); err != nil {
					return
				}
				block = blk
				clear(stream[:])
				c.XORKeyStream(stream[:], stream[:])
			}
			n := min(end, (block+1)*rc4Block) - i
			off := i % rc4Block
			for k := range n {
				b[i+k] ^= stream[off+k]
			}
			i += n
		}
	})
	return err
}

// deobfuscate undoes the XOR obfuscation of the records of b from from
// with the array a ([MS-XLS] 2.2.10): each byte of a record XORed with
// the array from its element of the place where the record ends, then
// turned left by 3 bits.
func deobfuscate(b []byte, from int, a [16]byte) {
	encrypted(b, from, func(start, first, end int) {
		idx := (end + first - start) % 16
		for i := first; i < end; i++ {
			v := b[i] ^ a[idx]
			b[i] = v<<3 | v>>5
			idx = (idx + 1) % 16
		}
	})
}

// Meta returns the properties of the .xls file of the compound file c:
// those it encrypts with password, or its default one, when it is
// encrypted with RC4 CryptoAPI, else those its streams keep plain.
func Meta(c *cfb.Reader, password string) model.Meta {
	b, err := workbookStream(c)
	if err != nil {
		return msbin.Meta(c)
	}
	biff, err := version(b)
	if err != nil || biff < 8 {
		return msbin.Meta(c)
	}
	fp := filePass(b)
	if fp == nil || int(binx.U16(fp.data, 0)) == 0 {
		return msbin.Meta(c)
	}
	for _, pw := range tries(password) {
		if key, err := offcrypto.NewBinaryKey(fp.data[2:], pw); err == nil {
			return key.Meta(c)
		}
	}
	return msbin.Meta(c)
}
