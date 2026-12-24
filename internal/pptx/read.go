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
	zr     *zipx.Reader
	p      *model.Presentation
	themes map[string]*dml.Theme // by the name of the master
	// masters gives the master of each layout, frames the placeholders of
	// each layout and master, and layoutTypes the type of each layout.
	masters     map[string]string
	frames      map[string][]phFrame
	layoutTypes map[string]string
	// The slide read: its relationships, the targets in the package
	// resolved, its theme, and the placeholders among its shapes.
	rels         map[string]opc.Rel
	theme        *dml.Theme
	placeholders map[*model.Shape]phRef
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
	r := &reader{zr: zr, p: &model.Presentation{}, themes: map[string]*dml.Theme{},
		masters: map[string]string{}, frames: map[string][]phFrame{}, layoutTypes: map[string]string{}}
	// Properties damaged do not keep the presentation from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.p.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	var slides []string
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
	}
	r.readThemeFonts(main, rels)
	r.p.Original = r.keep(main, rels, masterIDs, kept.M)
	return r.p, nil
}

// readThemeFonts reads the fonts of the theme of the presentation, of the
// headings and of the body: those of its first master, none when they are
// those of PowerPoint.
func (r *reader) readThemeFonts(main string, rels []opc.Rel) {
	for _, rel := range rels {
		if rel.Type != relSlideMaster || rel.External {
			continue
		}
		t := r.themeOf(opc.Resolve(main, rel.Target))
		if f := t.Font("+mj-lt"); f != model.DefaultHeadingFont {
			r.p.HeadingFont = f
		}
		if f := t.Font("+mn-lt"); f != model.DefaultBodyFont {
			r.p.BodyFont = f
		}
		return
	}
}

// readSlide reads the slide part called name: whether the slide show
// skips it, its background, its shapes, its placeholders and its layout,
// and its notes.
func (r *reader) readSlide(name string) (*model.Slide, error) {
	rels, err := opc.ReadRels(r.zr, name)
	if err != nil {
		return nil, err
	}
	r.rels = resolveRels(name, rels)
	layout, master := r.layoutOf(r.rels)
	r.theme = r.themeOf(master)
	r.placeholders = map[*model.Shape]phRef{}
	s := &model.Slide{}
	if f := r.zr.File(layout); f != nil {
		s.Original = &model.Original{Format: formatName, Links: []model.OriginalLink{{Kind: relSlideLayout, Target: strings.TrimPrefix(f.Name, "/")}}}
	}
	err = opc.ReadXMLRoot(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) error {
		if v := attr(root, "show"); v != "" && !on(v) {
			s.Hidden = true
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != pn("cSld") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("bg"):
					return r.readBackground(x, s)
				case pn("spTree"):
					return r.readShapes(x, identity, &s.Shapes)
				}
				return nil
			})
		})
	})
	if err != nil {
		return nil, err
	}
	r.resolvePlaceholders(s, layout, master)
	if !s.BackgroundColor.Set && s.BackgroundPicture == nil {
		r.inheritBackground(s, layout, master)
	}
	for _, rel := range rels {
		if rel.Type == relNotesSlide && !rel.External {
			if notes := opc.Resolve(name, rel.Target); r.zr.File(notes) != nil {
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
		if !rel.External {
			rel.Target = opc.Resolve(name, rel.Target)
		}
		byID[rel.ID] = rel
	}
	return byID
}

// transform maps the frames of the shapes of a group, in its own space, to
// the slide: x on the slide is offX + (x - childX) * scaleX.
type transform struct {
	offX, offY, childX, childY int64
	scaleX, scaleY             float64
}

var identity = transform{scaleX: 1, scaleY: 1}

func (t transform) apply(f model.Rect) model.Rect {
	return model.Rect{
		X:      t.offX + int64(float64(f.X-t.childX)*t.scaleX),
		Y:      t.offY + int64(float64(f.Y-t.childY)*t.scaleY),
		Width:  int64(float64(f.Width) * t.scaleX),
		Height: int64(float64(f.Height) * t.scaleY),
	}
}

// readShapes reads the shapes of a shape tree or a group into shapes, the
// shapes of its groups among them, mapped by t to the slide.
func (r *reader) readShapes(x *xmlx.Reader, t transform, shapes *[]*model.Shape) error {
	return x.Children(func(se xml.StartElement) error { return r.readElement(x, se, t, shapes) })
}

// readElement reads se, an element of a shape tree or a group: a shape, a
// group of shapes, or the alternate content of one.
func (r *reader) readElement(x *xmlx.Reader, se xml.StartElement, t transform, shapes *[]*model.Shape) error {
	switch se.Name {
	case pn("sp"), pn("cxnSp"):
		sh, err := r.readShape(x, se.Name == pn("cxnSp"))
		if sh != nil {
			sh.Frame = t.apply(sh.Frame)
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
			sh.Frame = t.apply(sh.Frame)
			*shapes = append(*shapes, sh)
		}
		return err
	case pn("grpSp"):
		return r.readGroup(x, t, shapes)
	case xml.Name{Space: xmlx.NSCompatibility, Local: "AlternateContent"}:
		// Its fallback holds what its choice holds, in a form older
		// programs read.
		return x.Children(func(se xml.StartElement) error {
			if se.Name == (xml.Name{Space: xmlx.NSCompatibility, Local: "Fallback"}) {
				return r.readShapes(x, t, shapes)
			}
			return nil
		})
	}
	return nil
}

// readGroup reads p:grpSp: its shapes, mapped from its own space to the
// slide.
func (r *reader) readGroup(x *xmlx.Reader, outer transform, shapes *[]*model.Shape) error {
	t := outer
	return x.Children(func(se xml.StartElement) error {
		if se.Name != pn("grpSpPr") {
			return r.readElement(x, se, t, shapes) // a shape of the group
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != an("xfrm") {
				return nil
			}
			var off, ext, chOff, chExt model.Rect
			err := x.Children(func(se xml.StartElement) error {
				px, _ := number(se, "x")
				py, _ := number(se, "y")
				cx, _ := number(se, "cx")
				cy, _ := number(se, "cy")
				switch se.Name {
				case an("off"):
					off.X, off.Y = px, py
				case an("ext"):
					ext.Width, ext.Height = cx, cy
				case an("chOff"):
					chOff.X, chOff.Y = px, py
				case an("chExt"):
					chExt.Width, chExt.Height = cx, cy
				}
				return nil
			})
			inner := transform{offX: off.X, offY: off.Y, childX: chOff.X, childY: chOff.Y, scaleX: 1, scaleY: 1}
			if chExt.Width > 0 {
				inner.scaleX = float64(ext.Width) / float64(chExt.Width)
			}
			if chExt.Height > 0 {
				inner.scaleY = float64(ext.Height) / float64(chExt.Height)
			}
			// The group's own place on the slide, mapped by the groups
			// around it.
			o := outer.apply(model.Rect{X: inner.offX, Y: inner.offY})
			inner.offX, inner.offY = o.X, o.Y
			inner.scaleX *= outer.scaleX
			inner.scaleY *= outer.scaleY
			t = inner
			return err
		})
	})
}

// readShape reads p:sp, or p:cxnSp when connector: its kind, frame, fill,
// outline, arrowheads, alternative text and paragraphs.
func (r *reader) readShape(x *xmlx.Reader, connector bool) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.RectangleShape}
	var look dml.Look
	textBox := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvSpPr"), pn("nvCxnSpPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("cNvPr"):
					sh.Alt = attr(se, "descr")
				case pn("cNvSpPr"):
					textBox = on(attr(se, "txBox"))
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
			return r.text().ReadTextBody(x, &sh.Paragraphs)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	ph, placeholder := r.placeholders[sh]
	if placeholder {
		textBox = true // a placeholder of text
		ph.framed = look.Framed
		r.placeholders[sh] = ph
	}
	sh.Kind = look.Kind(connector, textBox)
	look.Apply(sh, r.theme)
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Fill, sh.Paragraphs = false, 0, nil
	} else {
		sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
	}
	if len(sh.Paragraphs) == 1 && dml.IsEmpty(sh.Paragraphs[0]) {
		sh.Paragraphs = nil // the paragraph a text body needs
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

// text returns the reader of the text of the slide read, with the colors
// and fonts of its theme and the targets of its hyperlinks.
func (r *reader) text() dml.TextReader {
	return dml.TextReader{Theme: r.theme, Link: func(id string) string {
		if rel, ok := r.rels[id]; ok && rel.External && rel.Type == opc.RelHyperlink {
			return rel.Target
		}
		return ""
	}}
}
