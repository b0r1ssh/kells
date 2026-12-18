package kells

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

// check fails the test at once when err is not nil: for the setters a test
// builds its files with, which may not fail.
func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// buildZip returns an archive of the entries of files, name then content.
func buildZip(t testing.TB, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.Create(files[i])
		check(t, err)
		_, err = w.Write([]byte(files[i+1]))
		check(t, err)
	}
	check(t, zw.Close())
	return b.Bytes()
}

// testPNG returns a PNG picture of width by height pixels.
func testPNG(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	check(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height))))
	return b.Bytes()
}

// rebuild returns the archive of parts, the entries of names in their
// order, then those of extra, name then content.
func rebuild(t *testing.T, parts map[string][]byte, names []string, extra ...string) []byte {
	t.Helper()

	var files []string
	for _, n := range names {
		files = append(files, n, string(parts[n]))
	}
	return buildZip(t, append(files, extra...)...)
}

// edit replaces old by new in the part called name, which must hold it.
func edit(t *testing.T, parts map[string][]byte, name, old, new string) {
	t.Helper()

	if !bytes.Contains(parts[name], []byte(old)) {
		t.Fatalf("no %q in %s", old, name)
	}
	parts[name] = bytes.Replace(parts[name], []byte(old), []byte(new), 1)
}

// openBook returns the workbook src.
func openBook(t *testing.T, src []byte) *Workbook {
	t.Helper()
	wb, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	return wb
}

// written returns the parts of f once written, whose relationships it
// checks.
func written(t *testing.T, f File) map[string][]byte {
	t.Helper()
	var b bytes.Buffer
	check(t, f.Write(&b))
	parts, _ := readZip(t, b.Bytes())
	if parts["xl/workbook.xml"] != nil {
		checkPackage(t, b.Bytes())
	}
	return parts
}

// wantIn checks that the part called name holds each of wants, in order.
func wantIn(t *testing.T, parts map[string][]byte, name string, wants ...string) {
	t.Helper()
	rest := string(parts[name])
	for _, w := range wants {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Errorf("%s lacks, or has out of order,\n%s\nin\n%s", name, w, parts[name])
			return
		}
		rest = rest[i+len(w):]
	}
}

// wantNone checks that the part called name holds none of not.
func wantNone(t *testing.T, parts map[string][]byte, name string, not ...string) {
	t.Helper()
	for _, n := range not {
		if strings.Contains(string(parts[name]), n) {
			t.Errorf("%s holds %s:\n%s", name, n, parts[name])
		}
	}
}

// sheetNames returns the names of the sheets of wb, the active one after
// "*".
func sheetNames(wb *Workbook) []string {
	names := make([]string, len(wb.model.Sheets))
	for i, s := range wb.model.Sheets {
		names[i] = s.Name
		if i == wb.model.Active {
			names[i] = "*" + s.Name
		}
	}
	return names
}
