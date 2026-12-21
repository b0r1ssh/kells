package model

import "strings"

// Original is what a file read keeps of itself, or of one of its sheets or
// slides, that the model does not hold and nothing it holds points to,
// such as the theme or the settings of a document: files of its package
// kept as they are, links to them, and pieces of the files written again.
// The package of its format alone knows what it holds: it copies it when it
// writes the file again, and the packages of other formats leave it.
type Original struct {
	// Format names the format of the file, as the package that read it
	// names it.
	Format string
	// Main is the path of the part that holds the content, which the
	// writer writes again and links may point to; "" for none.
	Main  string
	Parts []OriginalPart
	// Links are the links of the content to the parts kept.
	Links []OriginalLink
	// Fragments are pieces of the parts written again, kept as they are, by
	// name, written with the prefixes of the writer.
	Fragments map[string][]byte
}

// Of returns o when the package of format kept it, nil otherwise: what a
// file of another format keeps is no use to that package.
func (o *Original) Of(format string) *Original {
	if o == nil || o.Format != format {
		return nil
	}
	return o
}

// Link returns the link of the content to the part at path, and whether it
// has one.
func (o *Original) Link(path string) (OriginalLink, bool) {
	for _, l := range o.Links {
		if l.Target == path && l.ToPart() {
			return l, true
		}
	}
	return OriginalLink{}, false
}

// OriginalPart is a file of the package of a file, or a folder, whose path
// ends with a slash.
type OriginalPart struct {
	Name      string // its path in the package, without a leading slash
	MediaType string // what it holds, as a MIME type
	Data      []byte
	// Links are its links to other parts, their targets given by path, or
	// out of the package.
	Links []OriginalLink
	// Props are what the writer of its format needs to know of it, by name.
	Props map[string]string
}

// OriginalLink is a link to a part, to a place in the content, after "#",
// or to a URL.
type OriginalLink struct {
	ID       string // the name its source gives it
	Kind     string // what it links to, in the words of its format
	Target   string
	External bool
}

// ToPart reports whether l points to a part of the package.
func (l OriginalLink) ToPart() bool { return !l.External && !strings.HasPrefix(l.Target, "#") }
