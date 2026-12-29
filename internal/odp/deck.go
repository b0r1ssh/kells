package odp

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// deck is a presentation as odp has it: its slides, on master pages that give them
// what its masters and their layouts do, and the names of all that they use.
type deck struct {
	*model.Presentation
	pictures *odf.Pictures
	// The table styles, and the templates that stand for them, in their order.
	index     model.TableIndex
	templates []*template
	byStyle   map[*model.TableStyle]*template
	// names are the names of the slides, which clicks go to.
	names map[*model.Slide]string
	pages []*masterPage
	taken map[string]bool // the names of the pages and of their styles
	// on gives the master page of the slides of a layout, and layouts those written as
	// page layouts, of the names of layoutNames.
	on          map[*model.Layout]*masterPage
	layouts     []*model.Layout
	layoutNames map[*model.Layout]layoutName
	content     *part // the slides
	styles      *part // the master pages
}

// newDeck returns p as odp has it, all that its parts write named.
func newDeck(p *model.Presentation) *deck {
	p.Complete()
	d := &deck{
		Presentation: p, pictures: &odf.Pictures{Base: "image"}, taken: map[string]bool{},
		index: p.TableStyles.SlideIndex(), byStyle: map[*model.TableStyle]*template{},
		names: pageNames(p.Slides), on: map[*model.Layout]*masterPage{}, layoutNames: map[*model.Layout]layoutName{},
	}
	for _, s := range p.TableStyles {
		if d.index.Style(s.Name) == s {
			t := templateOf(s, d.index)
			d.byStyle[s], d.templates = t, append(d.templates, t)
		}
	}
	d.content, d.styles = d.newPart(""), d.newPart("M")
	d.addPages()
	layouts := make([]*model.Layout, len(p.Slides))
	for i, s := range p.Slides {
		layouts[i] = d.layoutOf(s)
	}
	for i, pg := range d.pages {
		f := d.Backdrop(pg.page)
		if !f.HasFill {
			f = model.Filling{HasFill: true, Fill: pg.theme.At(model.Background1)}
		}
		d.styles.graphics.AddFill(&f)
		s := &sheet{part: d.styles, deck: d, on: pg, page: pg.page, shapes: pg.shapes, prompts: map[*model.Shape][]*model.Paragraph{}}
		s.look = d.styles.pages.add(pageLook{background: odf.FillPaint(&f)})
		s.add("m" + strconv.Itoa(i+1))
	}
	for i, slide := range p.Slides {
		d.content.graphics.AddFill(&slide.Background)
		s := &sheet{part: d.content, deck: d, on: d.on[layouts[i]], page: slide, shapes: slide.Shapes}
		s.look = d.content.pages.add(pageLook{hidden: slide.Hidden, bare: slide.HideMasterShapes,
			footers: s.on.hasFooters(), background: odf.FillPaint(&slide.Background)})
		s.add("s" + strconv.Itoa(i+1))
		d.content.text.On(d.Theme)
		d.content.text.AddText(slide.Notes, odf.PlainText)
	}
	return d
}

// pageNames returns the names of slides: theirs, or else page and their number, by
// which Impress knows that they have none.
func pageNames(slides []*model.Slide) map[*model.Slide]string {
	names, taken := make(map[*model.Slide]string, len(slides)), map[string]bool{}
	for _, s := range slides {
		if s.Name != "" {
			names[s] = unique(s.Name, taken)
		}
	}
	for i, s := range slides {
		if s.Name == "" {
			names[s] = unique(defaultPageName+strconv.Itoa(i+1), taken)
		}
	}
	return names
}

// defaultPageName starts the names of the slides that have none.
const defaultPageName = "page"

// unique returns name, or name after a number when it is taken, as PowerPoint tells
// apart the masters of the same name, "1_Office Theme"; and takes it.
func unique(name string, taken map[string]bool) string {
	own := name
	for i := 1; taken[own]; i++ {
		own = strconv.Itoa(i) + "_" + name
	}
	taken[own] = true
	return own
}

// part is content.xml or styles.xml: the pages it holds and their automatic styles.
type part struct {
	sheets   []*sheet
	graphics *odf.Graphics
	text     *odf.ShapeTexts
	looks    *placeholderStyles
	pages    *pageStyles
	tables   *tableStyles
}

// newPart returns a part whose automatic styles have names that start with prefix, ""
// for content.xml.
func (d *deck) newPart(prefix string) *part {
	text := odf.NewStyles(d.Theme, "")
	if prefix != "" {
		text = text.ForHeaders()
	}
	return &part{
		graphics: odf.NewGraphics(d.Theme, prefix, false, d.pictures),
		text:     odf.NewShapeTexts(text, d.pictures),
		looks:    &placeholderStyles{prefix: prefix, names: map[placeholderLook]string{}},
		pages:    &pageStyles{prefix: prefix, names: map[pageLook]string{}},
		tables:   newTableStyles(d, prefix),
	}
}

// writeNamespaces declares the namespaces of the part, which has templates of table
// styles or not.
func (pt *part) writeNamespaces(x *xmlx.Writer, templates bool) {
	for _, ns := range [][2]string{
		{"office", odf.NSOffice}, {"style", odf.NSStyle}, {"text", odf.NSText}, {"draw", odf.NSDraw}, {"svg", odf.NSSVG},
		{"presentation", odf.NSPresentation}, {"fo", odf.NSFO}, {"xlink", odf.NSXLink}, {"script", odf.NSScript},
		{"dom", odf.NSDOM}, {"loext", odf.NSLoext},
	} {
		x.Attr("xmlns:"+ns[0], ns[1])
	}
	if templates || !pt.tables.empty() {
		x.Attr("xmlns:table", odf.NSTable)
	}
	if pt.graphics.Extruded() {
		x.Attr("xmlns:dr3d", odf.NSDR3D)
	}
	x.Attr("office:version", odf.Version)
}

// writeStyles writes the automatic styles of the part.
func (pt *part) writeStyles(x *xmlx.Writer) {
	pt.graphics.Write(x)
	pt.tables.write(x)
	pt.pages.write(x, pt.graphics)
	pt.looks.write(x, pt.graphics)
	pt.text.WriteStyles(x)
	pt.text.WriteListStyles(x)
}

// writeContent writes content.xml: the automatic styles of the slides, then the slides.
func (d *deck) writeContent(x *xmlx.Writer) {
	x.Start("office:document-content")
	d.content.writeNamespaces(x, false)
	d.content.text.WriteFontFaces(x)
	x.Start("office:automatic-styles")
	d.content.writeStyles(x)
	x.End()
	x.Start("office:body")
	x.Start("office:presentation")
	for i, slide := range d.Slides {
		s := d.content.sheets[i]
		x.Start("draw:page")
		x.Attr("draw:name", d.names[slide])
		if s.look != "" {
			x.Attr("draw:style-name", s.look)
		}
		x.Attr("draw:master-page-name", s.on.style)
		x.Attr("presentation:presentation-page-layout-name", d.layoutNames[slide.Layout].name)
		s.write(x)
		if len(slide.Notes) > 0 {
			d.writeNotes(x, slide, i+1)
		}
		x.End()
	}
	x.End()
	x.End()
	x.End()
}

// writeStyles writes styles.xml: the styles of the text of shapes, those of the
// placeholders of each master page, the templates of the table styles and the page
// layouts, then the master pages, whose page layout gives the size of the slides.
// LibreOffice takes that size only from a styles.xml that has office:styles, be it empty.
func (d *deck) writeStyles(x *xmlx.Writer) {
	notes := d.HasNotes()
	x.Start("office:document-styles")
	d.styles.writeNamespaces(x, len(d.templates) > 0)
	for _, t := range d.templates {
		for i := range t.looks {
			d.styles.text.AddFonts(t.looks[i].Run)
		}
	}
	for _, pg := range d.pages {
		for class := range classCount {
			for level := range max(len(pg.levels[class]), 1) {
				d.styles.text.AddFonts(pg.named(pg.styled(class, level).Run))
			}
		}
	}
	d.styles.text.WriteFontFaces(x)
	x.Start("office:styles")
	odf.WriteDrawStyles(x, d.content.graphics, d.styles.graphics)
	writeTemplates(x, d.Theme, d.templates)
	d.writeTextStyles(x)
	for _, pg := range d.pages {
		d.writePageStyles(x, pg)
	}
	d.writePageLayouts(x)
	x.End()
	x.Start("office:automatic-styles")
	d.writePaper(x)
	if notes {
		writeNotesPaper(x)
	}
	d.styles.writeStyles(x)
	x.End()
	x.Start("office:master-styles")
	for i, pg := range d.pages {
		s := d.styles.sheets[i]
		x.Start("style:master-page")
		pg.writeName(x, "")
		x.Attr("style:page-layout-name", paperName)
		x.Attr("draw:style-name", s.look)
		odf.WriteTheme(x, pg.theme)
		s.write(x)
		if notes {
			d.writeNotesMaster(x, pg)
		}
		x.End()
	}
	x.End()
	x.End()
}

// paperName is the name of the page layout of the slides.
const paperName = "PM1"

// writePaper writes the page layout of the slides: their size, without margins.
func (d *deck) writePaper(x *xmlx.Writer) {
	x.Start("style:page-layout")
	x.Attr("style:name", paperName)
	x.Start("style:page-layout-properties")
	for _, m := range []string{"fo:margin-top", "fo:margin-bottom", "fo:margin-left", "fo:margin-right"} {
		x.Attr(m, "0cm")
	}
	w, h := d.SlideSize()
	x.Attr("fo:page-width", odf.Length(w))
	x.Attr("fo:page-height", odf.Length(h))
	if w >= h {
		x.Attr("style:print-orientation", "landscape")
	} else {
		x.Attr("style:print-orientation", "portrait")
	}
	x.End()
	x.End()
}
