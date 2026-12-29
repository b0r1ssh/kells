// Package pptx writes and reads the presentations of PowerPoint: pptx.
package pptx

import (
	"encoding/base64"
	"io"
	"slices"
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
	viewPropsName    = "ppt/viewProps.xml"
)

// The settings of a presentation, as PowerPoint writes them.
const (
	namespaces   = ` xmlns:a="` + opc.NSDrawing + `" xmlns:r="` + opc.NSRelationship + `" xmlns:p="` + nsP + `"`
	presPropsXML = xmlx.Declaration + `<p:presentationPr` + namespaces + `/>`
	viewPropsXML = xmlx.Declaration + `<p:viewPr` + namespaces + `><p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`
)

// Codec reads and writes pptx files: see [codec.Codec].
type Codec struct{}

// Write writes p to w as a pptx file. opts.Dir is the folder of the file
// written, from which relative links to pictures become file URLs, or
// empty when unknown: see [opc.LinkTarget]. A presentation read from a
// pptx file keeps what the model does not hold of it: the parts it shares
// between its slides, and what its masters and its layouts have besides,
// which Write writes again where they changed only.
func (Codec) Write(w io.Writer, p *model.Presentation, opts codec.Options) error {
	p.Complete()
	props, packageRels := opc.Properties(&p.Meta)
	slides := make(map[*model.Slide]int, len(p.Slides))
	written := []opc.Part{
		{Name: presentationName, ContentType: ContentType},
		{Name: viewPropsName, ContentType: typeViewProps, Write: opc.Static(viewPropsXML)},
	}
	for i, s := range p.Slides {
		slides[s] = i
		written = append(written, opc.Part{Name: slideName(i)})
		if len(s.Notes) > 0 {
			written = append(written, opc.Part{Name: notesName(i)})
		}
	}
	d := newDeck(p, opts.Dir, slides, slices.Concat(written, props))

	// What the slides and their notes link to, then the parts that they, or the
	// presentation, lead to, under the names those leave them.
	links, notes := make([]*linker, len(p.Slides)), make([]*linker, len(p.Slides))
	pages := make([]*pageLinks, len(p.Slides))
	var all []model.OriginalLink
	for i, s := range p.Slides {
		links[i] = newLinker(nil)
		links[i].to(relSlideLayout, d.names[s.Layout], false)
		links[i].only(relThemeOverride, d.looks[s].override)
		pages[i] = d.linksOf(s, links[i])
		if len(s.Notes) > 0 {
			links[i].to(relNotesSlide, notesName(i), false)
			notes[i] = newLinker(nil)
			notes[i].to(relNotesMaster, d.notes, false)
			notes[i].to(relSlide, slideName(i), false)
		}
		all = append(all, links[i].links...)
	}
	d.sweep(all)
	kept, _, names := opc.Kept(d.o, formatName, presentationName, slices.Concat(written, props))

	// The relationships of the presentation: its masters, its slides, then the others.
	l := newLinker(nil)
	refs := presentationRefs{defaultTextStyle: d.o.Fragments["defaultTextStyle"], namespaces: d.o.Fragments[opc.NamespacesKey]}
	for _, m := range p.Masters {
		refs.masters = append(refs.masters, [2]string{d.part(d.names[m]).Props[propMasterID], l.to(relSlideMaster, names[d.names[m]], false)})
	}
	for i := range p.Slides {
		refs.slides = append(refs.slides, l.to(relSlide, slideName(i), false))
	}
	for _, link := range d.o.Links {
		id := l.to(link.Kind, names[link.Target], false)
		switch link.Kind {
		case relNotesMaster:
			refs.notesMaster = id
		case relHandoutMaster:
			refs.handout = id
		}
	}
	l.to(relViewProps, viewPropsName, false)

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: presentationName}}, packageRels...)),
		{Name: presentationName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writePresentation(x, p, refs) })},
		opc.RelsPart(presentationName, l.rels(presentationName, names)),
	}
	for i, s := range p.Slides {
		if notes[i] != nil {
			parts = append(parts, notesParts(d.notesTheme().OwnParagraphs(s.Notes, p.Theme), notesName(i), notes[i], names)...)
		}
		pages[i].number(1)
		rest := sheetRest{colors: d.colorsIn(s, s.Layout.Master, nil)}
		parts = append(parts,
			opc.Part{Name: slideName(i), ContentType: typeSlide, Write: opc.XML(func(x *xmlx.Writer) { writeSheet(x, pages[i], rest) })},
			opc.RelsPart(slideName(i), links[i].rels(slideName(i), names)),
		)
	}
	return opc.Write(w, slices.Concat(parts, kept, written[1:2], props))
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

// writeShapes writes shapes, those of the page of pl or of a group at depth
// among groups, those of groups in p:grpSp.
func writeShapes(x *xmlx.Writer, shapes []*model.Shape, pl *pageLinks, depth int) {
	for _, sh := range shapes {
		id := pl.ids[sh]
		switch {
		case sh.Kind == model.GroupShape:
			if depth >= model.MaxGroupDepth {
				continue
			}
			x.Start("p:grpSp")
			x.Start("p:nvGrpSpPr")
			writeNonVisual(x, id, "Group "+strconv.Itoa(id-1), sh, pl)
			x.Raw(`<p:cNvGrpSpPr/><p:nvPr/>`)
			x.End()
			dml.WriteGroupProperties(x, "p:grpSpPr", sh)
			writeShapes(x, sh.Shapes, pl, depth+1)
			x.End()
		case sh.Kind == model.PictureShape:
			if rel := pl.pictures[sh]; rel != "" {
				writePicture(x, sh, id, rel, pl)
			}
		case sh.Kind == model.TableShape:
			if sh.Table != nil {
				writeTable(x, sh, id, pl)
			}
		case sh.Placeholder != model.NoPlaceholder:
			writePlaceholder(x, sh, id, pl)
		default:
			writeShape(x, sh, id, pl)
		}
	}
}

// writeSlide writes the slide s, of the color map colors in place of that of
// its master, nil for the same.
func writeSlide(x *xmlx.Writer, s *model.Slide, pl *pageLinks, colors dml.ColorMap) {
	startSheet(x, "p:sld")
	if s.HideMasterShapes {
		x.Attr("showMasterSp", "0")
	}
	if s.Hidden {
		x.Attr("show", "0")
	}
	writeContent(x, s.Name, pl)
	writeColorMap(x, colors)
	x.End()
}
