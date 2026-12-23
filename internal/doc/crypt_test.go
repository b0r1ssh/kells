package doc

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
)

// texts returns the texts of the paragraphs of the body of d.
func texts(d *model.Document) []string {
	var out []string
	model.BlockParagraphs(d.Body, func(p *model.Paragraph) { out = append(out, p.Text()) })
	return out
}

// open opens the compound file b.
func open(t *testing.T, b []byte) *cfb.Reader {
	t.Helper()
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestReadPassword checks testdata/password.doc, text.doc that LibreOffice
// saved with the password "kells", encrypted with RC4.
func TestReadPassword(t *testing.T) {
	t.Parallel()

	b, err := os.ReadFile("testdata/password.doc")
	if err != nil {
		t.Fatal(err)
	}
	d, protected, err := readWith(open(t, b), "kells")
	if err != nil || !protected {
		t.Fatalf("read %v, protected %v", err, protected)
	}
	if want := texts(readTextDoc(t)); !reflect.DeepEqual(texts(d), want) {
		t.Errorf("text\n%q\nwant\n%q", texts(d), want)
	}
	if d.Meta.Title != "Text of kells" {
		t.Errorf("properties %+v", d.Meta)
	}
	for pw, want := range map[string]string{"": "protected by a password", "other": "wrong password"} {
		if _, _, err := readWith(open(t, b), pw); !errors.Is(err, errs.ErrPassword) || !bytes.Contains([]byte(err.Error()), []byte(want)) {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	if enc, err := IsEncrypted(open(t, b)); !enc || err != nil {
		t.Errorf("encrypted %v, %v", enc, err)
	}
	plain, err := os.ReadFile("testdata/text.doc")
	if err != nil {
		t.Fatal(err)
	}
	if enc, err := IsEncrypted(open(t, plain)); enc || err != nil {
		t.Errorf("a plain file encrypted %v, %v", enc, err)
	}
	if _, err := IsEncrypted(open(t, compound(t, "Contents", []byte{0}))); err == nil {
		t.Errorf("a file of no WordDocument encrypted")
	}
	if m := Meta(open(t, b), "kells"); m.Title != "Text of kells" {
		t.Errorf("properties of the password %+v", m)
	}
	if m := Meta(open(t, b), "other"); m.Title != "Text of kells" {
		t.Errorf("properties, plain in the file, of another password %+v", m)
	}
}

// obfuscate returns the .doc file b obfuscated with XOR as Word obfuscates
// files with password, which obfuscation undoes: its FIB says so, its
// verifier in lKey; its streams but the FibBase obfuscated.
func obfuscate(t *testing.T, b []byte, password string, verifier uint32) []byte {
	t.Helper()
	c := open(t, b)
	a, ok := offcrypto.WordXOR(password, verifier)
	if !ok {
		t.Fatal("no array of the password")
	}
	root := cfb.NewRoot()
	for _, e := range c.Root.Children {
		if e.Kind != cfb.KindStream {
			continue // ObjectPool, which reading leaves alone
		}
		data, err := e.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		switch e.Name {
		case "WordDocument":
			offcrypto.WordDeobfuscate(data[fibBase:], fibBase, a)
			le.PutUint16(data[10:], binx.U16(data, 10)|0x0100|0x8000) // fEncrypted, fObfuscation
			le.PutUint32(data[14:], verifier)
		case "0Table", "1Table", "Data":
			offcrypto.WordDeobfuscate(data, 0, a)
		}
		if err := root.AddStream(e.Name, data); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if _, err := root.WriteTo(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestReadXOR(t *testing.T) {
	t.Parallel()

	b, err := os.ReadFile("testdata/tables.doc")
	if err != nil {
		t.Fatal(err)
	}
	// The verifier of "kells": its XOR key, then its verifier of
	// [MS-OFFCRYPTO] 2.3.7.1.
	const verifier = 0xEF01<<16 | 0xC4CC
	obfuscated := obfuscate(t, b, "kells", verifier)
	d, protected, err := readWith(open(t, obfuscated), "kells")
	if err != nil || !protected {
		t.Fatalf("read %v, protected %v", err, protected)
	}
	plain, _, _ := readWith(open(t, b), "")
	if !reflect.DeepEqual(texts(d), texts(plain)) || len(d.Body) != len(plain.Body) {
		t.Errorf("text\n%q\nwant\n%q", texts(d), texts(plain))
	}
	if _, _, err := readWith(open(t, obfuscated), "other"); !errors.Is(err, errs.ErrPassword) {
		t.Errorf("another password: %v", err)
	}
	// The properties of an obfuscated file are plain.
	if m := Meta(open(t, obfuscated), "kells"); !reflect.DeepEqual(m, plain.Meta) {
		t.Errorf("properties %+v", m)
	}
}
