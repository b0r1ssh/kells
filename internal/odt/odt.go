// Package odt writes the documents of LibreOffice Writer: odt.
package odt

import (
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Write writes d to w as an odt file.
func Write(w io.Writer, d *model.Document) error {
	ls := listsOf(d)
	dr := drawingsOf(d)
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, d, ls, dr) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, d) })},
		odf.MetaPart(&d.Meta),
	}, ls.parts()...)
	return odf.Write(w, odf.MediaText, append(parts, dr.parts()...))
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the formats and the lists of the document, then its body, the headings
// as text:h, the list items in text:list.
func writeContent(x *xmlx.Writer, d *model.Document, ls *lists, dr *drawings) {
	styles := odf.NewStyles(odf.StyleName(model.NormalStyle))
	d.Paragraphs(styles.Add)
	tables := tableStylesOf(d)
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:xlink", odf.NSXLink)
	if len(tables.tables) > 0 {
		x.Attr("xmlns:table", odf.NSTable)
	}
	if len(dr.ids) > 0 {
		x.Attr("xmlns:draw", odf.NSDraw)
	}
	if len(ls.order) > 0 {
		x.Attr("xmlns:loext", nsLoext)
	}
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	styles.WriteStyles(x)
	ls.write(x)
	tables.write(x)
	dr.write(x)
	x.End()
	x.Start("office:body")
	x.Start("office:text")
	lw := &listWriter{x: x, ls: ls, ids: map[*model.List]string{}, n: new(int)}
	// para writes p in the lists w writes, which it opens or closes.
	para := func(w *listWriter, p *model.Paragraph) {
		if p.List != nil {
			w.open(p)
		} else {
			w.close()
		}
		writeParagraph(x, d, p, styles, dr)
	}
	cell := func(ps []*model.Paragraph) {
		w := lw.inside()
		for _, p := range ps {
			para(w, p)
		}
		w.close()
	}
	for i, b := range d.Body {
		switch b := b.(type) {
		case *model.Paragraph:
			para(lw, b)
		case *model.Table:
			lw.close()
			tables.writeTable(x, b, cell)
			// As in docx, where Word joins tables that follow each other.
			if i+1 < len(d.Body) {
				if _, ok := d.Body[i+1].(*model.Table); ok {
					x.Raw(`<text:p/>`)
				}
			}
		}
	}
	lw.close()
	x.End()
	x.End()
	x.End()
}

// writeParagraph writes p: a heading as text:h, another paragraph as
// text:p; its text, and its drawings in frames.
func writeParagraph(x *xmlx.Writer, d *model.Document, p *model.Paragraph, styles *odf.Styles, dr *drawings) {
	level := 0
	if p.Style != "" {
		level = d.OutlineLevel(p.Style)
	}
	if level > 0 {
		x.Start("text:h")
		x.Attr("text:outline-level", strconv.Itoa(level))
	} else {
		x.Start("text:p")
	}
	if name := styles.Paragraph(p); name != "" {
		x.Attr("text:style-name", name)
	}
	start := 0 // the first run of text not written
	for i, r := range p.Runs {
		if r.Shape == nil {
			continue
		}
		styles.WriteRuns(x, p.Runs[start:i])
		dr.writeDrawing(x, r.Shape)
		start = i + 1
	}
	styles.WriteRuns(x, p.Runs[start:])
	x.End()
}

// writeStyles writes styles.xml: the fonts of the styles, the defaults of
// the document, then its named styles.
func writeStyles(x *xmlx.Writer, d *model.Document) {
	var fonts odf.Fonts
	fonts.Add(d.DefaultRun)
	for _, s := range d.Styles {
		fonts.Add(s.Run)
	}
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("office:version", odf.Version)
	fonts.Write(x)
	x.Start("office:styles")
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
	odf.WriteTextProperties(x, run)
	x.End()
	for _, s := range d.Styles {
		writeStyle(x, d, s)
	}
	x.End()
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
		odf.WriteTextProperties(x, s.Run)
	}
	x.End()
}
