// Package blowfish implements the Blowfish block cipher, which ODF 1.0 and
// 1.1 files encrypt their parts with, and the 64-bit CFB mode they use.
//
//go:generate go run gen.go
package blowfish

import (
	"crypto/cipher"
	"encoding/binary"
	"errors"
)

// BlockSize is the Blowfish block size in bytes.
const BlockSize = 8

// Cipher is a Blowfish cipher with its key schedule done.
type Cipher struct {
	p              [18]uint32
	s0, s1, s2, s3 [256]uint32
}

// NewCipher returns a Blowfish cipher for a key of 1 to 56 bytes.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) < 1 || len(key) > 56 {
		return nil, errors.New("blowfish: key must be 1 to 56 bytes")
	}
	c := &Cipher{p: initP, s0: initS0, s1: initS1, s2: initS2, s3: initS3}
	j := 0
	for i := range c.p {
		var w uint32
		for range 4 {
			w = w<<8 | uint32(key[j])
			j = (j + 1) % len(key)
		}
		c.p[i] ^= w
	}
	var l, r uint32
	for i := 0; i < len(c.p); i += 2 {
		l, r = c.encrypt(l, r)
		c.p[i], c.p[i+1] = l, r
	}
	for _, s := range []*[256]uint32{&c.s0, &c.s1, &c.s2, &c.s3} {
		for i := 0; i < len(s); i += 2 {
			l, r = c.encrypt(l, r)
			s[i], s[i+1] = l, r
		}
	}
	return c, nil
}

func (c *Cipher) f(x uint32) uint32 {
	return (c.s0[x>>24] + c.s1[x>>16&0xff]) ^ c.s2[x>>8&0xff] + c.s3[x&0xff]
}

func (c *Cipher) encrypt(l, r uint32) (uint32, uint32) {
	for i := 0; i < 16; i += 2 {
		l ^= c.p[i]
		r ^= c.f(l)
		r ^= c.p[i+1]
		l ^= c.f(r)
	}
	return r ^ c.p[17], l ^ c.p[16]
}

func (c *Cipher) decrypt(l, r uint32) (uint32, uint32) {
	for i := 17; i > 1; i -= 2 {
		l ^= c.p[i]
		r ^= c.f(l)
		r ^= c.p[i-1]
		l ^= c.f(r)
	}
	return r ^ c.p[0], l ^ c.p[1]
}

// BlockSize returns BlockSize.
func (c *Cipher) BlockSize() int { return BlockSize }

// Encrypt encrypts the first block of src into dst.
func (c *Cipher) Encrypt(dst, src []byte) {
	l, r := c.encrypt(binary.BigEndian.Uint32(src), binary.BigEndian.Uint32(src[4:]))
	binary.BigEndian.PutUint32(dst, l)
	binary.BigEndian.PutUint32(dst[4:], r)
}

// Decrypt decrypts the first block of src into dst.
func (c *Cipher) Decrypt(dst, src []byte) {
	l, r := c.decrypt(binary.BigEndian.Uint32(src), binary.BigEndian.Uint32(src[4:]))
	binary.BigEndian.PutUint32(dst, l)
	binary.BigEndian.PutUint32(dst[4:], r)
}

var _ cipher.Block = (*Cipher)(nil)

// DecryptCFB decrypts data in place in CFB mode with feedback of whole
// blocks (CFB-64 for Blowfish), starting from iv. The last block may be
// partial.
func DecryptCFB(b cipher.Block, iv, data []byte) {
	cfb(b, iv, data, false)
}

// EncryptCFB encrypts data in place in the mode of DecryptCFB.
func EncryptCFB(b cipher.Block, iv, data []byte) {
	cfb(b, iv, data, true)
}

func cfb(b cipher.Block, iv, data []byte, encrypt bool) {
	n := b.BlockSize()
	reg := append([]byte(nil), iv[:n]...)
	ks := make([]byte, n)
	for off := 0; off < len(data); off += n {
		b.Encrypt(ks, reg)
		chunk := data[off:min(off+n, len(data))]
		if !encrypt {
			copy(reg, chunk) // the ciphertext feeds back
		}
		for i := range chunk {
			chunk[i] ^= ks[i]
		}
		if encrypt {
			copy(reg, chunk)
		}
	}
}
