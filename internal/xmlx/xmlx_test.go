package xmlx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/errs"
)

func write(t *testing.T, fn func(x *Writer)) string {
	t.Helper()
	var b bytes.Buffer
	x := NewWriter(&b)
	fn(x)
	if err := x.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestWriter(t *testing.T) {
	t.Parallel()

	got := write(t, func(x *Writer) {
		x.Declaration()
		x.Start("w:document")
		x.Attr("xmlns:w", "urn:w")
		x.Start("w:p")
		x.Start("w:r")
		x.Leaf("w:t", "a < b & c > d \"e\"")
		x.End()
		x.Start("w:br")
		x.End()
		x.End()
		x.Start("w:sz")
		x.AttrInt("w:val", -24)
		x.End()
		x.Leaf("w:t", "")
		x.Start("w:n")
		x.Int(-1 << 63)
		x.Float(0.1)
		x.Float(1e21)
		x.End()
		x.End()
	})
	want := Declaration + `<w:document xmlns:w="urn:w"><w:p><w:r><w:t>a &lt; b &amp; c &gt; d "e"</w:t></w:r><w:br/></w:p><w:sz w:val="-24"/><w:t/><w:n>-92233720368547758080.11e+21</w:n></w:document>`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEscape(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, text, attr string }{
		{"plain", "plain", "plain"},
		{"tab\tline\nret\r", "tab\tline\nret&#xD;", "tab&#x9;line&#xA;ret&#xD;"},
		{`"q"`, `"q"`, "&quot;q&quot;"},
		{"bell\a nul\x00 esc\x1b", "bell nul esc", "bell nul esc"},
		{"é ü 中 😀 �", "é ü 中 😀 �", "é ü 中 😀 �"},
		{"bad \xff\xfe utf8", "bad �� utf8", "bad �� utf8"},
		{"non ￾￿ chars", "non  chars", "non  chars"},
	}
	for _, tt := range tests {
		text := write(t, func(x *Writer) { x.Leaf("t", tt.in) })
		if want := "<t>" + tt.text + "</t>"; text != want && (tt.text != "" || text != "<t/>") {
			t.Errorf("text %q = %q, want %q", tt.in, text, want)
		}
		attr := write(t, func(x *Writer) { x.Start("t"); x.Attr("v", tt.in); x.End() })
		if want := `<t v="` + tt.attr + `"/>`; attr != want {
			t.Errorf("attr %q = %q, want %q", tt.in, attr, want)
		}
	}
}

// TestEscapeRoundTrip checks that encoding/xml reads back what was written,
// the characters XML cannot hold aside.
func TestEscapeRoundTrip(t *testing.T) {
	t.Parallel()

	in := "a\tb\nc\rd & <e> \"f\" 'g' é 😀"
	doc := write(t, func(x *Writer) {
		x.Start("t")
		x.Attr("v", in)
		x.Text(in)
		x.End()
	})
	var v struct {
		V    string `xml:"v,attr"`
		Text string `xml:",chardata"`
	}
	if err := xml.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	if v.V != in || v.Text != in {
		t.Errorf("read back attr %q, text %q, want %q", v.V, v.Text, in)
	}
}

func TestWriterMisuse(t *testing.T) {
	t.Parallel()

	tests := map[string]func(x *Writer){
		"attr after text": func(x *Writer) { x.Start("a"); x.Text("t"); x.Attr("b", "c"); x.End() },
		"attr after child": func(x *Writer) {
			x.Start("a")
			x.Leaf("b", "")
			x.Attr("c", "d")
			x.End()
		},
		"int after the end": func(x *Writer) { x.End(); x.Int(1); x.Float(1) },
		"raw attributes":    func(x *Writer) { x.Start("a"); x.Text("t"); x.RawAttrs(` b="c"`); x.End() },
		"end without start": func(x *Writer) { x.End() },
		"not ended":         func(x *Writer) { x.Start("a"); x.Start("b"); x.End() },
	}
	for name, fn := range tests {
		x := NewWriter(io.Discard)
		fn(x)
		if err := x.Flush(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriterError(t *testing.T) {
	t.Parallel()

	x := NewWriter(failWriter{})
	x.Start("a")
	x.Text(strings.Repeat("x", 100<<10)) // more than the buffer
	x.End()
	if err := x.Flush(); err == nil || err.Error() != "disk full" {
		t.Errorf("Flush = %v", err)
	}
}

// shortWriter writes half of what it is given, and says so without an error.
type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

// pieces keeps the sizes of what is written to it.
type pieces struct {
	strings.Builder
	sizes []int
}

func (p *pieces) Write(b []byte) (int, error) {
	p.sizes = append(p.sizes, len(b))
	return p.Builder.Write(b)
}

// TestWriterFlushes checks that a long document is written as it goes.
func TestWriterFlushes(t *testing.T) {
	t.Parallel()

	var out pieces
	var want strings.Builder
	x := NewWriter(&out)
	x.Start("r")
	want.WriteString("<r>")
	for i := range 20000 {
		x.Start("c")
		x.AttrInt("n", int64(i))
		x.Int(int64(i))
		x.End()
		fmt.Fprintf(&want, `<c n="%d">%d</c>`, i, i)
	}
	x.End()
	want.WriteString("</r>")
	if err := x.Flush(); err != nil {
		t.Fatal(err)
	}
	if out.String() != want.String() {
		t.Error("the document written is not the one asked for")
	}
	if most := slices.Max(out.sizes); most > bufferSize {
		t.Errorf("%d bytes written at once", most)
	}

	x = NewWriter(shortWriter{})
	x.Leaf("a", "b")
	if err := x.Flush(); !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("half written: %v", err)
	}
}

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
	if _, err := r.Next(); err != io.EOF {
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
		{"too deep", strings.Repeat("<a>", MaxDepth+1), errs.ErrTooLarge},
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
