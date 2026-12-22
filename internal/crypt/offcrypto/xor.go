package offcrypto

import (
	"slices"

	"golang.org/x/text/encoding/charmap"
)

// The XOR obfuscation of binary documents ([MS-OFFCRYPTO] 2.3.7), which
// Word and Excel keep for files of older versions: neither encryption nor
// a hash, but a 16-byte array the password gives, XORed with the data.

// padArray pads a password of less than 15 characters.
var padArray = [15]byte{0xBB, 0xFF, 0xFF, 0xBA, 0xFF, 0xFF, 0xB9, 0x80, 0x00, 0xBE, 0x0F, 0x00, 0xBF, 0x0F, 0x00}

// initialCode is the first XOR key of a password, by its length.
var initialCode = [15]uint16{
	0xE1F0, 0x1D0F, 0xCC9C, 0x84C0, 0x110C, 0x0E10, 0xF1CE, 0x313E,
	0x1872, 0xE139, 0xD40F, 0x84F9, 0x280C, 0xA96A, 0x4EC3,
}

// xorMatrix are the values each bit of a password XORs its key with.
var xorMatrix = [105]uint16{
	0xAEFC, 0x4DD9, 0x9BB2, 0x2745, 0x4E8A, 0x9D14, 0x2A09, 0x7B61, 0xF6C2, 0xFDA5, 0xEB6B, 0xC6F7, 0x9DCF, 0x2BBF,
	0x4563, 0x8AC6, 0x05AD, 0x0B5A, 0x16B4, 0x2D68, 0x5AD0, 0x0375, 0x06EA, 0x0DD4, 0x1BA8, 0x3750, 0x6EA0, 0xDD40,
	0xD849, 0xA0B3, 0x5147, 0xA28E, 0x553D, 0xAA7A, 0x44D5, 0x6F45, 0xDE8A, 0xAD35, 0x4A4B, 0x9496, 0x390D, 0x721A,
	0xEB23, 0xC667, 0x9CEF, 0x29FF, 0x53FE, 0xA7FC, 0x5FD9, 0x47D3, 0x8FA6, 0x0F6D, 0x1EDA, 0x3DB4, 0x7B68, 0xF6D0,
	0xB861, 0x60E3, 0xC1C6, 0x93AD, 0x377B, 0x6EF6, 0xDDEC, 0x45A0, 0x8B40, 0x06A1, 0x0D42, 0x1A84, 0x3508, 0x6A10,
	0xAA51, 0x4483, 0x8906, 0x022D, 0x045A, 0x08B4, 0x1168, 0x76B4, 0xED68, 0xCAF1, 0x85C3, 0x1BA7, 0x374E, 0x6E9C,
	0x3730, 0x6E60, 0xDCC0, 0xA9A1, 0x4363, 0x86C6, 0x1DAD, 0x3331, 0x6662, 0xCCC4, 0x89A9, 0x0373, 0x06E6, 0x0DCC,
	0x1021, 0x2042, 0x4084, 0x8108, 0x1231, 0x2462, 0x48C4,
}

// xorKey returns the XOR key of the password pw, of 1 to 15 bytes
// (CreateXorKey_Method1).
func xorKey(pw []byte) uint16 {
	key := initialCode[len(pw)-1]
	element := len(xorMatrix) - 1
	for _, c := range slices.Backward(pw) {
		for range 7 {
			if c&0x40 != 0 {
				key ^= xorMatrix[element]
			}
			c <<= 1
			element--
		}
	}
	return key
}

// verifier1 returns the 16-bit verifier of the password pw
// (CreatePasswordVerifier_Method1).
func verifier1(pw []byte) uint16 {
	var v uint16
	for i := len(pw); i >= 0; i-- {
		b := byte(len(pw)) // the length comes first
		if i > 0 {
			b = pw[i-1]
		}
		v = (v>>14&1 | v<<1&0x7FFF) ^ uint16(b)
	}
	return v ^ 0xCE4B
}

// ror returns b rotated right by a bit.
func ror(b byte) byte { return b>>1 | b<<7 }

// wordXORArray returns the obfuscation array of the password pw, of 1 to
// 15 bytes (CreateXorArray_Method2).
func wordXORArray(pw []byte) [16]byte {
	key := xorKey(pw)
	low, high := byte(key), byte(key>>8)
	var a [16]byte
	copy(a[:], pw)
	copy(a[len(pw):], padArray[:])
	for i := range a {
		k := low
		if i%2 == 1 {
			k = high
		}
		a[i] = ror(a[i] ^ k)
	}
	return a
}

// passwordBytes returns the single bytes of a password ([MS-OFFCRYPTO]
// 2.3.7.4), at most 15: each character's low byte, or its high byte when
// the low one is 0; and in Windows-1252, the other way Word converts it.
func passwordBytes(password string) [][]byte {
	var lowHigh, ansi []byte
	for _, r := range password {
		if len(lowHigh) == 15 {
			break
		}
		if r > 0xFFFF {
			r = 0xFFFD // what UTF-16 would make of it, one byte of it
		}
		b := byte(r)
		if b == 0 {
			b = byte(r >> 8)
		}
		lowHigh = append(lowHigh, b)
		if c, ok := charmap.Windows1252.EncodeRune(r); ok {
			ansi = append(ansi, c)
		} else {
			ansi = append(ansi, '?')
		}
	}
	return [][]byte{lowHigh, ansi}
}

// WordXOR returns the obfuscation array of password for a Word document
// whose verifier is verifier, its XOR key in its high 16 bits, the
// verifier of [MS-OFFCRYPTO] 2.3.7.1 in its low ones; false when the
// password does not open it.
func WordXOR(password string, verifier uint32) ([16]byte, bool) {
	for _, pw := range passwordBytes(password) {
		if len(pw) == 0 {
			continue
		}
		if uint32(xorKey(pw))<<16|uint32(verifier1(pw)) == verifier {
			return wordXORArray(pw), true
		}
	}
	return [16]byte{}, false
}

// WordDeobfuscate deobfuscates b, the bytes of a stream from its offset
// from, with the array a ([MS-OFFCRYPTO] 2.3.7.6): each byte XORed with
// the element of the array of its offset, but a byte 0, or one equal to
// its element, which the obfuscation leaves as it is.
func WordDeobfuscate(b []byte, from int, a [16]byte) {
	for i := range b {
		if k := a[(from+i)%16]; b[i] != 0 && b[i] != k {
			b[i] ^= k
		}
	}
}

// excelXORArray returns the obfuscation array of the password pw, of 1 to
// 15 bytes, and of the XOR key key (CreateXorArray_Method1): the bytes of
// the password then of the padding, each XORed with a byte of the key,
// high and low in turn from the end of the password, and turned.
func excelXORArray(pw []byte, key uint16) [16]byte {
	high, low := byte(key>>8), byte(key)
	var a [16]byte
	i := len(pw)
	if i%2 == 1 {
		a[i] = ror(padArray[0] ^ high)
		i--
		a[i] = ror(pw[len(pw)-1] ^ low)
	}
	for i > 0 {
		i--
		a[i] = ror(pw[i] ^ high)
		i--
		a[i] = ror(pw[i] ^ low)
	}
	for i, pad := 15, 15-len(pw); pad > 0; i, pad = i-2, pad-2 {
		a[i] = ror(padArray[pad] ^ high)
		a[i-1] = ror(padArray[pad-1] ^ low)
	}
	return a
}

// ExcelXOR returns the obfuscation array of password for a workbook whose
// FILEPASS record states the XOR key key and the verifier verifier
// ([MS-XLS] 2.4.117); false when the password does not open it.
func ExcelXOR(password string, key, verifier uint16) ([16]byte, bool) {
	for _, pw := range passwordBytes(password) {
		if len(pw) > 0 && verifier1(pw) == verifier {
			return excelXORArray(pw, key), true
		}
	}
	return [16]byte{}, false
}
