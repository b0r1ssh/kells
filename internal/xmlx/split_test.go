package xmlx

import (
	"testing"
)

// The pieces of an element are as its document writes them, and make it again.
func TestSplit(t *testing.T) {
	t.Parallel()

	const doc = `<?xml version="1.0"?>` + "\n" + `<!-- a note --><p:a x="1">` + "\n " + `<p:b><c/>text</p:b> <d y='2'/></p:a>`
	before, tag, children, ok := Split([]byte(doc))
	if !ok || string(before) != doc[:len(`<?xml version="1.0"?>`)+1+len(`<!-- a note -->`)] || string(tag) != `<p:a x="1">` || len(children) != 2 {
		t.Fatalf("split into %q, %q and %q, %t", before, tag, children, ok)
	}
	for i, want := range []string{`<p:b><c/>text</p:b>`, `<d y='2'/>`} {
		if c := children[i]; string(c.Data) != want || c.Name != want[len(want)-2:len(want)-1] && c.Name != "d" {
			t.Errorf("child %d is %q, called %s", i, c.Data, c.Name)
		}
	}
	if got := string(Join(tag, children)); got != `<p:a x="1"><p:b><c/>text</p:b><d y='2'/></p:a>` {
		t.Errorf("joined as %s", got)
	}
	if got := string(Join(tag, nil)); got != `<p:a x="1"/>` {
		t.Errorf("joined without children as %s", got)
	}
	if got := string(Join(children[1].Data, children[:1])); got != `<d y='2'><p:b><c/>text</p:b></d>` {
		t.Errorf("an empty element joined with a child as %s", got)
	}
	for _, bad := range []string{"", "<a>", "<a><b></a>", "text", `<?xml version="1.0" encoding="ISO-8859-1"?><a/>`} {
		if _, _, _, ok := Split([]byte(bad)); ok {
			t.Errorf("%q is split", bad)
		}
	}
}

func TestSetAttr(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ tag, name, value, want string }{
		{`<a b="1" r:b="2">`, "b", "3", `<a b="3" r:b="2">`},
		{`<a r:b="2" b='1'/>`, "b", `"<`, `<a r:b="2" b="&quot;&lt;"/>`},
		{`<a>`, "b", "1", `<a b="1">`},
		{`<a/>`, "b", "1", `<a b="1"/>`},
		{`<a c="b" b = "1" d="2">`, "b", "", `<a c="b" d="2">`},
		{`<a>`, "b", "", `<a>`},
	} {
		if got := string(SetAttr([]byte(tt.tag), tt.name, tt.value)); got != tt.want {
			t.Errorf("%s with %s=%q is %s, want %s", tt.tag, tt.name, tt.value, got, tt.want)
		}
	}
}

// A document gets the namespaces it does not declare, unless it gives their prefixes
// to others.
func TestDeclare(t *testing.T) {
	t.Parallel()

	namespaces := map[string]string{"p": "urn:p", "a": "urn:a"}
	for _, tt := range []struct{ data, want string }{
		{`<?xml version="1.0"?><p:x xmlns:p="urn:p" n="1"><p:y/></p:x>`, `<?xml version="1.0"?><p:x xmlns:p="urn:p" n="1" xmlns:a="urn:a"><p:y/></p:x>`},
		{`<x xmlns:p='urn:p' xmlns:a="urn:a"/>`, `<x xmlns:p='urn:p' xmlns:a="urn:a"/>`},
		{`<x/>`, `<x xmlns:a="urn:a" xmlns:p="urn:p"/>`},
	} {
		if got, ok := Declare([]byte(tt.data), namespaces); !ok || string(got) != tt.want {
			t.Errorf("declared as %s, %v; want %s", got, ok, tt.want)
		}
	}
	for _, data := range []string{`<x xmlns:p="urn:other"/>`, `<x`, ``} {
		if got, ok := Declare([]byte(data), namespaces); ok {
			t.Errorf("%s declared as %s", data, got)
		}
	}
}
