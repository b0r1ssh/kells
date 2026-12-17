// Package pptx writes the presentations of PowerPoint: pptx.
package pptx

import (
	_ "embed"
	"io"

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

	// ContentType is the content type of the main part of a pptx file.
	ContentType     = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	typeSlideMaster = "application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"
	typeSlideLayout = "application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"
	typeTheme       = "application/vnd.openxmlformats-officedocument.theme+xml"
	typePresProps   = "application/vnd.openxmlformats-officedocument.presentationml.presProps+xml"
	typeViewProps   = "application/vnd.openxmlformats-officedocument.presentationml.viewProps+xml"
	typeTableStyles = "application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"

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
	props, rels := opc.Properties(&p.Meta, counts(p))
	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: presentationName}}, rels...)),
		{Name: presentationName, ContentType: ContentType, Write: opc.XML(writePresentation)},
		opc.RelsPart(presentationName, []opc.Rel{
			{Type: relSlideMaster, Target: "slideMasters/slideMaster1.xml"},
			{Type: relTheme, Target: "theme/theme1.xml"},
			{Type: relPresProps, Target: "presProps.xml"},
			{Type: relViewProps, Target: "viewProps.xml"},
			{Type: relTableStyles, Target: "tableStyles.xml"},
		}),
		{Name: masterName, ContentType: typeSlideMaster, Write: opc.Static(masterXML)},
		opc.RelsPart(masterName, []opc.Rel{
			{Type: relSlideLayout, Target: "../slideLayouts/slideLayout1.xml"},
			{Type: relTheme, Target: "../theme/theme1.xml"},
		}),
		{Name: layoutName, ContentType: typeSlideLayout, Write: opc.Static(layoutXML)},
		opc.RelsPart(layoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
		{Name: themeName, ContentType: typeTheme, Write: opc.Static(themeXML)},
		{Name: "ppt/presProps.xml", ContentType: typePresProps, Write: opc.Static(presPropsXML)},
		{Name: "ppt/viewProps.xml", ContentType: typeViewProps, Write: opc.Static(viewPropsXML)},
		{Name: "ppt/tableStyles.xml", ContentType: typeTableStyles, Write: opc.Static(tableStylesXML)},
	}
	return opc.Write(w, append(parts, props...))
}

// counts returns the counts of the content of p that the extended
// properties state.
func counts(p *model.Presentation) []opc.Count {
	return []opc.Count{{Name: "Words"}, {Name: "Paragraphs"}, {Name: "Slides"}, {Name: "Notes"}, {Name: "HiddenSlides"}}
}

// writePresentation writes presentation.xml: the slide master, and slides
// of 16:9 with notes pages of 7.5 × 10 inches, as PowerPoint makes them.
func writePresentation(x *xmlx.Writer) {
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
