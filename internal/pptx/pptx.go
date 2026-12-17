// Package pptx writes the presentations of PowerPoint: pptx.
package pptx

import (
	_ "embed"
	"io"
	"strconv"
	"strings"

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

	masterXML = xmlx.Declaration + `<p:sldMaster` + namespaces + `>` +
		`<p:cSld>` + emptyTree + `</p:cSld>` +
		`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
		`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>` +
		`</p:sldMaster>`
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

// Write writes p to w as a pptx file.
func Write(w io.Writer, p *model.Presentation) error {
	props, rels := opc.Properties(&p.Meta)
	// The relationships of the presentation: the master first, then the
	// slides, whose IDs presentation.xml gives.
	presRels := []opc.Rel{{ID: "rId1", Type: relSlideMaster, Target: "slideMasters/slideMaster1.xml"}}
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

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: presentationName}}, rels...)),
		{Name: presentationName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writePresentation(x, slideIDs) })},
		opc.RelsPart(presentationName, presRels),
	}
	for i, s := range p.Slides {
		parts = append(parts,
			opc.Part{Name: slideName(i), ContentType: typeSlide, Write: opc.XML(func(x *xmlx.Writer) { writeSlide(x, s) })},
			opc.RelsPart(slideName(i), []opc.Rel{{Type: relSlideLayout, Target: "../slideLayouts/slideLayout1.xml"}}),
		)
	}
	parts = append(parts,
		opc.Part{Name: masterName, ContentType: typeSlideMaster, Write: opc.Static(masterXML)},
		opc.RelsPart(masterName, []opc.Rel{
			{Type: relSlideLayout, Target: "../slideLayouts/slideLayout1.xml"},
			{Type: relTheme, Target: "../theme/theme1.xml"},
		}),
		opc.Part{Name: layoutName, ContentType: typeSlideLayout, Write: opc.Static(layoutXML)},
		opc.RelsPart(layoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
		opc.Part{Name: themeName, ContentType: typeTheme, Write: opc.Static(themeXML)},
		opc.Part{Name: "ppt/presProps.xml", ContentType: typePresProps, Write: opc.Static(presPropsXML)},
		opc.Part{Name: "ppt/viewProps.xml", ContentType: typeViewProps, Write: opc.Static(viewPropsXML)},
		opc.Part{Name: "ppt/tableStyles.xml", ContentType: typeTableStyles, Write: opc.Static(tableStylesXML)},
	)
	return opc.Write(w, append(parts, props...))
}

// slideName returns the name of the part of slide i, from 0.
func slideName(i int) string { return "ppt/slides/slide" + strconv.Itoa(i+1) + ".xml" }

// writePresentation writes presentation.xml: the slide master, the slides
// of relationship IDs slideIDs, and slides of 16:9 with notes pages of 7.5
// by 10 inches, as PowerPoint makes them.
func writePresentation(x *xmlx.Writer, slideIDs []string) {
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
	x.Start("p:sldSz")
	x.Attr("cx", "12192000")
	x.Attr("cy", "6858000")
	x.End()
	x.Start("p:notesSz")
	x.Attr("cx", "6858000")
	x.Attr("cy", "9144000")
	x.End()
	x.End()
}

// writeSlide writes a slide: its shapes, in the tree that holds them,
// whose own ID is 1.
func writeSlide(x *xmlx.Writer, s *model.Slide) {
	x.Start("p:sld")
	x.Attr("xmlns:a", nsA)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
	x.Start("p:cSld")
	x.Raw(`<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`)
	for i, sh := range s.Shapes {
		writeTextBox(x, sh, i+2)
	}
	x.Raw(`</p:spTree>`)
	x.End()
	x.Raw(`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	x.End()
}

// writeTextBox writes the text box sh, of shape ID id: no fill, no line,
// its text wrapped in its frame.
func writeTextBox(x *xmlx.Writer, sh *model.Shape, id int) {
	x.Start("p:sp")
	x.Start("p:nvSpPr")
	x.Start("p:cNvPr")
	x.AttrInt("id", int64(id))
	x.Attr("name", "TextBox "+strconv.Itoa(id-1))
	x.End()
	x.Start("p:cNvSpPr")
	x.Attr("txBox", "1")
	x.End()
	x.Start("p:nvPr")
	x.End()
	x.End()
	x.Start("p:spPr")
	x.Start("a:xfrm")
	x.Start("a:off")
	x.AttrInt("x", sh.Frame.X)
	x.AttrInt("y", sh.Frame.Y)
	x.End()
	x.Start("a:ext")
	x.AttrInt("cx", sh.Frame.Width)
	x.AttrInt("cy", sh.Frame.Height)
	x.End()
	x.End()
	x.Raw(`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/>`)
	x.End()
	x.Start("p:txBody")
	x.Raw(`<a:bodyPr wrap="square" rtlCol="0"><a:noAutofit/></a:bodyPr><a:lstStyle/>`)
	for _, p := range sh.Paragraphs {
		writeParagraph(x, p)
	}
	if len(sh.Paragraphs) == 0 {
		x.Start("a:p") // a text body holds a paragraph at least
		x.End()
	}
	x.End()
	x.End()
}

// writeParagraph writes a paragraph of DrawingML: a:r for its pieces of
// text, which keep their tabs, and a:br for its line breaks.
func writeParagraph(x *xmlx.Writer, p *model.Paragraph) {
	x.Start("a:p")
	for _, r := range p.Runs {
		for i, line := range strings.Split(r.Text, "\n") {
			if i > 0 {
				x.Start("a:br")
				x.End()
			}
			if line == "" {
				continue
			}
			x.Start("a:r")
			x.Leaf("a:t", line)
			x.End()
		}
	}
	x.End()
}
