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
	return odf.Write(w, odf.MediaText, append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, d, ls) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, d) })},
		odf.MetaPart(&d.Meta),
	}, ls.parts()...))
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the formats and the lists of the document, then its body, the headings
// as text:h, the list items in text:list.
func writeContent(x *xmlx.Writer, d *model.Document, ls *lists) {
	styles := odf.NewStyles(odf.StyleName(model.NormalStyle))
	for _, b := range d.Body {
		if p, ok := b.(*model.Paragraph); ok {
			styles.Add(p)
		}
	}
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:fo", odf.NSFO)
	x.Attr("xmlns:svg", odf.NSSVG)
	x.Attr("xmlns:xlink", odf.NSXLink)
	if len(ls.order) > 0 {
		x.Attr("xmlns:loext", nsLoext)
	}
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	styles.WriteStyles(x)
	ls.write(x)
	x.End()
	x.Start("office:body")
	x.Start("office:text")
	lw := &listWriter{x: x, ls: ls, ids: map[*model.List]string{}}
	for _, b := range d.Body {
		p, ok := b.(*model.Paragraph)
		if !ok {
			continue
		}
		if p.List != nil {
			lw.open(p)
		} else {
			lw.close()
		}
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
		styles.WriteRuns(x, p.Runs)
		x.End()
	}
	lw.close()
	x.End()
	x.End()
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
