// Package odt writes and reads the documents of LibreOffice Writer: odt.
package odt

import (
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names odt in the parts a document keeps of its file.
const formatName = "odt"

// Codec reads and writes odt files: see [codec.Codec].
type Codec struct{}

// Write writes d to w as an odt file, with the files d keeps of the odt
// file it was read from. Its tables of a style are drawn: Writer shows the
// template of a table only once it applies it, which it then does to all of
// its cells, over what they set.
func (Codec) Write(w io.Writer, d *model.Document, _ codec.Options) error {
	d = d.Drawn()
	sh := newShared(d)
	body := newText(d, d.Body, false, sh)
	heads := newText(d, headerBlocks(d), true, sh)
	body.dr.graphics.AddFill(&d.Background) // which the page layout fills with
	markers := []*odf.Graphics{body.dr.graphics, heads.dr.graphics}
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, d, body) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, d, heads, markers) })},
		odf.MetaPart(&d.Meta),
	}, sh.parts()...)
	parts = append(parts, odf.Kept(d.Original, formatName, parts)...)
	return odf.Write(w, odf.MediaText, odf.WithModifyPassword(parts, model.ODFHash(d.ModifyPassword)))
}

// text is what writing the blocks of one file needs, content.xml for the
// body, styles.xml for the headers and footers: the automatic styles of
// their paragraphs and runs, tables, frames and lists.
type text struct {
	d      *model.Document
	styles *odf.Styles
	tables *tableStyles
	dr     *drawings
	ls     *lists
	ids    map[*model.List]string // the xml:id of the last piece of each list
	n      *int                   // the pieces of lists written
	// Named is whether every paragraph names its style, Standard at least:
	// in headers, footers and drawings, LibreOffice gives those that name
	// none a style of its own.
	named bool
	// hidden is whether the text is that of a hidden shape, which LibreOffice
	// shows unless it is hidden too.
	hidden bool
}

// newText names the styles of blocks: those of the body, with every list
// of d, or those of the headers and footers, with names of their own, as
// LibreOffice names them, apart from those of content.xml.
func newText(d *model.Document, blocks []model.Block, headers bool, sh *shared) *text {
	styles, prefix := odf.NewStyles(d.Theme, odf.StyleName(model.NormalStyle)).WithFields(), ""
	if headers {
		styles, prefix = styles.ForHeaders(), "M"
	}
	model.BlockParagraphs(blocks, styles.Add)
	model.Drawings(blocks, func(sh *model.Shape) {
		if sh.Hidden {
			styles.AddHidden()
		}
		for _, p := range sh.Paragraphs {
			styles.Add(model.ShapeParagraph(sh, p)) // as odf.WriteShape writes it
		}
	})
	return &text{
		d: d, styles: styles,
		tables: tableStylesOf(blocks, prefix),
		dr:     drawingsOf(blocks, prefix, sh),
		ls:     listsOf(d, blocks, !headers, prefix, sh),
		ids:    map[*model.List]string{}, n: &sh.lists,
		named: headers,
	}
}

// writeNamespaces declares the namespaces the text uses, beyond those of
// every file.
func (t *text) writeNamespaces(x *xmlx.Writer) {
	if len(t.tables.tables) > 0 {
		x.Attr("xmlns:table", odf.NSTable)
	}
	if len(t.dr.ids) > 0 {
		x.Attr("xmlns:draw", odf.NSDraw)
	}
	if t.dr.graphics.Extruded() {
		x.Attr("xmlns:dr3d", odf.NSDR3D)
	}
}

// writeStyles writes the automatic styles of the text.
func (t *text) writeStyles(x *xmlx.Writer) {
	t.styles.WriteStyles(x)
	t.ls.write(x)
	t.tables.write(x)
	t.dr.write(x)
}

// writeBlocks writes blocks, the list items in text:list. lead, when not
// nil, writes the first thing of the first paragraph.
func (t *text) writeBlocks(x *xmlx.Writer, blocks []model.Block, lead func()) {
	lw := &listWriter{x: x, ls: t.ls, ids: t.ids, n: t.n}
	// para writes p in the lists w writes, which it opens or closes.
	para := func(w *listWriter, p *model.Paragraph) {
		if p.List != nil {
			w.open(p)
		} else {
			w.close()
		}
		t.writeParagraph(x, p, lead)
		lead = nil
	}
	cell := func(ps []*model.Paragraph) {
		w := lw.inside()
		for _, p := range ps {
			para(w, p)
		}
		w.close()
	}
	for i, b := range blocks {
		switch b := b.(type) {
		case *model.Paragraph:
			para(lw, b)
		case *model.Table:
			lw.close()
			t.tables.writeTable(x, b, cell)
			// As in docx, where Word joins tables that follow each other.
			if i+1 < len(blocks) {
				if _, ok := blocks[i+1].(*model.Table); ok {
					x.Raw(`<text:p/>`)
				}
			}
		}
	}
	lw.close()
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the formats and the lists of the body, then the body, the headings as
// text:h, the list items in text:list.
func writeContent(x *xmlx.Writer, d *model.Document, t *text) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:xlink", odf.NSXLink)
	x.Attr("xmlns:loext", odf.NSLoext)
	t.writeNamespaces(x)
	x.Attr("office:version", odf.Version)
	t.styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	t.writeStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:text")
	t.writeBlocks(x, d.Body, nil)
	x.End()
	x.End()
	x.End()
}

// writeParagraph writes p: a heading as text:h, another paragraph as
// text:p; lead, when not nil, then its text, and its drawings in frames.
func (t *text) writeParagraph(x *xmlx.Writer, p *model.Paragraph, lead func()) {
	level := 0
	if p.Style != "" {
		level = t.d.OutlineLevel(p.Style)
	}
	if level > 0 {
		x.Start("text:h")
		x.Attr("text:outline-level", strconv.Itoa(level))
	} else {
		x.Start("text:p")
	}
	name := t.styles.Paragraph(p)
	if name == "" && t.named {
		name = odf.StyleName(model.NormalStyle)
	}
	if name != "" {
		x.Attr("text:style-name", name)
	}
	mark := t.styles.Mark(p)
	if t.hidden {
		mark = t.styles.Hidden()
	}
	if mark != "" {
		x.Attr("loext:marker-style-name", mark)
	}
	// hide starts the text:span of a hidden text, or drawing.
	hide := func() {
		x.Start("text:span")
		x.Attr("text:style-name", t.styles.Hidden())
	}
	if t.hidden {
		hide()
		defer x.End()
	}
	if lead != nil {
		lead()
	}
	start := 0 // the first run of text not written
	for i, r := range p.Runs {
		if r.Shape == nil {
			continue
		}
		t.styles.WriteRuns(x, p.Runs[start:i])
		if inHiddenText(r.Shape) {
			hide()
		}
		t.dr.writeDrawing(x, r.Shape, func(sh *model.Shape, hidden bool) {
			shown := make([]model.Block, len(sh.Paragraphs))
			for j, q := range sh.Paragraphs {
				shown[j] = model.ShapeParagraph(sh, q)
			}
			held := *t
			held.named, held.hidden = true, hidden
			held.writeBlocks(x, shown, nil)
		})
		if inHiddenText(r.Shape) {
			x.End()
		}
		start = i + 1
	}
	t.styles.WriteRuns(x, p.Runs[start:])
	x.End()
}

func writeStyle(x *xmlx.Writer, d *model.Document, s *model.Style) {
	x.Start("style:style")
	name := odf.StyleName(s.Name)
	x.Attr("style:name", name)
	// Normal is the Standard style LibreOffice builds in, which keeps the
	// name it shows.
	if name != s.Name && s.Name != model.NormalStyle {
		x.Attr("style:display-name", s.Name)
	}
	if s.Kind == model.CharacterStyle {
		x.Attr("style:family", "text")
	} else {
		x.Attr("style:family", "paragraph")
	}
	if s.BasedOn != "" && d.Style(s.BasedOn, s.Kind) != nil {
		x.Attr("style:parent-style-name", odf.StyleName(s.BasedOn))
	}
	if s.Next != "" && d.Style(s.Next, model.ParagraphStyle) != nil {
		x.Attr("style:next-style-name", odf.StyleName(s.Next))
	}
	if s.Outline > 0 {
		x.Attr("style:default-outline-level", strconv.Itoa(s.Outline))
	}
	if s.Kind == model.ParagraphStyle && s.Paragraph != (model.ParagraphFormat{}) {
		odf.WriteParagraphProperties(x, s.Paragraph)
	}
	if s.Run != (model.RunFormat{}) {
		odf.WriteTextProperties(x, d.Theme, s.Run)
	}
	x.End()
}
