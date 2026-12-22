package kells

import (
	"bytes"
	"fmt"
	"io"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// legacyFormat returns the format of the legacy binary file c holds, 0
// for a compound file of another program.
func legacyFormat(c *cfb.Reader) Format {
	switch msbin.KindOf(c) {
	case msbin.Doc:
		return Doc
	case msbin.Ppt:
		return Ppt
	case msbin.Xls:
		return Xls
	}
	return 0
}

// unreadCompound returns the error of the compound file c, which holds no
// encrypted package: a legacy binary file, which kells does not read yet,
// or a file of another program.
func unreadCompound(c *cfb.Reader) error {
	if f := legacyFormat(c); f != 0 {
		return fmt.Errorf("reading %v files: %w", f, ErrUnsupported)
	}
	return fmt.Errorf("a compound file that is not an office file: %w", ErrUnsupported)
}

// openLegacy opens the legacy binary file of size bytes in r: its format
// and its compound file, 0 and nil for any other file, an OOXML package
// encrypted in a compound file included.
func openLegacy(r io.ReaderAt, size int64) (Format, *cfb.Reader, error) {
	var head [8]byte
	if n, _ := r.ReadAt(head[:], 0); !bytes.Equal(head[:n], compoundSignature) {
		return 0, nil, nil
	}
	c, err := openCompound(r, size)
	switch {
	case err != nil:
		return 0, nil, err
	case offcrypto.IsEncrypted(c):
		return 0, nil, nil
	}
	f := legacyFormat(c)
	if f == 0 {
		return 0, nil, unreadCompound(c)
	}
	return f, c, nil
}
