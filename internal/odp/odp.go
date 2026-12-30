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

// Write writes p to w as an odp file, of one master and one theme, with the
// files p keeps of the odp file it was read from.
func (Codec) Write(w io.Writer, p *model.Presentation, _ codec.Options) error {
	p = p.InOneTheme()
	pics := picturesOf(p)
	graphics := newGraphicStyles(p, pics)
	pages := pageStylesOf(p)
	tables := tableStylesOf(p)
	parts := append([]odf.Part{
		{Name: "content.xml", Write: odf.XML(func(x *xmlx.Writer) { writeContent(x, p, graphics, pics, pages, tables) })},
		{Name: "styles.xml", Write: odf.XML(func(x *xmlx.Writer) { writeStyles(x, p, graphics, tables.templates) })},
		odf.MetaPart(&p.Meta),
	}, pics.Parts()...)
	parts = append(parts, odf.Kept(p.Original, formatName, parts)...)
	return odf.Write(w, odf.MediaPresentation, odf.WithModifyPassword(parts, model.ODFHash(p.ModifyPassword)))
}

// writeStyles writes styles.xml: the markers, dashes, gradients and
// pictures of the fills of shapes and backgrounds, the templates of the table
// styles, then the master page of every slide, whose page layout gives the
// size of the slides, with its notes page. LibreOffice takes that size only
// from a styles.xml that has office:styles, be it empty.
func writeStyles(x *xmlx.Writer, p *model.Presentation, graphics *odf.Graphics, templates []*template) {
	notes := p.HasNotes()
	x.Start("office:document-styles")
	x.Attr("xmlns:office", odf.NSOffice)
	x.Attr("xmlns:style", odf.NSStyle)
	x.Attr("xmlns:fo", nsFO)
	x.Attr("xmlns:draw", odf.NSDraw)
	x.Attr("xmlns:svg", nsSVG)
	x.Attr("xmlns:text", odf.NSText)
	x.Attr("xmlns:presentation", odf.NSPresentation)
	if odf.FillImaged(graphics) {
		x.Attr("xmlns:xlink", odf.NSXLink)
	}
	if len(templates) > 0 {
		x.Attr("xmlns:table", odf.NSTable)
	}
	x.Attr("xmlns:loext", odf.NSLoext)
	x.Attr("office:version", odf.Version)
	fonts := odf.Fonts{Theme: p.Theme}
	for _, tt := range templates {
		for i := range tt.looks {
			fonts.Add(tt.looks[i].Run)
		}
	}
	fonts.Write(x)
	x.Start("office:styles")
	odf.WriteDrawStyles(x, graphics)
	writeTemplates(x, p.Theme, templates)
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
	writeMasterStyle(x, p.Theme.At(model.Background1))
	x.End()
	x.Start("office:master-styles")
	x.Start("style:master-page")
	x.Attr("style:name", "Default")
	x.Attr("style:page-layout-name", "PM1")
	x.Attr("draw:style-name", masterStyle)
	odf.WriteTheme(x, p.Theme)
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
func writeContent(x *xmlx.Writer, p *model.Presentation, graphics *odf.Graphics, pics *odf.Pictures, pages *pageStyles, tables *tableStyles) {
	styles := odf.NewStyles(p.Theme, "")
	for _, s := range p.Slides {
		for _, para := range s.Notes {
			styles.Add(para)
		}
		for sh := range model.AllShapes(s.Shapes) {
			for _, para := range sh.Paragraphs {
				styles.Add(placeholderParagraph(sh, s.Layout, model.ShapeParagraph(sh, para)))
			}
			if sh.Table != nil {
				for _, row := range tables.tables[sh.Table].Cells {
					for _, c := range row {
						for _, para := range c.Paragraphs {
							styles.Add(para)
						}
					}
				}
			}
		}
	}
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
	x.Attr("xmlns:script", odf.NSScript)
	x.Attr("xmlns:dom", odf.NSDOM)
	x.Attr("xmlns:loext", odf.NSLoext)
	if !tables.empty() {
		x.Attr("xmlns:table", odf.NSTable)
	}
	if graphics.Extruded() {
		x.Attr("xmlns:dr3d", odf.NSDR3D)
	}
	x.Attr("office:version", odf.Version)
	styles.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	graphics.Write(x)
	// The name of the page of each slide, which a click goes to.
	pageNames := make(map[*model.Slide]string, len(p.Slides))
	for i, s := range p.Slides {
		pageNames[s] = "page" + strconv.Itoa(i+1)
	}
	tables.write(x, p.Theme)
	pages.write(x, graphics)
	placeholders.write(x, graphics)
	if _, content := layoutsUsed(p); content {
		writeBullets(x, p.Theme.At(model.Text1))
	}
	styles.WriteStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:presentation")
	for i, s := range p.Slides {
		x.Start("draw:page")
		x.Attr("draw:name", pageNames[s])
		if l, ok := pages.looks[s]; ok {
			x.Attr("draw:style-name", pages.names[l])
		}
		x.Attr("draw:master-page-name", "Default")
		if s.Layout != model.BlankLayout {
			x.Attr("presentation:presentation-page-layout-name", pageLayoutNames[s.Layout])
		}
		events := func(sh *model.Shape) func() {
			return func() { writeEvents(x, sh.Action, pageNames) }
		}
		ids := odf.ConnectionIDs(s.Shapes, "s"+strconv.Itoa(i+1)+"c")
		writeShapes(x, s.Shapes, 0, 0, ids, func(sh *model.Shape) {
			switch {
			case sh.Kind == model.TableShape:
				if sh.Table != nil {
					tables.writeTable(x, sh, styles, graphics, events(sh))
				}
			case sh.Placeholder != model.NoPlaceholder:
				writePlaceholder(x, sh, s.Layout, styles, placeholders, ids, events(sh))
			default:
				writeShape(x, sh, styles, graphics, pics, ids, events(sh))
			}
		}, events, 0)
		if len(s.Notes) > 0 {
			writeNotes(x, p, s, i+1, styles)
		}
		x.End()
	}
	x.End()
	x.End()
	x.End()
}

// writeShapes writes shapes, moved by dx across and dy down to their place
// on the page, write writing each, those of a group in a draw:g, with its
// alternative text and the events events writes, from its top left corner.
func writeShapes(x *xmlx.Writer, shapes []*model.Shape, dx, dy int64, ids map[*model.Shape]string, write func(sh *model.Shape), events func(sh *model.Shape) func(), depth int) {
	for _, sh := range shapes {
		if sh.Kind == model.GroupShape {
			if depth < model.MaxGroupDepth {
				x.Start("draw:g")
				odf.WriteHidden(x, sh)
				odf.WriteDesc(x, sh)
				events(sh)()
				writeShapes(x, sh.Shapes, dx+sh.Frame.X, dy+sh.Frame.Y, ids, write, events, depth+1)
				x.End()
			}
			continue
		}
		if dx != 0 || dy != 0 {
			moved := *sh
			moved.Frame.X += dx
			moved.Frame.Y += dy
			if id, ok := ids[sh]; ok {
				ids[&moved] = id // the shape moved keeps the ID of the shape
			}
			sh = &moved
		}
		write(sh)
	}
}

// writeShape writes sh: a picture as a draw:frame holding a draw:image,
// with its alternative text, the other shapes as odf.WriteShape writes
// them, their paragraphs centered and white in a rectangle and an ellipse;
// events writes its event listeners.
func writeShape(x *xmlx.Writer, sh *model.Shape, styles *odf.Styles, graphics *odf.Graphics, pics *odf.Pictures, ids map[*model.Shape]string, events func()) {
	if sh.Kind != model.PictureShape {
		odf.WriteShape(x, sh, graphics.Name(sh), nil, events, true, odf.DrawUnit, ids, func() {
			for _, p := range sh.Paragraphs {
				p = model.ShapeParagraph(sh, p)
				x.Start("text:p")
				if name := styles.Paragraph(p); name != "" {
					x.Attr("text:style-name", name)
				}
				styles.WriteRuns(x, p.Runs)
				x.End()
			}
		})
		return
	}
	href := pics.Href(sh)
	if href == "" {
		return
	}
	f := sh.Frame
	x.Start("draw:frame")
	x.Attr("draw:style-name", graphics.Name(sh))
	odf.WriteHidden(x, sh)
	odf.WriteID(x, sh, ids)
	odf.WritePosition(x, f, odf.PictureRotation(sh))
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Start("draw:image")
	x.Attr("xlink:href", href)
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:show", "embed")
	x.Attr("xlink:actuate", "onLoad")
	x.End()
	events()
	odf.WriteDesc(x, sh) // a frame has its events and its description after its content
	x.End()
}
