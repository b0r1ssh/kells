package kells

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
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
