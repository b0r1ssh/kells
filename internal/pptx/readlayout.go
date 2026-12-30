package pptx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// phRef is the placeholder a shape of a slide is: its type, "" for obj,
// its index, and whether the shape gives its own frame.
type phRef struct {
	typ, idx string
	framed   bool
}

// phFrame is a placeholder of a layout or a master, and its frame when it
// gives one.
type phFrame struct {
	typ, idx string
	frame    model.Rect
	framed   bool
}

// readPlaceholderRef reads p:nvPr: when it holds p:ph, the shape sh is a
// placeholder of the slide.
func (r *reader) readPlaceholderRef(x *xmlx.Reader, sh *model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name == pn("ph") && r.placeholders != nil {
			r.placeholders[sh] = phRef{typ: attr(se, "type"), idx: attr(se, "idx")}
		}
		return nil
	})
}

// titleTypes and bodyTypes are the types of placeholders that match one
// another, the first of each those of the master.
var (
	titleTypes = map[string]bool{"title": true, "ctrTitle": true}
	bodyTypes  = map[string]bool{"body": true, "obj": true, "": true, "subTitle": true}
)

// sameType reports whether placeholders of types a and b match.
func sameType(a, b string) bool {
	return a == b || titleTypes[a] && titleTypes[b] || bodyTypes[a] && bodyTypes[b]
}

// placeholderFrames returns the placeholders of the layout or master part
// called name, read once.
func (r *reader) placeholderFrames(name string) []phFrame {
	if fs, ok := r.frames[name]; ok || name == "" {
		return fs
	}
	var frames []phFrame
	_ = opc.ReadXMLRoot(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) error {
		r.layoutTypes[name] = attr(root, "type")
		return x.Children(func(se xml.StartElement) error {
			if se.Name != pn("cSld") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name != pn("spTree") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case pn("sp"), pn("pic"), pn("graphicFrame"):
						f, ok := readPlaceholderFrame(x)
						if ok {
							frames = append(frames, f)
						}
					}
					return nil
				})
			})
		})
	})
	r.frames[name] = frames
	return frames
}

// readPlaceholderFrame reads a shape of a layout or a master: its
// placeholder and its frame, and whether it is a placeholder.
func readPlaceholderFrame(x *xmlx.Reader) (phFrame, bool) {
	var f phFrame
	ok := false
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvSpPr"), pn("nvPicPr"), pn("nvGraphicFramePr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != pn("nvPr") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name == pn("ph") {
						f.typ, f.idx, ok = attr(se, "type"), attr(se, "idx"), true
					}
					return nil
				})
			})
		case pn("spPr"), pn("xfrm"):
			inFrame := se.Name == pn("xfrm")
			return x.Children(func(se xml.StartElement) error {
				if inFrame {
					f.readOffsetExtent(se)
					return nil
				}
				if se.Name == an("xfrm") {
					return x.Children(func(se xml.StartElement) error {
						f.readOffsetExtent(se)
						return nil
					})
				}
				return nil
			})
		}
		return nil
	})
	return f, ok
}

// readOffsetExtent reads a:off or a:ext, se, of the frame of f.
func (f *phFrame) readOffsetExtent(se xml.StartElement) {
	switch se.Name {
	case an("off"):
		f.frame.X, _ = number(se, "x")
		f.frame.Y, _ = number(se, "y")
		f.framed = true
	case an("ext"):
		w, _ := number(se, "cx")
		h, _ := number(se, "cy")
		f.frame.Width, f.frame.Height = max(w, 0), max(h, 0)
	}
}

// placeholderFrame returns the frame of the placeholder ph of a slide of
// layout and master: that of the placeholder of the layout of the same
// index, or else of the same type, or else that of the master of its type,
// as PowerPoint takes them.
func (r *reader) placeholderFrame(layout, master string, ph phRef) (model.Rect, bool) {
	frames := r.placeholderFrames(layout)
	if ph.idx != "" {
		for _, f := range frames {
			if f.idx == ph.idx && f.framed && sameType(f.typ, ph.typ) {
				return f.frame, true
			}
		}
	}
	for _, f := range frames {
		if f.typ == ph.typ && f.framed {
			return f.frame, true
		}
	}
	for _, f := range frames {
		if sameType(f.typ, ph.typ) && f.framed && (ph.idx == "" || f.idx == ph.idx) {
			return f.frame, true
		}
	}
	for _, f := range r.placeholderFrames(master) {
		if sameType(f.typ, ph.typ) && f.framed {
			return f.frame, true
		}
	}
	return model.Rect{}, false
}

// resolvePlaceholders gives the placeholders of slide s, of layout and
// master, their roles and the frames they do not give, and the slide its
// layout. The placeholders of the footer, which the model has not, are
// text boxes of the text they show, the field of the slide number as its
// number; those left empty and those of objects to insert, which office
// suites show only while editing, are left out.
func (r *reader) resolvePlaceholders(s *model.Slide, layout, master string) {
	titleSlide, subtitle, content, title := false, false, false, false
	shapes := s.Shapes[:0]
	for _, sh := range s.Shapes {
		ph, ok := r.placeholders[sh]
		if !ok {
			shapes = append(shapes, sh)
			continue
		}
		if !ph.framed {
			if f, ok := r.placeholderFrame(layout, master, ph); ok {
				sh.Frame = f
			}
		}
		if sh.Kind == model.PictureShape || sh.Kind == model.TableShape {
			shapes = append(shapes, sh)
			continue
		}
		switch ph.typ {
		case "title", "ctrTitle":
			sh.Placeholder = model.TitlePlaceholder
			title, titleSlide = true, titleSlide || ph.typ == "ctrTitle"
		case "subTitle":
			sh.Placeholder, subtitle = model.SubtitlePlaceholder, true
		case "body", "obj", "":
			sh.Placeholder, content = model.ContentPlaceholder, true
		case "dt", "ftr", "sldNum", "hdr":
			if len(sh.Paragraphs) > 0 {
				shapes = append(shapes, sh) // a text box of the text it shows
			}
			continue
		default:
			continue // an object to insert
		}
		sh.Kind = model.TextBoxShape
		shapes = append(shapes, sh)
	}
	s.Shapes = shapes
	// The layout of the placeholders: content makes the title and content
	// layout, whatever the type of the title or of the layout, as the
	// writer gives the title layout a subtitle in its place.
	r.placeholderFrames(layout) // reads the type of the layout
	switch {
	case content:
		s.Layout = model.TitleContentLayout
	case subtitle || r.layoutTypes[layout] == "title" || titleSlide:
		s.Layout = model.TitleLayout
	case title:
		s.Layout = model.TitleContentLayout
	}
	for _, sh := range s.Shapes {
		if sh.Placeholder == model.NoPlaceholder || sh.Placeholder == model.ContentPlaceholder {
			continue
		}
		for _, p := range sh.Paragraphs {
			p.ListLevel = 0 // the level of content only
		}
	}
}

// readNotes reads the notes page called name: the paragraphs of its
// placeholder of the body, none when it holds one empty paragraph, as the
// theme of its master shows them.
func (r *reader) readNotes(name string) ([]*model.Paragraph, error) {
	rels, err := opc.ReadRels(r.zr, name)
	if err != nil {
		return nil, err
	}
	slideRels, slideTheme, slidePlaceholders := r.rels, r.theme, r.placeholders
	defer func() { r.rels, r.theme, r.placeholders = slideRels, slideTheme, slidePlaceholders }()
	r.rels, r.theme, r.placeholders = resolveRels(name, rels), r.first, map[*model.Shape]phRef{}
	for _, rel := range rels {
		if rel.Type == relNotesMaster && !rel.External {
			r.theme = r.themeOf(opc.Resolve(name, rel.Target))
			break
		}
	}
	var shapes []*model.Shape
	err = opc.ReadXMLRoot(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) error {
		if err := xmlx.CheckRoot(root, pn("notes")); err != nil {
			return err
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != pn("cSld") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name == pn("spTree") {
					err := r.readShapes(x, 0, &shapes)
					r.conns.Resolve()
					return err
				}
				return nil
			})
		})
	})
	for _, sh := range shapes {
		if ph, ok := r.placeholders[sh]; ok && ph.typ == "body" {
			for _, p := range sh.Paragraphs {
				p.ListLevel = 0
			}
			theme := r.theme.Model()
			return r.p.Theme.OwnParagraphs(sh.Paragraphs, &theme), err
		}
	}
	return nil, err
}

// inheritBackground gives slide s, which has no background of its own,
// that of its layout, or else of its master, when it is a picture or
// another color than the one of its theme, which the writer's master gives:
// the slide then looks as it did with a master of kells.
func (r *reader) inheritBackground(s *model.Slide, layout, master string) {
	slideRels, theme := r.rels, r.theme.Model()
	defer func() { r.rels = slideRels }()
	for _, part := range []string{layout, master} {
		if part == "" || r.zr.File(part) == nil {
			continue
		}
		rels, err := opc.ReadRels(r.zr, part)
		if err != nil {
			return
		}
		r.rels = resolveRels(part, rels)
		var bg model.Slide
		found := false
		_ = opc.ReadXML(r.zr, part, func(x *xmlx.Reader) error {
			return x.Children(func(se xml.StartElement) error {
				if se.Name != pn("cSld") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name == pn("bg") {
						found = true
						return r.readBackground(x, &bg)
					}
					return nil
				})
			})
		})
		if !found {
			continue // the background of the master
		}
		if f := bg.Background; f.HasFill && !f.Plain(theme.At(model.Background1)) {
			s.Background = f
		}
		return
	}
}

// readBackground reads p:bg, the background of slide s: the fill of
// p:bgPr, or the fill of the theme p:bgRef names, of its color.
func (r *reader) readBackground(x *xmlx.Reader, s *model.Slide) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("bgPr"):
			return x.Children(func(se xml.StartElement) error {
				r.theme.ReadFilling(x, se, &s.Background, dml.Pictures{Zip: r.zr, Rels: r.rels})
				return nil
			})
		case pn("bgRef"):
			idx := int64(0)
			if v, err := strconv.ParseInt(strings.TrimSpace(attr(se, "idx")), 10, 64); err == nil {
				idx = v
			}
			return x.Children(func(se xml.StartElement) error {
				if c, ok := r.theme.Color(x, se); ok && idx > 0 {
					s.Background = r.theme.StyleFill(idx, c)
				}
				return nil
			})
		}
		return nil
	})
}
