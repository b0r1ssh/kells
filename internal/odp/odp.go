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
	nsFO  = "urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
	nsSVG = "urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
)

// The size of the slides, 16:9 as PowerPoint makes them: 12192000 by
// 6858000 EMU.
const (
	slideWidth  = 12192000
	slideHeight = 6858000
)

// Write writes p to w as an odp file.
func Write(w io.Writer, p *model.Presentation) error {
	return odf.Write(w, odf.MediaPresentation, []odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, p) })},
		{Name: "styles.xml", Write: odf.XML(writeStyles)},
		odf.MetaPart(&p.Meta),
	})
}

// writeStyles writes styles.xml: the master page of every slide, whose
// page layout gives the size of the slides. LibreOffice takes that size
// only from a styles.xml that has office:styles, be it empty.
func writeStyles(x *xmlx.Writer) {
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
	x.Attr("fo:page-width", odf.Length(slideWidth))
	x.Attr("fo:page-height", odf.Length(slideHeight))
	x.Attr("style:print-orientation", "landscape")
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

// writeContent writes content.xml: the slides, and the style of their text
// boxes, without line nor fill, which keep their size.
func writeContent(x *xmlx.Writer, p *model.Presentation) {
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:svg", nsSVG)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	x.Attr("office:version", odf.Version)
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
	x.End()
	x.Start("office:body")
	x.Start("office:presentation")
	for i, s := range p.Slides {
		x.Start("draw:page")
		x.Attr("draw:name", "page"+strconv.Itoa(i+1))
		x.Attr("draw:master-page-name", "Default")
		for _, sh := range s.Shapes {
			writeTextBox(x, sh)
		}
		x.End()
	}
	x.End()
	x.End()
	x.End()
}

func writeTextBox(x *xmlx.Writer, sh *model.Shape) {
	x.Start("draw:frame")
	x.Attr("draw:style-name", "gr1")
	x.Attr("svg:x", odf.Length(sh.Frame.X))
	x.Attr("svg:y", odf.Length(sh.Frame.Y))
	x.Attr("svg:width", odf.Length(sh.Frame.Width))
	x.Attr("svg:height", odf.Length(sh.Frame.Height))
	x.Start("draw:text-box")
	for _, p := range sh.Paragraphs {
		x.Start("text:p")
		afterSpace := true
		for _, r := range p.Runs {
			afterSpace = odf.WriteText(x, r.Text, afterSpace)
		}
		x.End()
	}
	x.End()
	x.End()
}
