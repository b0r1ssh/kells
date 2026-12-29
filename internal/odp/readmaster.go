package odp

import (
	"cmp"
	"encoding/xml"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// pageMaster is a master page as it is read: a master, or the page of a layout that kells
// wrote, which has a master page of its own when it draws something.
type pageMaster struct {
	// style is its name, with which those of the styles of its placeholders start, and
	// name the one that people know it by.
	style, name string
	paper       string       // its page layout, which gives the size of its slides
	theme       *model.Theme // of the fonts of its styles
	background  model.Filling
	shapes      []*model.Shape // from back to front, its placeholders among them
	held        []*placeholder
	// of is the page of its master, nil when it is that of a master, and master this one;
	// layout is its layout, nil for none, and own whether its slides have the theme of the
	// page in place of that of this one.
	of     *pageMaster
	master *model.Master
	layout *model.Layout
	own    bool
	// made are the layouts made for its slides, by the roles of their placeholders.
	made map[string]*model.Layout
}

// readMasterPage reads style:master-page, se: its theme, its background, then its shapes.
func (r *reader) readMasterPage(x *xmlx.Reader, se xml.StartElement) error {
	pg := &pageMaster{style: attr(se, odf.NSStyle, "name"), paper: attr(se, odf.NSStyle, "page-layout-name"), made: map[string]*model.Layout{}}
	pg.name = cmp.Or(attr(se, odf.NSStyle, "display-name"), odf.DisplayName(pg.style))
	look := r.pageStyles[attr(se, odf.NSDraw, "style-name")]
	theme := model.DefaultTheme
	pg.theme = &theme
	begun := false
	begin := func() {
		if !begun {
			begun = true
			r.begin(pg, look)
		}
	}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSLoext, "theme"):
			return odf.ReadTheme(x, pg.theme)
		case name(odf.NSPresentation, "notes"):
			return nil
		}
		begin()
		return r.readElement(x, se, &pg.shapes, 0)
	})
	begin()
	r.conns.Resolve()
	pg.held, r.held = r.held, nil
	return err
}

// begin adds pg, whose theme is read, of the page style look, nil for none: with what its
// styles give its slides. ODF has no fonts for themes: they are those of the titles and of
// the content of masters. The first page gives the presentation its theme.
func (r *reader) begin(pg *pageMaster, look *pageStyle) {
	pg.background = model.Filling{HasFill: true, Fill: 0xFFFFFF}
	f, ok := r.graphics.Fill(pg.style + "-background") // which LibreOffice takes first
	if !ok && look != nil {
		r.graphics.Resolve(look.fill).ApplyFill(&f)
	}
	if f.HasFill {
		f.EachColor(func(c *model.Color) { odf.SettleLink(pg.theme, c) })
		pg.background = f
	}
	r.on, r.behind = pg, pg.background
	if pg.of, _ = r.masterNamed(pg.name); pg.of != nil {
		pg.master, pg.theme.Fonts = pg.of.master, pg.of.theme.Fonts
	} else {
		levels := func(class, count int) model.TextLevels {
			ls, ph := make(model.TextLevels, count), &placeholder{style: pg.style + classStyles[class]}
			for i := range ls {
				ls[i] = odf.Beyond(r.words(ph, i).Level(i, pg.theme, model.AutoColor(pg.background), class == outlineClass), model.TextLevel{})
			}
			return ls
		}
		pg.master = &model.Master{Name: pg.name, Titles: levels(titleClass, 1), Content: levels(outlineClass, model.ListLevels)}
		pg.master.LinkFonts(pg.theme)
		if !pg.background.Plain(pg.theme.At(model.Background1)) {
			pg.master.Background = pg.background
		}
		if r.masters[pg.name] == nil {
			r.masters[pg.name] = pg
		}
	}
	if len(r.pages) == 0 {
		r.p.SetTheme(*pg.theme)
		r.startTables()
	}
	r.pages = append(r.pages, pg)
	r.pageOf[pg.style] = pg
}

// masterNamed returns the page of the master that a page of a layout, or a page layout, of
// kells called name is of, nil for none, and the name of the layout: see deck.addPages.
func (r *reader) masterNamed(name string) (*pageMaster, string) {
	for i := strings.LastIndex(name, layoutMark); i > 0; i = strings.LastIndex(name[:i], layoutMark) {
		if pg := r.masters[name[:i]]; pg != nil {
			return pg, name[i+len(layoutMark):]
		}
	}
	return nil, ""
}

// words returns what the styles of ph, a placeholder or a shape of the page read, give its
// text at level, from 0.
func (r *reader) words(ph *placeholder, level int) odf.TextLook {
	return r.text.Words(r.graphics, ph.style, ph.textStyle, level, r.on.theme)
}

// settle unlinks a color as the file links it that the theme of the page read does not give
// so.
func (r *reader) settle(c *model.Color) { odf.SettleLink(r.on.theme, c) }

// arrange makes the masters of the presentation, and the layouts that kells wrote, of the
// master pages, once all are read.
func (r *reader) arrange() {
	owners := map[string]*pageMaster{} // the pages of layouts, by name
	for _, pg := range r.pages {
		if pg.of == nil {
			r.addMaster(pg)
		} else {
			owners[pg.name] = pg
		}
	}
	made := map[string]*model.Layout{} // by the names of their page layouts
	for _, pl := range r.pageLayouts {
		if of, name := r.masterNamed(pl.display); of != nil && made[pl.display] == nil {
			pl.of = r.addLayout(of, name, owners[pl.display], pl.objects)
			made[pl.display] = pl.of
		}
	}
	for _, pg := range r.pages {
		if pg.of == nil || pg.layout != nil {
			continue
		}
		// That of the slides of a layout which have a theme of their own is called after it.
		i := strings.LastIndex(pg.name, layoutMark)
		if l := made[pg.name[:i]]; l != nil {
			if _, err := strconv.Atoi(pg.name[i+len(layoutMark):]); err == nil {
				pg.layout, pg.own = l, true
				continue
			}
		}
		_, name := r.masterNamed(pg.name)
		made[pg.name] = r.addLayout(pg.of, name, pg, nil)
	}
}

// addMaster adds the master that pg is, with its shapes and those of its placeholders that
// a master has: a title, content and those of the footer. The others are those of a layout
// of its own, which its slides then have.
func (r *reader) addMaster(pg *pageMaster) {
	m := pg.master
	r.p.Masters = append(r.p.Masters, m)
	if *pg.theme != *r.p.Theme.OrDefault() {
		m.Theme = pg.theme
	}
	r.on = pg
	of := map[*model.Shape]*placeholder{}
	for _, ph := range pg.held {
		of[ph.Shape] = ph
	}
	var others bool
	taken := map[model.Placeholder]bool{}
	for _, sh := range pg.shapes {
		ph := of[sh]
		if ph == nil {
			m.Shapes = append(m.Shapes, sh)
			continue
		}
		role := sh.Placeholder
		if role != model.TitlePlaceholder && !role.Footer() {
			role = model.ContentPlaceholder
		}
		if sh.Placeholder == model.SubtitlePlaceholder || taken[role] {
			others = true
			continue
		}
		taken[role] = true
		m.Shapes = append(m.Shapes, sh)
		sh.Placeholder, sh.Index = role, role.MasterIndex()
		r.takeAfter(m, ph)
	}
	if !others {
		return
	}
	// The layout of the slides that have placeholders which no other layout would.
	l := &model.Layout{Name: pg.name, Master: m}
	for _, ph := range pg.held {
		switch {
		case ph.Placeholder.Footer():
		case slices.Contains(m.Shapes, ph.Shape):
			sh := &model.Shape{Placeholder: ph.Placeholder}
			sh.Put(ph.Place())
			l.Shapes = append(l.Shapes, sh)
		default:
			l.Shapes = append(l.Shapes, ph.Shape)
			r.takeAfter(l, ph)
		}
	}
	m.AddFooter(l)
	m.Add(l)
	pg.made[nativeLayout] = l
}

// nativeLayout is the key of the layout that a master page itself is among those made for
// its slides.
const nativeLayout = "native"

// takeAfter keeps of the formats of the text and of the look of ph, a placeholder of page,
// a master or a layout, what those it takes after do not give it. The paragraphs of ph,
// those that Impress prompts for its text with, have the formats of their levels.
func (r *reader) takeAfter(page model.Page, ph *placeholder) {
	class := classOf(ph.Placeholder)
	count, styled := 1, 1 // its levels, and those that its style gives
	switch class {
	case outlineClass:
		count, styled = model.ListLevels, model.ListLevels
	case subtitleClass:
		count = model.ListLevels
	}
	under := r.p.Under(page, ph.Shape)
	automatic := model.AutoColor(ph.Filling, r.on.background)
	ls := make(model.TextLevels, count)
	for i := range ls {
		if ls[i] = under.At(i); i < styled {
			ls[i] = r.words(ph, i).Level(i, r.on.theme, automatic, class == outlineClass)
		}
	}
	odf.SettleText(ph.Paragraphs, r.on.theme, automatic, func(level int) (odf.TextLook, model.TextLevel) {
		return r.words(ph, min(level, styled-1)), ls.At(level)
	})
	var prompted [model.ListLevels]bool
	for _, p := range ph.Paragraphs {
		if p.ListLevel >= count || prompted[p.ListLevel] {
			continue
		}
		prompted[p.ListLevel] = true
		l := model.TextLevel{Paragraph: p.Format}
		if p.Label != nil {
			l.Label = model.Some(*p.Label)
		}
		if len(p.Runs) > 0 {
			l.Run = p.Runs[0].Format
		}
		ls[p.ListLevel] = ls[p.ListLevel].Overlay(l)
	}
	ph.Paragraphs = nil
	first := model.BodyFont
	if class == titleClass {
		first = model.HeadingFont
	}
	th := r.p.ThemeOf(page).OrDefault()
	for i := range ls {
		if i >= styled && !prompted[i] {
			ls[i] = model.TextLevel{}
			continue
		}
		th.LinkText(&ls[i].Run, first)
		ls[i] = odf.Beyond(ls[i], under.At(i))
	}
	ph.Levels = ls.Trim()
	r.p.TakeAfter(page, ph.Shape)
}

// takeSubtitles gives the subtitles of l, a layout without a page of its own, what the
// styles of that of its master, which is the page read, have for them.
func (r *reader) takeSubtitles(l *model.Layout) {
	for _, sh := range l.Shapes {
		if sh.Placeholder == model.SubtitlePlaceholder {
			ph := &placeholder{Shape: sh, style: r.on.style + classStyles[subtitleClass]}
			r.graphics.Look(ph.style).Apply(sh)
			sh.EachColor(r.settle)
			r.takeAfter(l, ph)
		}
	}
}

// addLayout adds the layout called name to the master that of is, and returns it: of the
// objects of its page layout, nil for none, and of what pg draws, its own page, nil when it
// draws nothing.
func (r *reader) addLayout(of *pageMaster, name string, pg *pageMaster, objects []layoutObject) *model.Layout {
	l := &model.Layout{Name: name, Master: of.master}
	if pg == nil {
		r.on = of
		for _, o := range objects {
			l.Shapes = append(l.Shapes, &model.Shape{Placeholder: o.role, Frame: o.frame})
		}
		r.takeSubtitles(l)
	} else {
		r.on, pg.layout = pg, l
		if *pg.theme != *of.theme {
			l.Theme = pg.theme
		}
		if f := r.p.Backdrop(l); f.HasFill && !reflect.DeepEqual(f, pg.background) || !f.HasFill && !pg.background.Plain(pg.theme.At(model.Background1)) {
			l.Background = pg.background
		}
		if len(pg.held) == len(objects) {
			for i, o := range objects {
				pg.held[i].Placeholder = o.role
			}
		}
		var drawn []*model.Shape
		for _, sh := range pg.shapes {
			if sh.Placeholder == model.NoPlaceholder {
				drawn = append(drawn, sh)
			}
		}
		if behind := r.p.Behind(l); len(behind) > 0 {
			if len(drawn) >= len(behind) && reflect.DeepEqual(drawn[:len(behind)], behind) {
				drawn = drawn[len(behind):]
			} else {
				l.HideMasterShapes = true
			}
		}
		for _, sh := range pg.shapes {
			switch {
			case sh.Placeholder != model.NoPlaceholder:
				l.Shapes = append(l.Shapes, sh)
			case len(drawn) > 0 && drawn[0] == sh:
				l.Shapes, drawn = append(l.Shapes, sh), drawn[1:]
			}
		}
		for _, ph := range pg.held {
			r.takeAfter(l, ph)
		}
	}
	l.Master.Add(l)
	return l
}
