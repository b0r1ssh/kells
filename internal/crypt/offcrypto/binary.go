package offcrypto

import (
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"hash"
	"unicode/utf16"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The flags of the EncryptionHeader of RC4 CryptoAPI encryption.
const (
	flagCryptoAPI = 0x04
	flagDocProps  = 0x08 // the properties of the document stay plain
)

// algRC4 is the identifier of RC4 in an EncryptionHeader.
const algRC4 = 0x6801

// BinaryKey is the key of a binary file, .doc, .ppt or .xls, encrypted
// with RC4, as Office 97 and 2000 encrypt them, or with RC4 CryptoAPI, as
// Office 2002 and later do ([MS-OFFCRYPTO] 2.3.5, 2.3.6). Each format says
// which bytes of which streams it encrypts, in blocks of a key each.
type BinaryKey struct {
	cryptoAPI bool
	bits      int    // of the keys of the blocks
	base      []byte // the hash they derive from
	// plainProps tells the properties of the document stay plain; else an
	// EncryptedSummary stream holds them.
	plainProps bool
}

// The errors of the encryption headers of binary files.
var errBinaryInfo = fmt.Errorf("invalid RC4 encryption header: %w", errs.ErrCorrupt)

// NewBinaryKey returns the key of password of a binary file whose
// encryption header is info: RC4, version 1.1, or RC4 CryptoAPI, versions
// 2 to 4 point 2. A password that does not open it gives an error matching
// errs.ErrPassword.
func NewBinaryKey(info []byte, password string) (*BinaryKey, error) {
	if len(info) < 4 {
		return nil, errBinaryInfo
	}
	le := binary.LittleEndian
	major, minor := le.Uint16(info), le.Uint16(info[2:])
	pw := binx.EncodeUTF16(password)
	switch {
	case major == 1 && minor == 1: // RC4: a salt, the verifier and its MD5
		if len(info) < 52 {
			return nil, errBinaryInfo
		}
		k := &BinaryKey{bits: 128, base: rc4Base(info[4:20], pw), plainProps: true}
		return k.check(md5.New, info[20:36], info[36:52])
	case major >= 2 && major <= 4 && minor == 2:
		return parseCryptoAPI(info, pw)
	}
	return nil, fmt.Errorf("binary encryption of version %d.%d: %w", major, minor, errs.ErrUnsupported)
}

// parseCryptoAPI returns the key of the password pw, in UTF-16, of the
// RC4 CryptoAPI encryption header info: its flags, the size of its
// EncryptionHeader, the header, then the EncryptionVerifier.
func parseCryptoAPI(info, pw []byte) (*BinaryKey, error) {
	le := binary.LittleEndian
	if len(info) < 12 {
		return nil, errBinaryInfo
	}
	outer := le.Uint32(info[4:])
	size := int64(le.Uint32(info[8:]))
	if size < 32 || 12+size > int64(len(info)) {
		return nil, errBinaryInfo
	}
	h := info[12 : 12+size]
	flags, alg, algHash, bits := le.Uint32(h), le.Uint32(h[8:]), le.Uint32(h[12:]), int(le.Uint32(h[16:]))
	if flags == 0 {
		flags = outer
	}
	switch {
	case flags&flagAES != 0:
		return nil, fmt.Errorf("AES encryption of a binary file: %w", errs.ErrUnsupported)
	case flags&flagCryptoAPI == 0 || alg != 0 && alg != algRC4 || algHash != 0 && algHash != algSHA1:
		return nil, fmt.Errorf("binary encryption of flags %#x, algorithm %#x: %w", flags, alg, errs.ErrUnsupported)
	}
	if bits == 0 {
		bits = 40
	}
	if bits < 40 || bits > 128 || bits%8 != 0 {
		return nil, errBinaryInfo
	}
	// The EncryptionVerifier: the size of its salt, the salt, the
	// verifier, the size of its hash, its hash.
	v := info[12+size:]
	if len(v) < 40+sha1.Size || le.Uint32(v) != 16 {
		return nil, errBinaryInfo
	}
	k := &BinaryKey{cryptoAPI: true, bits: bits, base: digest(sha1.New, v[4:20], pw), plainProps: outer&flagDocProps != 0}
	return k.check(sha1.New, v[20:36], v[40:40+sha1.Size])
}

// rc4Base returns the hash the keys of the blocks of RC4 encryption derive
// from, of the salt and the password pw in UTF-16 ([MS-OFFCRYPTO] 2.3.6.2).
func rc4Base(salt, pw []byte) []byte {
	h0 := digest(md5.New, pw)[:5]
	buf := make([]byte, 0, 16*(5+len(salt)))
	for range 16 {
		buf = append(buf, h0...)
		buf = append(buf, salt...)
	}
	return digest(md5.New, buf)[:5]
}

// check decrypts the verifier and its hash, hashed by h, with one RC4
// stream keyed for block 0, and returns k when they match.
func (k *BinaryKey) check(h func() hash.Hash, encVerifier, encHash []byte) (*BinaryKey, error) {
	c, err := k.Cipher(0)
	if err != nil {
		return nil, err
	}

	verifier := make([]byte, len(encVerifier))
	c.XORKeyStream(verifier, encVerifier)
	sum := make([]byte, len(encHash))
	c.XORKeyStream(sum, encHash)
	if subtle.ConstantTimeCompare(digest(h, verifier), sum) != 1 {
		return nil, fmt.Errorf("wrong password: %w", errs.ErrPassword)
	}
	return k, nil
}

// Cipher returns the RC4 cipher of a block, which each format numbers:
// 512 bytes of a stream of a .doc file, 1,024 of the Workbook stream of a
// .xls file, a persist object of a .ppt file.
func (k *BinaryKey) Cipher(block uint32) (*rc4.Cipher, error) {
	var key []byte
	if k.cryptoAPI {
		key = digest(sha1.New, k.base, le32(block))[:k.bits/8]
		if k.bits == 40 {
			key = append(key, make([]byte, 11)...) // a 40-bit key is used as a 128-bit one
		}
	} else {
		key = digest(md5.New, k.base, le32(block))
	}
	c, err := rc4.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("RC4 cipher of block %d: %w", block, err)
	}
	return c, nil
}

// PlainProperties reports whether the properties of the document stay
// plain, in their streams; else the EncryptedSummary stream holds them.
func (k *BinaryKey) PlainProperties() bool { return k.plainProps }

// The streams of properties an EncryptedSummary stream holds.
const (
	summaryInfo    = "\x05SummaryInformation"
	docSummaryInfo = "\x05DocumentSummaryInformation"
)

// SummaryStream is the stream of a binary file encrypted with RC4
// CryptoAPI that holds its properties, when they are encrypted too.
const SummaryStream = "EncryptedSummary"

var errSummary = fmt.Errorf("invalid EncryptedSummary stream: %w", errs.ErrCorrupt)

// DecryptSummary returns the streams of properties the EncryptedSummary
// stream b holds ([MS-OFFCRYPTO] 2.3.5.4): the summary information, and
// the document summary information, nil when missing. Each is encrypted
// with the key of a block, the descriptors that list them with that of
// block 0.
func (k *BinaryKey) DecryptSummary(b []byte) (summary, docSummary []byte, err error) {
	le := binary.LittleEndian
	if len(b) < 8 {
		return nil, nil, errSummary
	}
	head := make([]byte, 8)
	c, err := k.Cipher(0)
	if err != nil {
		return nil, nil, err
	}

	c.XORKeyStream(head, b[:8])
	off, size := int64(le.Uint32(head)), int64(le.Uint32(head[4:]))
	if off < 8 || size < 4 || off+size > int64(len(b)) {
		return nil, nil, errSummary
	}
	desc := make([]byte, size)
	c, err = k.Cipher(0)
	if err != nil {
		return nil, nil, err
	}
	c.XORKeyStream(desc, b[off:off+size])
	streams := map[string][]byte{}
	count, p := int(le.Uint32(desc)), 4
	for i := 0; i < count && p+16 <= len(desc); i++ {
		at, n, block := int64(le.Uint32(desc[p:])), int64(le.Uint32(desc[p+4:])), le.Uint16(desc[p+8:])
		chars := int(desc[p+10])
		p += 16
		if p+2*chars > len(desc) {
			break
		}
		name := make([]uint16, chars)
		for j := range name {
			name[j] = le.Uint16(desc[p+2*j:])
		}
		p += 2*chars + 2 // its name, then a NUL
		s := string(utf16.Decode(name))
		if s != summaryInfo && s != docSummaryInfo || at < 0 || n < 0 || at+n > int64(len(b)) {
			continue
		}
		stream := make([]byte, n)
		c, err := k.Cipher(uint32(block))
		if err != nil {
			return nil, nil, err
		}
		c.XORKeyStream(stream, b[at:at+n])
		streams[s] = stream
	}
	if streams[summaryInfo] == nil {
		return nil, nil, errSummary
	}
	return streams[summaryInfo], streams[docSummaryInfo], nil
}

// Meta returns the properties of the binary file of the compound file c,
// encrypted with k: those its EncryptedSummary stream holds when they are
// encrypted too, else, or for a nil k, those of its streams of properties,
// which a damaged EncryptedSummary stream leaves too.
func (k *BinaryKey) Meta(c *cfb.Reader) model.Meta {
	if k == nil || k.plainProps {
		return msbin.Meta(c)
	}
	e := c.Root.Find(SummaryStream)
	if e == nil || e.Kind != cfb.KindStream {
		return msbin.Meta(c)
	}
	b, err := e.Bytes()
	if err != nil {
		return msbin.Meta(c)
	}
	summary, docSummary, err := k.DecryptSummary(b)
	if err != nil {
		return msbin.Meta(c)
	}
	return msbin.MetaOf(summary, docSummary)
}
