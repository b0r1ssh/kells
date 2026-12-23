package xmlx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"testing"

	"github.com/b0r1ssh/kells/internal/errs"
)

func TestUTF8(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, in, want string
	}{
		// Documents in UTF-8 already, or that say nothing of their
		// encoding: returned as they are.
		{"no declaration", "<a>é</a>", "<a>é</a>"},
		{"no encoding", `<?xml version="1.0"?><a>é</a>`, `<?xml version="1.0"?><a>é</a>`},
		{"UTF-8", `<?xml version="1.0" encoding="UTF-8"?><a>é</a>`, `<?xml version="1.0" encoding="UTF-8"?><a>é</a>`},
		{"utf8 in single quotes", `<?xml version='1.0' encoding='utf8'?><a/>`, `<?xml version='1.0' encoding='utf8'?><a/>`},
		// Declarations kells does not take apart: returned as they are.
		{"not a declaration", `<a encoding="latin1"?>x</a>`, `<a encoding="latin1"?>x</a>`},
		{"no end of the declaration", `<?xml version="1.0" encoding="latin1"`, `<?xml version="1.0" encoding="latin1"`},
		{"label without quotes", `<?xml version="1.0" encoding=latin1?><a/>`, `<?xml version="1.0" encoding=latin1?><a/>`},
		{"label not closed", `<?xml version="1.0" encoding="latin1?><a/>`, `<?xml version="1.0" encoding="latin1?><a/>`},
		{"nothing after encoding", `<?xml version="1.0" encoding?><a/>`, `<?xml version="1.0" encoding?><a/>`},
		// US-ASCII is UTF-8 already: only the declaration changes.
		{"US-ASCII", `<?xml version="1.0" encoding="US-ASCII"?><a>x</a>`, `<?xml version="1.0" encoding="UTF-8"?><a>x</a>`},
		{"ascii", `<?xml version="1.0" encoding="ascii"?><a>x</a>`, `<?xml version="1.0" encoding="UTF-8"?><a>x</a>`},
		// ISO-8859-1: each byte its character, the rest of the
		// declaration as it was.
		{"ISO-8859-1", "<?xml version=\"1.0\" encoding=\"ISO-8859-1\" standalone=\"yes\"?><a>caf\xe9 \xa9</a>",
			`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a>café ©</a>`},
		{"latin1, spaces around =", "<?xml version=\"1.0\" encoding = 'latin1'?><a>\xff</a>",
			`<?xml version="1.0" encoding = 'UTF-8'?><a>ÿ</a>`},
		{"Latin-1 in another case", "<?xml version=\"1.0\" encoding=\"LATIN-1\"?><a>\xe0</a>", `<?xml version="1.0" encoding="UTF-8"?><a>à</a>`},
		{"iso8859-1", "<?xml version=\"1.0\" encoding=\"iso8859-1\"?><a>\xe9</a>", `<?xml version="1.0" encoding="UTF-8"?><a>é</a>`},
		// The label in spaces, which the Reader takes too.
		{"label in spaces", "<?xml version=\"1.0\" encoding=\" latin1 \"?><a>\xe9</a>", `<?xml version="1.0" encoding="UTF-8"?><a>é</a>`},
		{"a tab after <?xml", "<?xml\tversion=\"1.0\" encoding=\"latin1\"?><a>\xe9</a>", "<?xml\tversion=\"1.0\" encoding=\"UTF-8\"?><a>é</a>"},
		// A processing instruction that is no declaration: the document,
		// of none, is in UTF-8.
		{"a stylesheet", `<?xml-stylesheet href="s.xsl" encoding="latin1"?><a>café</a>`, `<?xml-stylesheet href="s.xsl" encoding="latin1"?><a>café</a>`},
	} {
		in := []byte(tt.in)
		got, err := UTF8(in)
		if err != nil || string(got) != tt.want {
			t.Errorf("%s: %q, %v, want %q", tt.name, got, err, tt.want)
		}
		if string(in) != tt.in {
			t.Errorf("%s: the document given changed to %q", tt.name, in)
		}
		// A document written again is so in one allocation of its size.
		if tt.in != tt.want && cap(got) != len(got) {
			t.Errorf("%s: %d bytes in a slice of %d", tt.name, len(got), cap(got))
		}
	}
}

// TestUTF8Unsupported checks the encodings a Reader does not read either.
func TestUTF8Unsupported(t *testing.T) {
	t.Parallel()

	for _, label := range []string{"UTF-16", "windows-1252", "Shift_JIS", ""} {
		got, err := UTF8([]byte(`<?xml version="1.0" encoding="` + label + `"?><a/>`))
		if got != nil || !errors.Is(err, errs.ErrUnsupported) {
			t.Errorf("encoding %q: %q, %v, want %v", label, got, err, errs.ErrUnsupported)
		}
	}
}

// TestUTF8Reader checks that a Reader reads the document UTF8 returns as
// it reads the document given: the same text.
func TestUTF8Reader(t *testing.T) {
	t.Parallel()

	text := func(doc []byte) string {
		t.Helper()
		var out []byte
		r := NewReader(bytes.NewReader(doc))
		for {
			tok, err := r.Next()
			if errors.Is(err, io.EOF) {
				return string(out)
			}
			if err != nil {
				t.Fatal(err)
			}
			if cd, ok := tok.(xml.CharData); ok {
				out = append(out, cd...)
			}
		}
	}
	in := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a>caf\xe9 <b>cr\xe8me</b></a>")
	got, err := UTF8(in)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := text(in), text(got); a != "café crème" || b != a {
		t.Errorf("read %q from the document given, %q from that of UTF8", a, b)
	}
}

// TestUTF8Charsets checks that UTF8 takes the encodings the Reader reads,
// and those alone.
func TestUTF8Charsets(t *testing.T) {
	t.Parallel()

	for _, label := range []string{"UTF-8", "utf8", " UTF-8 ", "US-ASCII", "ascii", "ISO-8859-1", "iso8859-1",
		"latin1", "Latin-1", " latin1 ", "UTF-16", "windows-1252", "latin"} {
		doc := []byte(`<?xml version="1.0" encoding="` + label + `"?><a>x</a>`)
		_, err := UTF8(doc)
		_, rerr := NewReader(bytes.NewReader(doc)).Next()
		if (err == nil) != (rerr == nil) {
			t.Errorf("encoding %q: UTF8 %v, the Reader %v", label, err, rerr)
		}
	}
}
