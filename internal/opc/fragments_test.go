package opc

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

func TestFragments(t *testing.T) {
	t.Parallel()

	const doc = `<w:root xmlns:w="urn:w" xmlns:r="` + NSRelationship + `" xmlns:x="urn:x" a="1">` +
		`<w:one w:v="1"/><x:ext/><w:one w:v="2"/><w:link r:id="rId1"/><w:gone r:id="rId9"/><w:setup w:k="v" r:id="rId9"/></w:root>`
	x := xmlx.NewRawReader(strings.NewReader(doc))
	root, err := x.Root()
	if err != nil {
		t.Fatal(err)
	}
	f := NewFragments(root, map[string]string{"w": "urn:w"})
	f.Attrs(root, "root@", nil)
	if err := x.Children(func(se xml.StartElement) error { return f.Raw(x, se.Name.Local) }); err != nil {
		t.Fatal(err)
	}
	f.Settle([]model.OriginalLink{{ID: "rId1"}}, map[string]bool{"setup": true})
	want := map[string]string{
		NamespacesKey: ` xmlns:r="` + NSRelationship + `" xmlns:x="urn:x"`,
		"root@":       ` a="1"`,
		"one":         `<w:one w:v="1"/><w:one w:v="2"/>`,
		"ext":         `<x:ext/>`,
		"link":        `<w:link r:id="rId1"/>`,
		"setup":       `<w:setup w:k="v"/>`,
	}
	if len(f.M) != len(want) {
		t.Errorf("kept %q", f.M)
	}
	for key, v := range want {
		if string(f.M[key]) != v {
			t.Errorf("%s: %q, want %q", key, f.M[key], v)
		}
	}

	// A root that gives a prefix of the writer another namespace keeps
	// nothing.
	x = xmlx.NewRawReader(strings.NewReader(`<w:root xmlns:w="urn:other"><w:one/></w:root>`))
	if root, err = x.Root(); err != nil {
		t.Fatal(err)
	}
	f = NewFragments(root, map[string]string{"w": "urn:w"})
	f.Attrs(root, "root@", nil)
	if err := x.Children(func(se xml.StartElement) error { return f.Raw(x, se.Name.Local) }); err != nil {
		t.Fatal(err)
	}
	if f.OK || len(f.M) != 0 {
		t.Errorf("kept %q of a root the writer cannot declare", f.M)
	}
}
