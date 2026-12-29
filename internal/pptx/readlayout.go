package pptx

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// phRef is the placeholder a shape is: its type, whether the shape gives its own
// frame, and whether the text of one of a layout is what its slides show there when
// they have none, in place of the prompt of PowerPoint.
type phRef struct {
	typ      string
	framed   bool
	prompted bool
}

// placeholderRoles are the roles of the placeholders by their type, "" for obj.
var placeholderRoles = map[string]model.Placeholder{"title": model.TitlePlaceholder, "ctrTitle": model.TitlePlaceholder,
	"subTitle": model.SubtitlePlaceholder, "obj": model.ContentPlaceholder, "": model.ContentPlaceholder, "body": model.TextPlaceholder,
	"pic": model.PicturePlaceholder, "clipArt": model.PicturePlaceholder, "tbl": model.TablePlaceholder, "chart": model.ChartPlaceholder,
	"dgm": model.DiagramPlaceholder, "media": model.MediaPlaceholder,
	"dt": model.DatePlaceholder, "ftr": model.FooterPlaceholder, "sldNum": model.NumberPlaceholder}

// readPlaceholderRef reads p:nvPr: when it holds p:ph, the shape sh is a placeholder
// of the page. The body of a master is that of the content of its layouts.
func (r *reader) readPlaceholderRef(x *xmlx.Reader, sh *model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != pn("ph") {
			return nil
		}
		typ := attr(se, "type")
		r.placeholders[sh] = phRef{typ: typ, prompted: on(attr(se, "hasCustomPrompt"))}
		sh.Placeholder = placeholderRoles[typ]
		if _, master := r.page.(*model.Master); master && sh.Placeholder == model.TextPlaceholder {
			sh.Placeholder = model.ContentPlaceholder
		}
		if idx, ok := number(se, "idx"); ok && idx >= 0 && idx <= math.MaxUint32 {
			sh.Index = int(idx)
		}
		return nil
	})
}

// settlePlaceholders gives the placeholders of page the places they do not give:
// those of the placeholders they take after. On a slide, those of the footer, which
// it has not yet, are text boxes that look as they do, the field of the slide number
// its number, and those left empty are left out. On the others, the prompts of
// PowerPoint are no text of theirs: see promptsOf.
func (r *reader) settlePlaceholders(page model.Page) {
	shapes, _ := page.Drawn()
	_, slide := page.(*model.Slide)
	settled := (*shapes)[:0]
	for _, sh := range *shapes {
		ph, ok := r.placeholders[sh]
		if !ok {
			settled = append(settled, sh)
			continue
		}
		if of := model.Followed(page, sh); !ph.framed && of != nil {
			sh.Put(of.Place())
		}
		if of, ok := r.shapes[sh]; ok {
			of.Placed = ph.framed
			r.shapes[sh] = of
		}
		if slide && (sh.Placeholder == model.NoPlaceholder || sh.Placeholder.Footer()) {
			if len(sh.Paragraphs) == 0 && sh.Kind == model.TextBoxShape {
				continue
			}
			r.p.Release(page, sh)
		}
		if !slide && !ph.prompted && !sh.Placeholder.Footer() {
			sh.Paragraphs = nil
		}
		if sh.Placeholder == model.TitlePlaceholder {
			for _, p := range sh.Paragraphs {
				p.ListLevel = 0 // the level of content only
			}
		}
		settled = append(settled, sh)
	}
	*shapes = settled
}

// readNotes reads the notes page called name: the paragraphs of its
// placeholder of the body, none when it holds one empty paragraph, as the
// theme of its master shows them.
func (r *reader) readNotes(name string) ([]*model.Paragraph, error) {
	rels, err := opc.ReadRels(r.zr, name)
	if err != nil {
		return nil, err
	}
	r.sheet = sheet{rels: resolveRels(name, rels), theme: r.first, placeholders: map[*model.Shape]phRef{}}
	for _, rel := range rels {
		if rel.Type == relNotesMaster && !rel.External {
			if master := r.part(r.rels[rel.ID].Target); master != nil {
				r.theme = r.themeOf(look{theme: linkTo(master.Links, opc.RelTheme), colors: colorMapOf(master.Data)})
			}
			break
		}
	}
	var shapes []*model.Shape
	err = opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != pn("cSld") {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name == pn("spTree") {
					return r.readTree(x, &shapes)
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

// readBackground reads p:bg, the background of the page read, into f: the fill of
// p:bgPr, or the fill of the theme p:bgRef names, of its color; none for a master
// filled with the color of the background of its theme.
func (r *reader) readBackground(x *xmlx.Reader, f *model.Filling) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("bgPr"):
			return x.Children(func(se xml.StartElement) error {
				r.theme.ReadFilling(x, se, f, r.pictures(r.rels))
				return nil
			})
		case pn("bgRef"):
			idx := int64(0)
			if v, err := strconv.ParseInt(strings.TrimSpace(attr(se, "idx")), 10, 64); err == nil {
				idx = v
			}
			return x.Children(func(se xml.StartElement) error {
				if c, ok := r.theme.Color(x, se); ok && idx > 0 {
					*f = r.theme.StyleFill(idx, c)
				}
				th := r.theme.Model()
				if _, master := r.page.(*model.Master); master && f.Plain(th.At(model.Background1)) && f.Fill == th.At(model.Background1) {
					*f = model.Filling{}
				}
				return nil
			})
		}
		return nil
	})
}
