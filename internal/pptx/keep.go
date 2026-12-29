package pptx

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names pptx in the parts a presentation keeps of its file.
const formatName = "pptx"

const (
	relHandoutMaster = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/handoutMaster"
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
// of its masters, the types of its layouts, and the fragments of
// presentation.xml kept; nil when it keeps no master, which the writer
// then writes.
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
		switch p.MediaType {
		case typeSlideMaster:
			p.Props = map[string]string{propMasterID: ids[p.Name]}
			masters++
		case typeSlideLayout:
			kind := "cust"
			x := xmlx.NewReader(bytes.NewReader(p.Data))
			if root, err := x.Root(); err == nil {
				if t := attr(root, "type"); t != "" {
					kind = t
				}
			}
			p.Props = map[string]string{propLayoutType: kind}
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

// The props of the parts a presentation keeps: the ID presentation.xml gives
// a master, and the type of a layout.
const (
	propMasterID   = "master-id"
	propLayoutType = "layout-type"
)

// layoutOf returns the path of the part of the layout s was on, among the
// parts its presentation keeps, "" for none.
func layoutOf(s *model.Slide) string {
	if o := s.Original.Of(formatName); o != nil {
		for _, l := range o.Links {
			if l.Kind == relSlideLayout {
				return l.Target
			}
		}
	}
	return ""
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
	notesOf     model.Theme // its theme, when the presentation has notes
	handout     string      // the relationship of the master of handouts, "" for none
	layouts     []*model.OriginalPart
	slides      []string // the part of the layout of each slide
	fragments   map[string][]byte
	// tables are the definitions of the table styles, and themes the theme of
	// each slide, when the presentation has table styles.
	tables *dml.TableStyles
	themes []*dml.Theme
	// originals are the parts the presentation keeps, by name, and masterThemes
	// the themes themeOf read, by the part of their master.
	originals    map[string]*model.OriginalPart
	masterThemes map[string]*dml.Theme
}

// keptOf returns what the writer copies of the parts p keeps, besides
// parts, the parts it writes: nil when p keeps none of a pptx file.
func keptOf(p *model.Presentation, parts []opc.Part) *kept {
	o := p.Original.Of(formatName)
	if o == nil {
		return nil
	}
	o = withTheme(o, p)
	k := &kept{fragments: o.Fragments, tables: &dml.TableStyles{}, originals: partsByName(o), masterThemes: map[string]*dml.Theme{}}
	for i := range o.Parts {
		if part := &o.Parts[i]; part.MediaType == typeSlideLayout {
			k.layouts = append(k.layouts, part)
		}
	}
	for _, s := range p.Slides {
		k.slides = append(k.slides, k.layoutFor(p, s))
	}
	o = k.withTables(o, p)
	if p.HasNotes() {
		notes, _ := keptTheme(k.originals[linkTo(o.Links, relNotesMaster)], k.originals)
		k.notesOf = notes.Model()
	}
	k.parts, k.rels, k.names = opc.Kept(o, formatName, presentationName, parts)
	byTarget := map[string]opc.Rel{}
	for _, rel := range k.rels {
		byTarget[opc.Resolve(presentationName, rel.Target)] = rel
	}
	for _, part := range o.Parts {
		rel, ok := byTarget[k.names[part.Name]]
		link, _ := o.Link(part.Name)
		switch {
		case !ok:
		case link.Kind == relSlideMaster:
			k.masters = append(k.masters, [2]string{part.Props[propMasterID], rel.ID})
		case link.Kind == relNotesMaster:
			k.notesMaster, k.notesName = rel.ID, k.names[part.Name]
		case link.Kind == relHandoutMaster:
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

// themeOf returns the theme of the slide master that links lead to, read once.
func (k *kept) themeOf(links []model.OriginalLink) *dml.Theme {
	master := linkTo(links, relSlideMaster)
	t := k.masterThemes[master]
	if t == nil {
		t, _ = keptTheme(k.originals[master], k.originals)
		k.masterThemes[master] = t
	}
	return t
}

// layoutFor returns the part of the layout slide takes among those kept: its
// own, or else, of those of its theme, that most slides of p of its kind of
// layout take, or else the first of that kind, or else the first.
func (k *kept) layoutFor(p *model.Presentation, slide *model.Slide) string {
	if own := layoutOf(slide); k.originals[own] != nil {
		return own
	}
	theme := *p.ThemeOf(slide).OrDefault()
	counts, best := map[string]int{}, ""
	for _, s := range p.Slides {
		if name := layoutOf(s); s.Layout == slide.Layout && k.originals[name] != nil && *p.ThemeOf(s).OrDefault() == theme {
			counts[name]++
			if c := counts[name]; c > counts[best] || c == counts[best] && name < best {
				best = name
			}
		}
	}
	if best != "" {
		return best
	}
	types := map[model.Layout][]string{
		model.BlankLayout: {"blank"}, model.TitleLayout: {"title"}, model.TitleContentLayout: {"obj", "tx", "objTx", "twoObj"},
	}[slide.Layout]
	var first string
	for _, part := range k.layouts {
		if k.themeOf(part.Links).Model() != theme {
			continue
		}
		if i := slices.Index(types, part.Props[propLayoutType]); i >= 0 {
			best, types = part.Name, types[:i] // but for one of a type before
		}
		first = cmp.Or(first, part.Name)
	}
	if first == "" && len(k.layouts) > 0 {
		first = k.layouts[0].Name // of no theme that holds
	}
	return cmp.Or(best, first)
}

// withTables returns o with the definitions of the table styles of p in their
// part, which it adds when o has none: a copy, o left as it is, which it returns
// when neither has any. It gives k these definitions and the themes of the
// slides.
func (k *kept) withTables(o *model.Original, p *model.Presentation) *model.Original {
	name, old := linkTo(o.Links, relTableStyles), &dml.TableStyles{}
	if part := k.originals[name]; part != nil {
		_ = readKept(part.Data, func(x *xmlx.Reader, root xml.StartElement) (err error) {
			old, err = dml.ReadTableStyles(x, root)
			return err
		})
	}
	if len(p.TableStyles) == 0 && len(old.Styles) == 0 {
		return o
	}
	for _, layout := range k.slides {
		var links []model.OriginalLink
		if part := k.originals[layout]; part != nil {
			links = part.Links
		}
		k.themes = append(k.themes, k.themeOf(links))
	}
	k.tables = defineTables(p, old, func(slide int) *dml.Theme { return k.themes[slide] }, k.themeOf(o.Links))
	var b bytes.Buffer
	_ = xmlx.WriteDocument(&b, k.tables.Write) // a bytes.Buffer fails no write
	c := *o
	c.Parts = slices.Clone(o.Parts)
	for i := range c.Parts {
		if c.Parts[i].Name == name {
			c.Parts[i].Data = b.Bytes()
			return &c
		}
	}
	c.Parts = append(c.Parts, model.OriginalPart{Name: tableStylesName, MediaType: typeTableStyles, Data: b.Bytes()})
	c.Links = append(slices.Clone(o.Links), model.OriginalLink{Kind: relTableStyles, Target: tableStylesName})
	return &c
}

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

// keptTheme returns the theme of master, a part among parts or nil, and the map
// of its colors.
func keptTheme(master *model.OriginalPart, parts map[string]*model.OriginalPart) (*dml.Theme, dml.ColorMap) {
	t, colorMap := dml.NewTheme(), dml.DefaultColorMap
	if master == nil {
		return t, colorMap
	}
	_ = readKept(master.Data, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
		colorMap, err = readColorMap(x)
		return err
	})
	if part := parts[linkTo(master.Links, opc.RelTheme)]; part != nil {
		t = dml.ThemeOf(part.Data, colorMap)
	}
	return t, colorMap
}

// withTheme returns o with the theme of p, when it is not that of its first
// master any more, in place of that one: for the masters of slides and of notes
// that had it, the others keeping theirs. It is a copy, o left as it is.
func withTheme(o *model.Original, p *model.Presentation) *model.Original {
	parts := partsByName(o)
	first, _ := keptTheme(parts[linkTo(o.Links, relSlideMaster)], parts)
	from, to := first.Model(), *p.Theme.OrDefault()
	if from == to {
		return o
	}
	c := *o
	c.Parts = slices.Clone(o.Parts)
	changed := partsByName(&c)
	for _, link := range o.Links {
		if link.Kind != relSlideMaster && link.Kind != relNotesMaster || parts[link.Target] == nil {
			continue
		}
		master := parts[link.Target]
		if t, colorMap := keptTheme(master, parts); t.Model() == from {
			if part := changed[linkTo(master.Links, opc.RelTheme)]; part != nil {
				part.Data = dml.ChangeTheme(part.Data, colorMap, from, to)
			}
		}
	}
	return &c
}

// partsByName returns the parts of o by name.
func partsByName(o *model.Original) map[string]*model.OriginalPart {
	parts := make(map[string]*model.OriginalPart, len(o.Parts))
	for i := range o.Parts {
		parts[o.Parts[i].Name] = &o.Parts[i]
	}
	return parts
}
