package pptx

import (
	"encoding/xml"
	"errors"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// reader reads the parts of a pptx file into a presentation.
type reader struct {
	zr    *zipx.Reader
	main  string // the part of the presentation
	p     *model.Presentation
	first *dml.Theme // that of the presentation, of its first master
	sheet            // the part of shapes read
	// parts are those read whole, by name: those the presentation keeps, when
	// it does, masters and layouts among them.
	parts map[string]*model.OriginalPart
	kept  bool
	// The masters and the layouts read, by the names of their parts, and what
	// they give the pages under them; the themes read, by look, and the
	// pictures, by part.
	masters map[string]*model.Master
	layouts map[string]*model.Layout
	looks   map[model.Page]look
	themes  map[string]*dml.Theme
	seen    map[string]*model.Picture
	// tables are the definitions of the table styles.
	tables *dml.TableStyles
	// jumps are the shapes a click on which goes to a slide, with the
	// part of that slide, which slides gives once all are read.
	jumps  map[*model.Shape]string
	slides map[string]*model.Slide
	// remember keeps what the masters and the layouts are, once all is read.
	remember []func()
}

// Read reads the presentation of the package of src, a pptx file: its
// properties, the size of its slides and its slides, in order, with their
// shapes.
func (Codec) Read(src *codec.Source) (*model.Presentation, error) {
	zr := src.Zip
	main, _, err := opc.MainPart(zr)
	if err != nil {
		return nil, err
	}
	rels, err := opc.ReadRels(zr, main)
	if err != nil {
		return nil, err
	}
	r := &reader{zr: zr, main: main, p: &model.Presentation{}, parts: map[string]*model.OriginalPart{},
		masters: map[string]*model.Master{}, layouts: map[string]*model.Layout{}, looks: map[model.Page]look{},
		themes: map[string]*dml.Theme{}, seen: map[string]*model.Picture{},
		tables: &dml.TableStyles{}, jumps: map[*model.Shape]string{}, slides: map[string]*model.Slide{}}
	// Properties damaged do not keep the presentation from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.p.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	var slides, masters []string
	masterIDs := map[string]string{} // the ID of each master, by its relationship
	var kept *opc.Fragments          // of presentation.xml
	err = opc.ReadRaw(zr, main, func(x *xmlx.Reader, root xml.StartElement) error {
		kept = opc.NewFragments(root, ownNamespaces)
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case pn("sldSz"):
				w, _ := number(se, "cx")
				h, _ := number(se, "cy")
				if w > 0 && h > 0 && (w != model.DefaultSlideWidth || h != model.DefaultSlideHeight) {
					r.p.SlideWidth, r.p.SlideHeight = w, h
				}
			case pn("sldIdLst"):
				return x.Children(func(se xml.StartElement) error {
					if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && se.Name == pn("sldId") {
						slides = append(slides, id)
					}
					return nil
				})
			case pn("sldMasterIdLst"):
				return x.Children(func(se xml.StartElement) error {
					if rid, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && se.Name == pn("sldMasterId") {
						masters = append(masters, strings.TrimSpace(rid))
						masterIDs[strings.TrimSpace(rid)] = attr(se, "id")
					}
					return nil
				})
			case pn("defaultTextStyle"):
				return kept.Raw(x, "defaultTextStyle")
			case pn("modifyVerifier"):
				if h := modifyVerifier(se); h != nil {
					r.p.ModifyPassword = []model.PasswordHash{*h}
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if r.p.Original = r.keep(main, rels, masterIDs, kept.M); r.p.Original != nil {
		r.kept = true
		for i := range r.p.Original.Parts {
			part := &r.p.Original.Parts[i]
			r.parts[strings.ToLower(part.Name)] = part
		}
	}
	r.readMasters(rels, masters)
	if err := r.readTableStyles(rels); err != nil {
		return nil, err
	}
	byID := make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		byID[rel.ID] = rel
	}
	for _, id := range slides {
		rel, ok := byID[id]
		if !ok || rel.External || rel.Type != relSlide {
			continue
		}
		name := opc.Resolve(main, rel.Target)
		if zr.File(name) == nil {
			continue
		}
		s, err := r.readSlide(name)
		if err != nil {
			return nil, err
		}
		r.p.Slides = append(r.p.Slides, s)
		r.slides[name] = s
	}
	for sh, name := range r.jumps {
		if s := r.slides[name]; s != nil {
			sh.Action = model.Action{Kind: model.SlideAction, Slide: s}
		}
	}
	r.p.TableStyles = r.tables.Shown(r.first)
	r.p.Complete()
	for _, remember := range r.remember {
		remember()
	}
	if r.kept {
		for i := range r.p.Original.Parts {
			part := &r.p.Original.Parts[i]
			if pic := r.seen[strings.ToLower(part.Name)]; pic != nil {
				part.Data = pic.Data // the same, held once
			}
		}
	}
	return r.p, nil
}

// readTableStyles reads the definitions of the table styles, those before the
// damage of a part damaged.
func (r *reader) readTableStyles(rels []opc.Rel) error {
	for _, rel := range rels {
		name := opc.Resolve(r.main, rel.Target)
		if rel.Type != relTableStyles || rel.External || r.zr.File(name) == nil {
			continue
		}
		err := opc.ReadRaw(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) (err error) {
			r.tables, err = dml.ReadTableStyles(x, root)
			return err
		})
		if errors.Is(err, errs.ErrCorrupt) {
			return nil
		}
		return err
	}
	return nil
}

// readSlide reads the slide part called name: whether the slide show skips it, its
// layout, its background, its shapes, its placeholders, and its notes.
func (r *reader) readSlide(name string) (*model.Slide, error) {
	links, err := opc.ReadRels(r.zr, name)
	if err != nil {
		return nil, err
	}
	rels := resolveRels(name, links)
	s := &model.Slide{}
	lk := look{colors: dml.DefaultColorMap}
	for _, rel := range links {
		if rel.Type == relSlideLayout && !rel.External {
			s.Layout = r.layout(rels[rel.ID].Target, nil)
		}
	}
	if s.Layout != nil {
		lk = r.looks[s.Layout]
	}
	for _, rel := range links {
		if rel.Type == relThemeOverride && !rel.External {
			lk.override = rels[rel.ID].Target
		}
	}
	err = r.readPage(s, rels, &lk, func(fn func(x *xmlx.Reader, root xml.StartElement) error) error {
		return opc.ReadXMLRoot(r.zr, name, fn)
	}, func(_ *xmlx.Reader, se xml.StartElement) error {
		if se.Name == pn("sld") {
			s.Hidden, s.HideMasterShapes = off(attr(se, "show")), off(attr(se, "showMasterSp"))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.Layout != nil {
		s.Theme = r.ownTheme(s.Layout)
	}
	r.settlePlaceholders(s)
	for _, rel := range links {
		if rel.Type == relNotesSlide && !rel.External {
			if notes := rels[rel.ID].Target; r.zr.File(notes) != nil {
				if s.Notes, err = r.readNotes(notes); err != nil {
					return nil, err
				}
			}
			break
		}
	}
	return s, nil
}

// resolveRels returns rels, of the part called name, by ID, the targets in
// the package resolved.
func resolveRels(name string, rels []opc.Rel) map[string]opc.Rel {
	byID := make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		if !rel.External && !strings.HasPrefix(rel.Target, "#") {
			rel.Target = opc.Resolve(name, rel.Target)
		}
		byID[rel.ID] = rel
	}
	return byID
}

// readShapes reads the shapes of a shape tree or a group, at depth among
// groups, into shapes.
func (r *reader) readShapes(x *xmlx.Reader, depth int, shapes *[]*model.Shape) error {
	return x.Children(func(se xml.StartElement) error { return r.readElement(x, se, depth, shapes) })
}

// readElement reads se, an element of a shape tree or a group, at depth
// among groups: a shape, a group of shapes, or the alternate content of
// one.
func (r *reader) readElement(x *xmlx.Reader, se xml.StartElement, depth int, shapes *[]*model.Shape) error {
	switch se.Name {
	case pn("sp"), pn("cxnSp"):
		sh, err := r.readShape(x, se.Name == pn("cxnSp"))
		if sh != nil {
			*shapes = append(*shapes, sh)
		}
		return err
	case pn("pic"), pn("graphicFrame"):
		read := r.readPicture
		if se.Name == pn("graphicFrame") {
			read = r.readGraphicFrame
		}
		sh, err := read(x)
		if sh != nil {
			*shapes = append(*shapes, sh)
		}
		return err
	case pn("grpSp"):
		if depth >= model.MaxGroupDepth {
			return nil
		}
		return r.readGroup(x, depth, shapes)
	case xml.Name{Space: xmlx.NSCompatibility, Local: "AlternateContent"}:
		// Its fallback holds what its choice holds, in a form older
		// programs read.
		return x.Children(func(se xml.StartElement) error {
			if se.Name == (xml.Name{Space: xmlx.NSCompatibility, Local: "Fallback"}) {
				return r.readShapes(x, depth, shapes)
			}
			return nil
		})
	}
	return nil
}

// readGroup reads p:grpSp, at depth among groups: its alternative text,
// its frame and its shapes, from its top left corner, turned and mirrored
// as it is; nothing for a group of no shape.
func (r *reader) readGroup(x *xmlx.Reader, depth int, shapes *[]*model.Shape) error {
	g, outer := &model.Shape{Kind: model.GroupShape}, r.groupFill
	var gs dml.GroupSpace
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvGrpSpPr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == pn("cNvPr") {
					return r.readNonVisual(x, se, g)
				}
				return nil
			})
		case pn("grpSpPr"):
			var err error
			gs, err = dml.ReadGroupProperties(x, r.theme, dml.Look{Pictures: r.pictures(r.rels), GroupFill: outer})
			r.groupFill = gs.Fill
			return err
		}
		return r.readElement(x, se, depth+1, &g.Shapes) // a shape of the group
	})
	r.groupFill = outer
	for _, sh := range g.Shapes {
		if sh.Placeholder != model.NoPlaceholder { // which none of a group is
			r.p.Release(r.page, sh)
		}
	}
	if len(g.Shapes) > 0 {
		gs.Settle(g)
		*shapes = append(*shapes, g)
	}
	return err
}

// readNonVisual reads the p:cNvPr se of the shape sh: its ID, which
// connectors join it by, its alternative text, and what a click on it
// does, a jump to a slide resolved once the slides are read.
func (r *reader) readNonVisual(x *xmlx.Reader, se xml.StartElement, sh *model.Shape) error {
	sh.Alt = attr(se, "descr")
	r.readName(se, sh)
	return x.Children(func(se xml.StartElement) error {
		if se.Name != an("hlinkClick") {
			return nil
		}
		a, slide := dml.ReadClick(se, func(id string) (opc.Rel, bool) {
			rel, ok := r.rels[id]
			return rel, ok
		})
		sh.Action = a
		if slide != "" {
			r.jumps[sh] = slide
		}
		return nil
	})
}

// readShape reads p:sp, or p:cxnSp when connector: its kind, frame, fill,
// outline, arrowheads, alternative text and paragraphs.
func (r *reader) readShape(x *xmlx.Reader, connector bool) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.DrawnShape}
	look := dml.Look{Pictures: r.pictures(r.rels), GroupFill: r.groupFill}
	textBox := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvSpPr"), pn("nvCxnSpPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("cNvPr"):
					return r.readNonVisual(x, se, sh)
				case pn("cNvSpPr"):
					textBox = on(attr(se, "txBox"))
				case pn("cNvCxnSpPr"):
					return r.conns.ReadEnds(x, sh)
				case pn("nvPr"):
					return r.readPlaceholderRef(x, sh)
				}
				return nil
			})
		case pn("spPr"):
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		case pn("style"):
			return dml.ReadStyle(x, &look, r.theme)
		case pn("txBody"):
			return r.text(sh).ReadTextBody(x, sh, &look)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if ph, ok := r.placeholders[sh]; ok {
		ph.framed = look.Framed
		r.placeholders[sh] = ph
		// A placeholder of text: what it sets takes the place of what its layout
		// does, a value that office suites give shapes too.
		look.SetKind(sh, false, true)
		sh.Kind, sh.Levels = model.TextBoxShape, look.Levels
		model.SettleWarp(&sh.Text.Warp)
	} else {
		look.SetKind(sh, connector, textBox)
		model.SettleText(sh)
	}
	look.Apply(sh, r.theme)
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Fill, sh.Paragraphs = false, 0, nil
	}
	return sh, nil
}

// on reports whether the boolean attribute value v is true.
func on(v string) bool { return v == "1" || v == "true" || v == "on" }

// modifyVerifier returns the hash of the password that the modifyVerifier
// element se gives, the way of PowerPoint or that of ISO/IEC 29500 Strict;
// nil for none.
func modifyVerifier(se xml.StartElement) *model.PasswordHash {
	if alg := attr(se, "algorithmName"); alg != "" {
		return opc.PasswordHash(alg, attr(se, "hashValue"), attr(se, "saltValue"), attr(se, "spinValue"))
	}
	return opc.PasswordHash(opc.HashOfSid(attr(se, "cryptAlgorithmSid")), attr(se, "hashData"), attr(se, "saltData"), attr(se, "spinCount"))
}

// text returns the reader of the text of sh, a shape of the page read, or of a table
// for nil: with the colors and the fonts of its theme, the formats of the
// placeholder it takes after, and the targets of the hyperlinks of the page.
func (r *reader) text(sh *model.Shape) dml.TextReader {
	t := dml.TextReader{Theme: r.theme, Pictures: r.pictures(r.rels), Levels: r.theme.Text, Link: func(id string) string {
		if rel, ok := r.rels[id]; ok && rel.External && rel.Type == opc.RelHyperlink {
			return rel.Target
		}
		return ""
	}}
	if sh != nil && sh.Placeholder != model.NoPlaceholder && r.page != nil {
		t.Levels = r.p.Levels(r.page, sh)
	}
	return t
}
