package odfcrypto

import (
	"crypto/sha1"
	"encoding/binary"
	"math/bits"
)

// starOfficeSHA1 is the SHA-1 of StarOffice, OpenOffice.org and LibreOffice
// before 6.0, which ODF 1.1 files were keyed and checked with. It differs
// from SHA-1 when the message length is 52 to 55 modulo 64: the padding
// then takes a block of its own and the length a further one
// (LibreOffice bug tdf#114939).
func starOfficeSHA1(msg []byte) []byte {
	r := len(msg) % 64
	if r < 52 || r > 55 {
		sum := sha1.Sum(msg)
		return sum[:]
	}
	h := [5]uint32{0x67452301, 0xEFCDAB89, 0x98BADCFE, 0x10325476, 0xC3D2E1F0}
	full := len(msg) - r
	for i := 0; i < full; i += 64 {
		sha1Block(&h, msg[i:i+64])
	}
	var last [64]byte
	copy(last[:], msg[full:])
	last[r] = 0x80
	sha1Block(&h, last[:])
	var length [64]byte
	binary.BigEndian.PutUint64(length[56:], uint64(len(msg))*8)
	sha1Block(&h, length[:])
	out := make([]byte, 20)
	for i, v := range h {
		binary.BigEndian.PutUint32(out[4*i:], v)
	}
	return out
}

// sha1Block is the SHA-1 compression function of FIPS 180-4.
func sha1Block(h *[5]uint32, p []byte) {
	var w [80]uint32
	for i := range 16 {
		w[i] = binary.BigEndian.Uint32(p[4*i:])
	}
	for i := 16; i < 80; i++ {
		w[i] = bits.RotateLeft32(w[i-3]^w[i-8]^w[i-14]^w[i-16], 1)
	}
	a, b, c, d, e := h[0], h[1], h[2], h[3], h[4]
	for i := range 80 {
		var f, k uint32
		switch {
		case i < 20:
			f, k = b&c|^b&d, 0x5A827999
		case i < 40:
			f, k = b^c^d, 0x6ED9EBA1
		case i < 60:
			f, k = b&c|b&d|c&d, 0x8F1BBCDC
		default:
			f, k = b^c^d, 0xCA62C1D6
		}
		t := bits.RotateLeft32(a, 5) + f + e + k + w[i]
		a, b, c, d, e = t, a, bits.RotateLeft32(b, 30), c, d
	}
	h[0] += a
	h[1] += b
	h[2] += c
	h[3] += d
	h[4] += e
}
