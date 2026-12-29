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
	notesLayout             = "PM2"
	// notesStyle is the presentation style of the notes of the master
	// Default, which LibreOffice takes them from: 12 points, as in
	// PowerPoint.
	notesStyle = "Default-notes"
)

// pageLook is what the style of a slide sets: whether the slide show skips
// it, and its background.
type pageLook struct {
	hidden     bool
	background odf.Paint
}

// pageStyles names the styles of the slides that set their own look,
// dp1..., one per look.
type pageStyles struct {
	looks map[*model.Slide]pageLook
	names map[pageLook]string
	order []pageLook
}

func pageStylesOf(p *model.Presentation) *pageStyles {
	ps := &pageStyles{looks: map[*model.Slide]pageLook{}, names: map[pageLook]string{}}
	for _, s := range p.Slides {
		l := pageLook{hidden: s.Hidden, background: odf.FillPaint(&s.Background)}
		if l == (pageLook{}) {
			continue
		}
		ps.looks[s] = l
		if ps.names[l] == "" {
			ps.order = append(ps.order, l)
			ps.names[l] = "dp" + strconv.Itoa(len(ps.order))
		}
	}
	return ps
}

// masterStyle is the style of the master Default.
const masterStyle = "Mdp1"

// writeMasterStyle writes the style of the master, whose background is the
// color background.
func writeMasterStyle(x *xmlx.Writer, background model.Color) {
	x.Start("style:style")
	x.Attr("style:name", masterStyle)
	x.Attr("style:family", "drawing-page")
	x.Start("style:drawing-page-properties")
	x.Attr("draw:fill", "solid")
	x.Attr("draw:fill-color", odf.Color(background))
	odf.WriteLink(x, "fill", background)
	x.End()
	x.End()
}

// writeNotesStyle writes the style of the notes, in office:styles: their text in
// the color of Impress, on the white page it shows them on.
func writeNotesStyle(x *xmlx.Writer) {
	x.Raw(`<style:style style:name="` + notesStyle + `" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none"/>` +
		`<style:text-properties style:use-window-font-color="true" fo:font-size="12pt" style:font-size-asian="12pt" style:font-size-complex="12pt"/></style:style>`)
}

// write writes the styles of the slides, their backgrounds the fills
// graphics kept.
func (ps *pageStyles) write(x *xmlx.Writer, graphics *odf.Graphics) {
	for _, l := range ps.order {
		x.Start("style:style")
		x.Attr("style:name", ps.names[l])
		x.Attr("style:family", "drawing-page")
		x.Start("style:drawing-page-properties")
		if l.hidden {
			x.Attr("presentation:visibility", "hidden")
		}
		if l.background != (odf.Paint{}) {
			x.Attr("presentation:background-visible", "true")
			x.Attr("presentation:background-objects-visible", "true")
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

// writeNotesPage writes the layout of the notes pages, in the automatic
// styles of styles.xml.
func writeNotesPage(x *xmlx.Writer) {
	x.Raw(`<style:page-layout style:name="` + notesLayout + `"><style:page-layout-properties fo:margin-top="0cm" fo:margin-bottom="0cm" fo:margin-left="0cm" fo:margin-right="0cm" ` +
		`fo:page-width="` + odf.Length(notesWidth) + `" fo:page-height="` + odf.Length(notesHeight) + `" style:print-orientation="portrait"/></style:page-layout>`)
}

// writeNotesMaster writes the notes page of the master: the thumbnail and
// the frame of the notes, which the notes of each slide take.
func writeNotesMaster(x *xmlx.Writer, p *model.Presentation) {
	x.Start("presentation:notes")
	x.Attr("style:page-layout-name", notesLayout)
	writeThumbnail(x, p, 0)
	writeNotesFrame(x, nil)
	x.End()
}

func writeThumbnail(x *xmlx.Writer, p *model.Presentation, page int) {
	f := thumbnail(p)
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

// writeNotesFrame writes the frame of notes, holding write, or an empty
// placeholder when write is nil.
func writeNotesFrame(x *xmlx.Writer, write func()) {
	x.Start("draw:frame")
	x.Attr("presentation:style-name", notesStyle)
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

// writeNotes writes the notes page of slide s, the page-th: the picture of
// the slide, then its notes.
func writeNotes(x *xmlx.Writer, p *model.Presentation, s *model.Slide, page int, styles *odf.Styles) {
	x.Start("presentation:notes")
	writeThumbnail(x, p, page)
	writeNotesFrame(x, func() {
		for _, para := range s.Notes {
			x.Start("text:p")
			if name := styles.Paragraph(para); name != "" {
				x.Attr("text:style-name", name)
			}
			styles.WriteRuns(x, para.Runs)
			x.End()
		}
	})
	x.End()
}
