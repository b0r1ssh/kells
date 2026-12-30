package odt

import (
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	pageLayoutName = "Mpm1"
	watermarkStyle = "Mwatermark" // the graphic style of the watermark
	watermarkText  = "MPwatermark"

	// headerContent is the least height LibreOffice leaves the text of a
	// header or a footer, 0.1 cm, which takes it from the spacing to the
	// body as the text grows.
	headerContent = model.Millimeter

	// watermarkGeometry is that of the watermark, as LibreOffice writes
	// the WordArt of Word: plain text over the whole shape.
	watermarkGeometry = `<draw:enhanced-geometry draw:text-path="true" draw:text-path-mode="shape" draw:text-path-scale="path" draw:text-path-same-letter-heights="false" svg:viewBox="0 0 21600 21600" draw:text-areas="0 0 21600 21600" draw:type="fontwork-plain-text" draw:modifiers="10800" draw:enhanced-path="M ?f3 0 L ?f5 0 N M ?f6 21600 L ?f7 21600 N">` +
		`<draw:equation draw:name="f0" draw:formula="$0 -10800"/><draw:equation draw:name="f1" draw:formula="?f0 *2"/><draw:equation draw:name="f2" draw:formula="abs(?f1 )"/>` +
		`<draw:equation draw:name="f3" draw:formula="if(?f1 ,0,?f2 )"/><draw:equation draw:name="f4" draw:formula="21600-?f2 "/><draw:equation draw:name="f5" draw:formula="if(?f1 ,?f4 ,21600)"/>` +
		`<draw:equation draw:name="f6" draw:formula="if(?f1 ,?f2 ,0)"/><draw:equation draw:name="f7" draw:formula="if(?f1 ,21600,?f4 )"/>` +
		`<draw:handle draw:handle-position="$0 21600" draw:handle-range-x-minimum="6629" draw:handle-range-x-maximum="14971"/></draw:enhanced-geometry>`
)

// headerBlocks returns the blocks of the headers and footers of d, one
// after the other, to name their styles.
func headerBlocks(d *model.Document) []model.Block {
	var blocks []model.Block
	d.HeadersFooters(func(_ model.HeaderKind, _ bool, hf *model.HeaderFooter) { blocks = append(blocks, hf.Body...) })
	return blocks
}

// writeStyles writes styles.xml: the fonts of the styles and of the
// headers and footers, the defaults of the document, its named styles,
// then the page: its layout, its headers and footers with the watermark.
func writeStyles(x *xmlx.Writer, d *model.Document, heads *text, markers []*odf.Graphics) {
	fonts := odf.Fonts{Theme: d.Theme}
	fonts.Add(d.DefaultRun)
	for _, s := range d.Styles {
		fonts.Add(s.Run)
	}
	model.BlockParagraphs(headerBlocks(d), func(p *model.Paragraph) {
		for _, r := range p.Runs {
			fonts.Add(r.Format)
		}
	})
	if d.Watermark != "" {
		fonts.Add(model.RunFormat{Font: "Calibri"})
	}
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:draw", odf.NSDraw)   // for the watermark, the drawings of the headers and the markers of lines
	x.Attr("xmlns:xlink", odf.NSXLink) // for the links and pictures of the headers
	x.Attr("xmlns:loext", odf.NSLoext)
	if heads.dr.graphics.Extruded() {
		x.Attr("xmlns:dr3d", odf.NSDR3D)
	}
	if len(heads.tables.tables) > 0 {
		x.Attr("xmlns:table", odf.NSTable)
	}
	x.Attr("office:version", odf.Version)
	fonts.Write(x)
	x.Start("office:styles")
	odf.WriteTheme(x, d.Theme)
	odf.WriteDrawStyles(x, markers...)
	// LibreOffice gives its own parents to the headings, the title and the
	// subtitle, which then do not inherit from Normal as in Word: what
	// Normal sets goes to the defaults too, which every style inherits.
	run, para := d.DefaultRun, d.DefaultParagraph
	if normal := d.Style(model.NormalStyle, model.ParagraphStyle); normal != nil {
		run, para = run.Overlay(normal.Run), para.Overlay(normal.Paragraph)
	}
	x.Start("style:default-style")
	x.Attr("style:family", "paragraph")
	odf.WriteParagraphProperties(x, para)
	if run.Color.Set {
		odf.WriteTextProperties(x, d.Theme, run)
	} else { // black, or white on a dark cell, as in Word: LibreOffice takes a color not stated for black
		odf.WriteTextProperties(x, d.Theme, run, "style:use-window-font-color", "true")
	}
	x.End()
	for _, s := range d.Styles {
		writeStyle(x, d, s)
	}
	// Without the margins and the border LibreOffice gives it.
	x.Raw(`<style:style style:name="` + odf.FrameStyle + `" style:family="graphic"/>`)
	x.End()
	x.Start("office:automatic-styles")
	heads.writeStyles(x)
	if d.Watermark != "" {
		writeWatermarkStyles(x, d)
	}
	writePageLayout(x, d, markers[0])
	x.End()
	x.Start("office:master-styles")
	writeMasterPage(x, d, heads)
	x.End()
	x.End()
}

// writePageLayout writes the page layout of d: the size and margins of its
// pages, their background, of the fills graphics kept, over the whole
// page, as Word fills it, its columns, and the room of its headers and
// footers. Word puts
// the text at the margin and the header at its distance from the edge,
// where LibreOffice puts the header at the margin and the text below it:
// so the page has the header at its margin, the header as high as the
// distance to the text, as LibreOffice reads the page of Word.
func writePageLayout(x *xmlx.Writer, d *model.Document, graphics *odf.Graphics) {
	p := d.Page.Resolved()
	m := p.Margins.Value
	headers, footers := hasAny(d.Headers) || d.Watermark != "", hasAny(d.Footers)
	top, bottom := m.Top, m.Bottom
	if headers {
		top = p.HeaderDistance.Value
	}
	if footers {
		bottom = p.FooterDistance.Value
	}
	x.Start("style:page-layout")
	x.Attr("style:name", pageLayoutName)
	x.Start("style:page-layout-properties")
	x.Attr("fo:page-width", odf.Length(p.Width))
	x.Attr("fo:page-height", odf.Length(p.Height))
	if p.Width > p.Height {
		x.Attr("style:print-orientation", "landscape")
	} else {
		x.Attr("style:print-orientation", "portrait")
	}
	x.Attr("fo:margin-top", odf.Length(top))
	x.Attr("fo:margin-bottom", odf.Length(bottom))
	x.Attr("fo:margin-left", odf.Length(m.Left))
	x.Attr("fo:margin-right", odf.Length(m.Right))
	if background := odf.FillPaint(&d.Background); d.Background.HasFill {
		graphics.WriteFill(x, background)
		x.Attr("draw:background-size", "full")
		graphics.WriteLinks(x, background)
	}
	if p.Columns > 1 {
		x.Start("style:columns")
		x.AttrInt("fo:column-count", int64(p.Columns))
		x.Attr("fo:column-gap", odf.Length(p.ColumnGap.Value))
		x.End()
	}
	x.End()
	for _, room := range []struct {
		name   string
		on     bool
		height int64
		margin string
	}{
		{"style:header-style", headers, m.Top - p.HeaderDistance.Value, "fo:margin-bottom"},
		{"style:footer-style", footers, m.Bottom - p.FooterDistance.Value, "fo:margin-top"},
	} {
		x.Start(room.name)
		if room.on {
			x.Start("style:header-footer-properties")
			x.Attr("fo:min-height", odf.Length(room.height))
			x.Attr(room.margin, odf.Length(max(0, room.height-headerContent)))
			x.Attr("style:dynamic-spacing", "true")
			x.End()
		}
		x.End()
	}
	x.End()
}

func hasAny(hfs [model.HeaderKinds]*model.HeaderFooter) bool {
	for _, hf := range hfs {
		if hf != nil {
			return true
		}
	}
	return false
}

// writeMasterPage writes the master page of every page: its headers and
// footers, of all pages, of the even pages, as ODF calls the left ones,
// and of the first page, each empty where the pages of its kind have none
// of their own but a footer, or a header; the watermark in each header.
func writeMasterPage(x *xmlx.Writer, d *model.Document, heads *text) {
	x.Start("style:master-page")
	x.Attr("style:name", "Standard")
	x.Attr("style:page-layout-name", pageLayoutName)
	n := 0
	for _, part := range []struct {
		hfs     [model.HeaderKinds]*model.HeaderFooter
		names   [model.HeaderKinds]string
		headers bool
	}{
		{d.Headers, [...]string{"style:header", "style:header-first", "style:header-left"}, true},
		{d.Footers, [...]string{"style:footer", "style:footer-first", "style:footer-left"}, false},
	} {
		watermark := part.headers && d.Watermark != ""
		if !hasAny(part.hfs) && !watermark {
			continue
		}
		// ODF orders them all, left, first.
		for _, kind := range []model.HeaderKind{model.AllPages, model.EvenPages, model.FirstPage} {
			if kind != model.AllPages && !d.HasHeaders(kind) {
				continue
			}
			x.Start(part.names[kind])
			var blocks []model.Block
			if hf := part.hfs[kind]; hf != nil {
				blocks = hf.Body
			}
			var lead func()
			if watermark {
				n++
				i := n
				lead = func() { writeWatermark(x, d, i) }
			}
			// The watermark goes in the first paragraph, be it in a table,
			// so as not to make the header higher.
			if lead != nil && !hasParagraph(blocks) {
				heads.writeParagraph(x, &model.Paragraph{}, lead)
				lead = nil
			}
			heads.writeBlocks(x, blocks, lead)
			// Word ends a header or a footer with a paragraph, which makes
			// it a line higher after a table: so does this one. LibreOffice
			// shows none on any page when one of them holds nothing.
			last := false
			if n := len(blocks); n > 0 {
				_, last = blocks[n-1].(*model.Table)
			}
			if last || len(blocks) == 0 && !watermark {
				heads.writeParagraph(x, &model.Paragraph{}, nil)
			}
			x.End()
		}
	}
	x.End()
}

// hasParagraph reports whether blocks hold a paragraph, be it in a table.
func hasParagraph(blocks []model.Block) bool {
	found := false
	model.BlockParagraphs(blocks, func(*model.Paragraph) { found = true })
	return found
}

// writeWatermarkStyles writes the styles of the watermark: its shape,
// behind the text in the middle of the page, light gray at half opacity,
// and its text, which the shape stretches.
func writeWatermarkStyles(x *xmlx.Writer, d *model.Document) {
	w, h := d.WatermarkSize()
	x.Start("style:style")
	x.Attr("style:name", watermarkStyle)
	x.Attr("style:family", "graphic")
	x.Start("style:graphic-properties")
	x.Attr("draw:stroke", "none")
	x.Attr("draw:fill", "solid")
	x.Attr("draw:fill-color", "#c0c0c0")
	x.Attr("draw:opacity", "50%")
	x.Attr("draw:auto-grow-height", "false")
	x.Attr("draw:auto-grow-width", "false")
	x.Attr("fo:min-height", odf.Length(h))
	x.Attr("fo:min-width", odf.Length(w))
	x.Attr("style:run-through", "background")
	x.Attr("style:wrap", "run-through")
	x.Attr("style:number-wrapped-paragraphs", "no-limit")
	x.Attr("style:vertical-pos", "middle")
	x.Attr("style:vertical-rel", "page-content")
	x.Attr("style:horizontal-pos", "center")
	x.Attr("style:horizontal-rel", "page-content")
	x.Attr("style:flow-with-text", "false")
	x.End()
	x.End()
	x.Start("style:style")
	x.Attr("style:name", watermarkText)
	x.Attr("style:family", "paragraph")
	x.Start("style:text-properties")
	x.Attr("style:font-name", "Calibri")
	x.Attr("fo:font-size", "1pt")
	x.End()
	x.End()
}

// writeWatermark writes the watermark of d, the n-th shape of its kind,
// anchored to a character of the paragraph of a header: WordArt turned 45
// degrees up, its middle in the middle of the text area, which its style
// keeps it at.
func writeWatermark(x *xmlx.Writer, d *model.Document, n int) {
	w, h := d.WatermarkSize()
	p := d.Page.Resolved()
	m := p.Margins.Value
	// The shape turns about its top left corner, then moves.
	c := math.Sqrt2 / 2
	cx, cy := (float64(w)+float64(h))*c/2, (float64(h)-float64(w))*c/2
	tx := float64(p.Width-m.Left-m.Right)/2 - cx
	ty := float64(p.Height-m.Top-m.Bottom)/2 - cy
	cm := func(emu float64) string {
		return strconv.FormatFloat(math.Round(emu/(model.Millimeter/1000))/10000, 'f', -1, 64) + "cm"
	}
	x.Start("draw:custom-shape")
	x.Attr("text:anchor-type", "char")
	x.Attr("draw:z-index", "0")
	x.Attr("draw:name", "PowerPlusWaterMarkObject"+strconv.Itoa(n))
	x.Attr("draw:style-name", watermarkStyle)
	x.Attr("svg:width", odf.Length(w))
	x.Attr("svg:height", odf.Length(h))
	x.Attr("draw:transform", "rotate ("+strconv.FormatFloat(math.Pi/4, 'f', -1, 64)+") translate ("+cm(tx)+" "+cm(ty)+")")
	x.Start("text:p")
	x.Attr("text:style-name", watermarkText)
	x.Text(d.Watermark)
	x.End()
	x.Raw(watermarkGeometry)
	x.End()
}
