// Package odp writes and reads the presentations of LibreOffice Impress: odp.
package odp

import (
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsFO  = odf.NSFO
	nsSVG = odf.NSSVG
)

// formatName names odp in the parts a presentation keeps of its file.
const formatName = "odp"

// Codec reads and writes odp files: see [codec.Codec].
type Codec struct{}

// Write writes p to w as an odp file, with the files p keeps of the odp
// file it was read from.
func (Codec) Write(w io.Writer, p *model.Presentation, _ codec.Options) error {
	graphics := newGraphicStyles(p)
	pics := picturesOf(p)
	pages := pageStylesOf(p, pics)
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, p, graphics, pics, pages) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, p, graphics, pages) })},
		odf.MetaPart(&p.Meta),
	}, pics.parts()...)
	parts = append(parts, odf.Kept(p.Original, formatName, parts)...)
	return odf.Write(w, odf.MediaPresentation, odf.WithModifyPassword(parts, model.ODFHash(p.ModifyPassword)))
}

// writeStyles writes styles.xml: the markers of the lines and the pictures
// of the backgrounds, then the master page of every slide, whose page
// layout gives the size of the slides, with its notes page. LibreOffice
// takes that size only from a styles.xml that has office:styles, be it
// empty.
func writeStyles(x *xmlx.Writer, p *model.Presentation, graphics *graphicStyles, pages *pageStyles) {
	notes := p.HasNotes()
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:fo", nsFO)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:svg", nsSVG)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	if len(pages.fills) > 0 {
		x.Attr("xmlns:xlink", odf.NSXLink)
	}
	x.Attr("office:version", odf.Version)
	x.Start("office:styles")
	graphics.writeMarkers(x)
	pages.writeFills(x)
	if notes {
		writeNotesStyle(x)
	}
	writeThemeStyles(x, p)
	writePageLayouts(x, p)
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
	if notes {
		writeNotesPage(x)
	}
	x.End()
	x.Start("office:master-styles")
	x.Start("style:master-page")
	x.Attr("style:name", "Default")
	x.Attr("style:page-layout-name", "PM1")
	if title, content := layoutsUsed(p); title || content {
		writeMasterPlaceholders(x, p)
	}
	if notes {
		writeNotesMaster(x, p)
	}
	x.End()
	x.End()
	x.End()
}

// writeContent writes content.xml: the fonts and the automatic styles of
// the text, the graphic styles of the shapes, one per distinct look, and
// the slides.
func writeContent(x *xmlx.Writer, p *model.Presentation, graphics *graphicStyles, pics *pictures, pages *pageStyles) {
	styles := odf.NewStyles("")
	for _, s := range p.Slides {
		for _, para := range s.Notes {
			styles.Add(para)
		}
		for _, sh := range s.Shapes {
			for _, para := range sh.Paragraphs {
				styles.Add(placeholderParagraph(sh, s.Layout, shapeParagraph(sh, para)))
			}
			if sh.Table != nil {
				for _, row := range sh.Table.Cells {
					for _, c := range row {
						for _, para := range c.Paragraphs {
							styles.Add(para)
						}
					}
				}
			}
		}
	}
	tables := tableStylesOf(p)
	placeholders := placeholderStylesOf(p)
	x.Start("office:document-content")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:svg", nsSVG)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	x.Attr("xmlns:fo", nsFO)
	x.Attr("xmlns:xlink", odf.NSXLink)
	if !tables.empty() {
		x.Attr("xmlns:table", odf.NSTable)
		x.Attr("xmlns:loext", odf.NSLoext)
	}
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	graphics.write(x)
	tables.write(x)
	pages.write(x)
	placeholders.write(x)
	if _, content := layoutsUsed(p); content {
		writeBullets(x)
	}
	styles.WriteStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:presentation")
	for i, s := range p.Slides {
		x.Start("draw:page")
		x.Attr("draw:name", "page"+strconv.Itoa(i+1))
		if l, ok := pages.looks[s]; ok {
			x.Attr("draw:style-name", pages.names[l])
		}
		x.Attr("draw:master-page-name", "Default")
		if s.Layout != model.BlankLayout {
			x.Attr("presentation:presentation-page-layout-name", pageLayoutNames[s.Layout])
		}
		for _, sh := range s.Shapes {
			if sh.Kind == model.TableShape {
				if sh.Table != nil {
					tables.writeTable(x, sh, styles, graphics)
				}
				continue
			}
			if sh.Placeholder != model.NoPlaceholder {
				writePlaceholder(x, sh, s.Layout, styles, placeholders)
				continue
			}
			writeShape(x, sh, styles, graphics, pics)
		}
		if len(s.Notes) > 0 {
			writeNotes(x, p, s, i+1, styles)
		}
		x.End()
	}
	x.End()
	x.End()
	x.End()
}

// writeShape writes sh: a text box as a draw:frame holding a
// draw:text-box, a picture as a draw:frame holding a draw:image, a
// rectangle and an ellipse as draw:custom-shape holding their
// paragraphs, centered and white, as LibreOffice writes them, which wraps
// their text, a line as a draw:line between its points; each
// with its alternative text where ODF puts it.
func writeShape(x *xmlx.Writer, sh *model.Shape, styles *odf.Styles, graphics *graphicStyles, pics *pictures) {
	f := sh.Frame
	if sh.Kind == model.LineShape {
		x1, y1, x2, y2 := f.X, f.Y, f.X+f.Width, f.Y+f.Height
		if sh.FlipH {
			x1, x2 = x2, x1
		}
		if sh.FlipV {
			y1, y2 = y2, y1
		}
		x.Start("draw:line")
		x.Attr("draw:style-name", graphics.name(sh))
		x.Attr("svg:x1", odf.Length(x1))
		x.Attr("svg:y1", odf.Length(y1))
		x.Attr("svg:x2", odf.Length(x2))
		x.Attr("svg:y2", odf.Length(y2))
		writeDesc(x, sh)
		x.End()
		return
	}
	href := ""
	if sh.Kind == model.PictureShape {
		if href = pics.href(sh); href == "" {
			return
		}
	}
	element := map[model.ShapeKind]string{
		model.TextBoxShape: "draw:frame", model.RectangleShape: "draw:custom-shape", model.EllipseShape: "draw:custom-shape",
		model.PictureShape: "draw:frame",
	}[sh.Kind]
	x.Start(element)
	x.Attr("draw:style-name", graphics.name(sh))
	x.Attr("svg:x", odf.Length(f.X))
	x.Attr("svg:y", odf.Length(f.Y))
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	switch sh.Kind {
	case model.PictureShape:
		x.Start("draw:image")
		x.Attr("xlink:href", href)
		x.Attr("xlink:type", "simple")
		x.Attr("xlink:show", "embed")
		x.Attr("xlink:actuate", "onLoad")
		x.End()
		writeDesc(x, sh) // a frame has its description after its content
		x.End()
		return
	case model.RectangleShape, model.EllipseShape:
		writeDesc(x, sh) // the other shapes before their text
	case model.TextBoxShape:
		x.Start("draw:text-box")
	}
	for _, p := range sh.Paragraphs {
		p = shapeParagraph(sh, p)
		x.Start("text:p")
		if name := styles.Paragraph(p); name != "" {
			x.Attr("text:style-name", name)
		}
		styles.WriteRuns(x, p.Runs)
		x.End()
	}
	switch sh.Kind {
	case model.TextBoxShape:
		x.End()
		writeDesc(x, sh)
	case model.RectangleShape, model.EllipseShape:
		x.Raw(geometries[sh.Kind])
	}
	x.End()
}

// geometries are the enhanced geometries of the custom shapes of
// rectangles and ellipses, as LibreOffice writes them.
var geometries = map[model.ShapeKind]string{
	model.RectangleShape: `<draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="rectangle" draw:enhanced-path="M 0 0 L 21600 0 21600 21600 0 21600 Z N"/>`,
	model.EllipseShape: `<draw:enhanced-geometry svg:viewBox="0 0 21600 21600" draw:type="ellipse" draw:text-areas="3163 3163 18437 18437" ` +
		`draw:enhanced-path="U 10800 10800 10800 10800 0 360 Z N"/>`,
}
