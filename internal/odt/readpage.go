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
			pl.fill.ReadProperties(se)
			if c, ok := odf.ParseColor(attr(se, odf.NSFO, "background-color")); ok {
				pl.color = model.Some(c)
			}
			return x.Children(func(se xml.StartElement) error {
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

// readMasterStyles reads office:master-styles: the page of the document is
// that of its first master page, Standard when it has one, with its
// headers and footers.
func (r *reader) readMasterStyles(x *xmlx.Reader) error {
	done := false
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSStyle, "master-page") || done {
			return nil
		}
		done = attr(se, odf.NSStyle, "name") == "Standard"
		var headers, footers [model.HeaderKinds]*model.HeaderFooter
		r.inHeader = true
		defer func() { r.inHeader = false }()
		err := x.Children(func(se xml.StartElement) error {
			e, ok := headerElements[se.Name.Local]
			if !ok || se.Name.Space != odf.NSStyle || attr(se, odf.NSStyle, "display") == "false" {
				return nil
			}
			hf := &model.HeaderFooter{}
			if err := r.readBlocks(x, &hf.Body, nil, 0, 0); err != nil {
				return err
			}
			hf.Body = trimHeaderFooter(dropSeparators(hf.Body))
			if e.footer {
				footers[e.kind] = hf
			} else {
				headers[e.kind] = hf
			}
			return nil
		})
		r.d.Headers, r.d.Footers = headers, footers
		if pl := r.pageLayouts[attr(se, odf.NSStyle, "page-layout-name")]; pl != nil {
			r.d.Page = pl.page(headers[model.AllPages] != nil, footers[model.AllPages] != nil)
			// The background of the pages, or the color of ODF 1.1.
			r.graphics.Resolve(pl.fill).ApplyFill(&r.d.Background)
			if !r.d.Background.HasFill && pl.color.Set {
				r.d.Background = model.Filling{HasFill: true, Fill: pl.color.Value}
			}
		}
		return err
	})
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
