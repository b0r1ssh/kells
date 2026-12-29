package pptx

import (
	"bytes"
	"encoding/xml"
	"regexp"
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
	handout     string      // the relationship of the master of handouts, "" for none
	layouts     []*model.OriginalPart
	slides      []string // the part of the layout of each slide
	fragments   map[string][]byte
	// tables are the definitions of the table styles, and themes the theme of
	// each slide, when the presentation has table styles.
	tables *dml.TableStyles
	themes []*dml.Theme
}

// keptOf returns what the writer copies of the parts p keeps, besides
// parts, the parts it writes: nil when p keeps none of a pptx file.
func keptOf(p *model.Presentation, parts []opc.Part) *kept {
	o := p.Original.Of(formatName)
	if o == nil {
		return nil
	}
	o = withThemeFonts(o, p)
	k := &kept{fragments: o.Fragments, tables: &dml.TableStyles{}}
	byName := make(map[string]*model.OriginalPart, len(o.Parts))
	for i := range o.Parts {
		part := &o.Parts[i]
		byName[part.Name] = part
		if part.MediaType == typeSlideLayout {
			k.layouts = append(k.layouts, part)
		}
	}
	for _, s := range p.Slides {
		k.slides = append(k.slides, k.layoutFor(p, layoutOf(s), s.Layout, byName))
	}
	o = k.withTables(o, p, byName)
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

// layoutFor returns the part of the layout a slide of layout l, whose
// layout was original, takes among the layouts of parts, those kept:
// original when kept, or else that most slides of p of layout l take, or
// else the first of the type of l, or else the first.
func (k *kept) layoutFor(p *model.Presentation, original string, l model.Layout, parts map[string]*model.OriginalPart) string {
	if parts[original] != nil {
		return original
	}
	counts, best := map[string]int{}, ""
	for _, s := range p.Slides {
		if name := layoutOf(s); s.Layout == l && parts[name] != nil {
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
	}[l]
	for _, t := range types {
		for _, part := range k.layouts {
			if part.Props[propLayoutType] == t {
				return part.Name
			}
		}
	}
	if len(k.layouts) == 0 {
		return ""
	}
	return k.layouts[0].Name
}

// withTables returns o, whose parts are parts, with the definitions of the
// table styles of p in their part, which it adds when o has none: a copy, o
// left as it is, which it returns when neither has any. It gives k these
// definitions and the themes of the slides.
func (k *kept) withTables(o *model.Original, p *model.Presentation, parts map[string]*model.OriginalPart) *model.Original {
	name, old := linkTo(o.Links, relTableStyles), &dml.TableStyles{}
	if part := parts[name]; part != nil {
		_ = readKept(part.Data, func(x *xmlx.Reader, root xml.StartElement) (err error) {
			old, err = dml.ReadTableStyles(x, root)
			return err
		})
	}
	if len(p.TableStyles) == 0 && len(old.Styles) == 0 {
		return o
	}
	themes := map[string]*dml.Theme{} // by the part of their master
	themeOf := func(links []model.OriginalLink) *dml.Theme {
		master := linkTo(links, relSlideMaster)
		if themes[master] == nil {
			themes[master] = keptTheme(parts[master], parts)
		}
		return themes[master]
	}
	for _, layout := range k.slides {
		var links []model.OriginalLink
		if part := parts[layout]; part != nil {
			links = part.Links
		}
		k.themes = append(k.themes, themeOf(links))
	}
	k.tables = defineTables(p, old, func(slide int) *dml.Theme { return k.themes[slide] }, themeOf(o.Links))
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

// keptTheme returns the theme of master, a part among parts or nil, in the
// colors of its color map.
func keptTheme(master *model.OriginalPart, parts map[string]*model.OriginalPart) *dml.Theme {
	t := dml.NewTheme()
	if master == nil {
		return t
	}
	if part := parts[linkTo(master.Links, opc.RelTheme)]; part != nil {
		_ = readKept(part.Data, func(x *xmlx.Reader, _ xml.StartElement) error { return t.Read(x) })
	}
	colorMap := dml.DefaultColorMap
	_ = readKept(master.Data, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
		colorMap, err = readColorMap(x)
		return err
	})
	t.MapColors(colorMap)
	return t
}

// fontsRE finds the Latin font of the headings and of the body in a theme.
var fontsRE = regexp.MustCompile(`(<a:(major|minor)Font>\s*<a:latin\b[^>]*?\btypeface=")([^"]*)(")`)

// withThemeFonts returns o with the theme of the first master of p in the
// fonts of p, when they differ: a copy, o left as it is.
func withThemeFonts(o *model.Original, p *model.Presentation) *model.Original {
	heading, body := p.ThemeFonts()
	theme := ""
	for _, part := range o.Parts {
		if link, ok := o.Link(part.Name); ok && link.Kind == relSlideMaster {
			for _, rel := range part.Links {
				if rel.Kind == opc.RelTheme && !rel.External {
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
