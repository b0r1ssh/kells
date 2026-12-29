package odp

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// pageLayout is a page layout read: the placeholders it has, and the layout that it is when
// kells wrote it.
type pageLayout struct {
	display string // the name people know it by
	objects []layoutObject
	of      *model.Layout
}

// layoutObject is a placeholder of a page layout.
type layoutObject struct {
	role  model.Placeholder
	frame model.Rect
}

// objectRoles are the roles of the presentation:object of the placeholders of page layouts,
// which kells writes, and of the presentation:class of those of pages.
var objectRoles = map[string]model.Placeholder{
	"title": model.TitlePlaceholder, "subtitle": model.SubtitlePlaceholder, "outline": model.ContentPlaceholder,
	"text": model.TextPlaceholder, "graphic": model.PicturePlaceholder, "table": model.TablePlaceholder,
	"chart": model.ChartPlaceholder, "orgchart": model.DiagramPlaceholder, "object": model.MediaPlaceholder,
	verticalMark + "title": model.TitlePlaceholder, verticalMark + "outline": model.TextPlaceholder,
	"date-time": model.DatePlaceholder, "footer": model.FooterPlaceholder, "page-number": model.NumberPlaceholder,
}

// readPageLayout reads style:presentation-page-layout, se.
func (r *reader) readPageLayout(x *xmlx.Reader, se xml.StartElement) error {
	pl := &pageLayout{display: attr(se, odf.NSStyle, "display-name")}
	r.pageLayouts = append(r.pageLayouts, pl)
	r.layoutNamed[attr(se, odf.NSStyle, "name")] = pl
	return x.Children(func(se xml.StartElement) error {
		if role := objectRoles[attr(se, odf.NSPresentation, "object")]; se.Name == name(odf.NSPresentation, "placeholder") && role != model.NoPlaceholder {
			pl.objects = append(pl.objects, layoutObject{role, readFrame(se)})
		}
		return nil
	})
}

func readFrame(se xml.StartElement) model.Rect {
	return model.Rect{X: length(se, odf.NSSVG, "x"), Y: length(se, odf.NSSVG, "y"),
		Width: max(length(se, odf.NSSVG, "width"), 0), Height: max(length(se, odf.NSSVG, "height"), 0)}
}

// placeholder is a placeholder read, before what it takes after is known.
type placeholder struct {
	*model.Shape
	class            string // its presentation:class
	style, textStyle string // its style, and that of its text as a whole
	moved            bool   // whether the user put it elsewhere than Impress does
}

// layoutOf returns the layout of a slide of the page pg and of the page layout pl, nil for
// none, whose placeholders are held: the one that kells wrote, or else one of the placeholders
// of pl, that of the page itself, or one of those held, made for the first slide of it. The
// frames that LibreOffice gives those of a page layout are not theirs.
func (r *reader) layoutOf(pg *pageMaster, pl *pageLayout, held []*placeholder) *model.Layout {
	roles := make([]model.Placeholder, len(held))
	for i, ph := range held {
		roles[i] = ph.Placeholder
	}
	l := pg.layout
	if l == nil && pl != nil && pl.of != nil && pl.of.Master == pg.master {
		l = pl.of
	}
	if l != nil && model.Fits(model.Roles(l.Shapes), roles) {
		return l
	}
	if pl != nil && len(pl.objects) > 0 {
		var of []model.Placeholder
		for _, o := range pl.objects {
			if o.role == model.MediaPlaceholder || o.role == model.TextPlaceholder {
				o.role = model.ContentPlaceholder // any object, or a text
			}
			if !o.role.Footer() {
				of = append(of, o.role)
			}
		}
		if model.Fits(of, roles) {
			return r.makeLayout(pg, of, held)
		}
	}
	if l := pg.made[nativeLayout]; l != nil && len(held) > 0 && model.Fits(model.Roles(l.Shapes), roles) {
		return l
	}
	return r.makeLayout(pg, roles, held)
}

// makeLayout returns the layout of the placeholders of roles of the page pg, made for its
// first slide, whose placeholders are held: where they are, but for those that the user
// moved, which are where those of the master are.
func (r *reader) makeLayout(pg *pageMaster, roles []model.Placeholder, held []*placeholder) *model.Layout {
	key, bodies := string(roles), 0 // a byte each
	if l := pg.made[key]; l != nil {
		return l
	}
	for _, role := range roles {
		if role != model.TitlePlaceholder {
			bodies++
		}
	}
	l := &model.Layout{Master: pg.master}
	for _, role := range roles {
		l.Shapes = append(l.Shapes, &model.Shape{Placeholder: role})
	}
	became := match(l, held)
	for _, sh := range l.Shapes {
		of := became[sh]
		under := pg.master.Follows(sh)
		switch {
		case of != nil && !of.moved && of.Frame.Width > 0:
			sh.Put(of.Place())
		case under != nil && (sh.Placeholder == model.TitlePlaceholder || bodies == 1 && sh.Placeholder != model.SubtitlePlaceholder || of == nil):
			sh.Put(under.Place())
		case of != nil:
			sh.Put(of.Place())
		}
	}
	r.takeSubtitles(l)
	l.Master.AddFooter(l)
	l.Master.Add(l)
	pg.made[key] = l
	return l
}

// match returns the placeholders held of a slide by that of its layout l they are of: the
// one that is where they are, or else the first one of their class, or else of the content.
func match(l *model.Layout, held []*placeholder) map[*model.Shape]*placeholder {
	became := map[*model.Shape]*placeholder{}
	matched := map[*placeholder]bool{}
	for _, alike := range []func(sh *model.Shape, ph *placeholder) bool{
		func(sh *model.Shape, ph *placeholder) bool { return samePlace(sh.Place(), ph.Place()) },
		func(sh *model.Shape, ph *placeholder) bool { return classes[sh.Placeholder] == ph.class },
		func(*model.Shape, *placeholder) bool { return true },
	} {
		for _, ph := range held {
			if matched[ph] {
				continue
			}
			for _, sh := range l.Shapes {
				if sh.Placeholder != model.NoPlaceholder && !sh.Placeholder.Footer() && became[sh] == nil &&
					(sh.Placeholder == model.TitlePlaceholder) == (ph.Placeholder == model.TitlePlaceholder) && alike(sh, ph) {
					became[sh], matched[ph] = ph, true
					break
				}
			}
		}
	}
	return became
}

// near reports whether a and b are the same length, but for the rounding of LibreOffice.
func near(a, b int64) bool { return a-b <= 720 && b-a <= 720 }

// samePlace reports whether a and b are the same place, but for that rounding.
func samePlace(a, b model.Place) bool {
	return near(a.Frame.X, b.Frame.X) && near(a.Frame.Y, b.Frame.Y) && near(a.Frame.Width, b.Frame.Width) &&
		near(a.Frame.Height, b.Frame.Height) && a.Rotation == b.Rotation
}

// settlePlaceholders gives s, a slide of the page pg whose placeholders are held, its
// layout, that of the page layout pl, nil for none; and its placeholders what they do not
// take from those of its.
func (r *reader) settlePlaceholders(s *model.Slide, pg *pageMaster, pl *pageLayout, held []*placeholder) {
	s.Layout = r.layoutOf(pg, pl, held)
	if pg.own {
		s.Theme = pg.theme
	}
	for of, ph := range match(s.Layout, held) {
		ph.Placeholder, ph.Index = of.Placeholder, of.Index
		if ph.Frame.Width == 0 && ph.Frame.Height == 0 || samePlace(of.Place(), ph.Place()) {
			ph.Put(of.Place())
		}
	}
	for _, ph := range held {
		levels := r.p.Levels(s, ph.Shape)
		if ph.Placeholder == model.TitlePlaceholder {
			for _, p := range ph.Paragraphs {
				p.ListLevel = 0 // the level of content only
			}
		}
		odf.SettleText(ph.Paragraphs, r.on.theme, model.AutoColor(ph.Filling, r.behind), func(level int) (odf.TextLook, model.TextLevel) {
			return r.words(ph, level), levels.At(level)
		})
		r.p.TakeAfter(s, ph.Shape)
	}
}

// roleOf returns the role of a frame of a page of the presentation:class class: none for
// text, that of Impress for any.
func roleOf(class string) model.Placeholder {
	if class == "text" {
		return model.NoPlaceholder
	}
	return objectRoles[class]
}
