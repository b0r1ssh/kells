package odp

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// readPage reads draw:page, se, into slide s: whether the slide show skips
// it and its background, from its style; its shapes and its placeholders;
// its layout, from the placeholders of its presentation page layout, or of
// the slide; and its notes.
func (r *reader) readPage(x *xmlx.Reader, se xml.StartElement, s *model.Slide) error {
	r.pageMaster = attr(se, odf.NSDraw, "master-page-name")
	if ps := r.pages[attr(se, odf.NSDraw, "style-name")]; ps != nil {
		s.Hidden = ps.hidden
		r.background(s, ps)
	}
	// A slide without a background of its own takes that of its master, white
	// when this one has none, but for the color of the theme: it then looks as
	// it did with a master of kells.
	own := s.Background.HasFill
	if ps := r.pages[r.masterStyles[r.pageMaster]]; ps != nil && !own {
		r.background(s, ps)
	}
	if !s.Background.HasFill {
		s.Background = model.Filling{HasFill: true, Fill: 0xFFFFFF}
	}
	r.behind = s.Background
	if !own && s.Background.Plain(r.p.Theme.At(model.Background1)) {
		s.Background = model.Filling{}
	}
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSPresentation, "notes") {
			return r.readNotes(x, s)
		}
		return r.readElement(x, se, &s.Shapes, 0)
	})
	r.conns.Resolve()
	objects := r.pageLayouts[attr(se, odf.NSPresentation, "presentation-page-layout-name")]
	title, subtitle, content := false, false, false
	for _, o := range objects {
		title = title || o == "title"
		subtitle = subtitle || o == "subtitle"
		content = content || o == "outline"
	}
	for _, sh := range s.Shapes {
		title = title || sh.Placeholder == model.TitlePlaceholder
		subtitle = subtitle || sh.Placeholder == model.SubtitlePlaceholder
		content = content || sh.Placeholder == model.ContentPlaceholder
	}
	// Content makes the title and content layout, as the writer gives the
	// title layout a subtitle in its place.
	switch {
	case content:
		s.Layout = model.TitleContentLayout
	case subtitle:
		s.Layout = model.TitleLayout
	case title:
		s.Layout = model.TitleContentLayout
	}
	return err
}

// background gives slide s the background of the style of a page ps: its
// fill.
func (r *reader) background(s *model.Slide, ps *pageStyle) {
	r.graphics.Resolve(ps.fill).ApplyFill(&s.Background)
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
			for _, p := range ps {
				p.ListLevel = 0
			}
			if len(ps) == 1 && len(ps[0].Runs) == 0 && ps[0].Format == (model.ParagraphFormat{}) {
				ps = nil
			}
			s.Notes = append(s.Notes, ps...)
			return err
		})
	})
}
