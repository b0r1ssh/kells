// Package argon2 implements the Argon2 password hash of RFC 9106, which
// LibreOffice derives the keys of its encrypted files with, and the BLAKE2b
// hash it is built on.
package argon2

import (
	"encoding/binary"
	"math/bits"
	"sync"
)

// Argon2 variants.
const (
	modeD  = 0
	modeI  = 1
	modeID = 2
)

const (
	version    = 0x13
	blockWords = 128 // a block is 1024 bytes
	syncPoints = 4   // slices of a lane
)

type block [blockWords]uint64

// IDKey derives a key of keyLen bytes from password and salt with
// Argon2id, in time passes over memory KiB split into threads lanes. memory
// is rounded down to a multiple of 4*threads, and raised to 8*threads.
func IDKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	return deriveKey(modeID, password, salt, nil, nil, time, memory, uint32(threads), keyLen)
}

func deriveKey(mode int, password, salt, secret, data []byte, time, memory, threads, keyLen uint32) []byte {
	if time < 1 {
		time = 1
	}
	if threads < 1 {
		threads = 1
	}
	memory = max(memory, 8*threads)
	h0 := initHash(mode, password, salt, secret, data, time, memory, threads, keyLen)
	memory = memory / (syncPoints * threads) * (syncPoints * threads)
	lanes := int(threads)
	laneLen := int(memory) / lanes
	segLen := laneLen / syncPoints
	mem := make([]block, memory)

	// The first two blocks of each lane come from H0.
	var buf [1024]byte
	for l := range lanes {
		for j := range 2 {
			var tail [8]byte
			binary.LittleEndian.PutUint32(tail[:], uint32(j))
			binary.LittleEndian.PutUint32(tail[4:], uint32(l))
			hashLong(buf[:], h0, tail[:])
			b := &mem[l*laneLen+j]
			for k := range b {
				b[k] = binary.LittleEndian.Uint64(buf[8*k:])
			}
		}
	}

	fill := func(pass, slice, lane int) {
		var addr, zero, input block
		dataIndependent := mode == modeI || mode == modeID && pass == 0 && slice < syncPoints/2
		if dataIndependent {
			input[0] = uint64(pass)
			input[1] = uint64(lane)
			input[2] = uint64(slice)
			input[3] = uint64(memory)
			input[4] = uint64(time)
			input[5] = uint64(mode)
		}
		start := 0
		if pass == 0 && slice == 0 {
			start = 2
			if dataIndependent {
				nextAddresses(&addr, &input, &zero)
			}
		}
		offset := lane*laneLen + slice*segLen + start
		prev := offset - 1
		if offset%laneLen == 0 {
			prev = offset + laneLen - 1
		}
		for index := start; index < segLen; index, offset, prev = index+1, offset+1, offset {
			var rnd uint64
			if dataIndependent {
				if index%blockWords == 0 {
					nextAddresses(&addr, &input, &zero)
				}
				rnd = addr[index%blockWords]
			} else {
				rnd = mem[prev][0]
			}
			refLane := int(rnd>>32) % lanes
			if pass == 0 && slice == 0 {
				refLane = lane
			}
			ref := refIndex(pass, slice, index, refLane == lane, uint32(rnd), laneLen, segLen)
			compress(&mem[offset], &mem[prev], &mem[refLane*laneLen+ref], pass > 0)
		}
	}
	for pass := range int(time) {
		for slice := range syncPoints {
			var wg sync.WaitGroup
			for lane := range lanes {
				wg.Add(1)
				go func() {
					defer wg.Done()
					fill(pass, slice, lane)
				}()
			}
			wg.Wait()
		}
	}

	final := mem[laneLen-1]
	for l := 1; l < lanes; l++ {
		for k, v := range mem[l*laneLen+laneLen-1] {
			final[k] ^= v
		}
	}
	for k, v := range final {
		binary.LittleEndian.PutUint64(buf[8*k:], v)
	}
	out := make([]byte, keyLen)
	hashLong(out, buf[:])
	return out
}

func initHash(mode int, password, salt, secret, data []byte, time, memory, threads, keyLen uint32) []byte {
	d := newBlake2b(64)
	le := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		d.Write(b[:])
	}
	le(threads)
	le(keyLen)
	le(memory)
	le(time)
	le(version)
	le(uint32(mode))
	for _, s := range [][]byte{password, salt, secret, data} {
		le(uint32(len(s)))
		d.Write(s)
	}
	return d.Sum()
}

// hashLong is H' of RFC 9106: a hash of any length, len(out), of the
// concatenated parts.
func hashLong(out []byte, parts ...[]byte) {
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(out)))
	if len(out) <= 64 {
		copy(out, sum(len(out), append([][]byte{n[:]}, parts...)...))
		return
	}
	v := sum(64, append([][]byte{n[:]}, parts...)...)
	r := (len(out)+31)/32 - 2
	for i := range r {
		copy(out[32*i:], v[:32])
		if i < r-1 {
			v = sum(64, v)
		}
	}
	copy(out[32*r:], sum(len(out)-32*r, v))
}

// refIndex returns the index, in its lane, of the block the block at index
// of the segment refers to.
func refIndex(pass, slice, index int, sameLane bool, j1 uint32, laneLen, segLen int) int {
	var area int
	switch {
	case pass == 0 && slice == 0:
		area = index - 1
	case pass == 0 && sameLane:
		area = slice*segLen + index - 1
	case pass == 0:
		area = slice * segLen
		if index == 0 {
			area--
		}
	case sameLane:
		area = laneLen - segLen + index - 1
	default:
		area = laneLen - segLen
		if index == 0 {
			area--
		}
	}
	x := uint64(j1)
	x = x * x >> 32
	rel := area - 1 - int(uint64(area)*x>>32)
	start := 0
	if pass != 0 && slice != syncPoints-1 {
		start = (slice + 1) * segLen
	}
	return (start + rel) % laneLen
}

// nextAddresses advances the counter of input and makes the next block of
// pseudo-random addresses of data-independent addressing.
func nextAddresses(addr, input, zero *block) {
	input[6]++
	compress(addr, zero, input, false)
	compress(addr, zero, addr, false)
}

// compress sets out to G(x, y), XORed into out when xor is set.
func compress(out, x, y *block, xor bool) {
	var r, z block
	for i := range r {
		r[i] = x[i] ^ y[i]
	}
	z = r
	for i := 0; i < blockWords; i += 16 { // rows
		permute(&z, i, i+1, i+2, i+3, i+4, i+5, i+6, i+7, i+8, i+9, i+10, i+11, i+12, i+13, i+14, i+15)
	}
	for i := 0; i < 16; i += 2 { // columns
		permute(&z, i, i+1, i+16, i+17, i+32, i+33, i+48, i+49, i+64, i+65, i+80, i+81, i+96, i+97, i+112, i+113)
	}
	if xor {
		for i := range out {
			out[i] ^= z[i] ^ r[i]
		}
		return
	}
	for i := range out {
		out[i] = z[i] ^ r[i]
	}
}

// permute is the permutation P of RFC 9106 on 16 words of b.
func permute(b *block, i0, i1, i2, i3, i4, i5, i6, i7, i8, i9, i10, i11, i12, i13, i14, i15 int) {
	gb := func(a, bb, c, d int) {
		b[a] = b[a] + b[bb] + 2*uint64(uint32(b[a]))*uint64(uint32(b[bb]))
		b[d] = bits.RotateLeft64(b[d]^b[a], -32)
		b[c] = b[c] + b[d] + 2*uint64(uint32(b[c]))*uint64(uint32(b[d]))
		b[bb] = bits.RotateLeft64(b[bb]^b[c], -24)
		b[a] = b[a] + b[bb] + 2*uint64(uint32(b[a]))*uint64(uint32(b[bb]))
		b[d] = bits.RotateLeft64(b[d]^b[a], -16)
		b[c] = b[c] + b[d] + 2*uint64(uint32(b[c]))*uint64(uint32(b[d]))
		b[bb] = bits.RotateLeft64(b[bb]^b[c], -63)
	}
	gb(i0, i4, i8, i12)
	gb(i1, i5, i9, i13)
	gb(i2, i6, i10, i14)
	gb(i3, i7, i11, i15)
	gb(i0, i5, i10, i15)
	gb(i1, i6, i11, i12)
	gb(i2, i7, i8, i13)
	gb(i3, i4, i9, i14)
}
