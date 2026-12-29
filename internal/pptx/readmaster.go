package pptx

import (
	"encoding/xml"
	"maps"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// sheet is a part of shapes, while it is read: a slide, a layout, a master or a
// page of notes.
type sheet struct {
	page  model.Page // nil for a page of notes
	rels  map[string]opc.Rel
	theme *dml.Theme
	// placeholders are those among its shapes.
	placeholders map[*model.Shape]phRef
	// conns joins its connectors to their shapes.
	conns dml.Connections
	// groupFill is the fill of the group of shapes read.
	groupFill model.Filling
	// shapes are what the part has of its shapes, for a master and a layout.
	shapes map[*model.Shape]model.OriginalShape
}

// part returns the part called name: one the presentation keeps, or else as the
// file has it; nil for none.
func (r *reader) part(name string) *model.OriginalPart {
	key := strings.ToLower(name)
	if part, ok := r.parts[key]; ok || r.zr.File(name) == nil {
		return part
	}
	part, ok := opc.ReadPart(r.zr, name)
	if !ok {
		part = nil
	}
	r.parts[key] = part
	return part
}

// linked returns the relationships of part by ID, their targets by name.
func linked(part *model.OriginalPart) map[string]opc.Rel {
	rels := make(map[string]opc.Rel, len(part.Links))
	for _, l := range part.Links {
		rels[l.ID] = opc.Rel{ID: l.ID, Type: l.Kind, Target: l.Target, External: l.External}
	}
	return rels
}

// readMasters reads the masters of the presentation, of the relationships ids in
// rels, with their layouts, in their order. The theme of the first one is that of
// the presentation.
func (r *reader) readMasters(rels []opc.Rel, ids []string) {
	byID := resolveRels(r.main, rels)
	for _, id := range ids {
		if rel, ok := byID[id]; ok && rel.Type == relSlideMaster && !rel.External {
			r.master(rel.Target)
		}
	}
	for _, rel := range rels { // those the presentation does not name
		if rel.Type == relSlideMaster && !rel.External {
			r.master(byID[rel.ID].Target)
		}
	}
	if len(r.p.Masters) == 0 {
		r.first = r.themeOf(look{colors: dml.DefaultColorMap})
	}
}

// master returns the master of the part called name, read once with its layouts;
// nil for none.
func (r *reader) master(name string) *model.Master {
	key := strings.ToLower(name)
	if m, ok := r.masters[key]; ok {
		return m
	}
	part := r.part(name)
	if part == nil {
		return nil
	}
	m := &model.Master{}
	r.masters[key] = m
	r.p.Masters = append(r.p.Masters, m)
	lk := look{theme: linkTo(part.Links, opc.RelTheme), colors: dml.DefaultColorMap}
	var layouts []string
	r.readSheet(m, part, &lk, func(x *xmlx.Reader, se xml.StartElement) error {
		switch se.Name {
		case pn("sldLayoutIdLst"):
			layouts = nil
			return x.Children(func(se xml.StartElement) error {
				if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok {
					layouts = append(layouts, strings.TrimSpace(id))
				}
				return nil
			})
		case pn("txStyles"):
			return x.Children(func(se xml.StartElement) (err error) {
				switch se.Name {
				case pn("titleStyle"):
					m.Titles, err = r.text(nil).ReadLevels(x, nil)
				case pn("bodyStyle"):
					m.Content, err = r.text(nil).ReadLevels(x, nil)
				}
				return err
			})
		}
		return nil
	})
	if th := r.theme.Model(); r.first == nil {
		r.first = r.theme
		r.p.SetTheme(th)
	} else if th != *r.p.Theme.OrDefault() {
		m.Theme = &th
	}
	if theme := r.part(lk.theme); theme != nil {
		_ = readKept(theme.Data, func(_ *xmlx.Reader, root xml.StartElement) error {
			m.Name = attr(root, "name")
			return nil
		})
	}
	rels := linked(part)
	for _, id := range layouts {
		if rel, ok := rels[id]; ok && rel.Type == relSlideLayout && !rel.External {
			r.layout(rel.Target, m)
		}
	}
	return m
}

// layout returns the layout of the part called name, read once, of the master m, or
// for nil of the one it names; nil for none.
func (r *reader) layout(name string, m *model.Master) *model.Layout {
	key := strings.ToLower(name)
	if l, ok := r.layouts[key]; ok {
		return l
	}
	part := r.part(name)
	if part == nil {
		return nil
	}
	if m == nil {
		m = r.master(linkTo(part.Links, relSlideMaster))
		if l, ok := r.layouts[key]; ok || m == nil {
			return l // read with its master
		}
	}
	l := &model.Layout{Master: m}
	r.layouts[key] = l
	m.Layouts = append(m.Layouts, l)
	lk, typ := r.looks[m], ""
	r.readSheet(l, part, &lk, func(_ *xmlx.Reader, se xml.StartElement) error {
		if se.Name == pn("sldLayout") {
			typ, l.HideMasterShapes = attr(se, "type"), off(attr(se, "showMasterSp"))
		}
		return nil
	})
	var ok bool
	if l.Kind, ok = layoutKinds[typ]; !ok { // one of the user, or of another type
		l.Kind = l.KindOfRoles()
	}
	l.Theme = r.ownTheme(m)
	return l
}

// off reports whether the boolean attribute value v is given, and false.
func off(v string) bool { return v != "" && !on(v) }

// ownTheme returns the theme of the page read, nil when it is that of above, the
// page over it.
func (r *reader) ownTheme(above model.Page) *model.Theme {
	th := r.theme.Model()
	if th == *r.p.ThemeOf(above).OrDefault() {
		return nil
	}
	return &th
}

// layoutKinds are the kinds of the layouts by their type.
var layoutKinds = map[string]model.LayoutKind{"blank": model.BlankLayout, "title": model.TitleLayout, "obj": model.TitleContentLayout,
	"tx": model.TitleContentLayout, "titleOnly": model.TitleOnlyLayout, "secHead": model.SectionHeaderLayout, "twoObj": model.TwoContentLayout}

// readSheet reads page, a master or a layout, of part: its shapes, its background,
// its name, and what other reads of its root and of the elements it holds. lk is the
// look of the page over it, which it makes that of page. What follows the damage of a
// part damaged is left out, and the part is written anew: the slides are worth more
// than their layouts.
func (r *reader) readSheet(page model.Page, part *model.OriginalPart, lk *look, other func(x *xmlx.Reader, se xml.StartElement) error) {
	if name := linkTo(part.Links, relThemeOverride); name != "" {
		lk.override = name
	}
	err := r.readPage(page, linked(part), lk, func(fn func(x *xmlx.Reader, root xml.StartElement) error) error {
		return readKept(part.Data, fn)
	}, other)
	r.looks[page] = *lk
	r.settlePlaceholders(page)
	if r.kept && err == nil {
		o := &model.Original{Format: formatName, Main: part.Name, Shapes: r.shapes}
		r.remember = append(r.remember, func() { o.Remember(page) })
	}
}

// readPage reads page, of the relationships rels, with read, which gives a reader of
// its part and the root of it: its name, its background and its shapes, in the
// colors of the map it has, or else of that of lk, which it gives this map; and what
// other reads of its root and of the elements it holds.
func (r *reader) readPage(page model.Page, rels map[string]opc.Rel, lk *look, read func(fn func(x *xmlx.Reader, root xml.StartElement) error) error,
	other func(x *xmlx.Reader, se xml.StartElement) error) error {
	for {
		r.sheet = sheet{page: page, rels: rels, theme: r.themeOf(*lk), placeholders: map[*model.Shape]phRef{}}
		if _, slide := page.(*model.Slide); !slide {
			r.shapes = map[*model.Shape]model.OriginalShape{}
		}
		shapes, background := page.Drawn()
		*shapes, *background = nil, model.Filling{}
		colors := lk.colors
		err := read(func(x *xmlx.Reader, root xml.StartElement) error {
			if err := other(x, root); err != nil {
				return err
			}
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("cSld"):
					switch page := page.(type) {
					case *model.Layout:
						page.Name = attr(se, "name")
					case *model.Slide:
						page.Name = attr(se, "name")
					}
					return x.Children(func(se xml.StartElement) error {
						switch se.Name {
						case pn("bg"):
							return r.readBackground(x, background)
						case pn("spTree"):
							return r.readTree(x, shapes)
						}
						return nil
					})
				case pn("clrMap"):
					colors = dml.ReadColorMap(se)
				case pn("clrMapOvr"):
					return x.Children(func(se xml.StartElement) error {
						if se.Name == an("overrideClrMapping") {
							colors = dml.ReadColorMap(se)
						}
						return nil
					})
				}
				return other(x, se)
			})
		})
		if maps.Equal(colors, lk.colors) {
			return err
		}
		lk.colors = colors // those read are of another map, which the part gives after its shapes
	}
}

// readTree reads the shape tree x is in into shapes.
func (r *reader) readTree(x *xmlx.Reader, shapes *[]*model.Shape) error {
	element := -1
	err := x.Children(func(se xml.StartElement) error {
		element++
		n := len(*shapes)
		err := r.readElement(x, se, 0, shapes)
		if r.shapes != nil {
			for _, sh := range (*shapes)[n:] {
				of := r.shapes[sh]
				of.Element = element
				r.shapes[sh] = of
			}
		}
		return err
	})
	r.conns.Resolve()
	return err
}

// readName reads the p:cNvPr se of the shape sh: its ID, by which connectors join
// it.
func (r *reader) readName(se xml.StartElement, sh *model.Shape) {
	id := attr(se, "id")
	r.conns.Shape(id, sh)
	if r.shapes != nil {
		n, _ := strconv.Atoi(id)
		r.shapes[sh] = model.OriginalShape{Element: -1, ID: n}
	}
}

// themeOf returns the theme of the look lk, read once, with the default text style of
// the presentation in its colors.
func (r *reader) themeOf(lk look) *dml.Theme {
	if t, ok := r.themes[lk.key()]; ok {
		return t
	}
	t := lk.read(r.part, r.pictures)
	r.themes[lk.key()] = t
	_ = opc.ReadXML(r.zr, r.main, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) (err error) {
			if se.Name == pn("defaultTextStyle") {
				t.Text, err = dml.TextReader{Theme: t}.ReadLevels(x, nil)
			}
			return err
		})
	})
	return t
}

// pictures returns the pictures of the relationships rels.
func (r *reader) pictures(rels map[string]opc.Rel) dml.Pictures {
	return dml.Pictures{Zip: r.zr, Rels: rels, Seen: r.seen}
}
