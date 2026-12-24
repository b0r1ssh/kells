package odp

import (
	"encoding/xml"
	"strings"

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
	// A slide without a background of its own takes that of its master,
	// when it is a picture or a color but white: it then looks as it did
	// with a master of kells.
	if ps := r.pages[r.masterStyles[r.pageMaster]]; ps != nil && !s.BackgroundColor.Set && s.BackgroundPicture == nil {
		r.background(s, ps)
		if s.BackgroundColor.Set && s.BackgroundColor.Value == 0xFFFFFF {
			s.BackgroundColor = model.Opt[model.Color]{}
		}
	}
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSPresentation, "notes") {
			return r.readNotes(x, s)
		}
		if se.Name == name(odf.NSDraw, "g") {
			return r.readShapes(x, &s.Shapes)
		}
		kind, ok := odf.ShapeKinds[se.Name]
		if !ok {
			return nil
		}
		sh, err := r.readShape(x, se, kind)
		if sh != nil {
			s.Shapes = append(s.Shapes, sh)
		}
		return err
	})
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
// color, its picture, or the first color of its gradient.
func (r *reader) background(s *model.Slide, ps *pageStyle) {
	switch ps.fill {
	case "solid":
		if ps.color.Set {
			s.BackgroundColor = ps.color
		}
	case "bitmap":
		s.BackgroundPicture = r.picture(r.fillImages[ps.image])
	case "gradient":
		if c, ok := r.gradients[ps.gradient]; ok {
			s.BackgroundColor = model.Some(c)
		}
	}
}

// picture returns the picture of the package at href, nil when it is
// missing or in a format kells does not take.
func (r *reader) picture(href string) *model.Picture {
	f := r.zr.File(strings.TrimPrefix(href, "./"))
	if href == "" || f == nil {
		return nil
	}
	data, err := r.zr.ReadFile(f.Name)
	if err != nil {
		return nil
	}
	pic, err := model.DecodePicture(data)
	if err != nil {
		return nil
	}
	return pic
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
			err := r.readParagraphs(x, &ps)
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
