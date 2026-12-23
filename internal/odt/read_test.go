package odt

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// TestDeepLists checks that lists nested deeper than the levels of the
// model stay at its last level, which the writer then writes.
func TestDeepLists(t *testing.T) {
	t.Parallel()

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{"mimetype", "application/vnd.oasis.opendocument.text"},
		{"content.xml", `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text>` +
			strings.Repeat(`<text:list><text:list-item>`, 12) + `<text:p>deep</text:p>` + strings.Repeat(`</text:list-item></text:list>`, 12) +
			`</office:text></office:body></office:document-content>`},
	} {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := d.Body[0].(*model.Paragraph); !ok || p.List == nil || p.ListLevel != model.ListLevels-1 {
		t.Fatalf("the paragraph is %+v, not at the last level of a list", d.Body[0])
	}
	var out bytes.Buffer
	if err := (Codec{}).Write(&out, d, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	read, err := zipx.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	again, err := Codec{}.Read(&codec.Source{Zip: read})
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := again.Body[0].(*model.Paragraph); !ok || p.Text() != "deep" || p.ListLevel != model.ListLevels-1 {
		t.Errorf("read again: %+v", again.Body[0])
	}
}
