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

func TestDeclarations(t *testing.T) {
	t.Parallel()

	own := map[string]string{"": "d", "r": "rel"}
	for _, tt := range []struct {
		name, root, want string
		ok               bool
	}{
		{"the others", `<r xmlns="d" xmlns:r="rel" xmlns:m="` + NSCompatibility + `" xmlns:x14="&lt;u&gt;" m:Ignorable="x14 xr" other="1"/>`,
			` xmlns:m="` + NSCompatibility + `" xmlns:x14="&lt;u&gt;" m:Ignorable="x14 xr"`, true},
		{"none", `<r/>`, "", true},
		{"declared twice", `<r xmlns:x="u" xmlns:x="v"/>`, ` xmlns:x="u"`, true},
		{"mc:Ignorable without mc", `<r xmlns:x="u"/>`, ` xmlns:x="u"`, true},
		{"a prefix of the writer for another namespace", `<r xmlns:r="other"/>`, "", false},
		{"another default namespace", `<r xmlns="other"/>`, "", false},
	} {
		root, err := NewReader(strings.NewReader(tt.root)).Root()
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := Declarations(root, own); got != tt.want || ok != tt.ok {
			t.Errorf("%s: %q, %v, want %q, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
	// A writer that declares no default namespace takes no root that does.
	root, err := NewReader(strings.NewReader(`<r xmlns="d"/>`)).Root()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := Declarations(root, map[string]string{"r": "rel"}); ok {
		t.Error("a default namespace the writer does not declare taken")
	}
}
