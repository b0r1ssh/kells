package kells

import (
	"archive/zip"
	"bytes"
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
