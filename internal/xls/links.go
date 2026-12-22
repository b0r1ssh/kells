package xls

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// The classes of the monikers of hyperlinks ([MS-OSHARED] 2.3.7).
var (
	urlMoniker  = []byte{0xE0, 0xC9, 0xEA, 0x79, 0xF9, 0xBA, 0xCE, 0x11, 0x8C, 0x82, 0x00, 0xAA, 0x00, 0x4B, 0xA9, 0x0B}
	fileMoniker = []byte{0x03, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}
)

// parseLink returns the target of the hyperlink of an HLINK record
// ([MS-XLS] 2.4.140): a URL or a path, and where in it after a #, or a
// place in the workbook after a # alone, as xlsx reads them; false for
// none.
func (rd *reader) parseLink(r *record) (string, bool) {
	if len(r.data) < 32 {
		return "", false
	}
	c := newCursor(r, 24) // past the range and the class of the object
	c.skip(4)             // the version of the stream
	flags := c.u32()
	str := func() string {
		n := int(c.u32())
		if n < 0 || n > maxChars {
			c.bad = true
			return ""
		}
		return utf16z(c.bytes(2 * n))
	}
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
		target = rd.moniker(c)
	}
	if flags&0x08 != 0 { // hlstmfHasLocationStr
		location = str()
	}
	if c.bad {
		return "", false
	}
	if location != "" {
		target += "#" + location
	}
	return target, target != ""
}

// moniker returns the target of a URL or a file moniker: of the path of
// its Unicode extension, else of the one in the code page of the workbook.
func (rd *reader) moniker(c *cursor) string {
	class := c.bytes(16)
	switch {
	case bytes.Equal(class, urlMoniker):
		n := int(c.u32())
		if n < 0 || n > 2*maxChars {
			return ""
		}
		return utf16z(c.bytes(n))
	case bytes.Equal(class, fileMoniker):
		up := c.u16()
		n := int(c.u32())
		if n < 0 || n > maxChars {
			return ""
		}
		path := rd.decode(bytes.TrimRight(c.bytes(n), "\x00"))
		c.skip(2 + 2 + 20) // endServer, versionNumber, reserved
		if size := int(c.u32()); size > 0 && size <= 2*maxChars+6 {
			k := int(c.u32())
			c.skip(2) // usKeyValue
			if k > 0 && k <= 2*maxChars {
				path = utf16z(c.bytes(k))
			}
		}
		return strings.Repeat("../", min(up, 64)) + strings.ReplaceAll(path, `\`, "/")
	}
	return ""
}

// utf16z returns the text of the little-endian UTF-16 b, up to its first
// NUL.
func utf16z(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		v := binary.LittleEndian.Uint16(b[i:])
		if v == 0 {
			break
		}
		u = append(u, v)
	}
	return string(utf16.Decode(u))
}
