package odp

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The notes page, as PowerPoint makes it: 7.5 by 10 inches, the slide in
// the box of the thumbnail, the notes below it.
const (
	notesWidth, notesHeight = 6858000, 9144000
	thumbX, thumbY          = 685800, 1143000
	thumbWidth, thumbHeight = 5486400, 3086100
	notesX, notesY          = 685800, 4400550
	notesBoxW, notesBoxH    = 5486400, 3600450
	notesPaper              = "PM2"
	// notesSuffix ends the name of the presentation style of the notes of a master
	// page, which LibreOffice takes them from.
	notesSuffix = "-notes"
)

// pageLook is what the style of a page sets: whether the slide show skips it, whether it
// is bare, without the shapes of its master page, or that page has a footer, which it
// does not show; and its background.
type pageLook struct {
	hidden, bare, footers bool
	background            odf.Paint
}

// pageStyles names the styles of the pages that set their own look, prefix and dp1,
// dp2..., one for each look.
type pageStyles struct {
	prefix string
	names  map[pageLook]string
	order  []pageLook
}

// add returns the name of the style of a page of look l, "" for one that sets nothing.
func (ps *pageStyles) add(l pageLook) string {
	if l == (pageLook{}) {
		return ""
	}
	if ps.names[l] == "" {
		ps.order = append(ps.order, l)
		ps.names[l] = ps.prefix + "dp" + strconv.Itoa(len(ps.order))
	}
	return ps.names[l]
}

// writeNotesStyle writes the style of the notes of the slides of pg: 12 points as in
// PowerPoint, in the color of Impress, on the white page it shows them on.
func (pg *masterPage) writeNotesStyle(x *xmlx.Writer) {
	x.Start("style:style")
	pg.writeName(x, notesSuffix)
	x.Attr("style:family", "presentation")
	x.Raw(`<style:graphic-properties draw:stroke="none" draw:fill="none"/>` +
		`<style:text-properties style:use-window-font-color="true" fo:font-size="12pt" style:font-size-asian="12pt" style:font-size-complex="12pt"/>`)
	x.End()
}

// write writes the styles, their backgrounds the fills that graphics keeps.
func (ps *pageStyles) write(x *xmlx.Writer, graphics *odf.Graphics) {
	for _, l := range ps.order {
		x.Start("style:style")
		x.Attr("style:name", ps.names[l])
		x.Attr("style:family", "drawing-page")
		x.Start("style:drawing-page-properties")
		if l.hidden {
			x.Attr("presentation:visibility", "hidden")
		}
		if l.footers {
			for _, shown := range []string{"footer", "page-number", "date-time"} {
				x.Attr("presentation:display-"+shown, "false")
			}
		}
		if ps.prefix == "" && l != (pageLook{hidden: l.hidden}) {
			x.Attr("presentation:background-visible", "true")
			x.Attr("presentation:background-objects-visible", strconv.FormatBool(!l.bare))
		}
		if l.background != (odf.Paint{}) {
			graphics.WriteFill(x, l.background)
			graphics.WriteLinks(x, l.background)
		}
		x.End()
		x.End()
	}
}

// thumbnail returns the frame of the picture of a slide of p on its notes
// page: in the box of PowerPoint, as large as the slide lets it, centered.
func thumbnail(p *model.Presentation) model.Rect {
	w, h := p.SlideSize()
	tw, th := int64(thumbWidth), int64(thumbWidth)*h/w
	if th > thumbHeight {
		tw, th = int64(thumbHeight)*w/h, thumbHeight
	}
	return model.Rect{X: thumbX + (thumbWidth-tw)/2, Y: thumbY + (thumbHeight-th)/2, Width: tw, Height: th}
}

// writeNotesPaper writes the page layout of the notes pages.
func writeNotesPaper(x *xmlx.Writer) {
	x.Raw(`<style:page-layout style:name="` + notesPaper + `"><style:page-layout-properties fo:margin-top="0cm" fo:margin-bottom="0cm" fo:margin-left="0cm" fo:margin-right="0cm" ` +
		`fo:page-width="` + odf.Length(notesWidth) + `" fo:page-height="` + odf.Length(notesHeight) + `" style:print-orientation="portrait"/></style:page-layout>`)
}

// writeNotesMaster writes the notes page of the master page pg: the thumbnail and the
// frame of the notes, which the notes of each slide take.
func (d *deck) writeNotesMaster(x *xmlx.Writer, pg *masterPage) {
	x.Start("presentation:notes")
	x.Attr("style:page-layout-name", notesPaper)
	d.writeThumbnail(x, 0)
	writeNotesFrame(x, pg, nil)
	x.End()
}

func (d *deck) writeThumbnail(x *xmlx.Writer, page int) {
	f := thumbnail(d.Presentation)
	x.Start("draw:page-thumbnail")
	x.Attr("draw:layer", "layout")
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Attr("svg:x", odf.Length(f.X))
	x.Attr("svg:y", odf.Length(f.Y))
	if page > 0 {
		x.Attr("draw:page-number", strconv.Itoa(page))
	}
	x.Attr("presentation:class", "page")
	x.End()
}

// writeNotesFrame writes the frame of the notes of pg, or of one of its slides, holding
// write, or an empty placeholder when write is nil.
func writeNotesFrame(x *xmlx.Writer, pg *masterPage, write func()) {
	x.Start("draw:frame")
	x.Attr("presentation:style-name", pg.style+notesSuffix)
	x.Attr("draw:layer", "layout")
	x.Attr("svg:width", odf.Length(notesBoxW))
	x.Attr("svg:height", odf.Length(notesBoxH))
	x.Attr("svg:x", odf.Length(notesX))
	x.Attr("svg:y", odf.Length(notesY))
	x.Attr("presentation:class", "notes")
	if write == nil {
		x.Attr("presentation:placeholder", "true")
	}
	x.Start("draw:text-box")
	if write != nil {
		write()
	}
	x.End()
	x.End()
}

// writeNotes writes the notes page of the i-th slide, s: the picture of the slide, then
// its notes.
func (d *deck) writeNotes(x *xmlx.Writer, s *model.Slide, i int) {
	x.Start("presentation:notes")
	d.writeThumbnail(x, i)
	writeNotesFrame(x, d.content.sheets[i-1].on, func() { d.content.text.WriteText(x, s.Notes) })
	x.End()
}
