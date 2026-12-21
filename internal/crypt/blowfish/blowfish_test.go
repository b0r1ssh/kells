package blowfish

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// Vectors of Eric Young's Blowfish test set.
func TestVectors(t *testing.T) {
	t.Parallel()
	for _, v := range []struct{ key, plain, cipher string }{
		{"0000000000000000", "0000000000000000", "4ef997456198dd78"},
		{"ffffffffffffffff", "ffffffffffffffff", "51866fd5b85ecb8a"},
		{"3000000000000000", "1000000000000001", "7d856f9a613063f2"},
		{"1111111111111111", "1111111111111111", "2466dd878b963c9d"},
		{"0123456789abcdef", "1111111111111111", "61f9c3802281b096"},
		{"fedcba9876543210", "0123456789abcdef", "0aceab0fc6a0a28d"},
	} {
		key, _ := hex.DecodeString(v.key)
		plain, _ := hex.DecodeString(v.plain)
		want, _ := hex.DecodeString(v.cipher)
		c, err := NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 8)
		c.Encrypt(got, plain)
		if !bytes.Equal(got, want) {
			t.Errorf("key %s: encrypt = %x, want %x", v.key, got, want)
		}
		c.Decrypt(got, got)
		if !bytes.Equal(got, plain) {
			t.Errorf("key %s: decrypt = %x, want %x", v.key, got, plain)
		}
	}
}

func TestCFB(t *testing.T) {
	t.Parallel()
	c, _ := NewCipher([]byte("0123456789abcdef"))
	iv := []byte("initvect")
	plain := []byte("a message that is not a whole number of blocks")
	data := append([]byte(nil), plain...)
	EncryptCFB(c, iv, data)
	if bytes.Equal(data, plain) {
		t.Fatal("not encrypted")
	}
	// CFB with full-block feedback: the first block is plain XOR E(iv).
	ks := make([]byte, 8)
	c.Encrypt(ks, iv)
	for i := range 8 {
		if data[i] != plain[i]^ks[i] {
			t.Fatal("first block is not plain XOR E(iv)")
		}
	}
	DecryptCFB(c, iv, data)
	if !bytes.Equal(data, plain) {
		t.Errorf("round trip = %q", data)
	}
	if _, err := NewCipher(nil); err == nil {
		t.Error("empty key accepted")
	}
}
