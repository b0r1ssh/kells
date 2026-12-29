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

// deck gathers the parts of a presentation but its slides, while it is written: those
// it keeps of its file, with what became of them, and those its file does not have.
type deck struct {
	p      *model.Presentation
	dir    string               // the folder of the file written: see linksOf
	slides map[*model.Slide]int // the slides, by their place
	o      *model.Original      // the parts, under the names their links give them
	index  map[string]int       // the places of the parts, by name in lower case
	taken  map[string]bool      // the names not to give a part, in lower case
	// names are the parts of the masters and of the layouts, looks what the pages
	// take their colors and their fonts from, and themes these, by look.
	names     map[model.Page]string
	looks     map[model.Page]look
	themes    map[string]*dml.Theme
	overrides map[model.Theme]string // the parts that override the theme of a master
	lastID    int64                  // the last ID of a master or of a layout
	tables    *dml.TableStyles
	styles    map[*dml.Theme]tableStyles
	notes     string // the part of the master of the notes, "" for none
}

// newDeck returns the parts of p, whose slides are slides, for a file of the folder dir
// that has the parts written too.
func newDeck(p *model.Presentation, dir string, slides map[*model.Slide]int, written []opc.Part) *deck {
	d := &deck{p: p, dir: dir, slides: slides, index: map[string]int{}, taken: map[string]bool{},
		names: map[model.Page]string{}, looks: map[model.Page]look{}, themes: map[string]*dml.Theme{},
		overrides: map[model.Theme]string{}, styles: map[*dml.Theme]tableStyles{}}
	for _, part := range written {
		d.taken[strings.ToLower(part.Name)] = true
	}
	if o := p.Original.Of(formatName); o != nil {
		c := *o
		c.Parts, c.Links = slices.Clone(o.Parts), slices.Clone(o.Links)
		d.o = &c
		d.followSlides()
	} else {
		d.o = &model.Original{Format: formatName, Main: presentationName, Fragments: map[string][]byte{"defaultTextStyle": []byte(defaultTextStyle)}}
	}
	d.reindex()
	d.addMasters()
	if p.Original.Of(formatName) == nil {
		d.link(relPresProps, d.add("ppt/presProps.xml", typePresProps, []byte(presPropsXML)))
	}
	for _, s := range p.Slides {
		over := d.looks[s.Layout]
		d.looks[s] = d.dress(s, over, over)
	}
	d.addNotesMaster()
	d.addTables()
	for _, m := range p.Masters {
		for _, l := range m.Layouts {
			d.writeLayout(l)
		}
		d.writeMaster(m)
	}
	return d
}

// followSlides gives the links of the parts to slides the names that these have now. A
// click that leads to a slide removed does nothing any more.
func (d *deck) followSlides() {
	if d.o.Slides == nil {
		return
	}
	for i := range d.o.Parts {
		part, links := &d.o.Parts[i], []model.OriginalLink(nil)
		for _, l := range part.Links {
			if l.Kind == relSlide && l.ToPart() {
				n, ok := d.slides[d.o.Slides[l.Target]]
				if !ok {
					part.Data = clickRE(l.ID).ReplaceAll(part.Data, nil)
					continue
				}
				l.Target = slideName(n)
			}
			links = append(links, l)
		}
		part.Links = links
	}
}

// clickRE returns what finds the clicks of the link called id.
func clickRE(id string) *regexp.Regexp {
	const click, attrs = `[\w.-]+:hlink(?:Click|Hover|MouseOver)`, `(?:[^>"']|"[^"]*"|'[^']*')*?`
	return regexp.MustCompile(`(?s)<` + click + `\s` + attrs + `["']` + regexp.QuoteMeta(id) + `["']` + attrs + `(?:/>|>.*?</` + click + `>)`)
}

// reindex finds the places of the parts again.
func (d *deck) reindex() {
	clear(d.index)
	for i, part := range d.o.Parts {
		d.index[strings.ToLower(part.Name)] = i
	}
}

// part returns the part called name, nil for none.
func (d *deck) part(name string) *model.OriginalPart {
	if i, ok := d.index[strings.ToLower(name)]; ok {
		return &d.o.Parts[i]
	}
	return nil
}

// add adds a part of data and returns its name: name, or when it is taken, or ends
// with "#" but for its extension, with the first number after it that makes it free.
func (d *deck) add(name, mediaType string, data []byte) string {
	base, ext := name[:strings.LastIndexByte(name, '.')], name[strings.LastIndexByte(name, '.'):]
	base, numbered := strings.CutSuffix(base, "#")
	name = base + ext
	for n := 1; numbered || d.has(name); n++ {
		name, numbered = base+strconv.Itoa(n)+ext, false
	}
	d.index[strings.ToLower(name)] = len(d.o.Parts)
	d.o.Parts = append(d.o.Parts, model.OriginalPart{Name: name, MediaType: mediaType, Data: data})
	return name
}

// has reports whether a part, or the relationships of one, may be called name.
func (d *deck) has(name string) bool {
	_, part := d.index[strings.ToLower(name)]
	return part || d.taken[strings.ToLower(name)] || d.taken[strings.ToLower(opc.RelsName(name))]
}

// link links the presentation to the part called name.
func (d *deck) link(kind, name string) {
	d.o.Links = append(d.o.Links, model.OriginalLink{Kind: kind, Target: name})
}

// picture returns the part of pic, which it adds when none has it.
func (d *deck) picture(pic *model.Picture) string {
	for i := range d.o.Parts {
		if part := &d.o.Parts[i]; strings.HasPrefix(part.MediaType, "image/") && bytes.Equal(part.Data, pic.Data) {
			return part.Name
		}
	}
	return d.add("ppt/media/image#."+pic.Type.Extension(), pic.Type.MediaType(), pic.Data)
}

// read returns what page, a master or a layout, was in the part it has, and what that
// part has of it; nil for a page that the file of the presentation does not have.
func (d *deck) read(page model.Page) (model.Page, *model.Original) {
	o := model.OriginalOf(page).Of(formatName)
	if o == nil || d.part(o.Main) == nil {
		return nil, nil
	}
	return model.Remembered(page), o
}

// addMasters gives the masters of the presentation, and their layouts, their parts, and
// their themes: those of its file, with what changed of them, or new ones.
func (d *deck) addMasters() {
	masters, ids := map[string]bool{}, map[string]bool{}
	d.lastID = minMasterID - 1
	for _, m := range d.p.Masters {
		if _, o := d.read(m); o != nil {
			part := d.part(o.Main)
			masters[part.Name] = true
			id, _ := strconv.ParseInt(part.Props[propMasterID], 10, 64)
			d.lastID = max(d.lastID, id)
			for _, l := range layoutIDs(part.Data) {
				d.lastID = max(d.lastID, l.id)
			}
		}
	}
	d.o.Links = slices.DeleteFunc(d.o.Links, func(l model.OriginalLink) bool {
		return l.Kind == opc.RelTheme || l.Kind == relSlideMaster && !masters[l.Target]
	})
	name := func(page model.Page, name, mediaType string) *model.OriginalPart {
		if _, o := d.read(page); o != nil {
			d.names[page] = o.Main
		} else {
			d.names[page] = d.add(name, mediaType, nil)
		}
		return d.part(d.names[page])
	}
	for _, m := range d.p.Masters {
		part := name(m, "ppt/slideMasters/slideMaster#.xml", typeSlideMaster)
		if !masters[part.Name] {
			d.link(relSlideMaster, part.Name)
		}
		if id := part.Props[propMasterID]; id == "" || ids[id] { // a new one, or one of a file without
			d.lastID++
			part.Props = map[string]string{propMasterID: strconv.FormatInt(d.lastID, 10)}
		}
		ids[part.Props[propMasterID]] = true
		for _, l := range m.Layouts {
			name(l, "ppt/slideLayouts/slideLayout#.xml", typeSlideLayout)
		}
		d.addTheme(m)
		for _, l := range m.Layouts {
			own := d.looks[m]
			if part := d.part(d.names[l]); part.Data != nil {
				own.override = linkTo(part.Links, relThemeOverride)
				if colors := colorsOver(part.Data); colors != nil {
					own.colors = colors
				}
			}
			d.looks[l] = d.dress(l, own, d.looks[m])
		}
	}
	d.link(opc.RelTheme, d.looks[d.p.Masters[0]].theme) // that of the presentation
}

// addTheme gives the master m its theme: that of its part, with the colors, the fonts
// and the name that changed, or a new one.
func (d *deck) addTheme(m *model.Master) {
	th, master := d.p.ThemeOf(m).OrDefault(), d.part(d.names[m])
	name := linkTo(master.Links, opc.RelTheme)
	kept := d.part(name)
	if kept == nil {
		colors := dml.MapOf(th)
		data := dml.Rename([]byte(dml.ThemeXML(th, colors)), m.Name)
		d.looks[m] = look{theme: d.add("ppt/theme/theme#.xml", opc.TypeTheme, data), colors: colors}
		return
	}
	in := func(data []byte, colors dml.ColorMap) model.Theme { return dml.ThemeOf(data, colors).Model() }
	data, colors := kept.Data, colorMapOf(master.Data)
	if from := in(data, colors); from != *th {
		data = nil
		for _, c := range []dml.ColorMap{colors.Following(&from, th), dml.MapOf(th)} {
			if changed := dml.ChangeTheme(kept.Data, c, in(kept.Data, c), *th); data == nil && in(changed, c) == *th {
				data, colors = changed, c
			}
		}
		if data == nil { // a part damaged
			colors = dml.MapOf(th)
			data = []byte(dml.ThemeXML(th, colors))
		}
	}
	if before, _ := d.read(m); before == nil || before.(*model.Master).Name != m.Name {
		data = dml.Rename(data, m.Name)
	}
	if !bytes.Equal(data, kept.Data) {
		if from, to := in(kept.Data, dml.DefaultColorMap), in(data, dml.DefaultColorMap); m == d.p.Masters[0] && from != to {
			d.followTheme(from, to)
		}
		shared := func(part model.OriginalPart) bool {
			return part.MediaType == typeSlideMaster && linkTo(part.Links, opc.RelTheme) == name
		}
		if one := slices.IndexFunc(d.o.Parts, shared); slices.ContainsFunc(d.o.Parts[one+1:], shared) {
			links := kept.Links
			name = d.add("ppt/theme/theme#.xml", opc.TypeTheme, data)
			d.part(name).Links = links
		} else {
			kept.Data = data
		}
	}
	d.looks[m] = look{theme: name, colors: colors}
}

// followTheme gives the masters of notes and of handouts of the theme from the theme
// to: that of the first master, which changes, both as light pages have them.
func (d *deck) followTheme(from, to model.Theme) {
	for _, l := range d.o.Links {
		if l.Kind != relNotesMaster && l.Kind != relHandoutMaster {
			continue
		}
		if master := d.part(l.Target); master != nil {
			part := d.part(linkTo(master.Links, opc.RelTheme))
			if part != nil && dml.ThemeOf(part.Data, dml.DefaultColorMap).Model() == from {
				part.Data = dml.ChangeTheme(part.Data, dml.DefaultColorMap, from, to)
			}
		}
	}
}

// dress returns the look that gives page, a layout or a slide, its theme: own, that it
// has in its file, or over, that of its master or of its layout, when they still do; or
// else over with the colors of its map swapped, or with a part that overrides its theme.
func (d *deck) dress(page model.Page, own, over look) look {
	th := *d.p.ThemeOf(page).OrDefault()
	swapped := over
	swapped.colors = over.colors.Swapped()
	for _, lk := range []look{own, over, swapped} {
		if d.theme(lk).Model() == th {
			return lk
		}
	}
	colors := dml.MapOf(&th)
	name := d.overrides[th]
	if name == "" {
		name = d.add("ppt/theme/themeOverride#.xml", typeThemeOverride, []byte(dml.OverrideXML(&th, colors)))
		d.overrides[th] = name
	}
	return look{theme: over.theme, override: name, colors: colors}
}

// theme returns the theme of the look lk, read once.
func (d *deck) theme(lk look) *dml.Theme {
	t := d.themes[lk.key()]
	if t == nil {
		t = lk.read(d.part, func(map[string]opc.Rel) dml.Pictures { return dml.Pictures{} })
		d.themes[lk.key()] = t
	}
	return t
}

// colorsIn returns the color map that page, a layout or a slide of the master m, gives
// its colors: nil for that of its master, unless its file gives it was, the same.
func (d *deck) colorsIn(page model.Page, m *model.Master, was dml.ColorMap) dml.ColorMap {
	lk := d.looks[page]
	if lk.override == "" && lk.colors.Key() == d.looks[m].colors.Key() && (was == nil || was.Key() != lk.colors.Key()) {
		return nil
	}
	return lk.colors
}

// addNotesMaster adds a master of the notes, in the theme of the first master, when the
// presentation has notes and no master for them.
func (d *deck) addNotesMaster() {
	if d.notes = linkTo(d.o.Links, relNotesMaster); d.notes != "" || !d.p.HasNotes() {
		return
	}
	theme := d.add("ppt/theme/theme#.xml", opc.TypeTheme, d.part(d.looks[d.p.Masters[0]].theme).Data)
	d.part(theme).Links = d.part(d.looks[d.p.Masters[0]].theme).Links
	d.notes = d.add("ppt/notesMasters/notesMaster#.xml", typeNotesMaster, []byte(notesMasterXML))
	d.part(d.notes).Links = []model.OriginalLink{{ID: "rId1", Kind: opc.RelTheme, Target: theme}}
	d.link(relNotesMaster, d.notes)
}

// notesTheme returns the theme of the notes: that of their master, whose pages are light
// in a dark theme too, as those of PowerPoint.
func (d *deck) notesTheme() *model.Theme {
	master := d.part(d.notes)
	th := d.theme(look{theme: linkTo(master.Links, opc.RelTheme), colors: colorMapOf(master.Data)}).Model()
	return &th
}

// addTables gives the presentation the definitions of its table styles, in the part that
// has those of its file, or in a new one.
func (d *deck) addTables() {
	name, old := linkTo(d.o.Links, relTableStyles), &dml.TableStyles{}
	if part := d.part(name); part != nil {
		_ = readKept(part.Data, func(x *xmlx.Reader, root xml.StartElement) (err error) {
			old, err = dml.ReadTableStyles(x, root)
			return err
		})
	}
	d.tables = defineTables(d.p, old, func(page model.Page) *dml.Theme { return d.theme(d.looks[page]) })
	if len(d.p.TableStyles)+len(old.Styles) == 0 && d.p.Original.Of(formatName) != nil {
		return // as its file has it
	}
	data := document(d.tables.Write)
	if part := d.part(name); part != nil {
		part.Data = data
	} else {
		d.link(relTableStyles, d.add("ppt/tableStyles.xml", typeTableStyles, data))
	}
}

// tablesOf returns the table styles as the tables of page take them.
func (d *deck) tablesOf(page model.Page) tableStyles {
	t := d.theme(d.looks[page])
	ts, ok := d.styles[t]
	if !ok {
		ts = tableStylesOf(d.p, d.tables, t)
		d.styles[t] = ts
	}
	return ts
}

// sweep leaves out the parts that none of links leads to, nor the presentation.
func (d *deck) sweep(links []model.OriginalLink) {
	reached := map[string]bool{}
	links = slices.Concat(links, d.o.Links)
	for len(links) > 0 {
		l := links[len(links)-1]
		links = links[:len(links)-1]
		if part := d.part(l.Target); part != nil && l.ToPart() && !reached[part.Name] {
			reached[part.Name] = true
			links = append(links, part.Links...)
		}
	}
	d.o.Parts = slices.DeleteFunc(d.o.Parts, func(part model.OriginalPart) bool { return !reached[part.Name] })
	d.reindex()
}

// minMasterID is the first ID of the masters and of the layouts, which share them.
const minMasterID = 1 << 31

// layoutID is what a master gives a layout: its ID and its relationship.
type layoutID struct {
	id  int64
	rel string
}

// layoutIDs returns those of master, the part of a master.
func layoutIDs(master []byte) []layoutID {
	var ids []layoutID
	_ = readKept(master, func(x *xmlx.Reader, _ xml.StartElement) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != pn("sldLayoutIdLst") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if rel, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok {
					id, _ := strconv.ParseInt(attr(se, "id"), 10, 64)
					ids = append(ids, layoutID{id: id, rel: strings.TrimSpace(rel)})
				}
				return nil
			})
		})
	})
	return ids
}

// writeLayout writes the layout l in its part.
func (d *deck) writeLayout(l *model.Layout) {
	links := newLinker(d.part(d.names[l]).Links)
	links.only(relSlideMaster, d.names[l.Master])
	links.only(relThemeOverride, d.looks[l].override)
	was := colorsOver(d.part(d.names[l]).Data)
	d.write(l, links, sheetRest{colors: was}, sheetRest{colors: d.colorsIn(l, l.Master, was)})
}

// writeMaster writes the master m in its part, with its layouts.
func (d *deck) writeMaster(m *model.Master) {
	part := d.part(d.names[m])
	links := newLinker(slices.DeleteFunc(slices.Clone(part.Links), func(link model.OriginalLink) bool {
		return link.Kind == relSlideLayout && !slices.ContainsFunc(m.Layouts, func(l *model.Layout) bool { return d.names[l] == link.Target })
	}))
	was := sheetRest{colors: colorMapOf(part.Data), layouts: layoutIDs(part.Data), first: m == d.p.Masters[0]}
	is := sheetRest{colors: d.looks[m].colors, first: was.first}
	for _, l := range m.Layouts {
		rel := links.to(relSlideLayout, d.names[l], false)
		if i := slices.IndexFunc(was.layouts, func(id layoutID) bool { return id.rel == rel }); i >= 0 {
			is.layouts = append(is.layouts, was.layouts[i])
			continue
		}
		d.lastID++
		is.layouts = append(is.layouts, layoutID{id: d.lastID, rel: rel})
	}
	links.only(opc.RelTheme, d.looks[m].theme)
	d.write(m, links, was, is)
}

// write writes page, a master or a layout, in its part: the whole of it, or what changed
// of it since its file was read, which was tells with was, as is does with is.
func (d *deck) write(page model.Page, links *linker, was, is sheetRest) {
	name := d.names[page]
	before, o := d.read(page)
	data := d.part(name).Data
	if before == nil || model.Changed(page) || !was.same(is) {
		pl := d.linksOf(page, links)
		if before != nil {
			data = rewrite(data, o, linksOf(before, links, d.picture, d.dir, nil), pl, was, is)
		}
		if data == nil {
			pl.number(1)
			data = document(func(x *xmlx.Writer) { writeSheet(x, pl, is) })
		}
		links.sweep(data)
	}
	part := d.part(name) // which parts added may have moved
	part.Data, part.Links = data, links.links
}

// linksOf returns what the shapes of page refer to, linked with links, the styles of its
// tables, and the kind of title of a slide, that of its layout, which is written.
func (d *deck) linksOf(page model.Page, links *linker) *pageLinks {
	pl := linksOf(page, links, d.picture, d.dir, d.slides)
	pl.tables = d.tablesOf(page)
	if s, ok := page.(*model.Slide); ok {
		pl.centered = bytes.Contains(d.part(d.names[s.Layout]).Data, []byte(`"ctrTitle"`))
	}
	return pl
}

// document returns the XML document that write writes.
func document(write func(x *xmlx.Writer)) []byte {
	var b bytes.Buffer
	_ = xmlx.WriteDocument(&b, write) // a bytes.Buffer fails no write
	return b.Bytes()
}
