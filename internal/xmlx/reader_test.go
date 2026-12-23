package xmlx

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/errs"
)

const doc = `<?xml version="1.0" encoding="UTF-8"?>
<!-- comment -->
<w:document xmlns:w="urn:w" xmlns:r="urn:r" plain="1">
  <w:body>
    <w:p><w:r><w:t>Hello</w:t></w:r><w:r><w:t xml:space="preserve"> world</w:t></w:r></w:p>
    <?pi data?>
    <w:tbl><w:tr><w:tc><w:p><w:r><w:t>cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
    <w:p r:id="rId1"/>
  </w:body>
</w:document>`

func TestReader(t *testing.T) {
	t.Parallel()

	r := NewReader(strings.NewReader(doc))
	root, err := r.Root()
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != (xml.Name{Space: "urn:w", Local: "document"}) || r.Depth() != 1 {
		t.Fatalf("root %v at depth %d", root.Name, r.Depth())
	}
	if v, ok := Attr(root, "", "plain"); !ok || v != "1" {
		t.Errorf("plain = %q, %v", v, ok)
	}
	if _, ok := Attr(root, "urn:w", "plain"); ok {
		t.Error("plain found in the wrong namespace")
	}
	var seen []string
	err = r.Children(func(body xml.StartElement) error {
		return r.Children(func(se xml.StartElement) error {
			switch se.Name.Local {
			case "p":
				if id, ok := Attr(se, "urn:r", "id"); ok {
					seen = append(seen, "p "+id)
					return nil
				}
				text, err := r.Text()
				seen = append(seen, "p "+text)
				return err
			case "tbl":
				seen = append(seen, "tbl") // left unread: skipped
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, "|"); got != "p Hello world|tbl|p rId1" {
		t.Errorf("seen %s", got)
	}
	if r.Depth() != 0 {
		t.Errorf("depth %d after the root", r.Depth())
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("after the root: %v", err)
	}
}

func TestReaderSkip(t *testing.T) {
	t.Parallel()

	r := NewReader(strings.NewReader(`<a><b><c>x</c></b><d>y</d></a>`))
	for _, step := range []func() error{
		func() error { _, err := r.Root(); return err },
		func() error { _, err := r.Next(); return err }, // <b>
		r.Skip,
		func() error { _, err := r.Next(); return err }, // <d>
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	if text, err := r.Text(); err != nil || text != "y" {
		t.Errorf("Text = %q, %v", text, err)
	}
}

func TestReaderErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, doc string
		want      error
	}{
		{"empty", "", errs.ErrCorrupt},
		{"comment only", "<!-- x -->", errs.ErrCorrupt},
		{"mismatched", "<a><b></a>", errs.ErrCorrupt},
		{"cut short", "<a><b>text", errs.ErrCorrupt},
		{"too deep", strings.Repeat("<a>", maxDepth+1), errs.ErrTooLarge},
	}
	for _, tt := range tests {
		r := NewReader(strings.NewReader(tt.doc))
		_, err := r.Root()
		if err == nil {
			err = r.Skip()
		}
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestMixed(t *testing.T) {
	t.Parallel()

	x := NewReader(strings.NewReader(`<p>a <b>bold <i>x</i></b> c<s/><u>skipped</u>d</p>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	var got []string
	err := x.Mixed(func(se xml.StartElement) error {
		got = append(got, "<"+se.Name.Local+">")
		if se.Name.Local == "b" {
			text, err := x.Text()
			got = append(got, text)
			return err
		}
		return nil
	}, func(s string) { got = append(got, s) })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a ", "<b>", "bold x", " c", "<s>", "<u>", "d"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Mixed read %q, want %q", got, want)
	}
	if _, err := NewReader(strings.NewReader(`<p>a<b>`)).Root(); err != nil {
		t.Fatal(err)
	}
	cut := NewReader(strings.NewReader(`<p>a<b>`))
	if _, err := cut.Root(); err != nil {
		t.Fatal(err)
	}
	if err := cut.Mixed(func(xml.StartElement) error { return nil }, func(string) {}); err == nil {
		t.Error("a document cut short read without error")
	}
}

func TestCharsets(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		doc  string
		want string
	}{
		{"<?xml version=\"1.0\" encoding=\"us-ascii\"?><a>plain</a>", "plain"},
		{"<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a>caf\xe9 \xe0 \xff</a>", "café à ÿ"},
	} {
		x := NewReader(strings.NewReader(c.doc))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		got, err := x.Text()
		if err != nil || got != c.want {
			t.Errorf("%q: %q, %v", c.doc, got, err)
		}
	}
	x := NewReader(strings.NewReader(`<?xml version="1.0" encoding="EBCDIC"?><a/>`))
	if _, err := x.Root(); !errors.Is(err, errs.ErrUnsupported) {
		t.Errorf("EBCDIC: %v", err)
	}
}

func TestCapture(t *testing.T) {
	t.Parallel()

	const doc = `<p:root xmlns:p="urn:p" xmlns:a="urn:a" xmlns:x="urn:x"><p:style p:n="1" x:skip="2"><a:lvl a:sz="1800">T &amp; t<x:ext><a:inner/></x:ext><a:b/></a:lvl></p:style><p:after/></p:root>`
	x := NewReader(strings.NewReader(doc))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	var got []byte
	err := x.Children(func(se xml.StartElement) error {
		if se.Name.Local != "style" {
			return nil
		}
		var err error
		got, err = x.Capture(se, map[string]string{"urn:p": "p", "urn:a": "a"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `<p:style p:n="1"><a:lvl a:sz="1800">T &amp; t<a:b></a:b></a:lvl></p:style>`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// FuzzReader fuzzes documents walked with Children and Text: reading may
// not panic, hang or leave the depth out of step.
func FuzzReader(f *testing.F) {
	f.Add(doc)
	f.Add(`<a><b><c>x</c></b><d>y</d></a>`)
	f.Fuzz(func(t *testing.T, s string) {
		r := NewReader(strings.NewReader(s))
		if _, err := r.Root(); err != nil {
			return
		}
		var walk func(xml.StartElement) error
		walk = func(se xml.StartElement) error {
			if len(se.Attr) > 0 {
				_, err := r.Text()
				return err
			}
			return r.Children(walk)
		}
		if err := r.Children(walk); err != nil {
			return
		}
		if r.Depth() != 0 {
			t.Fatalf("depth %d after the root", r.Depth())
		}
		for {
			if _, err := r.Next(); err != nil {
				if !errors.Is(err, io.EOF) && r.Depth() < 0 {
					t.Fatalf("depth %d", r.Depth())
				}
				return
			}
		}
	})
}
