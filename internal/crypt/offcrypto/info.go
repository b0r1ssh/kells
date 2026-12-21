package offcrypto

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"hash"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
)

// kind is a way of encrypting a package.
type kind int

const (
	// standard is the encryption of Office 2007: AES in ECB mode, with a
	// key from SHA-1.
	standard kind = iota + 1
	// agile is the encryption of Office 2010 and later: AES in CBC mode,
	// with keys from a hash the file names.
	agile
)

// Flags of the EncryptionHeader of Standard encryption.
const (
	flagExternal = 0x10
	flagAES      = 0x20
)

// Algorithm identifiers of Standard encryption.
const (
	algAES128 = 0x660E
	algAES192 = 0x660F
	algAES256 = 0x6610
	algSHA1   = 0x8004
)

// maxSpinCount bounds the hashing a file may ask for: [MS-OFFCRYPTO] caps
// the spin count at 10,000,000.
const maxSpinCount = 10_000_000

// info is the encryption information of a package: the EncryptionInfo
// stream of its compound file.
type info struct {
	kind kind

	// Standard encryption.
	keyBits         int
	salt            []byte
	encVerifier     []byte
	encVerifierHash []byte

	// Agile encryption.
	agile *agileInfo
}

var errInfo = fmt.Errorf("invalid encryption information: %w", errs.ErrCorrupt)

// parseInfo parses an EncryptionInfo stream.
func parseInfo(b []byte) (*info, error) {
	if len(b) < 8 {
		return nil, errInfo
	}
	le := binary.LittleEndian
	major, minor := le.Uint16(b), le.Uint16(b[2:])
	switch {
	case major == 4 && minor == 4:
		a, err := parseAgile(b[8:])
		if err != nil {
			return nil, err
		}
		return &info{kind: agile, agile: a}, nil
	case major >= 2 && major <= 4 && minor == 2:
		return parseStandard(b)
	case (major == 3 || major == 4) && minor == 3:
		return nil, fmt.Errorf("extensible encryption: %w", errs.ErrUnsupported)
	}
	return nil, fmt.Errorf("encryption version %d.%d: %w", major, minor, errs.ErrUnsupported)
}

// parseStandard parses the EncryptionHeader and the EncryptionVerifier of
// Standard encryption ([MS-OFFCRYPTO] 2.3.4.5).
func parseStandard(b []byte) (*info, error) {
	le := binary.LittleEndian
	if len(b) < 12 {
		return nil, errInfo
	}
	outer := le.Uint32(b[4:])
	hsize := int64(le.Uint32(b[8:]))
	if hsize < 32 || 12+hsize > int64(len(b)) {
		return nil, errInfo
	}
	h := b[12 : 12+hsize]
	flags := le.Uint32(h)
	if flags == 0 {
		flags = outer
	}
	switch {
	case flags&flagExternal != 0:
		return nil, fmt.Errorf("external encryption: %w", errs.ErrUnsupported)
	case flags&flagAES == 0:
		return nil, fmt.Errorf("RC4 encryption of a package: %w", errs.ErrUnsupported)
	}
	alg, algHash, keyBits := le.Uint32(h[8:]), le.Uint32(h[12:]), int(le.Uint32(h[16:]))
	if algHash != 0 && algHash != algSHA1 {
		return nil, fmt.Errorf("hash algorithm %#x: %w", algHash, errs.ErrUnsupported)
	}
	var bits int
	switch alg {
	case 0, algAES128:
		bits = 128
	case algAES192:
		bits = 192
	case algAES256:
		bits = 256
	default:
		return nil, fmt.Errorf("cipher algorithm %#x: %w", alg, errs.ErrUnsupported)
	}
	if keyBits == 0 {
		keyBits = bits
	}
	if keyBits != bits {
		return nil, errInfo
	}
	// The verifier: a salt of 16 bytes, the verifier and its SHA-1 hash,
	// encrypted, the hash padded to two AES blocks.
	v := b[12+hsize:]
	if len(v) < 72 || le.Uint32(v) != 16 {
		return nil, errInfo
	}
	return &info{kind: standard, keyBits: keyBits, salt: v[4:20], encVerifier: v[20:36], encVerifierHash: v[40:72]}, nil
}

// params are the parameters of a key of Agile encryption.
type params struct {
	saltSize, blockSize, keyBits, hashSize int
	newHash                                func() hash.Hash
	salt                                   []byte
}

// agileInfo is the encryption information of Agile encryption: the key of
// the package, and the key encryptor of the password, which holds that
// key encrypted.
type agileInfo struct {
	keyData   params
	hmacKey   []byte // encrypted, nil without dataIntegrity
	hmacValue []byte // encrypted

	password      params
	spinCount     int
	verifierInput []byte // encrypted
	verifierValue []byte // encrypted
	keyValue      []byte // encrypted
}

// xmlParams are the attributes of the keyData and encryptedKey elements.
type xmlParams struct {
	SaltSize        int    `xml:"saltSize,attr"`
	BlockSize       int    `xml:"blockSize,attr"`
	KeyBits         int    `xml:"keyBits,attr"`
	HashSize        int    `xml:"hashSize,attr"`
	CipherAlgorithm string `xml:"cipherAlgorithm,attr"`
	CipherChaining  string `xml:"cipherChaining,attr"`
	HashAlgorithm   string `xml:"hashAlgorithm,attr"`
	SaltValue       string `xml:"saltValue,attr"`
}

// nsPassword is the namespace of the key encryptor of a password, and the
// URI that names it.
const nsPassword = "http://schemas.microsoft.com/office/2006/keyEncryptor/password"

// parseAgile parses the XML of Agile encryption ([MS-OFFCRYPTO] 2.3.4.10).
func parseAgile(b []byte) (*agileInfo, error) {
	var doc struct {
		KeyData       xmlParams `xml:"keyData"`
		DataIntegrity *struct {
			Key   string `xml:"encryptedHmacKey,attr"`
			Value string `xml:"encryptedHmacValue,attr"`
		} `xml:"dataIntegrity"`
		KeyEncryptors []struct {
			URI string `xml:"uri,attr"`
			Key []struct {
				XMLName xml.Name
				xmlParams
				SpinCount     int    `xml:"spinCount,attr"`
				VerifierInput string `xml:"encryptedVerifierHashInput,attr"`
				VerifierValue string `xml:"encryptedVerifierHashValue,attr"`
				KeyValue      string `xml:"encryptedKeyValue,attr"`
			} `xml:",any"`
		} `xml:"keyEncryptors>keyEncryptor"`
	}
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", errInfo, err)
	}
	a := &agileInfo{}
	var err error
	if a.keyData, err = doc.KeyData.params(); err != nil {
		return nil, err
	}
	if di := doc.DataIntegrity; di != nil {
		if a.hmacKey, err = decode64(di.Key); err != nil {
			return nil, err
		}
		if a.hmacValue, err = decode64(di.Value); err != nil {
			return nil, err
		}
	}
	for _, ke := range doc.KeyEncryptors {
		for _, k := range ke.Key {
			if ke.URI != nsPassword && k.XMLName.Space != nsPassword {
				continue // a certificate
			}
			if a.password, err = k.params(); err != nil {
				return nil, err
			}
			if k.SpinCount < 0 || k.SpinCount > maxSpinCount {
				return nil, fmt.Errorf("spin count %d: %w", k.SpinCount, errInfo)
			}
			a.spinCount = k.SpinCount
			for _, f := range []struct {
				dst *[]byte
				src string
			}{{&a.verifierInput, k.VerifierInput}, {&a.verifierValue, k.VerifierValue}, {&a.keyValue, k.KeyValue}} {
				if *f.dst, err = decode64(f.src); err != nil {
					return nil, err
				}
			}
			return a, nil
		}
	}
	return nil, fmt.Errorf("encryption for certificates only: %w", errs.ErrUnsupported)
}

// params checks the parameters of a key and returns them.
func (x xmlParams) params() (params, error) {
	p := params{saltSize: x.SaltSize, blockSize: x.BlockSize, keyBits: x.KeyBits}
	if x.CipherAlgorithm != "AES" {
		return p, fmt.Errorf("cipher %q: %w", x.CipherAlgorithm, errs.ErrUnsupported)
	}
	if x.CipherChaining != "ChainingModeCBC" {
		return p, fmt.Errorf("chaining %q: %w", x.CipherChaining, errs.ErrUnsupported)
	}
	if p.keyBits != 128 && p.keyBits != 192 && p.keyBits != 256 || p.blockSize != 16 {
		return p, fmt.Errorf("key of %d bits, blocks of %d bytes: %w", p.keyBits, p.blockSize, errInfo)
	}
	switch strings.ToUpper(strings.ReplaceAll(x.HashAlgorithm, "-", "")) {
	case "SHA1":
		p.newHash = sha1.New
	case "SHA256":
		p.newHash = sha256.New
	case "SHA384":
		p.newHash = sha512.New384
	case "SHA512":
		p.newHash = sha512.New
	case "MD5":
		p.newHash = md5.New
	default:
		return p, fmt.Errorf("hash %q: %w", x.HashAlgorithm, errs.ErrUnsupported)
	}
	p.hashSize = p.newHash().Size()
	var err error
	if p.salt, err = decode64(x.SaltValue); err != nil {
		return p, err
	}
	if len(p.salt) == 0 {
		return p, errInfo
	}
	if p.saltSize <= 0 || p.saltSize > len(p.salt) {
		p.saltSize = len(p.salt)
	}
	return p, nil
}

func decode64(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errInfo, err)
	}
	return b, nil
}
