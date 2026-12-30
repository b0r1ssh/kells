package model

import (
	"math"
	"unicode/utf8"
)

// Document is a text document.
type Document struct {
	File
	Body []Block
	// DefaultRun and DefaultParagraph are the formats every style and
	// paragraph starts from, before the styles.
	DefaultRun       RunFormat
	DefaultParagraph ParagraphFormat
	Styles           []*Style
	// Lists are the lists the paragraphs refer to, and those unused.
	Lists []*List
	// Page is the page setup of the whole document.
	Page PageSetup
	// Headers and Footers are those of the pages, by kind: nil where the
	// pages of a kind have none.
	Headers, Footers [HeaderKinds]*HeaderFooter
	// Watermark is a text written across every page, behind the text; ""
	// for none.
	Watermark string
	// Background fills every page, when it has a fill, behind the text and
	// the watermark.
	Background Filling
}

// WatermarkSize returns the size of the watermark of d, in EMU, as Word
// sizes it: its text as high as a quarter of its width for 12 letters,
// three times as high for a third of the letters, and so on; the shape,
// turned 45 degrees, as wide as the text area, or as high when it is
// lower.
func (d *Document) WatermarkSize() (width, height int64) {
	p := d.Page.Resolved()
	m := p.Margins.Value
	room := min(p.Width-m.Left-m.Right, p.Height-m.Top-m.Bottom)
	ratio := min(1, 3/float64(max(1, utf8.RuneCountInString(d.Watermark))))
	w := float64(room) * math.Sqrt2 / (1 + ratio)
	return int64(math.Round(w)), int64(math.Round(w * ratio))
}

// HasHeaders reports whether d has a header or a footer of kind.
func (d *Document) HasHeaders(kind HeaderKind) bool {
	return d.Headers[kind] != nil || d.Footers[kind] != nil
}

// OwnHeaders gives the pages of kind headers and footers of their own when d
// holds none for them: an empty header in place of that of all pages, or an
// empty footer when all pages have no header.
func (d *Document) OwnHeaders(kind HeaderKind) {
	switch {
	case d.HasHeaders(kind):
	case d.Headers[AllPages] != nil:
		d.Headers[kind] = &HeaderFooter{}
	case d.Footers[AllPages] != nil:
		d.Footers[kind] = &HeaderFooter{}
	}
}

// Paragraphs calls fn on each paragraph of d, in order: those of the body,
// then those of the headers and footers, each with those of the cells of
// its tables, row by row.
func (d *Document) Paragraphs(fn func(p *Paragraph)) {
	BlockParagraphs(d.Body, fn)
	d.HeadersFooters(func(_ HeaderKind, _ bool, hf *HeaderFooter) { BlockParagraphs(hf.Body, fn) })
}

// HeadersFooters calls fn on each header and footer of d: the headers,
// then the footers, of all pages, of the first page, then of the even
// pages.
func (d *Document) HeadersFooters(fn func(kind HeaderKind, footer bool, hf *HeaderFooter)) {
	for i, hfs := range [2][HeaderKinds]*HeaderFooter{d.Headers, d.Footers} {
		for kind, hf := range hfs {
			if hf != nil {
				fn(HeaderKind(kind), i == 1, hf)
			}
		}
	}
}

// HeaderKind is the kind of pages a header or a footer goes on.
type HeaderKind int

// The kinds of pages, and their number.
const (
	AllPages  HeaderKind = iota // every page, or the odd ones when the even pages have their own
	FirstPage                   // the first page, which then has its own
	EvenPages                   // the even pages, which then have their own
	HeaderKinds
)

// HeaderFooter is a header or a footer: blocks, as the body.
type HeaderFooter struct {
	Body []Block
}

// Floating returns the floating drawings of the text of d, those of its
// headers and footers included, from back to front: by their Z, then in
// the order of the text.
func (d *Document) Floating() []*Shape {
	var drawings []*Shape
	for _, blocks := range d.Texts() {
		BlockParagraphs(blocks, func(p *Paragraph) {
			for _, r := range p.Runs {
				if r.Shape != nil && r.Shape.Wrap != WrapInline {
					drawings = append(drawings, r.Shape)
				}
			}
		})
	}
	return Stacked(drawings)
}

// Texts returns the blocks of the body of d, then those of its headers and
// its footers.
func (d *Document) Texts() [][]Block {
	texts := [][]Block{d.Body}
	for _, hfs := range [][HeaderKinds]*HeaderFooter{d.Headers, d.Footers} {
		for _, hf := range hfs {
			if hf != nil {
				texts = append(texts, hf.Body)
			}
		}
	}
	return texts
}

// PageSetup is the page setup of a document. Unset fields take the
// defaults of [DefaultPage].
type PageSetup struct {
	Width, Height int64 // 0 for the default
	Margins       Opt[Margins]
	// HeaderDistance and FooterDistance are the distances from the top
	// edge to the header and from the bottom edge to the footer.
	HeaderDistance Opt[int64]
	FooterDistance Opt[int64]
	Columns        int // 0 for one
	ColumnGap      Opt[int64]
}

// Resolved returns p with the defaults in place of what it does not set.
func (p PageSetup) Resolved() PageSetup {
	if p.Width <= 0 || p.Height <= 0 {
		p.Width, p.Height = DefaultPage.Width, DefaultPage.Height
	}
	p.Margins = over(DefaultPage.Margins, p.Margins)
	p.HeaderDistance = over(DefaultPage.HeaderDistance, p.HeaderDistance)
	p.FooterDistance = over(DefaultPage.FooterDistance, p.FooterDistance)
	p.ColumnGap = over(DefaultPage.ColumnGap, p.ColumnGap)
	if p.Columns < 1 {
		p.Columns = 1
	}
	return p
}

// TextWidth returns the width of the text of the pages, that of one of its
// columns.
func (p PageSetup) TextWidth() int64 {
	p = p.Resolved()
	m, columns := p.Margins.Value, int64(p.Columns)
	return (p.Width - m.Left - m.Right - (columns-1)*p.ColumnGap.Value) / columns
}

// Margins are the margins of a page, from its edges to the text.
type Margins struct {
	Top, Right, Bottom, Left int64
}

// DefaultPage is the page of a document that sets none: A4, portrait, 2.5
// cm margins, the header and the footer 1.25 cm from the edges, as Word
// sets them for A4, one column, a gap of 1.25 cm between columns.
var DefaultPage = PageSetup{
	Width:          210 * Millimeter,
	Height:         297 * Millimeter,
	Margins:        Some(Margins{Top: defaultMargin, Right: defaultMargin, Bottom: defaultMargin, Left: defaultMargin}),
	HeaderDistance: Some[int64](defaultMargin / 2),
	FooterDistance: Some[int64](defaultMargin / 2),
	Columns:        1,
	ColumnGap:      Some[int64](defaultMargin / 2),
}

const defaultMargin = 25 * Millimeter
