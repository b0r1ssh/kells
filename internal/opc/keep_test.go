package opc

import (
	"archive/zip"
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// packageOf returns the package of files, name then content, whose XML
// parts are all of type "t/xml", but those in "pages/", of type "t/page".
func packageOf(t *testing.T, files ...string) *zipx.Reader {
	t.Helper()
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="t/xml"/>`
	for i := 0; i < len(files); i += 2 {
		if strings.HasPrefix(files[i], "pages/") && strings.HasSuffix(files[i], ".xml") {
			types += `<Override PartName="/` + files[i] + `" ContentType="t/page"/>`
		}
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, all := 0, append(files, "[Content_Types].xml", types+`</Types>`); i < len(all); i += 2 {
		w, err := zw.Create(all[i])
		if err == nil {
			_, err = w.Write([]byte(all[i+1]))
		}
		if err != nil {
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
	return zr
}

func relsOf(list ...string) string {
	s := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	for i := 0; i < len(list); i += 3 {
		s += `<Relationship Id="` + list[i] + `" Type="` + list[i+1] + `" Target="` + list[i+2] + `"/>`
	}
	return s + `</Relationships>`
}

func TestKeeper(t *testing.T) {
	t.Parallel()

	zr := packageOf(t,
		"book.xml", "<b/>", "_rels/book.xml.rels", relsOf("r1", "page", "pages/1.xml", "r2", "theme", "theme.xml", "r3", "cache", "cache.xml", "r4", "gone", "missing.xml"),
		"pages/1.xml", "<p/>", "pages/_rels/1.xml.rels", relsOf("a", "pivot", "../pivot.xml", "b", "link", "#top", "c", "gone", "../missing.xml", "d", "book", "../book.xml", "e", "no", "../other.xml"),
		"theme.xml", "<t/>", "cache.xml", "<c/>", "other.xml", "<o/>", "untyped.bin", "?",
		"pivot.xml", "<v/>", "_rels/pivot.xml.rels", relsOf("x", "cache", "cache.xml", "y", "page", "pages/1.xml", "z", "bin", "untyped.bin", "w", "deep", "deep.xml", "v", "up", "book.xml", "u", "place", "#Data!A1"),
		"deep.xml", "<d/>", "_rels/deep.xml.rels", relsOf("k", "loop", "pivot.xml"))
	k := NewKeeper(zr, "f", "book.xml", func(contentType string) bool { return contentType == "t/page" })
	rels, err := ReadRels(zr, "book.xml")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := k.Add("book.xml", rels, func(string) bool { return true }), []model.OriginalLink{{ID: "r2", Kind: "theme", Target: "theme.xml"}, {ID: "r3", Kind: "cache", Target: "cache.xml"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the book keeps %+v, want %+v", got, want)
	}
	if rels, err = ReadRels(zr, "pages/1.xml"); err != nil {
		t.Fatal(err)
	}
	if got, want := k.Add("pages/1.xml", rels, func(typ string) bool { return typ != "no" }), []model.OriginalLink{{ID: "a", Kind: "pivot", Target: "pivot.xml"}, {ID: "b", Kind: "link", Target: "#top"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("the page keeps %+v, want %+v", got, want)
	}
	o := k.Original()
	want := []model.OriginalPart{
		{Name: "theme.xml", MediaType: "t/xml", Data: []byte("<t/>")},
		{Name: "cache.xml", MediaType: "t/xml", Data: []byte("<c/>")},
		{Name: "pivot.xml", MediaType: "t/xml", Data: []byte("<v/>"), Links: []model.OriginalLink{{ID: "x", Kind: "cache", Target: "cache.xml"}, {ID: "w", Kind: "deep", Target: "deep.xml"},
			{ID: "v", Kind: "up", Target: "book.xml"}, {ID: "u", Kind: "place", Target: "#Data!A1"}}},
		{Name: "deep.xml", MediaType: "t/xml", Data: []byte("<d/>"), Links: []model.OriginalLink{{ID: "k", Kind: "loop", Target: "pivot.xml"}}},
	}
	if !reflect.DeepEqual(o.Parts, want) {
		t.Errorf("parts\n%+v, want\n%+v", o.Parts, want)
	}
	// The book links to the parts it keeps.
	if wantLinks := []model.OriginalLink{{ID: "r2", Kind: "theme", Target: "theme.xml"}, {ID: "r3", Kind: "cache", Target: "cache.xml"}}; !reflect.DeepEqual(o.Links, wantLinks) {
		t.Errorf("links %+v, want %+v", o.Links, wantLinks)
	}

	// Written with a part of the name of one kept, which takes another.
	parts, mainRels, names := Kept(o, "f", "x/main.xml", []Part{{Name: "cache.xml"}})
	if names["cache.xml"] == "cache.xml" || names["pivot.xml"] != "pivot.xml" || len(mainRels) != 2 || mainRels[0].Target != "../theme.xml" {
		t.Errorf("names %v, relationships %+v", names, mainRels)
	}
	for _, p := range parts {
		if p.Name != RelsName("pivot.xml") {
			continue
		}
		var b bytes.Buffer
		if err := p.Write(&b); err != nil {
			t.Fatal(err)
		}
		for _, w := range []string{`Target="` + names["cache.xml"] + `"`, `Target="x/main.xml"`, `Target="#Data!A1"`} {
			if !strings.Contains(b.String(), w) {
				t.Errorf("the relationships of the pivot lack %s: %s", w, b.String())
			}
		}
	}
}

// A part whose relationships cannot be read is none.
func TestReadPart(t *testing.T) {
	t.Parallel()

	zr := packageOf(t, "pages/1.xml", "<p/>", "pages/_rels/1.xml.rels", relsOf("a", "pivot", "../pivot.xml", "b", "link", "#top"),
		"broken.xml", "<p/>", "_rels/broken.xml.rels", "<Relationships")
	part, ok := ReadPart(zr, "/pages/1.xml")
	if !ok || part.Name != "pages/1.xml" || string(part.Data) != "<p/>" || len(part.Links) != 2 || part.Links[0].Target != "pivot.xml" || part.Links[1].Target != "#top" {
		t.Errorf("the page reads as %+v, %v", part, ok)
	}
	if part, ok := ReadPart(zr, "broken.xml"); ok {
		t.Errorf("a part of broken relationships reads as %+v", part)
	}
}
