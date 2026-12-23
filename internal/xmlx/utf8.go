package xmlx

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// UTF8 returns the XML document b in UTF-8, declared so, for the code
// that edits a document where a decoder finds its elements: the offsets
// of the decoder are then those of the bytes. A document in US-ASCII or
// ISO-8859-1, the other encodings the Reader reads, is written again in
// UTF-8.
func UTF8(b []byte) ([]byte, error) {
	decl, _, ok := bytes.Cut(b, []byte("?>"))
	// The declaration, "<?xml" and a space, not a processing instruction
	// such as <?xml-stylesheet?>.
	if !ok || len(decl) < 6 || !bytes.HasPrefix(decl, []byte("<?xml")) || !strings.ContainsRune(" \t\r\n", rune(decl[5])) {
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
	cs, err := charsetOf(string(label))
	switch {
	case err != nil:
		return nil, err
	case cs == charsetUTF8:
		return b, nil
	}
	n := len(b) - len(label) + len("UTF-8") // the size of the result
	if cs == charsetLatin1 {
		for _, c := range text {
			if c >= utf8.RuneSelf {
				n++ // two bytes in UTF-8
			}
		}
	}
	out := make([]byte, 0, n)
	out = append(out, b[:start]...)
	out = append(out, "UTF-8"...)
	out = append(out, decl[start+len(label):]...)
	if cs == charsetASCII {
		return append(out, text...), nil
	}
	for _, c := range text {
		out = utf8.AppendRune(out, rune(c))
	}
	return out, nil
}
