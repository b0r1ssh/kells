package msbin

import (
	"bytes"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The class of hyperlinks, which some come after, and those of their
// monikers ([MS-OSHARED] 2.3.7).
var (
	stdLink     = []byte{0xD0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	urlMoniker  = []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	fileMoniker = []byte{0x03, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}
)

// maxLinkChars bounds the strings of a hyperlink read.
const maxLinkChars = 1 << 16

// Hyperlink returns the target of the Hyperlink Object b ([MS-OSHARED]
// 2.3.7.1), from its version: a URL or a path, and where in it after a #,
// or a place in the file after a # alone; false for none or a damaged
// one. decode turns the path of a file moniker in the code page of the
// file into text, when it has no Unicode one.
func Hyperlink(b []byte, decode func([]byte) string) (string, bool) {
	off, bad := 4, false // past the version of the stream
	u32 := func() int {
		if off+4 > len(b) {
			bad = true
			return 0
		}
		v := int(binx.U32(b, off))
		off += 4
		return v
	}
	take := func(n int) []byte {
		if n < 0 || off+n > len(b) {
			bad = true
			return nil
		}
		v := b[off : off+n]
		off += n
		return v
	}
	str := func() string {
		n := u32()
		if n > maxLinkChars {
			bad = true
			return ""
		}
		return binx.UTF16Z(take(2 * n))
	}
	flags := u32()
	if flags&0x10 != 0 { // hlstmfHasDisplayName
		str()
	}
	if flags&0x80 != 0 { // hlstmfHasFrameName
		str()
	}
	var target, location string
	switch {
	case flags&0x100 != 0: // hlstmfMonikerSavedAsStr
		target = str()
	case flags&0x01 != 0: // hlstmfHasMoniker
		class := take(16)
		switch {
		case bytes.Equal(class, urlMoniker):
			if n := u32(); n <= 2*maxLinkChars {
				target = binx.UTF16Z(take(n))
			}
		case bytes.Equal(class, fileMoniker):
			up := 0
			if v := take(2); v != nil {
				up = int(binx.U16(v, 0))
			}
			n := u32()
			if n > maxLinkChars {
				return "", false
			}
			path := decode(bytes.TrimRight(take(n), "\x00"))
			take(2 + 2 + 20) // endServer, versionNumber, reserved
			if size := u32(); size > 0 && size <= 2*maxLinkChars+6 {
				k := u32()
				take(2) // usKeyValue
				if k > 0 && k <= 2*maxLinkChars {
					path = binx.UTF16Z(take(k))
				}
			}
			target = strings.Repeat("../", min(up, 64)) + strings.ReplaceAll(path, `\`, "/")
		}
	}
	if flags&0x08 != 0 { // hlstmfHasLocationStr
		location = str()
	}
	if bad {
		return "", false
	}
	if location != "" {
		target += "#" + location
	}
	return target, target != ""
}

// Click returns what a click on the shape of props does: open the link of
// its PropHyperlink, as Word and Excel give one, after its class or not;
// none for a shape without.
func Click(props map[uint16]Prop, decode func([]byte) string) model.Action {
	if p, ok := props[PropHyperlink]; ok && p.Complex != nil {
		if t, ok := Hyperlink(bytes.TrimPrefix(p.Complex, stdLink), decode); ok {
			return model.Action{Kind: model.LinkAction, Target: t}
		}
	}
	return model.Action{}
}
