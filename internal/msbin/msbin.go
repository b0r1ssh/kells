// Package msbin reads what the legacy binary formats of Office share:
// the compound file that holds the streams of a .doc, .ppt or .xls file,
// its property sets, and the code pages of its text.
//
// Every offset and size read is checked, since the files are untrusted:
// what a file damages is left out, never a panic.
package msbin

import "github.com/b0r1ssh/cfb"

// Kind is the kind of a legacy binary file.
type Kind int

// The kinds of legacy binary files.
const (
	NoKind Kind = iota // a compound file of another program
	Doc                // Word, from Word 6
	Ppt                // PowerPoint
	Xls                // Excel, from Excel 5
)

// KindOf returns the kind of the binary file c holds, from the stream of
// its content: WordDocument, PowerPoint Document, or Workbook, Book for
// Excel 5 and 95.
func KindOf(c *cfb.Reader) Kind {
	stream := func(name string) bool {
		e := c.Root.Find(name)
		return e != nil && e.Kind == cfb.KindStream
	}
	switch {
	case stream("WordDocument"):
		return Doc
	case stream("PowerPoint Document"):
		return Ppt
	case stream("Workbook"), stream("Book"):
		return Xls
	}
	return NoKind
}
