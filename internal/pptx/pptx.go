// Package pptx writes and reads the presentations of PowerPoint: pptx.
package pptx

import (
	"encoding/base64"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsP = "http://schemas.openxmlformats.org/presentationml/2006/main"

	relSlideMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster"
	relSlideLayout = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	relPresProps   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/presProps"
	relViewProps   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/viewProps"
	relTableStyles = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/tableStyles"
	relSlide       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"

	// ContentType is the content type of the main part of a pptx file.
	ContentType     = "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"
	typeSlideMaster = "application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"
	typeSlideLayout = "application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"
	typePresProps   = "application/vnd.openxmlformats-officedocument.presentationml.presProps+xml"
	typeViewProps   = "application/vnd.openxmlformats-officedocument.presentationml.viewProps+xml"
	typeTableStyles = "application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"
	typeSlide       = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"

	presentationName = "ppt/presentation.xml"
	masterName       = "ppt/slideMasters/slideMaster1.xml"
	layoutName       = "ppt/slideLayouts/slideLayout1.xml"
	themeName        = "ppt/theme/theme1.xml"
	tableStylesName  = "ppt/tableStyles.xml"
)

// The parts of a presentation that do not change yet: a slide master with
// one blank layout, its theme, and the presentation settings PowerPoint
// writes.
const (
	namespaces = ` xmlns:a="` + opc.NSDrawing + `" xmlns:r="` + opc.NSRelationship + `" xmlns:p="` + nsP + `"`
	emptyTree  = `<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/></p:spTree>`

	layoutXML = xmlx.Declaration + `<p:sldLayout` + namespaces + ` type="blank" preserve="1">` +
		`<p:cSld name="Blank">` + emptyTree + `</p:cSld>` +
		`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>` +
		`</p:sldLayout>`
	presPropsXML = xmlx.Declaration + `<p:presentationPr` + namespaces + `/>`
	viewPropsXML = xmlx.Declaration + `<p:viewPr` + namespaces + `><p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`
)

// Codec reads and writes pptx files: see [codec.Codec].
type Codec struct{}

// Write writes p to w as a pptx file. opts.Dir is the folder of the file
// written, from which relative links to pictures become file URLs, or
// empty when unknown: see [opc.LinkTarget]. A presentation read from a
// pptx file keeps its masters, layouts and themes, which Write copies in
// place of those of kells, each slide on its layout.
func (Codec) Write(w io.Writer, p *model.Presentation, opts codec.Options) error {
	if p.Original.Of(formatName) == nil {
		p = p.InOneTheme() // that of kells
	}
	dir := opts.Dir
	props, rels := opc.Properties(&p.Meta)
	// The relationships of the slides, and their pictures.
	var m media
	type slideRels struct {
		links      *slideLinks
		rels       []opc.Rel
		background string
	}
	srels := make([]slideRels, len(p.Slides))
	slides := make(map[*model.Slide]int, len(p.Slides))
	for i, s := range p.Slides {
		slides[s] = i
	}
	for i, s := range p.Slides {
		links, rels := slideRelsOf(s, &m, dir, slides)
		sr := slideRels{links: links, rels: rels}
		if pic := s.Background.FilledPicture(); pic != nil {
			sr.background = "rId" + strconv.Itoa(len(rels)+2)
			sr.rels = append(sr.rels, opc.Rel{ID: sr.background, Type: opc.RelImage, Target: "../media/" + m.name(pic)[len("ppt/media/"):]})
		}
		srels[i] = sr
	}
	notes := p.HasNotes()

	// The parts written, then those kept of the file read, named apart.
	var written []opc.Part
	for _, n := range []string{presentationName, opc.RelsName(presentationName), "ppt/viewProps.xml"} {
		written = append(written, opc.Part{Name: n})
	}
	for i, s := range p.Slides {
		written = append(written, opc.Part{Name: slideName(i)}, opc.Part{Name: opc.RelsName(slideName(i))})
		if len(s.Notes) > 0 {
			written = append(written, opc.Part{Name: notesName(i)}, opc.Part{Name: opc.RelsName(notesName(i))})
		}
	}
	written = append(written, m.parts()...)
	written = append(written, props...)
	k := keptOf(p, written)
	colorMap := dml.MapOf(p.Theme)
	theme := dml.ThemeXML(p.Theme, colorMap)
	var tables *dml.TableStyles
	own := dml.NewTheme()
	if k != nil {
		tables = k.tables
	} else {
		if len(p.TableStyles) > 0 {
			own = dml.ThemeOf([]byte(theme), colorMap)
		}
		tables = defineTables(p, &dml.TableStyles{}, func(int) *dml.Theme { return own }, own)
	}
	styles := map[*dml.Theme]tableStyles{}
	for i := range srels {
		if k != nil && k.themes != nil {
			own = k.themes[i]
		}
		ts, ok := styles[own]
		if !ok {
			ts = tableStylesOf(p, tables, own)
			styles[own] = ts
		}
		srels[i].links.tables = ts
	}

	// The relationships of the presentation: the masters first, then the
	// slides, whose IDs presentation.xml gives.
	presRels := make([]opc.Rel, 0, 1+len(p.Slides)+5)
	if k == nil {
		presRels = append(presRels, opc.Rel{ID: "rId1", Type: relSlideMaster, Target: "slideMasters/slideMaster1.xml"})
	}
	slideIDs := make([]string, len(p.Slides))
	for i := range p.Slides {
		slideIDs[i] = "rId" + strconv.Itoa(i+2)
		presRels = append(presRels, opc.Rel{ID: slideIDs[i], Type: relSlide, Target: slideName(i)[len("ppt/"):]})
	}
	others := []opc.Rel{
		{Type: opc.RelTheme, Target: "theme/theme1.xml"},
		{Type: relPresProps, Target: "presProps.xml"},
		{Type: relViewProps, Target: "viewProps.xml"},
		{Type: relTableStyles, Target: "tableStyles.xml"},
	}
	if k != nil {
		others = others[2:3] // the view properties, kept of none
	}
	n := len(p.Slides) + 1
	for i, r := range others {
		r.ID = "rId" + strconv.Itoa(n+i+1)
		presRels = append(presRels, r)
	}
	pres := presentationRefs{slides: slideIDs, masters: [][2]string{{"2147483648", "rId1"}}, defaultTextStyle: []byte(defaultTextStyle)}
	ownNotesMaster := notes
	notesMaster, notesTheme := notesMasterName, notesThemeName
	if k != nil {
		presRels = append(presRels, k.rels...)
		pres.masters, pres.handout = k.masters, k.handout
		pres.defaultTextStyle, pres.namespaces = k.fragments["defaultTextStyle"], k.fragments[opc.NamespacesKey]
		if k.notesMaster != "" {
			pres.notesMaster, ownNotesMaster, notesMaster = k.notesMaster, false, k.notesName
		} else {
			// The notes master of kells, named apart from the parts kept.
			notesMaster, notesTheme = k.free(notesMaster), k.free(notesTheme)
		}
	}
	if ownNotesMaster {
		pres.notesMaster = "rId" + strconv.Itoa(len(presRels)+1)
		presRels = append(presRels, opc.Rel{ID: pres.notesMaster, Type: relNotesMaster, Target: opc.RelTarget(presentationName, notesMaster)})
	}
	notesMasterTarget := opc.RelTarget(notesName(0), notesMaster)
	// The notes are in the theme of their master: that of kells has light pages
	// in a dark theme too, as those of PowerPoint.
	var notesOf model.Theme
	switch {
	case ownNotesMaster:
		notesOf = dml.ThemeOf([]byte(theme), dml.DefaultColorMap).Model()
	case notes:
		notesOf = k.notesOf
	}

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: presentationName}}, rels...)),
		{Name: presentationName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writePresentation(x, p, pres) })},
		opc.RelsPart(presentationName, presRels),
	}
	for i, s := range p.Slides {
		sr := srels[i]
		layout := "../slideLayouts/" + layoutNames[s.Layout][len("ppt/slideLayouts/"):]
		if k != nil {
			if name := k.slides[i]; name != "" {
				layout = opc.RelTarget(slideName(i), k.names[name])
			}
		}
		rels := append([]opc.Rel{{ID: "rId1", Type: relSlideLayout, Target: layout}}, sr.rels...)
		if len(s.Notes) > 0 {
			rels = append(rels, opc.Rel{ID: "rId" + strconv.Itoa(len(rels)+1), Type: relNotesSlide, Target: "../notesSlides/notesSlide" + strconv.Itoa(i+1) + ".xml"})
			parts = append(parts, notesParts(notesOf.OwnParagraphs(s.Notes, p.Theme), i, notesMasterTarget)...)
		}
		parts = append(parts,
			opc.Part{Name: slideName(i), ContentType: typeSlide, Write: opc.XML(func(x *xmlx.Writer) { writeSlide(x, s, sr.links, sr.background) })},
			opc.RelsPart(slideName(i), rels),
		)
	}
	parts = append(parts, m.parts()...)
	if k == nil {
		parts = append(parts,
			opc.Part{Name: masterName, ContentType: typeSlideMaster, Write: opc.XML(func(x *xmlx.Writer) { writeMaster(x, p, colorMap) })},
			opc.RelsPart(masterName, []opc.Rel{
				{Type: relSlideLayout, Target: "../slideLayouts/slideLayout1.xml"},
				{Type: relSlideLayout, Target: "../slideLayouts/slideLayout2.xml"},
				{Type: relSlideLayout, Target: "../slideLayouts/slideLayout3.xml"},
				{Type: opc.RelTheme, Target: "../theme/theme1.xml"},
			}),
			opc.Part{Name: layoutName, ContentType: typeSlideLayout, Write: opc.Static(layoutXML)},
			opc.RelsPart(layoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
			opc.Part{Name: titleLayoutName, ContentType: typeSlideLayout, Write: opc.XML(func(x *xmlx.Writer) { writeTitleLayout(x, p) })},
			opc.RelsPart(titleLayoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
			opc.Part{Name: contentLayoutName, ContentType: typeSlideLayout, Write: opc.Static(contentLayoutXML)},
			opc.RelsPart(contentLayoutName, []opc.Rel{{Type: relSlideMaster, Target: "../slideMasters/slideMaster1.xml"}}),
			opc.Part{Name: themeName, ContentType: opc.TypeTheme, Write: opc.Static(theme)},
			opc.Part{Name: "ppt/presProps.xml", ContentType: typePresProps, Write: opc.Static(presPropsXML)},
			opc.Part{Name: tableStylesName, ContentType: typeTableStyles, Write: opc.XML(tables.Write)},
		)
	}
	parts = append(parts, opc.Part{Name: "ppt/viewProps.xml", ContentType: typeViewProps, Write: opc.Static(viewPropsXML)})
	if ownNotesMaster {
		parts = append(parts,
			opc.Part{Name: notesMaster, ContentType: typeNotesMaster, Write: opc.Static(notesMasterXML)},
			opc.RelsPart(notesMaster, []opc.Rel{{Type: opc.RelTheme, Target: opc.RelTarget(notesMaster, notesTheme)}}),
			opc.Part{Name: notesTheme, ContentType: opc.TypeTheme, Write: opc.Static(theme)},
		)
	}
	parts = append(parts, props...)
	if k != nil {
		parts = append(parts, k.parts...)
	}
	return opc.Write(w, parts)
}

// presentationRefs are the relationships presentation.xml names: of the
// masters, each with its ID, of the master of notes and of handouts, ""
// for none, and of the slides; and the default text style it holds as it
// was read, nil for that of kells.
type presentationRefs struct {
	masters              [][2]string
	notesMaster, handout string
	slides               []string
	defaultTextStyle     []byte
	namespaces           []byte // the other declarations defaultTextStyle uses
}

// slideName returns the name of the part of slide i, from 0.
func slideName(i int) string { return "ppt/slides/slide" + strconv.Itoa(i+1) + ".xml" }

// writePresentation writes presentation.xml: the slide masters, the
// notes and handout masters, the slides, of the relationships refs gives,
// their size, notes pages of 7.5 by 10 inches, as PowerPoint makes them,
// and the default text style read.
func writePresentation(x *xmlx.Writer, p *model.Presentation, refs presentationRefs) {
	x.Start("p:presentation")
	x.Attr("xmlns:a", opc.NSDrawing)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
	x.RawAttrs(string(refs.namespaces))
	x.Start("p:sldMasterIdLst")
	for _, m := range refs.masters {
		x.Start("p:sldMasterId")
		x.Attr("id", m[0])
		x.Attr("r:id", m[1])
		x.End()
	}
	x.End()
	for _, master := range [][2]string{{"p:notesMasterIdLst", refs.notesMaster}, {"p:handoutMasterIdLst", refs.handout}} {
		if master[1] == "" {
			continue
		}
		x.Start(master[0])
		x.Start(master[0][:len(master[0])-3])
		x.Attr("r:id", master[1])
		x.End()
		x.End()
	}
	if len(refs.slides) > 0 {
		x.Start("p:sldIdLst")
		for i, id := range refs.slides {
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
	if refs.defaultTextStyle != nil {
		x.Raw(string(refs.defaultTextStyle))
	}
	if h := model.OfficeHash(p.ModifyPassword); h != nil {
		writeModifyVerifier(x, h)
	}
	x.End()
}

// writeModifyVerifier writes the hash h of the password asked before the
// presentation is changed, as PowerPoint writes it.
func writeModifyVerifier(x *xmlx.Writer, h *model.PasswordHash) {
	sid, provider := opc.CryptSid(h.Algorithm)
	x.Start("p:modifyVerifier")
	x.Attr("cryptProviderType", provider)
	x.Attr("cryptAlgorithmClass", "hash")
	x.Attr("cryptAlgorithmType", "typeAny")
	x.Attr("cryptAlgorithmSid", sid)
	x.AttrInt("spinCount", int64(h.Count))
	x.Attr("saltData", base64.StdEncoding.EncodeToString(h.Salt))
	x.Attr("hashData", base64.StdEncoding.EncodeToString(h.Hash))
	x.End()
}

// writeShapes writes shapes, those of groups in p:grpSp, numbering them
// from the shape ID after id.
func writeShapes(x *xmlx.Writer, shapes []*model.Shape, layout model.Layout, id *int, sl *slideLinks, depth int) {
	for _, sh := range shapes {
		*id++
		switch {
		case sh.Kind == model.GroupShape:
			if depth >= model.MaxGroupDepth {
				continue
			}
			x.Start("p:grpSp")
			x.Start("p:nvGrpSpPr")
			writeNonVisual(x, *id, "Group "+strconv.Itoa(*id-1), sh, sl)
			x.Raw(`<p:cNvGrpSpPr/><p:nvPr/>`)
			x.End()
			dml.WriteGroupProperties(x, "p:grpSpPr", sh)
			writeShapes(x, sh.Shapes, layout, id, sl, depth+1)
			x.End()
		case sh.Kind == model.PictureShape:
			if rel := sl.pictures[sh]; rel != "" {
				writePicture(x, sh, *id, rel, sl)
			}
		case sh.Kind == model.TableShape:
			if sh.Table != nil {
				writeTable(x, sh, *id, sl)
			}
		case sh.Placeholder != model.NoPlaceholder:
			writePlaceholder(x, sh, layout, *id, sl)
		default:
			writeShape(x, sh, *id, sl)
		}
	}
}

// shapeIDs gives each of shapes, and of the shapes of its groups, the ID
// writeShapes gives it, numbering them from the ID after id; it returns
// the last ID.
func shapeIDs(shapes []*model.Shape, id int, ids map[*model.Shape]int, depth int) int {
	for _, sh := range shapes {
		id++
		ids[sh] = id
		if sh.Kind == model.GroupShape && depth < model.MaxGroupDepth {
			id = shapeIDs(sh.Shapes, id, ids, depth+1)
		}
	}
	return id
}

// writeSlide writes a slide: whether the slide show skips it, its
// background, of picture of relationship background, then its shapes, in
// the tree that holds them, whose own ID is 1.
func writeSlide(x *xmlx.Writer, s *model.Slide, sl *slideLinks, background string) {
	x.Start("p:sld")
	x.Attr("xmlns:a", opc.NSDrawing)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
	if s.Hidden {
		x.Attr("show", "0")
	}
	x.Start("p:cSld")
	writeBackground(x, s, background)
	x.Raw(`<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`)
	sl.ids = map[*model.Shape]int{}
	shapeIDs(s.Shapes, 1, sl.ids, 0)
	id := 1
	writeShapes(x, s.Shapes, s.Layout, &id, sl, 0)
	x.Raw(`</p:spTree>`)
	x.End()
	x.Raw(`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	x.End()
}
