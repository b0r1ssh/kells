package xmlx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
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
		x.End()
	})
	want := Declaration + `<w:document xmlns:w="urn:w"><w:p><w:r><w:t>a &lt; b &amp; c &gt; d "e"</w:t></w:r><w:br/></w:p><w:sz w:val="-24"/><w:t/></w:document>`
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

func TestRawAttrs(t *testing.T) {
	t.Parallel()

	got := write(t, func(x *Writer) {
		x.Start("n")
		x.RawAttrs(` a="&lt;"`)
		x.RawAttrs("")
		x.End()
	})
	if want := `<n a="&lt;"/>`; got != want {
		t.Errorf("wrote %s, want %s", got, want)
	}
	x := NewWriter(io.Discard)
	x.Start("n")
	x.Text("t")
	x.RawAttrs(` a="1"`)
	x.End()
	if x.Flush() == nil {
		t.Error("attributes written after the text")
	}
}
