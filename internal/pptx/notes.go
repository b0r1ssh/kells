package pptx

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	relNotesSlide   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide"
	relNotesMaster  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster"
	typeNotesSlide  = "application/vnd.openxmlformats-officedocument.presentationml.notesSlide+xml"
	typeNotesMaster = "application/vnd.openxmlformats-officedocument.presentationml.notesMaster+xml"

	notesMasterName = "ppt/notesMasters/notesMaster1.xml"
	notesThemeName  = "ppt/theme/theme2.xml"

	// notesLevel is the style of a level of the notes, as PowerPoint writes
	// it: the body font of the theme, 12 points, the text color.
	notesLevel = ` algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1200" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill>` +
		`<a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr>`

	// notesMasterXML is the master of the notes pages, as PowerPoint makes
	// it: the slide above, the notes below, on a page of 7.5 by 10 inches.
	notesMasterXML = xmlx.Declaration + `<p:notesMaster` + namespaces + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="685800" y="1143000"/><a:ext cx="5486400" cy="3086100"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/>` +
		`<a:ln w="12700"><a:solidFill><a:prstClr val="black"/></a:solidFill></a:ln></p:spPr></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" sz="quarter" idx="3"/></p:nvPr></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="685800" y="4400550"/><a:ext cx="5486400" cy="3600450"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
		`<p:txBody><a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0"/><a:lstStyle/><a:p><a:pPr lvl="0"/><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
		`</p:spTree></p:cSld>` +
		`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
		`<p:notesStyle>` +
		`<a:lvl1pPr marL="0"` + notesLevel + `</a:lvl1pPr><a:lvl2pPr marL="457200"` + notesLevel + `</a:lvl2pPr><a:lvl3pPr marL="914400"` + notesLevel + `</a:lvl3pPr>` +
		`<a:lvl4pPr marL="1371600"` + notesLevel + `</a:lvl4pPr><a:lvl5pPr marL="1828800"` + notesLevel + `</a:lvl5pPr><a:lvl6pPr marL="2286000"` + notesLevel + `</a:lvl6pPr>` +
		`<a:lvl7pPr marL="2743200"` + notesLevel + `</a:lvl7pPr><a:lvl8pPr marL="3200400"` + notesLevel + `</a:lvl8pPr><a:lvl9pPr marL="3657600"` + notesLevel + `</a:lvl9pPr>` +
		`</p:notesStyle></p:notesMaster>`
)

// notesSize gives the notes 12 points, as the notes master does, which
// LibreOffice does not read, where it reads the list style of the shape.
const notesSize = `<a:lvl1pPr><a:defRPr sz="1200"/></a:lvl1pPr>`

// notesName returns the name of the part of the notes of slide i, from 0.
func notesName(i int) string { return "ppt/notesSlides/notesSlide" + strconv.Itoa(i+1) + ".xml" }

// hasNotes reports whether a slide of p has notes, which then need the
// notes master.
func hasNotes(p *model.Presentation) bool {
	for _, s := range p.Slides {
		if len(s.Notes) > 0 {
			return true
		}
	}
	return false
}

// notesParts returns the part of the notes of slide i, s, with its
// relationships: to the notes master, to the slide, and to the targets of
// its hyperlinks.
func notesParts(s *model.Slide, i int) []opc.Part {
	rels := []opc.Rel{
		{ID: "rId1", Type: relNotesMaster, Target: "../notesMasters/notesMaster1.xml"},
		{ID: "rId2", Type: relSlide, Target: "../slides/slide" + strconv.Itoa(i+1) + ".xml"},
	}
	links := map[string]string{}
	for _, p := range s.Notes {
		for _, r := range p.Runs {
			if r.Link != "" && links[r.Link] == "" {
				links[r.Link] = "rId" + strconv.Itoa(len(rels)+1)
				rels = append(rels, opc.Rel{ID: links[r.Link], Type: relHyperlink, Target: r.Link, External: true})
			}
		}
	}
	return []opc.Part{
		{Name: notesName(i), ContentType: typeNotesSlide, Write: opc.XML(func(x *xmlx.Writer) { writeNotes(x, s, links) })},
		opc.RelsPart(notesName(i), rels),
	}
}

// writeNotes writes the notes page of s: the picture of the slide, then its
// notes in the placeholder of the body.
func writeNotes(x *xmlx.Writer, s *model.Slide, links map[string]string) {
	x.Raw(`<p:notes` + namespaces + `><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/>` +
		`<p:txBody><a:bodyPr/><a:lstStyle>` + notesSize + `</a:lstStyle>`)
	for _, p := range s.Notes {
		writeParagraph(x, p, links)
	}
	x.Raw(`</p:txBody></p:sp></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`)
}

// writeBackground writes the background of s, when it has its own: its
// color, or its picture of relationship rel stretched over the slide.
func writeBackground(x *xmlx.Writer, s *model.Slide, rel string) {
	if !s.BackgroundColor.Set && rel == "" {
		return
	}
	x.Start("p:bg")
	x.Start("p:bgPr")
	if s.BackgroundColor.Set {
		solidFill(x, "a:solidFill", s.BackgroundColor.Value)
	} else {
		x.Start("a:blipFill")
		x.Attr("dpi", "0")
		x.Attr("rotWithShape", "1")
		x.Start("a:blip")
		x.Attr("r:embed", rel)
		x.End()
		x.Raw(`<a:srcRect/><a:stretch><a:fillRect/></a:stretch>`)
		x.End()
	}
	x.Raw(`<a:effectLst/>`)
	x.End()
	x.End()
}
