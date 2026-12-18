package xmlx

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestRaw(t *testing.T) {
	t.Parallel()

	filler := strings.Repeat("<skip>é</skip>\r\n", 3000) // past the buffers of the decoder
	parts := []string{`<a:one x='1'  a:y="&quot;&#233;"><!-- c --><b/>t&amp;é</a:one>`, `<two/>`, `<two ></two >`, "<three>\r\n<![CDATA[<x>]]></three>"}
	doc := `<?xml version="1.0" encoding="UTF-8"?><!-- before --><r xmlns="d" xmlns:a="u">` + filler + strings.Join(parts, filler) + filler + `</r>`
	for name, src := range map[string]io.Reader{"whole": strings.NewReader(doc), "byte by byte": iotest.OneByteReader(strings.NewReader(doc))} {
		x := NewRawReader(src)
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		var got []string
		skipped := 0
		err := x.Children(func(se xml.StartElement) error {
			if se.Name.Local == "skip" {
				skipped++
				return nil
			}
			b, ok, err := x.Raw()
			if !ok {
				t.Errorf("%s: %s not given back", name, se.Name.Local)
			}
			got = append(got, string(b))
			return err
		})
		if err != nil || skipped != 5*3000 || strings.Join(got, "|") != strings.Join(parts, "|") {
			t.Errorf("%s: %v, %d skipped, got\n%q, want\n%q", name, err, skipped, got, parts)
		}
	}
}

func TestRawNone(t *testing.T) {
	t.Parallel()

	for name, x := range map[string]*Reader{
		"a plain reader": NewReader(strings.NewReader(`<r><a>b</a><c/></r>`)),
		"latin1":         NewRawReader(strings.NewReader("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><r><a>\xe9</a><c/></r>")),
	} {
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		n := 0
		err := x.Children(func(xml.StartElement) error {
			n++
			b, ok, err := x.Raw()
			if ok || b != nil {
				t.Errorf("%s gave %q back", name, b)
			}
			return err
		})
		if err != nil || n != 2 {
			t.Errorf("%s: %v after %d elements", name, err, n)
		}
	}
	x := NewRawReader(strings.NewReader(`<r><a><b></a></r>`))
	_, _ = x.Root()
	if err := x.Children(func(xml.StartElement) error { _, _, err := x.Raw(); return err }); err == nil {
		t.Error("an element cut short was given back")
	}
}

func TestNamespaces(t *testing.T) {
	t.Parallel()

	x := NewReader(strings.NewReader(`<r xmlns="d" xmlns:r="rel" xmlns:m="` + NSCompatibility + `" xmlns:x14="&lt;u&gt;" m:Ignorable="x14 xr" other="1"/>`))
	root, err := x.Root()
	if err != nil {
		t.Fatal(err)
	}
	ns := NamespacesOf(root)
	if ns.URL("") != "d" || ns.URL("r") != "rel" || ns.URL("none") != "" {
		t.Errorf("namespaces %+v", ns)
	}
	var b strings.Builder
	w := NewWriter(&b)
	w.Start("n")
	ns.Write(w, "r")
	w.RawAttrs(` a="&lt;"`)
	w.End()
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if want := `<n xmlns:m="` + NSCompatibility + `" xmlns:x14="&lt;u&gt;" m:Ignorable="x14 xr" a="&lt;"/>`; b.String() != want {
		t.Errorf("wrote %s, want %s", b.String(), want)
	}
	w = NewWriter(io.Discard)
	w.Start("n")
	w.Text("t")
	w.RawAttrs(` a="1"`)
	w.End()
	if w.Flush() == nil {
		t.Error("attributes written after the text")
	}
}
