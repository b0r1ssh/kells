package odfcrypto

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/blowfish" //nolint:staticcheck // the cipher of ODF 1.0 and 1.1, read only

	"github.com/b0r1ssh/kells/internal/errs"
)

// Bounds on the work a file may ask for, beyond which LibreOffice refuses
// it too.
const (
	maxIterations   = 10_000_000
	maxArgonTime    = 32
	maxArgonMemory  = 512 << 10 // KiB
	maxArgonThreads = 32
)

// The ciphers of the parts.
const (
	cipherBlowfish = iota + 1
	cipherCBC
	cipherGCM
)

// entry is the encryption data of a part, from its file entry in the
// manifest.
type entry struct {
	path        string
	cipher      int
	keySize     int
	iv          []byte
	startSHA256 bool
	argon       bool
	iterations  int // PBKDF2
	salt        []byte
	argonTime   uint32
	argonMemory uint32 // KiB
	argonLanes  uint8
	sumSHA256   bool
	checksum    []byte // nil without a checksum

	start, end int // the encryption-data element in the manifest
}

// parseEntry parses the encryption-data element se of the part at path,
// up to its end tag.
func parseEntry(d *xml.Decoder, se xml.StartElement, path string) (*entry, error) {
	var alg, skg, kd *xml.StartElement
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errManifest, err)
		}
		if _, end := tok.(xml.EndElement); end {
			break
		}
		t, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		t = t.Copy()
		switch t.Name {
		case mname("algorithm"):
			alg = &t
		case mname("start-key-generation"):
			skg = &t
		case mname("key-derivation"):
			kd = &t
		}
		if err := d.Skip(); err != nil {
			return nil, fmt.Errorf("%w: %w", errManifest, err)
		}
	}
	if alg == nil || kd == nil {
		return nil, fmt.Errorf("%s without its algorithm or key derivation: %w", path, errManifest)
	}

	e := &entry{path: path}
	switch name := attr(*alg, nsManifest, "algorithm-name"); name {
	case "Blowfish CFB", nsManifest + "#blowfish":
		e.cipher, e.keySize = cipherBlowfish, 16
	case "http://www.w3.org/2001/04/xmlenc#aes128-cbc", "http://www.w3.org/2001/04/xmlenc#aes192-cbc", "http://www.w3.org/2001/04/xmlenc#aes256-cbc":
		e.cipher, e.keySize = cipherCBC, aesKeySize(name)
	case "http://www.w3.org/2009/xmlenc11#aes128-gcm", "http://www.w3.org/2009/xmlenc11#aes192-gcm", "http://www.w3.org/2009/xmlenc11#aes256-gcm":
		e.cipher, e.keySize = cipherGCM, aesKeySize(name)
	default:
		return nil, fmt.Errorf("algorithm %q: %w", name, errs.ErrUnsupported)
	}
	var err error
	if e.iv, err = decode64(attr(*alg, nsManifest, "initialisation-vector")); err != nil {
		return nil, err
	}

	if skg != nil {
		switch name := attr(*skg, nsManifest, "start-key-generation-name"); name {
		case "SHA1", "http://www.w3.org/2000/09/xmldsig#sha1":
		case "SHA256", "http://www.w3.org/2000/09/xmldsig#sha256", "http://www.w3.org/2001/04/xmlenc#sha256":
			e.startSHA256 = true
		default:
			return nil, fmt.Errorf("start key %q: %w", name, errs.ErrUnsupported)
		}
	}

	if e.salt, err = decode64(attr(*kd, nsManifest, "salt")); err != nil {
		return nil, err
	}
	switch name := attr(*kd, nsManifest, "key-derivation-name"); name {
	case "PBKDF2", nsManifest + "#pbkdf2":
		s := attr(*kd, nsManifest, "iteration-count")
		e.iterations, err = strconv.Atoi(s)
		if err != nil || e.iterations < 1 || e.iterations > maxIterations {
			return nil, fmt.Errorf("%q iterations: %w", s, errManifest)
		}
	case "urn:org:documentfoundation:names:experimental:office:manifest:argon2id",
		"urn:oasis:names:tc:opendocument:xmlns:manifest:1.5#argon2id":
		e.argon = true
		param := func(local string, limit uint64) (uint64, error) {
			s := attr(*kd, nsLoext, local)
			if s == "" {
				s = attr(*kd, nsManifest, local)
			}
			v, err := strconv.ParseUint(s, 10, 32)
			if err != nil || v < 1 || v > limit {
				return 0, fmt.Errorf("%s %q: %w", local, s, errManifest)
			}
			return v, nil
		}
		t, err := param("argon2-iterations", maxArgonTime)
		if err != nil {
			return nil, err
		}
		m, err := param("argon2-memory", maxArgonMemory)
		if err != nil {
			return nil, err
		}
		l, err := param("argon2-lanes", maxArgonThreads)
		if err != nil {
			return nil, err
		}
		if m < 8*l { // RFC 9106, section 3.1: 8 KiB a lane at least
			return nil, fmt.Errorf("argon2-memory of %d KiB for %d lanes: %w", m, l, errManifest)
		}
		e.argonTime, e.argonMemory, e.argonLanes = uint32(t), uint32(m), uint8(l)
	default:
		return nil, fmt.Errorf("key derivation %q: %w", name, errs.ErrUnsupported)
	}
	if s := attr(*kd, nsManifest, "key-size"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 64 {
			return nil, fmt.Errorf("key size %q: %w", s, errManifest)
		}
		e.keySize = n
	}
	if e.cipher != cipherBlowfish && e.keySize != 16 && e.keySize != 24 && e.keySize != 32 ||
		e.cipher == cipherBlowfish && e.keySize > 56 {
		return nil, fmt.Errorf("key size %d: %w", e.keySize, errManifest)
	}
	wantIV := map[int]int{cipherBlowfish: 8, cipherCBC: 16, cipherGCM: 12}[e.cipher]
	if len(e.iv) != wantIV && (e.cipher != cipherGCM || len(e.iv) != 0) {
		return nil, fmt.Errorf("initialisation vector of %d bytes: %w", len(e.iv), errManifest)
	}

	switch attr(se, nsManifest, "checksum-type") {
	case "":
	case "SHA1/1K", nsManifest + "#sha1-1k":
		e.checksum, err = decode64(attr(se, nsManifest, "checksum"))
	case nsManifest + "#sha256-1k":
		e.sumSHA256 = true
		e.checksum, err = decode64(attr(se, nsManifest, "checksum"))
	default:
		// A checksum kells does not compute: the data alone tells
		// whether the password is right.
	}
	if err != nil {
		return nil, err
	}
	return e, nil
}

func aesKeySize(uri string) int {
	switch {
	case strings.Contains(uri, "aes128"):
		return 16
	case strings.Contains(uri, "aes192"):
		return 24
	}
	return 32
}

func decode64(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errManifest, err)
	}
	return b, nil
}

// startKey is a way of hashing the password into the start key, from which
// the key derives. Old files may need the faulty SHA-1 of StarOffice, or a
// password in Windows-1252.
type startKey int

const (
	startSHA256 startKey = iota
	startSHA1
	startSHA1StarOffice
	startSHA1CP1252
)

// startKeys returns the start keys to try for an entry, in the order of
// LibreOffice: files of SHA-1 that StarOffice, OpenOffice.org and
// LibreOffice before 6.0 wrote need the workarounds.
func (e *entry) startKeys() []startKey {
	if e.startSHA256 {
		return []startKey{startSHA256}
	}
	return []startKey{startSHA1, startSHA1StarOffice, startSHA256, startSHA1CP1252}
}

func (s startKey) hash(password string) []byte {
	switch s {
	case startSHA256:
		sum := sha256.Sum256([]byte(password))
		return sum[:]
	case startSHA1StarOffice:
		return starOfficeSHA1([]byte(password))
	case startSHA1CP1252:
		return starOfficeSHA1(cp1252(password))
	}
	sum := sha1.Sum([]byte(password))
	return sum[:]
}

// starOfficeSum reports whether the checksum is computed with the faulty
// SHA-1 too.
func (s startKey) starOfficeSum() bool {
	return s == startSHA1StarOffice || s == startSHA1CP1252
}

// derive returns the key of the entry from the start key.
func (e *entry) derive(start []byte) ([]byte, error) {
	if e.argon {
		return argon2.IDKey(start, e.salt, e.argonTime, e.argonMemory, e.argonLanes, uint32(e.keySize)), nil
	}
	return pbkdf2.Key(sha1.New, string(start), e.salt, e.iterations, e.keySize)
}

// errBadKey reports data that a key does not decrypt.
var errBadKey = errors.New("wrong key")

// decrypt returns the data of the entry decrypted with key, still
// compressed, checked against its checksum or its authentication tag.
func (e *entry) decrypt(data, key []byte, starOfficeSum bool) ([]byte, error) {
	var out []byte
	switch e.cipher {
	case cipherBlowfish:
		c, err := blowfish.NewCipher(key)
		if err != nil {
			return nil, err
		}
		// CFB with feedback of whole blocks, 64 bits, as ODF 1.0 and 1.1
		// encrypt: deprecated for new systems, read here only.
		out = make([]byte, len(data))
		cipher.NewCFBDecrypter(c, e.iv).XORKeyStream(out, data) //nolint:staticcheck // the mode of ODF 1.0 and 1.1
	case cipherCBC:
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		if len(data) == 0 || len(data)%aes.BlockSize != 0 {
			return nil, errBadKey
		}
		out = make([]byte, len(data))
		cipher.NewCBCDecrypter(block, e.iv).CryptBlocks(out, data)
		// The padding of W3C: only the last byte, its length, counts.
		n := int(out[len(out)-1])
		if n < 1 || n > aes.BlockSize {
			return nil, errBadKey
		}
		out = out[:len(out)-n]
	case cipherGCM:
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		ns := gcm.NonceSize()
		if len(data) < ns+gcm.Overhead() {
			return nil, errBadKey
		}
		if len(e.iv) > 0 && !bytes.Equal(e.iv, data[:ns]) {
			return nil, fmt.Errorf("%s: the initialisation vectors differ: %w", e.path, errs.ErrCorrupt)
		}
		if out, err = gcm.Open(nil, data[:ns], data[ns:], nil); err != nil {
			return nil, errBadKey
		}
		return out, nil
	}
	if e.checksum != nil {
		head := out[:min(len(out), 1024)]
		var sum []byte
		switch {
		case e.sumSHA256:
			s := sha256.Sum256(head)
			sum = s[:]
		case starOfficeSum:
			sum = starOfficeSHA1(head)
		default:
			s := sha1.Sum(head)
			sum = s[:]
		}
		if subtle.ConstantTimeCompare(sum, e.checksum) != 1 {
			return nil, errBadKey
		}
	}
	return out, nil
}

// errTooLarge reports data that inflates beyond its limit.
var errTooLarge = errors.New("inflates beyond the limit")

// inflate decompresses raw Deflate data, refusing more than limit bytes.
func inflate(data []byte, limit int64) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(data))
	defer func() { _ = r.Close() }() // a reader of memory has nothing to report
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errTooLarge
	}
	return b, nil
}

// isFlate reports whether err is the error of data that does not inflate.
func isFlate(err error) bool {
	var fe flate.CorruptInputError
	return errors.As(err, &fe) || errors.Is(err, io.ErrUnexpectedEOF)
}

// cp1252 encodes the password in Windows-1252, as StarOffice 6 did; the
// characters it lacks become '?'.
func cp1252(s string) []byte {
	high := map[rune]byte{
		'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88,
		'‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93,
		'”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B,
		'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
	}
	var b []byte
	for _, r := range s {
		switch {
		case r < 0x80 || r >= 0xA0 && r <= 0xFF:
			b = append(b, byte(r))
		case high[r] != 0:
			b = append(b, high[r])
		default:
			b = append(b, '?')
		}
	}
	return b
}
