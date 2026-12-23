// Package codec is the contract between kells and the package of each
// format: a Reader reads the files of its format into the model of their
// kind, a Writer writes that model back; a Codec does both. The formats
// kells only reads, the legacy binary formats, have a Reader alone.
package codec

import (
	"io"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Model is the model of a kind of file, by pointer.
type Model interface {
	*model.Document | *model.Presentation | *model.Workbook
}

// Source is an office file to read: the ZIP package of a file of XML,
// decrypted already, or the compound file of a legacy binary file, which
// its reader decrypts with Password.
type Source struct {
	Zip      *zipx.Reader
	CFB      *cfb.Reader
	Password string
	// Protected is set by the reader of a binary file that Password
	// opened, which needs it: the file is saved again with it.
	Protected bool
}

// Options are what writing a file takes besides its model.
type Options struct {
	// Dir is the folder of the file written, in full, from which links to
	// pictures at a relative path are resolved; "" when unknown.
	Dir string
}

// A Reader reads the files of a format into the model M of their kind.
type Reader[M Model] interface {
	Read(src *Source) (M, error)
}

// A Writer writes the model M of a kind as a file of a format.
type Writer[M Model] interface {
	Write(w io.Writer, m M, opts Options) error
}

// A Codec reads and writes the files of a format.
type Codec[M Model] interface {
	Reader[M]
	Writer[M]
}
