package xmlx

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/errs"
)

// UTF8 returns the XML document b in UTF-8, declared so, for the code
// that edits a document where a decoder finds its elements: the offsets
// of the decoder are then those of the bytes. A document in US-ASCII or
// ISO-8859-1, the other encodings the Reader reads, is written again in
// UTF-8.
func UTF8(b []byte) ([]byte, error) {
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
		return nil, fmt.Errorf("%w: XML in the encoding %q", errs.ErrUnsupported, label)
	}
	out := append(bytes.Clone(b[:start]), "UTF-8"...)
	out = append(out, decl[start+len(label):]...)
	return append(out, text...), nil
}
