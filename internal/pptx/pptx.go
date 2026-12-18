// Package pptx writes the presentations of PowerPoint: pptx.
package pptx

import (
	_ "embed"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsA = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsP = "http://schemas.openxmlformats.org/presentationml/2006/main"

	relSlideMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster"
	relSlideLayout = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	relTheme       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"
	relPresProps   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps"
	relViewProps   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/viewProps"
	relTableStyles = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/tableStyles"
	relSlide       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	relHyperlink   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"

	// ContentType is the content type of the main part of a pptx file.
	ContentType     = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	typeSlideMaster = "application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"
	typeSlideLayout = "application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"
	typeTheme       = "application/vnd.openxmlformats-officedocument.theme+xml"
	typePresProps   = "application/vnd.openxmlformats-officedocument.presentationml.presProps+xml"
	typeViewProps   = "application/vnd.openxmlformats-officedocument.presentationml.viewProps+xml"
	typeTableStyles = "application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"
	typeSlide       = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"

	presentationName = "ppt/presentation.xml"
	masterName       = "ppt/slideMasters/slideMaster1.xml"
	layoutName       = "ppt/slideLayouts/slideLayout1.xml"
	themeName        = "ppt/theme/theme1.xml"
)

// The parts of a presentation that do not change yet: a slide master with
// one blank layout, its theme, and the presentation settings PowerPoint
// writes.
const (
	namespaces = ` xmlns:a="` + nsA + `" xmlns:r="` + opc.NSRelationship + `" xmlns:p="` + nsP + `"`
	emptyTree  = `<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree>`

	layoutXML = xmlx.Declaration + `<p:sldLayout` + namespaces + ` type="blank" preserve="1">` +
		`<p:cSld name="Blank">` + emptyTree + `</p:cSld>` +
		`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>` +
		`</p:sldLayout>`
	presPropsXML   = xmlx.Declaration + `<p:presentationPr` + namespaces + `/>`
	viewPropsXML   = xmlx.Declaration + `<p:viewPr` + namespaces + `><p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`
	tableStylesXML = xmlx.Declaration + `<a:tblStyleLst xmlns:a="` + nsA + `" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`
)

//go:embed theme1.xml
var themeXML string

// Write writes p to w as a pptx file. dir is the folder of the file
// written, from which relative links to pictures become file URLs, or
// empty when unknown: see [opc.LinkTarget].
func Write(w io.Writer, p *model.Presentation, dir string) error {
	props, rels := opc.Properties(&p.Meta)
	// The relationships of the presentation: the master first, then the
	// slides, whose IDs presentation.xml gives.
	presRels := make([]opc.Rel, 0, 1+len(p.Slides)+4)
	presRels = append(presRels, opc.Rel{ID: "rId1", Type: relSlideMaster, Target: "slideMasters/slideMaster1.xml"})
	slideIDs := make([]string, len(p.Slides))
	for i := range p.Slides {
		slideIDs[i] = "rId" + strconv.Itoa(i+2)
		presRels = append(presRels, opc.Rel{ID: slideIDs[i], Type: relSlide, Target: slideName(i)[len("ppt/"):]})
	}
	n := len(presRels)
	for i, r := range []opc.Rel{
		{Type: relTheme, Target: "theme/theme1.xml"},
		{Type: relPresProps, Target: "presProps.xml"},
		{Type: relViewProps, Target: "viewProps.xml"},
		{Type: relTableStyles, Target: "tableStyles.xml"},
	} {
		r.ID = "rId" + strconv.Itoa(n+i+1)
		presRels = append(presRels, r)
	}
	notesMaster := ""
	if hasNotes(p) {
		notesMaster = "rId" + strconv.Itoa(len(presRels)+1)
		presRels = append(presRels, opc.Rel{ID: notesMaster, Type: relNotesMaster, Target: "notesMasters/notesMaster1.xml"})
	}

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: presentationName}}, rels...)),
		{Name: presentationName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writePresentation(x, p, slideIDs, notesMaster) })},
		opc.RelsPart(presentationName, presRels),
	}
	var m media
	for i, s := range p.Slides {
		links, pictures, rels := slideRels(s, &m, dir)
		rels = append([]opc.Rel{{ID: "rId1", Type: relSlideLayout, Target: "../slideLayouts/" + layoutNames[s.Layout][len("ppt/slideLayouts/"):]}}, rels...)
		background := ""
		if s.BackgroundPicture != nil && !s.BackgroundColor.Set {
			background = "rId" + strconv.Itoa(len(rels)+1)
			rels = append(rels, opc.Rel{ID: background, Type: relImage, Target: "../media/" + m.name(s.BackgroundPicture)[len("ppt/media/"):]})
		}
		if len(s.Notes) > 0 {
			rels = append(rels, opc.Rel{ID: "rId" + strconv.Itoa(len(rels)+1), Type: relNotesSlide, Target: "../notesSlides/notesSlide" + strconv.Itoa(i+1) + ".xml"})
			parts = append(parts, notesParts(s, i)...)
		}
		parts = append(parts,
			opc.Part{Name: slideName(i), ContentType: typeSlide, Write: opc.XML(func(x *xmlx.Writer) { writeSlide(x, s, links, pictures, background) })},
			opc.RelsPart(slideName(i), rels),
		)
	}
	parts = append(parts, m.parts()...)
	parts = append(parts,
		opc.Part{Name: masterName, ContentType: typeSlideMaster, Write: opc.XML(func(x *xmlx.Writer) { writeMaster(x, p) })},
		opc.RelsPart(masterName, []opc.Rel{
			{Type: relSlideLayout, Target: "../slideLayouts/slideLayout1.xml"},
			{Type: relSlideLayout, Target: "../slideLayouts/slideLayout2.xml"},
			{Type: relSlideLayout, Target: "../slideLayouts/slideLayout3.xml"},
			{Type: relTheme, Target: "../theme/theme1.xml"},
		}),
		opc.Part{Name: layoutName, ContentType: typeSlideLayout, Write: opc.Static(layoutXML)},
		opc.RelsPart(layoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
		opc.Part{Name: titleLayoutName, ContentType: typeSlideLayout, Write: opc.XML(func(x *xmlx.Writer) { writeTitleLayout(x, p) })},
		opc.RelsPart(titleLayoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
		opc.Part{Name: contentLayoutName, ContentType: typeSlideLayout, Write: opc.Static(contentLayoutXML)},
		opc.RelsPart(contentLayoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
		opc.Part{Name: themeName, ContentType: typeTheme, Write: opc.Static(theme(p))},
		opc.Part{Name: "ppt/presProps.xml", ContentType: typePresProps, Write: opc.Static(presPropsXML)},
		opc.Part{Name: "ppt/viewProps.xml", ContentType: typeViewProps, Write: opc.Static(viewPropsXML)},
		opc.Part{Name: "ppt/tableStyles.xml", ContentType: typeTableStyles, Write: opc.Static(tableStylesXML)},
	)
	if notesMaster != "" {
		parts = append(parts,
			opc.Part{Name: notesMasterName, ContentType: typeNotesMaster, Write: opc.Static(notesMasterXML)},
			opc.RelsPart(notesMasterName, []opc.Rel{{Type: relTheme, Target: "../theme/theme2.xml"}}),
			opc.Part{Name: notesThemeName, ContentType: typeTheme, Write: opc.Static(theme(p))},
		)
	}
	return opc.Write(w, append(parts, props...))
}

// slideName returns the name of the part of slide i, from 0.
func slideName(i int) string { return "ppt/slides/slide" + strconv.Itoa(i+1) + ".xml" }

// writePresentation writes presentation.xml: the slide master, the notes
// master of relationship ID notesMaster, when not "", the slides of
// relationship IDs slideIDs, their size, and notes pages of 7.5 by 10
// inches, as PowerPoint makes them.
func writePresentation(x *xmlx.Writer, p *model.Presentation, slideIDs []string, notesMaster string) {
	x.Start("p:presentation")
	x.Attr("xmlns:a", nsA)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
	x.Start("p:sldMasterIdLst")
	x.Start("p:sldMasterId")
	x.Attr("id", "2147483648")
	x.Attr("r:id", "rId1")
	x.End()
	x.End()
	if notesMaster != "" {
		x.Start("p:notesMasterIdLst")
		x.Start("p:notesMasterId")
		x.Attr("r:id", notesMaster)
		x.End()
		x.End()
	}
	if len(slideIDs) > 0 {
		x.Start("p:sldIdLst")
		for i, id := range slideIDs {
			x.Start("p:sldId")
			x.AttrInt("id", int64(256+i)) // PowerPoint numbers slides from 256
			x.Attr("r:id", id)
			x.End()
		}
		x.End()
	}
	w, h := p.SlideSize()
	x.Start("p:sldSz")
	x.AttrInt("cx", w)
	x.AttrInt("cy", h)
	x.End()
	x.Start("p:notesSz")
	x.Attr("cx", "6858000")
	x.Attr("cy", "9144000")
	x.End()
	x.End()
}

// writeSlide writes a slide: whether the slide show skips it, its
// background, of picture of relationship background, then its shapes, in
// the tree that holds them, whose own ID is 1.
func writeSlide(x *xmlx.Writer, s *model.Slide, links map[string]string, pictures map[*model.Shape]string, background string) {
	x.Start("p:sld")
	x.Attr("xmlns:a", nsA)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
	if s.Hidden {
		x.Attr("show", "0")
	}
	x.Start("p:cSld")
	writeBackground(x, s, background)
	x.Raw(`<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`)
	for i, sh := range s.Shapes {
		switch sh.Kind {
		case model.PictureShape:
			if rel := pictures[sh]; rel != "" {
				writePicture(x, sh, i+2, rel)
			}
			continue
		case model.TableShape:
			if sh.Table != nil {
				writeTable(x, sh, i+2, links)
			}
			continue
		}
		if sh.Placeholder != model.NoPlaceholder {
			writePlaceholder(x, sh, s.Layout, i+2, links)
			continue
		}
		writeShape(x, sh, i+2, links)
	}
	x.Raw(`</p:spTree>`)
	x.End()
	x.Raw(`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	x.End()
}
