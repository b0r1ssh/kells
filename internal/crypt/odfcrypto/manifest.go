package odfcrypto

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/errs"
)

var errManifest = fmt.Errorf("invalid manifest: %w", errs.ErrCorrupt)

// manifest is the manifest of a package: its text, and where its file
// entries lie in it, which Decrypt and Encrypt edit in place, so that the
// rest stays as it was.
type manifest struct {
	text    []byte
	prefix  string // of the manifest namespace, with its colon: "manifest:"
	version string // of the manifest
	rootEnd int    // where the end tag of the root starts
	entries []*fileEntry
}

// fileEntry is a file-entry element of a manifest.
type fileEntry struct {
	path string
	// start and end bound the element; tagEnd ends its start tag, and
	// close starts its end tag: both equal end for an empty-element tag.
	start, tagEnd, close, end int
	hasSize                   bool   // whether it gives the size of its part
	enc                       *entry // its encryption data, nil for none
}

func mname(local string) xml.Name { return xml.Name{Space: nsManifest, Local: local} }

// attr returns the value of the attribute of se in space called local.
func attr(se xml.StartElement, space, local string) string {
	for _, a := range se.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// readManifest parses the text of a manifest.
func readManifest(b []byte) (*manifest, error) {
	b, err := utf8Text(b)
	if err != nil {
		return nil, err
	}
	m := &manifest{text: b}
	d := xml.NewDecoder(bytes.NewReader(b))
	var fe *fileEntry
	depth := 0
	for {
		off := int(d.InputOffset())
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errManifest, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 1:
				if t.Name != mname("manifest") {
					return nil, errManifest
				}
				m.prefix = prefixAt(b, off)
				m.version = attr(t, nsManifest, "version")
			case depth == 2 && t.Name == mname("file-entry"):
				fe = &fileEntry{path: attr(t, nsManifest, "full-path"), start: off, tagEnd: int(d.InputOffset()),
					hasSize: attr(t, nsManifest, "size") != ""}
			case depth == 3 && fe != nil && t.Name == mname("encryption-data"):
				e, err := parseEntry(d, t, fe.path)
				if err != nil {
					return nil, err
				}
				depth-- // parseEntry read its end
				e.start, e.end = off, int(d.InputOffset())
				fe.enc = e
			}
		case xml.EndElement:
			switch {
			case depth == 1:
				m.rootEnd = off
			case depth == 2 && fe != nil:
				fe.close, fe.end = off, int(d.InputOffset())
				m.entries = append(m.entries, fe)
				fe = nil
			}
			depth--
		}
	}
	if m.rootEnd == 0 {
		return nil, errManifest
	}
	return m, nil
}

// utf8Text returns the XML text b in UTF-8, declared so: the offsets of
// the decoder, where the manifest is edited, are those of its bytes. Like
// the other XML kells reads, it may be in US-ASCII or ISO-8859-1.
func utf8Text(b []byte) ([]byte, error) {
	decl, _, ok := bytes.Cut(b, []byte("?>"))
	if !ok || !bytes.HasPrefix(decl, []byte("<?xml")) {
		return b, nil
	}
	_, after, ok := bytes.Cut(decl, []byte("encoding"))
	if !ok {
		return b, nil
	}
	rest := bytes.TrimLeft(after, " \t\r\n=")
	if len(rest) == 0 || rest[0] != '"' && rest[0] != '\'' {
		return b, nil
	}
	label, _, ok := bytes.Cut(rest[1:], rest[:1])
	if !ok {
		return b, nil
	}
	start := len(decl) - len(rest) + 1 // where the label starts
	text := b[len(decl):]
	switch strings.ToLower(string(label)) {
	case "utf-8", "utf8":
		return b, nil
	case "us-ascii", "ascii":
	case "iso-8859-1", "iso8859-1", "latin1", "latin-1":
		var u []byte
		for _, c := range text {
			u = utf8.AppendRune(u, rune(c))
		}
		text = u
	default:
		return nil, fmt.Errorf("a manifest in the encoding %q: %w", label, errs.ErrUnsupported)
	}
	out := append(bytes.Clone(b[:start]), "UTF-8"...)
	out = append(out, decl[start+len(label):]...)
	return append(out, text...), nil
}

// prefixAt returns the prefix of the name of the tag that starts at off in
// b, with its colon, or "" for a name without one.
func prefixAt(b []byte, off int) string {
	tag := b[off+1:]
	if i := bytes.IndexAny(tag, " \t\r\n/>"); i >= 0 {
		tag = tag[:i]
	}
	if i := bytes.IndexByte(tag, ':'); i >= 0 {
		return string(tag[:i+1])
	}
	return ""
}

// encrypted returns the entries of the parts that the password of the
// document encrypts: not those with a password of their own, such as the
// Basic libraries LibreOffice protects, whose documents open without one.
func (m *manifest) encrypted() []*entry {
	var out []*entry
	for _, fe := range m.entries {
		if fe.enc != nil && !strings.HasPrefix(fe.path, "Basic/") {
			out = append(out, fe.enc)
		}
	}
	return out
}

// entry returns the file entry of the part at path, or nil.
func (m *manifest) entry(path string) *fileEntry {
	for _, fe := range m.entries {
		if fe.path == path {
			return fe
		}
	}
	return nil
}

// edit is text that replaces the bytes from start to end of a manifest.
type edit struct {
	start, end int
	text       string
}

// apply returns the text of m with edits made, which may not overlap.
func (m *manifest) apply(edits []edit) []byte {
	slices.SortStableFunc(edits, func(a, b edit) int { return a.start - b.start })
	var out bytes.Buffer
	at := 0
	for _, e := range edits {
		out.Write(m.text[at:e.start])
		out.WriteString(e.text)
		at = e.end
	}
	out.Write(m.text[at:])
	return out.Bytes()
}

// q returns the name local in the manifest namespace, as m writes it.
func (m *manifest) q(local string) string { return m.prefix + local }
