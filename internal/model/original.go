package model

import (
	"iter"
	"reflect"
	"slices"
	"strings"
)

// Original is what a file read keeps of itself, or of one of its sheets, of its
// masters or of their layouts, that the model does not hold, such as the theme or
// the settings of a document: files of its package kept as they are, links to them,
// and pieces of the files written again.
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
	// name.
	Fragments map[string][]byte
	// Slides are those of a presentation whose masters link to some, by the part that
	// each was read from.
	Slides map[string]*Slide
	// Shapes are, by those of a master or of a layout, what its file has of them.
	Shapes map[*Shape]OriginalShape
	read   Page // the master or the layout as its file has it: see Remember
}

// OriginalShape is what a file has of a shape of a master or of a layout.
type OriginalShape struct {
	// Element is its place among the elements of the part, -1 for a shape of a
	// group, and ID the number that the part gives it.
	Element, ID int
	// Placed tells that the part gives a placeholder its place, which it takes
	// otherwise from the one it takes after.
	Placed bool
	// Was is the shape as it was read: see Remember.
	Was *Shape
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

// Remember keeps in o, which it gives to page, a master or a layout read, what
// page is, for Changed to tell what became of it.
func (o *Original) Remember(page Page) {
	switch p := page.(type) {
	case *Master:
		p.Original = o
	case *Layout:
		p.Original = o
	}
	o.read = alone(page, true)
	shapes, _ := page.Drawn()
	was, _ := o.read.Drawn()
	next, stop := iter.Pull(AllShapes(*was))
	defer stop()
	for sh := range AllShapes(*shapes) {
		s := o.Shapes[sh]
		s.Was, _ = next()
		o.Shapes[sh] = s
	}
}

// Changed reports whether page, a master or a layout, is not what its file has: what
// it is of its own, not its layouts nor its master, and the places it leaves its
// placeholders. It does for a page of a click to a slide, whose number may be another.
func Changed(page Page) bool {
	read := Remembered(page)
	if read == nil || !reflect.DeepEqual(alone(page, false), read) {
		return true
	}
	shapes, _ := page.Drawn()
	for sh := range AllShapes(*shapes) {
		if sh.Action.Kind == SlideAction {
			return true
		}
		if sh.Placeholder != NoPlaceholder && !OriginalOf(page).Shapes[sh].Placed {
			if of := Followed(page, sh); of != nil && of.Place() != sh.Place() {
				return true
			}
		}
	}
	return false
}

// Remembered returns page, a master or a layout, as its file has it, without its
// layouts or its master; nil for one that no file has.
func Remembered(page Page) Page {
	if o := OriginalOf(page); o != nil {
		return o.read
	}
	return nil
}

// OriginalOf returns what the file of page keeps of it, nil for none.
func OriginalOf(page Page) *Original {
	switch p := page.(type) {
	case *Master:
		return p.Original
	case *Layout:
		return p.Original
	}
	return nil
}

// alone returns a copy of page without what points to others, that shares
// nothing with it when clone.
func alone(page Page, clone bool) Page {
	var copy Page
	switch p := page.(type) {
	case *Master:
		m := *p
		m.Layouts, m.Original = nil, nil
		m.Titles, m.Content = slices.Clone(m.Titles.Trim()), slices.Clone(m.Content.Trim())
		copy = &m
	case *Layout:
		l := *p
		l.Master, l.Original = nil, nil
		copy = &l
	default:
		return nil
	}
	shapes, background := copy.Drawn()
	if clone {
		*shapes, *background = cloneShapes(*shapes), background.Clone()
		return copy
	}
	for i, sh := range *shapes {
		if ls := sh.Levels.Trim(); len(ls) < len(sh.Levels) { // as those that nothing formats are read
			trimmed := *sh
			trimmed.Levels, *shapes = ls, slices.Clone(*shapes)
			(*shapes)[i] = &trimmed
		}
	}
	return copy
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
