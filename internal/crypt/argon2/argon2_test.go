package argon2

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// Hashes computed by Python's hashlib.blake2b.
func TestBlake2b(t *testing.T) {
	t.Parallel()
	all := bytes.Repeat(func() []byte {
		b := make([]byte, 256)
		for i := range b {
			b[i] = byte(i)
		}
		return b
	}(), 3)
	for _, v := range []struct {
		in   []byte
		size int
		want string
	}{
		{[]byte("abc"), 64, "ba80a53f981c4d0d6a2797b69f12f6e94c212f14685ac4b74b12bb6fdbffa2d17d87c5392aab792dc252d5de4533cc9518d38aa8dbf1925ab92386edd4009923"},
		{nil, 64, "786a02f742015903c6c6fd852552d272912f4740e15847618a86e217f71f5419d25e1031afee585313896444934eb04b903a685b1448b755d56f701afe9be2ce"},
		{all, 32, "b8007121274217790e2923e0ad7027986e5a99d5531ef6ae7d294140fc81615d"},
		{make([]byte, 128), 20, "8d26f158f564e3293b42f5e3d34263cb173aa9c9"},
	} {
		if got := hex.EncodeToString(sum(v.size, v.in)); got != v.want {
			t.Errorf("blake2b-%d(%d bytes) = %s, want %s", v.size*8, len(v.in), got, v.want)
		}
		// Written in pieces.
		d := newBlake2b(v.size)
		for i := 0; i < len(v.in); i += 7 {
			d.Write(v.in[i:min(i+7, len(v.in))])
		}
		if got := hex.EncodeToString(d.Sum()); got != v.want {
			t.Errorf("blake2b-%d(%d bytes) in pieces = %s", v.size*8, len(v.in), got)
		}
	}
}

// The test vectors of RFC 9106, section 5.
func TestRFC9106(t *testing.T) {
	t.Parallel()
	password := bytes.Repeat([]byte{1}, 32)
	salt := bytes.Repeat([]byte{2}, 16)
	secret := bytes.Repeat([]byte{3}, 8)
	data := bytes.Repeat([]byte{4}, 12)
	for _, v := range []struct {
		mode int
		want string
	}{
		{modeD, "512b391b6f1162975371d30919734294f868e3be3984f3c1a13a4db9fabe4acb"},
		{modeI, "c814d9d1dc7f37aa13f0d77f2494bda1c8de6b016dd388d29952a4c4672b6ce8"},
		{modeID, "0d640df58d78766c08c037a34a8b53c9d01ef0452d75b65eb52520e96b01e659"},
	} {
		got := hex.EncodeToString(deriveKey(v.mode, password, salt, secret, data, 3, 32, 4, 32))
		if got != v.want {
			t.Errorf("mode %d = %s, want %s", v.mode, got, v.want)
		}
	}
}

func TestHashLong(t *testing.T) {
	t.Parallel()
	// Lengths around the 64-byte switch and the 32-byte steps must give
	// distinct, deterministic outputs.
	seen := map[string]bool{}
	for _, n := range []int{1, 32, 63, 64, 65, 96, 97, 128, 1024} {
		a, b := make([]byte, n), make([]byte, n)
		hashLong(a, []byte("x"))
		hashLong(b, []byte("x"))
		if !bytes.Equal(a, b) || seen[string(a)] {
			t.Errorf("hashLong(%d) not deterministic or repeated", n)
		}
		seen[string(a)] = true
	}
}
