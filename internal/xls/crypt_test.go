package xls

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
)

// testdata/password.xls is values.xls that LibreOffice saved with the
// password "kells", encrypted with RC4; default.xls is values.xls saved
// with the password Excel encrypts a workbook with when it protects it
// without one. Saving them again, LibreOffice wrote other results of the
// formulas of a string and of a boolean.

// texts returns the cells of sh as values, formulas as their text alone.
func texts(sh *model.Sheet) []value {
	out := values(sh)
	for i, v := range out {
		if f, ok := v.v.(formulaOf); ok {
			out[i].v = f.text
		}
	}
	return out
}

// openFile opens the compound file at path.
func openFile(t *testing.T, path string) *cfb.Reader {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestReadPassword(t *testing.T) {
	t.Parallel()

	plain := readFile(t, "testdata/values.xls")
	same := func(name string, wb *model.Workbook) {
		t.Helper()
		if len(wb.Sheets) != len(plain.Sheets) || !reflect.DeepEqual(texts(wb.Sheets[0]), texts(plain.Sheets[0])) {
			t.Errorf("%s: cells %v", name, texts(wb.Sheets[0]))
		}
		if wb.Meta.Title != "Values of kells" {
			t.Errorf("%s: properties %+v", name, wb.Meta)
		}
	}
	wb, protected, err := readWith(openFile(t, "testdata/password.xls"), "kells")
	if err != nil || !protected {
		t.Fatalf("read %v, protected %v", err, protected)
	}
	same("password.xls", wb)
	for pw, want := range map[string]string{"": "protected by a password", "other": "wrong password"} {
		if _, _, err := readWith(openFile(t, "testdata/password.xls"), pw); !errors.Is(err, errs.ErrPassword) || !strings.Contains(err.Error(), want) {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	// The default password opens the file without one, or with another.
	for _, pw := range []string{"", "other", offcrypto.DefaultPassword} {
		wb, protected, err := readWith(openFile(t, "testdata/default.xls"), pw)
		if err != nil || protected {
			t.Fatalf("default.xls of the password %q: %v, protected %v", pw, err, protected)
		}
		same("default.xls", wb)
	}
	for _, path := range []string{"testdata/password.xls", "testdata/default.xls"} {
		if enc, err := IsEncrypted(openFile(t, path)); !enc || err != nil {
			t.Errorf("%s encrypted %v, %v", path, enc, err)
		}
	}
	// LibreOffice keeps the properties plain.
	for path, pw := range map[string]string{"testdata/password.xls": "kells", "testdata/default.xls": "", "testdata/values.xls": ""} {
		if m := Meta(openFile(t, path), pw); m.Title != "Values of kells" {
			t.Errorf("properties of %s %+v", path, m)
		}
	}
	if m := Meta(openFile(t, "testdata/password.xls"), "other"); m.Title != "Values of kells" {
		t.Errorf("properties, plain in the file, of another password %+v", m)
	}
}

// obfuscate obfuscates the records of the Workbook stream b past its
// FILEPASS record with XOR, with the array a, as Excel does: the inverse
// of the deobfuscation.
func obfuscate(b []byte, a [16]byte) {
	fp := filePass(b)
	encrypted(b, fp.pos+4+len(fp.data), func(start, first, end int) {
		idx := (end + first - start) % 16
		for i := first; i < end; i++ {
			b[i] = (b[i]>>3 | b[i]<<5) ^ a[idx]
			idx = (idx + 1) % 16
		}
	})
}

// TestReadXOR checks workbooks obfuscated with XOR, which LibreOffice
// does not write, of Excel 97 and of Excel 95: with the key and verifier
// of the password "abc" of a file of Excel 97, and with those of the
// default password of a file of Excel 95.
func TestReadXOR(t *testing.T) {
	t.Parallel()

	const key, verifier = 0x514A, 0xCC1A       // abc
	const keyDef, verifierDef = 0xB359, 0x9A0A // the default password
	sst := rec(recSST, le32(1, 1), xlstr("secret"))
	sheet := bytes.Join([][]byte{
		bof(8, 0x0010),
		rec(recLabelSST, cell(0, 0, 0), le32(0)), rec(recNumber, cell(0, 1, 0), float(42)),
		eof(),
	}, nil)
	stream := func(filePass []byte) []byte {
		return workbook(8, [][]byte{filePass, rec(recCodePage, le16(1200)), sst}, func(pos []uint32) [][]byte {
			return [][]byte{boundSheetRec(pos[0], 0, sheetWorksheet, "Sheet")}
		}, sheet)
	}
	want := []value{{0, 0, model.TextCell, "secret"}, {0, 1, model.NumberCell, 42.0}}

	b := stream(rec(recFilePass, le16(0, key, verifier)))
	a, _ := offcrypto.ExcelXOR("abc", key, verifier)
	obfuscate(b, a)
	wb, k, protected, err := read(b, "abc")
	if err != nil || k != nil || !protected || wb.Sheets[0].Name != "Sheet" {
		t.Fatalf("read %v, key %v, protected %v", err, k, protected)
	}
	if got := values(wb.Sheets[0]); !reflect.DeepEqual(got, want) {
		t.Errorf("cells %v", got)
	}
	for pw, msg := range map[string]string{"": "protected by a password", "abd": "wrong password"} {
		if _, _, _, err := read(b, pw); !errors.Is(err, errs.ErrPassword) || !strings.Contains(err.Error(), msg) {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	if enc, err := IsEncrypted(compound(t, map[string][]byte{"Workbook": b})); !enc || err != nil {
		t.Errorf("encrypted %v, %v", enc, err)
	}
	if m := Meta(compound(t, map[string][]byte{"Workbook": b}), "abc"); m.Title != "" {
		t.Errorf("properties %+v", m)
	}

	// Excel 95, of the default password, which needs none.
	str5 := func(s string) []byte { return append(le16(len(s)), s...) }
	sheet5 := bytes.Join([][]byte{bof(5, 0x0010), rec(recLabel, cell(0, 0, 0), str5("plain")), eof()}, nil)
	b5 := workbook(5, [][]byte{rec(recFilePass, le16(keyDef, verifierDef))}, func(pos []uint32) [][]byte {
		return [][]byte{rec(recBoundSht, le32(pos[0]), []byte{0, 0}, []byte{2, 'S', '5'})}
	}, sheet5)
	a5, ok := offcrypto.ExcelXOR(offcrypto.DefaultPassword, keyDef, verifierDef)
	if !ok {
		t.Fatal("the default password does not open the file of Excel 95")
	}
	obfuscate(b5, a5)
	wb5, _, protected5, err := read(b5, "")
	if err != nil || protected5 || wb5.Sheets[0].Name != "S5" {
		t.Fatalf("Excel 95: %v, protected %v", err, protected5)
	}
	if got := values(wb5.Sheets[0]); !reflect.DeepEqual(got, []value{{0, 0, model.TextCell, "plain"}}) {
		t.Errorf("cells of Excel 95 %v", got)
	}
	if m := Meta(compound(t, map[string][]byte{"Book": b5}), ""); m.Title != "" {
		t.Errorf("properties of Excel 95 %+v", m)
	}

	// Damaged FILEPASS records: of XOR too short, of RC4 of a bad header.
	for name, fp := range map[string][]byte{"XOR": rec(recFilePass, le16(0, key)), "RC4": rec(recFilePass, le16(1, 1, 1))} {
		if _, _, _, err := read(stream(fp), "abc"); !errors.Is(err, errs.ErrCorrupt) {
			t.Errorf("damaged %s: %v", name, err)
		}
		if m := Meta(compound(t, map[string][]byte{"Workbook": stream(fp)}), "abc"); m.Title != "" {
			t.Errorf("properties of damaged %s %+v", name, m)
		}
	}
	if m := Meta(compound(t, map[string][]byte{"Other": {1}}), ""); m.Title != "" {
		t.Errorf("properties of no workbook %+v", m)
	}
}
