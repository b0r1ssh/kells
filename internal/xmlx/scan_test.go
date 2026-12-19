package xmlx

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/b0r1ssh/kells/internal/errs"
)

// event is a token with where it starts and ends in the document.
type event struct {
	token      string
	start, end int64
}

// events returns the tokens next gives until its error, and that error.
func events(next func() (xml.Token, error), offset func() int64, start func() int64) ([]event, string) {
	var out []event
	for {
		tok, err := next()
		if err != nil {
			return out, err.Error()
		}
		e := event{start: start(), end: offset()}
		switch tok := tok.(type) {
		case xml.StartElement:
			e.token = fmt.Sprintf("<%q %q", tok.Name, tok.Attr)
		case xml.EndElement:
			e.token = fmt.Sprintf("</%q", tok.Name)
		case xml.CharData:
			e.token = fmt.Sprintf("%q", string(tok))
		default:
			continue
		}
		out = append(out, e)
	}
}

// expected returns what encoding/xml gives of doc, its errors as the Reader
// words them.
func expected(doc string) ([]event, string) {
	d := xml.NewDecoder(strings.NewReader(doc))
	d.CharsetReader = charsetReader
	var start int64
	depth := 0
	return events(func() (xml.Token, error) {
		start = d.InputOffset()
		tok, err := d.Token()
		var syntax *xml.SyntaxError
		if errors.As(err, &syntax) {
			err = fmt.Errorf("%w: %w", errs.ErrCorrupt, err)
		}
		switch tok.(type) {
		case xml.StartElement:
			if depth++; depth > MaxDepth {
				return nil, fmt.Errorf("%w: elements nested over %d deep", errs.ErrTooLarge, MaxDepth)
			}
		case xml.EndElement:
			depth--
		}
		return tok, err
	}, d.InputOffset, func() int64 { return start })
}

// sameAsStandard checks that the Reader reads doc as encoding/xml does,
// however the document comes, and reports whether it did so by itself.
func sameAsStandard(t testing.TB, doc string) bool {
	t.Helper()
	want, wantErr := expected(doc)
	alone := false
	for name, src := range map[string]io.Reader{
		"whole": strings.NewReader(doc), "by the byte": iotest.OneByteReader(strings.NewReader(doc)),
		"by halves": iotest.HalfReader(strings.NewReader(doc)), "end with the data": iotest.DataErrReader(strings.NewReader(doc)),
	} {
		for _, raw := range []bool{false, true} {
			r := NewReader(src)
			if raw {
				r = NewRawReader(strings.NewReader(doc))
			}
			got, err := events(r.Next, r.s.offset, func() int64 { return r.start })
			if err != wantErr {
				t.Errorf("%.200q %s: error %q, want %q", doc, name, err, wantErr)
			}
			for i := range max(len(got), len(want)) {
				if i >= len(got) || i >= len(want) || got[i] != want[i] {
					t.Errorf("%.200q %s: token %d of %d is %+v, want %+v", doc, name, i, len(got), got[min(i, len(got)):min(i+1, len(got))], want[min(i, len(want)):min(i+1, len(want))])
					return false
				}
			}
			alone = r.s.slow == nil
		}
	}
	return alone
}

// usual are documents of the forms OOXML and ODF write, which the Reader
// reads by itself; unusual ones those it leaves to encoding/xml.
var (
	usual = []string{
		doc,
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\r\n" + `<a xmlns="d" xmlns:x="u"><x:b x:c="1" c='2'/><b xmlns="">t</b><x:b xmlns:x="v"/><x:b/></a>`,
		`<a b = "1"` + "\n\t" + `c='>"' d="'>"  ><e /></a >` + "\n",
		`<a>&lt;&gt;&amp;&apos;&quot;&#65;&#x1F600;&#13;</a>`,
		"<a b=\"x\r\ny\rz&#10;\">x\r\ny\rz\r\r\n</a>",
		`<a>é€😀<![CDATA[<b> & ]] ]]></a><!-- after --><?p i?>`,
		`<a><![CDATA[]]><![CDATA[x]]>]] ></a>`,
		`<a xml:space="preserve" xml:lang="fr"> <xmlns/><y:z y:w="1"/></a>`,
		`<a:b xmlns:a="1" xmlns:a2="2"><a:b xmlns:a="3" a:c="" a2:c=""/><a:b/></a:b>`,
		`<a/><b/>text`, `<:a b:="1" :c="2"></:a>`, ``, `   `, `text`,
		`<a b="]]>">]]</a>`, `<a b="1" b="2"/>`, `<a b=">" c='">' d=">>"><e f="/>"/></a>`,
		`<a xmlns:x="1" xmlns:x="2"><x:b xmlns:x="3" xmlns:x="4"/><x:c/></a>`,
	}
	unusual = []string{
		`<!DOCTYPE a [<!ENTITY e "x">]><a>&e;</a>`, "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a b=\"\xe9\">\xe9t\xe9</a>", `<?xml version="1.1"?><a/>`,
		`<?xml version="1.0" encoding="UTF-16"?><a/>`, `<é à="1"/>`, `<a><b></a></b>`, `<a><x:b></y:b></a>`, `<a>`, `<a`, `<a b`, `<a b="`, `<a b="1`, `</a>`,
		`<a></a></a>`, `<a b=1/>`, `<a b/>`, `<a b="<"/>`, `<a>&nbsp;</a>`, `<a>& </a>`, `<a>&#0;</a>`, `<a>&#xD800;</a>`, `<a>&#99999999999;</a>`, "<a>\x01</a>", "<a>\xff</a>",
		`<a>]]></a>`, `<!-- a -- b --><a/>`, `<!-- a ---><a/>`, `<a:b:c/>`, `<a><![CDATA[x</a>`, `<!-- x`, `<? ?>`, `<?xml`, `<a / >`, `<1/>`, `<>`, `</>`, `<`, `<a><`, `<a></`, `<a>x`,
		"\n\n<a>\n<b>\n</c></a>", "<a>\n\n&bad;</a>", `<a><!x></a>`, `<!DOCTYPE a><a>` + "\n" + `<b></a>`, `<a b="1"c="2"/>`, `<a></a b>`, `<a b="&#x41"/>`,
		strings.Repeat("<a>", MaxDepth+1),
	}
)

func TestSameAsStandard(t *testing.T) {
	t.Parallel()

	for _, d := range usual {
		if !sameAsStandard(t, d) {
			t.Errorf("%q was left to encoding/xml", d)
		}
	}
	for _, d := range unusual {
		sameAsStandard(t, d)
		// Past the window, and lines before.
		sameAsStandard(t, "<!-- \n -->\n<r>"+strings.Repeat("<p>\r\nx</p>\n", smallWindow/12)+d)
	}
	// Documents longer than the windows, tokens longer than them, at every
	// place around their ends.
	row := `<row r="1" spans="1:3"><c r="A1" s="12" t="s"><v>&amp;12</v></c></row>` + "\n"
	for _, n := range []int{smallWindow, largeWindow} {
		for d := -20; d < 20; d += n / smallWindow {
			doc := `<s v="` + strings.Repeat("x", n+d) + `">` + strings.Repeat("y", 2*n+d) + strings.Repeat(row, 10) + "<!--" + strings.Repeat("z", n/2) + "--></s>"
			if !sameAsStandard(t, doc) {
				t.Errorf("window %d, %d: left to encoding/xml", n, d)
			}
		}
	}
	if !sameAsStandard(t, "<s>"+strings.Repeat(row, 1500)+"</s>") {
		t.Error("a long sheet was left to encoding/xml")
	}
}

// TestReaderFails checks that an error of what the document is read from
// comes after the tokens before it.
func TestReaderFails(t *testing.T) {
	t.Parallel()

	broken := errors.New("broken")
	for _, doc := range []string{`<a>`, `<a>text`, `<a><b c="1`, `<a>&am`, `<a><!-- x`, ``, `<a><b/>`} {
		d := xml.NewDecoder(io.MultiReader(strings.NewReader(doc), iotest.ErrReader(broken)))
		r := NewReader(io.MultiReader(strings.NewReader(doc), iotest.ErrReader(broken)))
		for {
			want, wantErr := d.Token()
			got, err := r.Next()
			if !errors.Is(err, broken) && errors.Is(wantErr, broken) || fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
				t.Errorf("%q: %q, %v, want %q, %v", doc, got, err, want, wantErr)
			}
			if err != nil || wantErr != nil {
				break
			}
		}
	}
	// And one that never gives anything.
	if _, err := NewReader(empty{}).Root(); !errors.Is(err, io.ErrNoProgress) {
		t.Errorf("a reader without progress: %v", err)
	}
}

// TestHostile reads documents made to be slow to read, which would take
// minutes if what is read of them were gone through again and again.
func TestHostile(t *testing.T) {
	t.Parallel()

	var spaces, attrs strings.Builder
	for i := range 50000 {
		fmt.Fprintf(&spaces, ` xmlns:p%d="u%d"`, i, i)
		fmt.Fprintf(&attrs, ` a%d=">"`, i)
	}
	for name, doc := range map[string]string{
		"namespaces":             "<r" + spaces.String() + ">" + strings.Repeat("<p0:a/><p1:a/>", 50000) + "</r>",
		"attributes with > ":     "<r" + attrs.String() + "/>",
		"a value of >":           `<r a="` + strings.Repeat(">", 1<<20) + `"/>`,
		"a value of references":  `<r a="` + strings.Repeat("&gt;", 1<<18) + `"/>`,
		"comments of > and dash": "<r>" + strings.Repeat("<!--- > -->", 50000) + "</r>",
	} {
		want, wantErr := expected(doc)
		r := NewReader(strings.NewReader(doc))
		got, err := events(r.Next, r.s.offset, func() int64 { return r.start })
		if err != wantErr || !slices.Equal(got, want) {
			t.Errorf("%s: %d tokens, %s, want %d, %s", name, len(got), err, len(want), wantErr)
		}
	}
}

type empty struct{}

func (empty) Read([]byte) (int, error) { return 0, nil }

func TestElements(t *testing.T) {
	t.Parallel()

	const doc = `<r xmlns="d" xmlns:x="u"><c r="A&amp;1" x:r="2" s=""><v>1</v><f>a<b>c</b></f></c><x:c r="B"/>text<c/></r>`
	r := NewReader(strings.NewReader(doc))
	if _, err := r.Root(); err != nil {
		t.Fatal(err)
	}
	var got []string
	err := r.Elements(func(e *Element) error {
		got = append(got, fmt.Sprintf("%s:%s %q %v %v", e.Name.Space, e.Name.Local, e.Attr("r"), e.Attr("s") != nil, e.Attr("t") != nil))
		if len(got) > 1 {
			return nil
		}
		return r.Elements(func(e *Element) error {
			name := e.Name.Local
			b, err := r.TextBytes()
			got = append(got, name+"="+string(b))
			return err
		})
	})
	if want := `[d:c "A&1" true false v=1 f=ac u:c "B" false false d:c "" false false]`; err != nil || fmt.Sprint(got) != want {
		t.Errorf("%v, %v, want %s", got, err, want)
	}
}

// FuzzSame checks that the Reader reads any document as encoding/xml does.
func FuzzSame(f *testing.F) {
	for _, d := range append(append([]string(nil), usual...), unusual...) {
		if len(d) < 1000 {
			f.Add(d)
		}
	}
	f.Fuzz(func(t *testing.T, doc string) { sameAsStandard(t, doc) })
}
