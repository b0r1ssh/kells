package pptx

import (
	"bytes"
	"encoding/xml"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names pptx in the parts a presentation keeps of its file.
const formatName = "pptx"

const (
	relHandoutMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/handoutMaster"
	relThemeOverride = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/themeOverride"

	typeThemeOverride = "application/vnd.openxmlformats-officedocument.themeOverride+xml"
)

// ownNamespaces are those presentation.xml declares as the writer writes it,
// by prefix.
var ownNamespaces = map[string]string{"a": opc.NSDrawing, "p": nsP, "r": opc.NSRelationship}

// keptRels are the types of the relationships of the presentation to the
// parts a presentation read keeps, which the writer copies when it writes
// a pptx file: the masters with their layouts and themes, the masters of
// notes and handouts, the properties of the presentation and the styles
// of tables, the custom XML. The view properties, which name the slides,
// are written again.
func keptRel(relType string) bool {
	switch relType {
	case relSlideMaster, relNotesMaster, relHandoutMaster, opc.RelTheme, relPresProps, relTableStyles, opc.RelCustomXML:
		return true
	}
	return false
}

// rewritten reports whether parts of contentType are written again from
// the model, not kept: slides and their notes.
func rewritten(contentType string) bool {
	return contentType == typeSlide || contentType == typeNotesSlide
}

// keep returns the parts of the file the presentation keeps, with the IDs
// of its masters and the fragments of presentation.xml kept; nil when it keeps
// no master, which the writer then writes.
func (r *reader) keep(main string, rels []opc.Rel, masterIDs map[string]string, fragments map[string][]byte) *model.Original {
	o := opc.Keep(r.zr, formatName, main, rels, keptRel, rewritten)
	if o == nil {
		return nil
	}
	ids := map[string]string{}
	for _, rel := range rels {
		if rel.Type == relSlideMaster && !rel.External {
			if f := r.zr.File(opc.Resolve(main, rel.Target)); f != nil {
				ids[strings.TrimPrefix(f.Name, "/")] = masterIDs[rel.ID]
			}
		}
	}
	masters := 0
	for i := range o.Parts {
		p := &o.Parts[i]
		if p.MediaType == typeSlideMaster {
			p.Props = map[string]string{propMasterID: ids[p.Name]}
			masters++
		}
		if !bytes.Contains(p.Data, []byte("ppaction://hlinksldjump")) {
			continue
		}
		// Its links to slides, which are not kept, follow them: see followSlides.
		links, _ := opc.ReadRels(r.zr, p.Name)
		for at, rel := range links {
			if rel.Type == relSlide && !rel.External {
				link := model.OriginalLink{ID: rel.ID, Kind: rel.Type, Target: opc.Resolve(p.Name, rel.Target)}
				p.Links = slices.Insert(p.Links, min(at, len(p.Links)), link)
				o.Slides = r.slides
			}
		}
	}
	if masters == 0 {
		return nil
	}
	if len(fragments) > 0 {
		o.Fragments = fragments
	}
	return o
}

// propMasterID is the prop of a master a presentation keeps: the ID that
// presentation.xml gives it.
const propMasterID = "master-id"

// linkTo returns the target of the first of links of kind to a part, "" for
// none.
func linkTo(links []model.OriginalLink, kind string) string {
	for _, l := range links {
		if l.Kind == kind && l.ToPart() {
			return l.Target
		}
	}
	return ""
}

// readKept reads data, a part kept: fn gets the reader inside its root
// element, and that element.
func readKept(data []byte, fn func(x *xmlx.Reader, root xml.StartElement) error) error {
	x := xmlx.NewRawReader(bytes.NewReader(data))
	root, err := x.Root()
	if err != nil {
		return err
	}
	return fn(x, root)
}
