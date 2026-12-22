package doc

import (
	"fmt"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// fibBase is the size of the FibBase, which encryption leaves plain: it
// says how the rest is encrypted.
const fibBase = 68

// blockSize is the size of the blocks of the streams of a .doc file that
// RC4 encrypts, each with a key of its own, numbered from the start of the
// stream ([MS-DOC] 2.2.6.2).
const blockSize = 512

// decrypt decrypts the streams of a .doc file protected by password, in
// place, and reads its FIB again: obfuscated with XOR, of the verifier
// lKey; or encrypted with RC4 or RC4 CryptoAPI, of the encryption header
// that starts the table stream, lKey bytes long ([MS-DOC] 2.2.6). It
// returns the key of RC4, nil for XOR.
func (rd *reader) decrypt(password string) (*offcrypto.BinaryKey, error) {
	if password == "" {
		return nil, fmt.Errorf("the file is protected by a password: %w", errs.ErrPassword)
	}
	if rd.fib.obfuscated {
		a, ok := offcrypto.WordXOR(password, rd.fib.lKey)
		if !ok {
			return nil, fmt.Errorf("wrong password: %w", errs.ErrPassword)
		}
		offcrypto.WordDeobfuscate(rd.doc[min(fibBase, len(rd.doc)):], fibBase, a)
		offcrypto.WordDeobfuscate(rd.tbl, 0, a)
		offcrypto.WordDeobfuscate(rd.data, 0, a)
		return nil, rd.rereadFIB()
	}
	n := int(min(rd.fib.lKey, uint32(len(rd.tbl))))
	key, err := offcrypto.NewBinaryKey(rd.tbl[:n], password)
	if err != nil {
		return nil, err
	}
	decryptStream(rd.doc, fibBase, key)
	decryptStream(rd.tbl, n, key)
	decryptStream(rd.data, 0, key)
	return key, rd.rereadFIB()
}

// decryptStream decrypts b, a stream encrypted with key from its start in
// blocks of blockSize, but its first plain bytes, kept as they are.
func decryptStream(b []byte, plain int, key *offcrypto.BinaryKey) {
	buf := make([]byte, blockSize)
	for blk := 0; blk*blockSize < len(b); blk++ {
		start, end := blk*blockSize, min(len(b), (blk+1)*blockSize)
		c := key.Cipher(uint32(blk))
		c.XORKeyStream(buf[:end-start], b[start:end])
		for i := max(start, plain); i < end; i++ {
			b[i] = buf[i-start]
		}
	}
}

// rereadFIB reads the FIB of the decrypted WordDocument stream, past its
// base encrypted too.
func (rd *reader) rereadFIB() error {
	f, err := readFIB(rd.doc)
	if err != nil {
		return err
	}
	f.encrypted, f.obfuscated, f.lKey = rd.fib.encrypted, rd.fib.obfuscated, rd.fib.lKey
	rd.fib = f
	return nil
}

// meta returns the properties of the compound file c, encrypted with key:
// those its EncryptedSummary stream holds when its properties are
// encrypted too, else those of its streams of properties.
func meta(c *cfb.Reader, key *offcrypto.BinaryKey) model.Meta {
	if key == nil || key.PlainProperties() {
		return msbin.Meta(c)
	}
	b, err := stream(c, offcrypto.SummaryStream)
	if err != nil || b == nil {
		return msbin.Meta(c)
	}
	summary, docSummary, err := key.DecryptSummary(b)
	if err != nil {
		return msbin.Meta(c)
	}
	return msbin.MetaOf(summary, docSummary)
}

// IsEncrypted reports whether the .doc file of the compound file c is
// protected by a password: encrypted or obfuscated.
func IsEncrypted(c *cfb.Reader) (bool, error) {
	b, err := stream(c, "WordDocument")
	if err != nil {
		return false, err
	}
	f, err := readFIB(b)
	if err != nil {
		return false, err
	}
	return f.encrypted, nil
}

// Meta returns the properties of the .doc file of the compound file c,
// those encrypted with password when it is protected, or those its
// streams keep plain when the password does not open it.
func Meta(c *cfb.Reader, password string) model.Meta {
	rd := &reader{}
	var err error
	if rd.doc, err = stream(c, "WordDocument"); err != nil || rd.doc == nil {
		return msbin.Meta(c)
	}
	if rd.fib, err = readFIB(rd.doc); err != nil || !rd.fib.encrypted || rd.fib.obfuscated || password == "" {
		return msbin.Meta(c)
	}
	table := "0Table"
	if rd.fib.table1 {
		table = "1Table"
	}
	if rd.tbl, err = stream(c, table); err != nil {
		return msbin.Meta(c)
	}
	key, err := offcrypto.NewBinaryKey(rd.tbl[:int(min(rd.fib.lKey, uint32(len(rd.tbl))))], password)
	if err != nil {
		return msbin.Meta(c)
	}
	return meta(c, key)
}
