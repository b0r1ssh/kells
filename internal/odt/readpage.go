package odt

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// pageLayout is a style:page-layout read: the size and margins of its
// pages, its columns, and the heights of its header and footer.
type pageLayout struct {
	width, height            int64
	top, bottom, left, right int64
	columns                  int
	gap                      model.Opt[int64]
	header, footer           model.Opt[int64]
	fill                     odf.GraphicStyle       // that of the background of its pages
	color                    model.Opt[model.Color] // the fo:background-color of ODF 1.1
}

// readPageLayout reads a style:page-layout, se.
func (r *reader) readPageLayout(x *xmlx.Reader, se xml.StartElement) error {
	pl := &pageLayout{}
	r.pageLayouts[attr(se, odf.NSStyle, "name")] = pl
	length := func(se xml.StartElement, local string) int64 {
		v, _ := odf.ParseLength(attr(se, odf.NSFO, local))
		return max(v, 0)
	}
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "page-layout-properties"):
			pl.width, pl.height = length(se, "page-width"), length(se, "page-height")
			pl.top, pl.bottom = length(se, "margin-top"), length(se, "margin-bottom")
			pl.left, pl.right = length(se, "margin-left"), length(se, "margin-right")
			if c, ok := odf.ParseColor(attr(se, odf.NSFO, "background-color")); ok {
				pl.color = model.Some(c)
			}
			return pl.fill.ReadProperties(x, se, func(se xml.StartElement) error {
				if se.Name == name(odf.NSStyle, "columns") {
					if n, err := strconv.Atoi(attr(se, odf.NSFO, "column-count")); err == nil && n > 1 {
						pl.columns = min(n, 45)
					}
					if v, ok := odf.ParseLength(attr(se, odf.NSFO, "column-gap")); ok {
						pl.gap = model.Some(max(v, 0))
					}
				}
				return nil
			})
		case name(odf.NSStyle, "header-style"), name(odf.NSStyle, "footer-style"):
			header := se.Name.Local == "header-style"
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name(odf.NSStyle, "header-footer-properties") {
					return nil
				}
				h, _ := odf.ParseLength(attr(se, odf.NSFO, "min-height"))
				if h <= 0 {
					h, _ = odf.ParseLength(attr(se, odf.NSSVG, "height"))
				}
				if header {
					pl.header = model.Some(max(h, 0))
				} else {
					pl.footer = model.Some(max(h, 0))
				}
				return nil
			})
		}
		return nil
	})
}

// headerElements are the kinds of headers and footers of the elements of a
// master page.
var headerElements = map[string]struct {
	kind   model.HeaderKind
	footer bool
}{
	"header": {model.AllPages, false}, "header-left": {model.EvenPages, false}, "header-first": {model.FirstPage, false},
	"footer": {model.AllPages, true}, "footer-left": {model.EvenPages, true}, "footer-first": {model.FirstPage, true},
}

// masterPage is a style:master-page read: its page layout and the master page
// of the pages after its first one, its headers and footers, their lists, and
// its watermark.
type masterPage struct {
	layout, next     string
	headers, footers [model.HeaderKinds]*model.HeaderFooter
	lists            []*model.List
	watermark        string
}

// readMasterStyles reads the master pages of office:master-styles. That of the
// document is Standard, or the first one, unless its text says otherwise.
func (r *reader) readMasterStyles(x *xmlx.Reader) error {
	r.inHeader = true
	err := x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSStyle, "master-page") {
			return nil
		}
		m := &masterPage{layout: attr(se, odf.NSStyle, "page-layout-name"), next: attr(se, odf.NSStyle, "next-style-name")}
		n := attr(se, odf.NSStyle, "name")
		if len(r.masters) == 0 {
			r.master = n
		}
		r.masters[n] = m
		err := x.Children(func(se xml.StartElement) error {
			e, ok := headerElements[se.Name.Local]
			if !ok || se.Name.Space != odf.NSStyle || attr(se, odf.NSStyle, "display") == "false" {
				return nil
			}
			hf := &model.HeaderFooter{}
			if err := r.readBlocks(x, &hf.Body, item{}); err != nil {
				return err
			}
			hf.Body = trimHeaderFooter(dropSeparators(hf.Body))
			if e.footer {
				m.footers[e.kind] = hf
			} else {
				m.headers[e.kind] = hf
			}
			return nil
		})
		m.lists, r.d.Lists = r.d.Lists, nil
		m.watermark, r.d.Watermark = r.d.Watermark, ""
		return err
	})
	if r.masters["Standard"] != nil {
		r.master = "Standard"
	}
	r.inHeader = false
	// The automatic colors of the text of shapes depend on the background,
	// which is this one until the text starts pages of another.
	if m := r.masters[r.master]; m != nil {
		r.setLayout(m)
	}
	return err
}

// addStartMaster keeps the master page that se, a style of paragraphs or of
// tables, starts a page of: its own, or that of the style it inherits from.
func (r *reader) addStartMaster(se xml.StartElement) {
	m, ok := xmlx.Attr(se, odf.NSStyle, "master-page-name")
	if !ok {
		m = r.startMasters[attr(se, odf.NSStyle, "parent-style-name")]
	}
	if m != "" {
		r.startMasters[attr(se, odf.NSStyle, "name")] = m
	}
}

// startPage makes the last block of blocks, of the style called style, start on
// a page of the master page it names, if any, when it is one of the body.
func (r *reader) startPage(blocks *[]model.Block, style string) {
	m := r.startMasters[style]
	if m == "" || blocks != &r.d.Body {
		return
	}
	r.master = m
	if last := len(*blocks) - 1; last > 0 {
		model.StartAt(blocks, last, model.PageBreak)
	}
}

// setPage gives the document the page of the last master page its text starts,
// as Word has that of the last section: that of the pages after the first one,
// which has its own headers and footers when its master page is another; two
// that follow each other are those of the odd and of the even pages.
func (r *reader) setPage() {
	first := r.masters[r.master]
	if first == nil {
		return
	}
	m := first
	next := r.masters[first.next]
	twoSided := next != nil && next != first && r.masters[next.next] == first
	if next != nil && !twoSided {
		m = next
	}
	r.d.Headers, r.d.Footers = m.headers, m.footers
	r.d.Lists, r.d.Watermark = append(m.lists, r.d.Lists...), m.watermark
	if m != first || twoSided {
		other, kind := first, model.FirstPage
		if twoSided {
			other, kind = next, model.EvenPages
		}
		r.d.Headers[kind], r.d.Footers[kind] = other.headers[model.AllPages], other.footers[model.AllPages]
		r.d.Lists = append(r.d.Lists, other.lists...)
		r.d.OwnHeaders(kind)
	}
	r.setLayout(m)
}

// setLayout gives the document the page setup and the background of the pages
// of m.
func (r *reader) setLayout(m *masterPage) {
	pl := r.pageLayouts[m.layout]
	if pl == nil {
		return
	}
	r.d.Page = pl.page(m.headers[model.AllPages] != nil, m.footers[model.AllPages] != nil)
	r.d.Background = model.Filling{}
	r.graphics.Resolve(pl.fill).ApplyFill(&r.d.Background)
	if !r.d.Background.HasFill && pl.color.Set { // the color of ODF 1.1
		r.d.Background = model.Filling{HasFill: true, Fill: pl.color.Value}
	}
}

// page returns the page setup of pl, as Word sets it: the header at the
// margin of the page and the text below it, at the margin plus the height
// of the header, when the pages have a header, and so for the footer.
func (pl *pageLayout) page(header, footer bool) model.PageSetup {
	p := model.PageSetup{Width: pl.width, Height: pl.height, Columns: max(pl.columns, 1), ColumnGap: pl.gap}
	m := model.Margins{Top: pl.top, Bottom: pl.bottom, Left: pl.left, Right: pl.right}
	if header && pl.header.Set {
		p.HeaderDistance = model.Some(pl.top)
		m.Top += pl.header.Value
	}
	if footer && pl.footer.Set {
		p.FooterDistance = model.Some(pl.bottom)
		m.Bottom += pl.footer.Value
	}
	p.Margins = model.Some(m)
	return p
}

// trimHeaderFooter returns the blocks of a header or footer without the
// paragraph that ends one after a table, and without an empty paragraph
// alone, which the writer adds back.
func trimHeaderFooter(blocks []model.Block) []model.Block {
	if n := len(blocks); n >= 2 {
		if p, ok := blocks[n-1].(*model.Paragraph); ok && isEmpty(p) {
			if _, table := blocks[n-2].(*model.Table); table {
				blocks = blocks[:n-1]
			}
		}
	}
	if len(blocks) == 1 {
		if p, ok := blocks[0].(*model.Paragraph); ok && isEmpty(p) {
			return nil
		}
	}
	return blocks
}

// readWatermark reads a draw:custom-shape of a header, se: fontwork, as
// Word and LibreOffice write watermarks, gives the document its watermark.
func (r *reader) readWatermark(x *xmlx.Reader, se xml.StartElement) error {
	text, fontwork := "", false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSText, "p"):
			t, err := x.Text()
			text += strings.TrimSpace(t)
			return err
		case name(odf.NSDraw, "enhanced-geometry"):
			fontwork = attr(se, odf.NSDraw, "text-path") == "true"
		}
		return nil
	})
	if (fontwork || strings.HasPrefix(attr(se, odf.NSDraw, "name"), "PowerPlusWaterMarkObject")) && text != "" {
		if r.d.Watermark == "" {
			r.d.Watermark = text
		}
		r.watermarked = true
	}
	return err
}
