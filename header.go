package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// HeaderKind is the kind of pages a header or a footer goes on.
type HeaderKind int

// The kinds of pages. A document whose first page has a header or a footer
// of its own gives that page a header and a footer of its own, empty when
// not added; and so for the even pages.
const (
	AllPages  HeaderKind = iota // every page, or the odd ones when the even pages have their own
	FirstPage                   // the first page
	EvenPages                   // the even pages
)

// String returns "all pages", "first page" or "even pages".
func (k HeaderKind) String() string {
	switch k {
	case AllPages:
		return "all pages"
	case FirstPage:
		return "first page"
	case EvenPages:
		return "even pages"
	}
	return fmt.Sprintf("HeaderKind(%d)", int(k))
}

func checkHeaderKind(kind HeaderKind) error {
	if kind < AllPages || kind > EvenPages {
		return fmt.Errorf("kells: unknown %v", kind)
	}
	return nil
}

// HeaderFooter is a header or a footer of the pages of a document: its
// paragraphs and tables, which take the same setters as those of the body;
// AddPageNumber and AddPageCount number its pages.
type HeaderFooter struct {
	model *model.HeaderFooter
	doc   *model.Document
}

// AddHeader adds an empty header to the pages of kind, in place of the one
// they have. It fails for a kind kells does not know.
func (d *Document) AddHeader(kind HeaderKind) (*HeaderFooter, error) {
	return d.addHeaderFooter(&d.model.Headers, kind)
}

// AddFooter adds an empty footer to the pages of kind, in place of the one
// they have. It fails for a kind kells does not know.
func (d *Document) AddFooter(kind HeaderKind) (*HeaderFooter, error) {
	return d.addHeaderFooter(&d.model.Footers, kind)
}

func (d *Document) addHeaderFooter(hfs *[model.HeaderKinds]*model.HeaderFooter, kind HeaderKind) (*HeaderFooter, error) {
	if err := checkHeaderKind(kind); err != nil {
		return nil, err
	}
	hf := &model.HeaderFooter{}
	hfs[kind] = hf
	return &HeaderFooter{model: hf, doc: &d.model}, nil
}

// Header returns the header of the pages of kind, and false for none.
func (d *Document) Header(kind HeaderKind) (*HeaderFooter, bool) {
	return d.headerFooter(&d.model.Headers, kind)
}

// Footer returns the footer of the pages of kind, and false for none.
func (d *Document) Footer(kind HeaderKind) (*HeaderFooter, bool) {
	return d.headerFooter(&d.model.Footers, kind)
}

func (d *Document) headerFooter(hfs *[model.HeaderKinds]*model.HeaderFooter, kind HeaderKind) (*HeaderFooter, bool) {
	if checkHeaderKind(kind) != nil || hfs[kind] == nil {
		return nil, false
	}
	return &HeaderFooter{model: hfs[kind], doc: &d.model}, true
}

// RemoveHeader removes the header of the pages of kind.
func (d *Document) RemoveHeader(kind HeaderKind) {
	if checkHeaderKind(kind) == nil {
		d.model.Headers[kind] = nil
	}
}

// RemoveFooter removes the footer of the pages of kind.
func (d *Document) RemoveFooter(kind HeaderKind) {
	if checkHeaderKind(kind) == nil {
		d.model.Footers[kind] = nil
	}
}

// AddParagraph adds a paragraph of text at the end of the header or
// footer. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a line break.
func (h *HeaderFooter) AddParagraph(text string) *Paragraph {
	p := newParagraph(text)
	h.model.Body = append(h.model.Body, p)
	return wrapParagraph(p, h.doc)
}

// Paragraphs returns the paragraphs of the header or footer, in order.
func (h *HeaderFooter) Paragraphs() []*Paragraph {
	var ps []*Paragraph
	for _, b := range h.model.Body {
		if p, ok := b.(*model.Paragraph); ok {
			ps = append(ps, wrapParagraph(p, h.doc))
		}
	}
	return ps
}

// AddTable adds a table of rows by columns empty cells at the end of the
// header or footer, as Document.AddTable adds one to the body.
func (h *HeaderFooter) AddTable(rows, columns int) (*Table, error) {
	t, err := newTable(rows, columns)
	if err != nil {
		return nil, err
	}
	h.model.Body = append(h.model.Body, t)
	return &Table{model: t, doc: h.doc}, nil
}

// Tables returns the tables of the header or footer, in order.
func (h *HeaderFooter) Tables() []*Table {
	var tables []*Table
	for _, b := range h.model.Body {
		if t, ok := b.(*model.Table); ok {
			tables = append(tables, &Table{model: t, doc: h.doc})
		}
	}
	return tables
}
