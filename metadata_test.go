package kells

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

var fullCustom = []CustomProperty{
	{"Client", "ACME & Co"},
	{"Budget", int64(12000)},
	{"Large", int64(1 << 40)},
	{"Rate", 0.25},
	{"Signed", true},
	{"Due", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)},
}

// wantStatistics are the counts each format states for an empty file.
var wantStatistics = map[Format]Statistics{
	Ods: {Sheets: 1},
}

func TestMetadataRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, f := range files(t) {
		if err := f.SetProperties(fullProperties); err != nil {
			t.Fatal(err)
		}
		for _, c := range fullCustom {
			if err := f.SetCustomProperty(c.Name, c.Value); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(dir, "file"+f.Format().Extension())
		if err := f.Save(path); err != nil {
			t.Fatal(err)
		}
		md, err := Metadata(path)
		if err != nil {
			t.Fatalf("%v: %v", f.Format(), err)
		}
		if md.Format != f.Format() {
			t.Errorf("%v: read as %v", f.Format(), md.Format)
		}
		if !reflect.DeepEqual(md.Properties, fullProperties) {
			t.Errorf("%v: properties\n got %+v\nwant %+v", f.Format(), md.Properties, fullProperties)
		}
		// Large does not fit the 32 bits of an OOXML integer: it is
		// written as a float.
		wantCustom := fullCustom
		if !isODF(f.Format()) {
			wantCustom = append([]CustomProperty(nil), fullCustom...)
			wantCustom[2].Value = float64(1 << 40)
		}
		if !reflect.DeepEqual(md.CustomProperties, wantCustom) {
			t.Errorf("%v: custom properties\n got %v\nwant %v", f.Format(), md.CustomProperties, wantCustom)
		}
		if md.Statistics != wantStatistics[f.Format()] {
			t.Errorf("%v: statistics %+v", f.Format(), md.Statistics)
		}
	}
}

// TestMetadataEmpty checks a file whose properties are all empty.
func TestMetadataEmpty(t *testing.T) {
	dir := t.TempDir()
	for _, f := range files(t) {
		if err := f.SetProperties(Properties{}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "empty"+f.Format().Extension())
		if err := f.Save(path); err != nil {
			t.Fatal(err)
		}
		md, err := Metadata(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(md.Properties, Properties{}) || md.CustomProperties == nil || len(md.CustomProperties) != 0 {
			t.Errorf("%v: %+v", f.Format(), md)
		}
	}
}

// TestMetadataByContent checks that the format comes from the content of
// the file, not from its name.
func TestMetadataByContent(t *testing.T) {
	dir := t.TempDir()
	for _, f := range files(t) {
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "misnamed.txt")
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		md, err := Metadata(path)
		if err != nil || md.Format != f.Format() {
			t.Errorf("%v read as %v, %v", f.Format(), md.Format, err)
		}
	}
}

func TestMetadataErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var other bytes.Buffer
	zw := zip.NewWriter(&other)
	w, _ := zw.Create("readme.txt")
	w.Write([]byte("hello"))
	zw.Close()
	var odg bytes.Buffer
	zw = zip.NewWriter(&odg)
	w, _ = zw.Create("mimetype")
	w.Write([]byte("application/vnd.oasis.opendocument.graphics"))
	zw.Close()

	tests := []struct {
		name string
		path string
		want error
	}{
		{"missing", filepath.Join(dir, "missing.docx"), fs.ErrNotExist},
		{"text", write("a.docx", []byte("plain text")), ErrUnsupported},
		{"empty", write("b.docx", nil), ErrUnsupported},
		{"compound file", write("c.doc", append(compoundSignature, make([]byte, 504)...)), ErrUnsupported},
		{"other zip", write("d.zip", other.Bytes()), ErrUnsupported},
		{"drawing", write("e.odg", odg.Bytes()), ErrUnsupported},
		{"cut zip", write("f.docx", append(append([]byte{}, zipSignature...), "garbage"...)), ErrCorrupt},
	}
	for _, tt := range tests {
		_, err := Metadata(tt.path)
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

// TestMetadataBadValues checks the values a file may hold that kells does
// not write: they are left out, without failing.
func TestMetadataBadValues(t *testing.T) {
	doc, _ := NewDocument(Docx)
	var b bytes.Buffer
	if err := doc.Write(&b); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		w, _ := zw.Create(f.Name)
		if f.Name == "docProps/core.xml" {
			w.Write([]byte(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/">` +
				`<dc:title> Spaced </dc:title><cp:revision>many</cp:revision><dcterms:created>yesterday</dcterms:created>` +
				`<cp:keywords>a; b, ,c</cp:keywords><unknown>x</unknown></cp:coreProperties>`))
			continue
		}
		rc, _ := f.Open()
		var part bytes.Buffer
		part.ReadFrom(rc)
		rc.Close()
		w.Write(part.Bytes())
	}
	zw.Close()
	md, err := readMetadata(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	p := md.Properties
	if p.Title != "Spaced" || p.Revision != 0 || !p.Created.IsZero() || !reflect.DeepEqual(p.Keywords, []string{"a", "b", "c"}) {
		t.Errorf("read %+v", p)
	}
}
