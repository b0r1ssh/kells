package pptx

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names pptx in the parts a presentation keeps of its file.
const formatName = "pptx"

const (
	relHandoutMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/handoutMaster"
)

// prefixes are those of the namespaces of presentation.xml, as the writer
// declares them.
var prefixes = map[string]string{opc.NSDrawing: "a", nsP: "p", opc.NSRelationship: "r"}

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
// of its masters, the types of its layouts, and the fragments of
// presentation.xml kept; nil when it keeps no master, which the writer
// then writes.
func (r *reader) keep(main string, rels []opc.Rel, masterIDs map[string]string, fragments map[string][]byte) *opc.Original {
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
		switch p.Type {
		case typeSlideMaster:
			p.ID = ids[p.Name]
			masters++
		case typeSlideLayout:
			p.Kind = "cust"
			x := xmlx.NewReader(bytes.NewReader(p.Data))
			if root, err := x.Root(); err == nil {
				if t := attr(root, "type"); t != "" {
					p.Kind = t
				}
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

// slideLayout is what a slide of a pptx file keeps of it: the name of the
// part of its layout, among the parts its presentation keeps.
type slideLayout string

// OriginalFormat names pptx, the format of the file the layout was kept
// from.
func (slideLayout) OriginalFormat() string { return formatName }

// layoutOf returns the name of the part of the layout s was on in its
// file, "" for none.
func layoutOf(s *model.Slide) string {
	l, _ := s.Original.(slideLayout)
	return string(l)
}

// kept is what the writer copies of the parts a presentation keeps: the
// parts and the relationships of the presentation to them, the names
// they take, and its masters.
type kept struct {
	parts       []opc.Part
	rels        []opc.Rel
	names       map[string]string
	masters     [][2]string // the ID and the relationship of each master
	notesMaster string      // the relationship of the master of notes, "" for none
	notesName   string      // its part
	handout     string      // the relationship of the master of handouts, "" for none
	layouts     []opc.KeptPart
	fragments   map[string][]byte
}

// keptOf returns what the writer copies of the parts p keeps, besides
// parts, the parts it writes: nil when p keeps none of a pptx file.
func keptOf(p *model.Presentation, parts []opc.Part) *kept {
	o := opc.OriginalOf(p.Original, formatName)
	if o == nil {
		return nil
	}
	o = withThemeFonts(o, p)
	ps, rels, names := opc.Kept(o, formatName, presentationName, parts)
	k := &kept{parts: ps, rels: rels, names: names, fragments: o.Fragments}
	byTarget := map[string]opc.Rel{}
	for _, rel := range rels {
		byTarget[opc.Resolve(presentationName, rel.Target)] = rel
	}
	for _, part := range o.Parts {
		rel, ok := byTarget[names[part.Name]]
		switch {
		case part.Type == typeSlideLayout:
			k.layouts = append(k.layouts, part)
		case !ok:
		case part.RelType == relSlideMaster:
			k.masters = append(k.masters, [2]string{part.ID, rel.ID})
		case part.RelType == relNotesMaster:
			k.notesMaster, k.notesName = rel.ID, names[part.Name]
		case part.RelType == relHandoutMaster:
			k.handout = rel.ID
		}
	}
	if len(k.masters) == 0 {
		return nil
	}
	// The IDs of masters, which share their range with those of layouts:
	// those given, or else ones above all.
	for i := range k.masters {
		if k.masters[i][0] == "" {
			k.masters[i][0] = "2147483648"
		}
	}
	return k
}

// free returns name, a part of kells the writer may write, or, when a part
// kept takes it, a name none takes.
func (k *kept) free(name string) string {
	taken := map[string]bool{}
	for _, n := range k.names {
		taken[strings.ToLower(n)] = true
	}
	free := name
	for i := 2; taken[strings.ToLower(free)] || taken[strings.ToLower(opc.RelsName(free))]; i++ {
		free = strings.TrimSuffix(name, ".xml") + "-" + strconv.Itoa(i) + ".xml"
	}
	return free
}

// layoutFor returns the part of the layout a slide of layout l, whose
// layout was original, takes among the layouts kept: original when kept,
// or else that most slides of p of layout l take, or else the first of the
// type of l, or else the first.
func (k *kept) layoutFor(p *model.Presentation, original string, l model.Layout) string {
	if name, ok := k.names[original]; ok && original != "" {
		return name
	}
	counts, best := map[string]int{}, ""
	for _, s := range p.Slides {
		if name := layoutOf(s); name != "" && s.Layout == l {
			if _, ok := k.names[name]; !ok {
				continue
			}
			counts[name]++
			if c := counts[name]; c > counts[best] || c == counts[best] && name < best {
				best = name
			}
		}
	}
	if best != "" {
		return k.names[best]
	}
	types := map[model.Layout][]string{
		model.BlankLayout: {"blank"}, model.TitleLayout: {"title"}, model.TitleContentLayout: {"obj", "tx", "objTx", "twoObj"},
	}[l]
	for _, t := range types {
		for _, part := range k.layouts {
			if part.Kind == t {
				return k.names[part.Name]
			}
		}
	}
	if len(k.layouts) == 0 {
		return ""
	}
	return k.names[k.layouts[0].Name]
}

// fontsRE finds the Latin font of the headings and of the body in a theme.
var fontsRE = regexp.MustCompile(`(<a:(major|minor)Font>\s*<a:latin\b[^>]*?\btypeface=")([^"]*)(")`)

// withThemeFonts returns o with the theme of the first master of p in the
// fonts of p, when they differ: a copy, o left as it is.
func withThemeFonts(o *opc.Original, p *model.Presentation) *opc.Original {
	heading, body := p.ThemeFonts()
	theme := ""
	for _, part := range o.Parts {
		if part.RelType == relSlideMaster {
			for _, rel := range part.Rels {
				if rel.Type == opc.RelTheme && !rel.External {
					theme = rel.Target
				}
			}
			break
		}
	}
	for i, part := range o.Parts {
		if part.Name != theme {
			continue
		}
		data := fontsRE.ReplaceAllFunc(part.Data, func(m []byte) []byte {
			sub := fontsRE.FindSubmatch(m)
			font := body
			if string(sub[2]) == "major" {
				font = heading
			}
			if xmlx.Escape(font) == string(sub[3]) {
				return m
			}
			return slices.Concat(sub[1], []byte(xmlx.Escape(font)), sub[4])
		})
		if bytes.Equal(data, part.Data) {
			return o
		}
		c := *o
		c.Parts = slices.Clone(o.Parts)
		c.Parts[i].Data = data
		return &c
	}
	return o
}
