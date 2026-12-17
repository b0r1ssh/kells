// Package odp writes the presentations of LibreOffice Impress: odp.
package odp

import (
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsFO  = odf.NSFO
	nsSVG = odf.NSSVG
)

// Write writes p to w as an odp file.
func Write(w io.Writer, p *model.Presentation) error {
	return odf.Write(w, odf.MediaPresentation, []odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, p) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, p) })},
		odf.MetaPart(&p.Meta),
	})
}

// writeStyles writes styles.xml: the master page of every slide, whose
// page layout gives the size of the slides. LibreOffice takes that size
// only from a styles.xml that has office:styles, be it empty.
func writeStyles(x *xmlx.Writer, p *model.Presentation) {
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:fo", nsFO)
	x.Attr("office:version", odf.Version)
	x.Start("office:styles")
	x.End()
	x.Start("office:automatic-styles")
	x.Start("style:page-layout")
	x.Attr("style:name", "PM1")
	x.Start("style:page-layout-properties")
	for _, m := range []string{"fo:margin-top", "fo:margin-bottom", "fo:margin-left", "fo:margin-right"} {
		x.Attr(m, "0cm")
	}
	w, h := p.SlideSize()
	x.Attr("fo:page-width", odf.Length(w))
	x.Attr("fo:page-height", odf.Length(h))
	if w >= h {
		x.Attr("style:print-orientation", "landscape")
	} else {
		x.Attr("style:print-orientation", "portrait")
	}
	x.End()
	x.End()
	x.End()
	x.Start("office:master-styles")
	x.Start("style:master-page")
	x.Attr("style:name", "Default")
	x.Attr("style:page-layout-name", "PM1")
	x.End()
	x.End()
	x.End()
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the text, the style of the text boxes, without line nor fill, which keep
// their size, and the slides.
func writeContent(x *xmlx.Writer, p *model.Presentation) {
	styles := odf.NewStyles("")
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			for _, para := range sh.Paragraphs {
				styles.Add(para)
			}
		}
	}
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:svg", nsSVG)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	x.Attr("xmlns:fo", nsFO)
	x.Attr("xmlns:xlink", odf.NSXLink)
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	x.Start("style:style")
	x.Attr("style:name", "gr1")
	x.Attr("style:family", "graphic")
	x.Start("style:graphic-properties")
	x.Attr("draw:stroke", "none")
	x.Attr("draw:fill", "none")
	x.Attr("draw:auto-grow-height", "false")
	x.Attr("draw:auto-grow-width", "false")
	x.End()
	x.End()
	styles.WriteStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:presentation")
	for i, s := range p.Slides {
		x.Start("draw:page")
		x.Attr("draw:name", "page"+strconv.Itoa(i+1))
		x.Attr("draw:master-page-name", "Default")
		for _, sh := range s.Shapes {
			writeTextBox(x, sh, styles)
		}
		x.End()
	}
	x.End()
	x.End()
	x.End()
}

func writeTextBox(x *xmlx.Writer, sh *model.Shape, styles *odf.Styles) {
	x.Start("draw:frame")
	x.Attr("draw:style-name", "gr1")
	x.Attr("svg:x", odf.Length(sh.Frame.X))
	x.Attr("svg:y", odf.Length(sh.Frame.Y))
	x.Attr("svg:width", odf.Length(sh.Frame.Width))
	x.Attr("svg:height", odf.Length(sh.Frame.Height))
	x.Start("draw:text-box")
	for _, p := range sh.Paragraphs {
		x.Start("text:p")
		if name := styles.Paragraph(p); name != "" {
			x.Attr("text:style-name", name)
		}
		styles.WriteRuns(x, p.Runs)
		x.End()
	}
	x.End()
	x.End()
}
