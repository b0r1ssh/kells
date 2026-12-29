package odp

import (
	"encoding/xml"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// readPage reads draw:page, se, a slide of its master page, or else of the first one: its
// name, but for the one Impress gives the slides without; whether the slide show skips it
// and what it hides of its master page, and its background, from its style; its shapes, its
// layout, which its placeholders take after, and its notes.
func (r *reader) readPage(x *xmlx.Reader, se xml.StartElement) error {
	s := &model.Slide{}
	r.p.Slides = append(r.p.Slides, s)
	if page := attr(se, odf.NSDraw, "name"); page != "" {
		r.pageNames[page] = s
		if page != defaultPageName+strconv.Itoa(len(r.p.Slides)) {
			s.Name = page
		}
	}
	pg := r.pageOf[attr(se, odf.NSDraw, "master-page-name")]
	if pg == nil {
		pg = r.pages[0]
	}
	if len(r.p.Slides) == 1 {
		r.paper = pg.paper
	}
	r.on, r.slide, r.behind = pg, true, pg.background
	if ps := r.pageStyles[attr(se, odf.NSDraw, "style-name")]; ps != nil {
		s.Hidden, s.HideMasterShapes = ps.hidden, ps.bare
		r.graphics.Resolve(ps.fill).ApplyFill(&s.Background)
		s.Background.EachColor(r.settle)
		if ps.blank && !s.Background.HasFill {
			s.Background = model.Filling{HasFill: true, Fill: 0xFFFFFF}
		}
		if s.Background.HasFill {
			r.behind = s.Background
		}
	}
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSPresentation, "notes") {
			return r.readNotes(x, s)
		}
		return r.readElement(x, se, &s.Shapes, 0)
	})
	r.conns.Resolve()
	held := r.held
	r.held = nil
	r.settlePlaceholders(s, pg, r.layoutNamed[attr(se, odf.NSPresentation, "presentation-page-layout-name")], held)
	return err
}

// readNotes reads presentation:notes, the notes page of slide s: the
// paragraphs of its frame of notes, none when it holds one empty
// paragraph.
func (r *reader) readNotes(x *xmlx.Reader, s *model.Slide) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSDraw, "frame") || attr(se, odf.NSPresentation, "class") != "notes" {
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != name(odf.NSDraw, "text-box") {
				return nil
			}
			var ps []*model.Paragraph
			err := r.text.Paragraphs(x, &ps)
			if len(ps) == 1 && len(ps[0].Runs) == 0 && ps[0].Format == (model.ParagraphFormat{}) {
				ps = nil
			}
			odf.SettleText(ps, r.p.Theme, 0, nil)
			s.Notes = append(s.Notes, ps...)
			return err
		})
	})
}
