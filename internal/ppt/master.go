package ppt

import (
	"cmp"
	"slices"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// master is a master read: a main master, or a master of title slides, which is a layout of
// the main master it names.
type master struct {
	*look                          // of the slides that have its colors
	main  *master                  // itself for a main master
	model *model.Master            // that of the main master
	title *model.Layout            // the layout that a master of title slides is, nil for a main master
	kept  *dml.Theme               // the theme that PowerPoint 2007 and later keep with it, nil for none
	made  map[string]*model.Layout // the layouts made for the slides of a main master: see layoutOf
	// props are the properties of its shapes, by their IDs, and types those of its
	// placeholders, by their types.
	props map[uint32]map[uint16]msbin.Prop
	types map[int]map[uint16]msbin.Prop
}

// newMaster returns a master of the look lk, that of m or of a layout of it, with which the
// theme kept is.
func newMaster(lk *look, m *model.Master, kept *dml.Theme) *master {
	return &master{look: lk, model: m, kept: kept, props: map[uint32]map[uint16]msbin.Prop{}, types: map[int]map[uint16]msbin.Prop{}}
}

// page is what the records of a slide or of a master say of it.
type page struct {
	geom          uint32 // a SlideLayoutType
	types         []int  // the types of the placeholders of its layout, in the order of their positions
	master, notes uint32 // the ids of its master and of its notes
	flags         uint16
	design, name  string // that of the design of a main master, and its own
	hidden        bool
	drawing       record
	scheme        []model.Color // its own color scheme, nil for none
	hf            headerFooter
}

// The flags of a SlideAtom.
const (
	fMasterObjects    = 1 << iota // the page shows the shapes of its master
	fMasterScheme                 // it has its color scheme
	fMasterBackground             // it has its background
)

// slBlank is the SlideLayoutType of a slide without placeholders.
const slBlank = 0x10

// fHidden is the flag of a SlideShowSlideInfoAtom of a slide the slide
// show skips.
const fHidden = 0x0004

// readPage reads what the records of rec, a slide or a master, say of it.
func (rd *reader) readPage(rec record) *page {
	pg := &page{geom: slBlank, flags: fMasterObjects | fMasterScheme | fMasterBackground, hf: rd.hf}
	for _, c := range rec.Children() {
		switch c.Type {
		case rtSlideAtom:
			pg.geom, pg.master, pg.notes, pg.flags = binx.U32(c.Data, 0), binx.U32(c.Data, 12), binx.U32(c.Data, 16), binx.U16(c.Data, 20)
			for i := range 8 {
				if pt := int(binx.U8(c.Data, 4+i)); roles[pt] != model.NoPlaceholder && !roles[pt].Footer() {
					pg.types = append(pg.types, pt)
				}
			}
		case rtSlideShowSlideInfoAtom:
			pg.hidden = binx.U16(c.Data, 10)&fHidden != 0
		case rtDrawing:
			pg.drawing = c
		case rtColorSchemeAtom:
			if c.Instance == 1 {
				pg.scheme = schemeOf(c)
			}
		case rtHeadersFooters:
			pg.hf = readHeadersFooters(c, pg.hf)
		case rtCString:
			switch c.Instance {
			case 2:
				pg.design = binx.UTF16Z(c.Data)
			case 3:
				pg.name = binx.UTF16Z(c.Data)
			}
		}
	}
	return pg
}

// readMasters reads the masters of list: the main masters, then those of title slides. The
// first main master gives the presentation its theme; a file without any has an empty one.
func (rd *reader) readMasters(list []listEntry) {
	for _, m := range []struct {
		typ  uint16
		read func(e listEntry, rec record) *master
	}{{rtMainMaster, rd.mainMaster}, {rtSlide, rd.titleMaster}} {
		for _, e := range list {
			if rec, ok := rd.object(e.ref, m.typ); ok && !rd.read[e.ref] {
				rd.read[e.ref] = true
				rd.masters[e.slideID] = m.read(e, rec)
			}
		}
		if rd.first == nil {
			rd.first = rd.mainMaster(listEntry{}, record{})
		}
	}
}

// masterOf returns the master whose slide id is id, the first one for one that the file
// lost.
func (rd *reader) masterOf(id uint32) *master {
	return cmp.Or(rd.masters[id], rd.first)
}

// mainMaster reads the main master rec, of the entry e: its colors, its fonts and the
// formats of its texts, its background, its shapes and its placeholders, a title, a body and
// those of the footer.
func (rd *reader) mainMaster(e listEntry, rec record) *master {
	pg, styles := rd.readPage(rec), rd.textStyles(rec)
	if pg.scheme == nil {
		pg.scheme = defaultScheme
	}
	th, kept := rd.themeOf(rec, pg.scheme, styles)
	m := newMaster(newLook(rd, &th, pg.scheme, styles), &model.Master{Name: cmp.Or(pg.design, pg.name)}, kept)
	m.main, m.made = m, map[string]*model.Layout{}
	if rd.first == nil {
		rd.first = m
		rd.p.SetTheme(th)
	} else if th != *rd.p.Theme.OrDefault() {
		m.model.Theme = &th
	}
	rd.p.Masters = append(rd.p.Masters, m.model)
	unset := model.TextLevel{Run: model.RunFormat{Color: model.Some(th.At(model.Text1))}} // what text that sets nothing shows
	formats := func(typ uint16, levels int) model.TextLevels {
		ls := slices.Clone(m.levels(typ)[:levels])
		for i := range ls {
			ls[i] = ls[i].Beyond(unset)
		}
		return ls
	}
	m.model.Titles, m.model.Content = formats(txTitle, 1), formats(txBody, model.ListLevels)
	sc := &scope{look: m.look, texts: e.texts, hf: pg.hf, into: m}
	shapes := sc.drawing(pg.drawing)
	if bg := sc.background(pg.drawing); bg.HasFill && !bg.Plain(th.At(model.Background1)) {
		m.model.Background = bg
	}
	taken := map[model.Placeholder]bool{model.SubtitlePlaceholder: true} // which is of layouts only
	m.model.Shapes = slices.DeleteFunc(shapes, func(sh *model.Shape) bool {
		again := sh.Placeholder != model.NoPlaceholder && taken[sh.Placeholder]
		taken[sh.Placeholder] = true
		return again
	})
	for _, h := range sc.held {
		h.Index = h.Placeholder.MasterIndex()
		sc.takeAfter(m.model, h)
	}
	return m
}

// titleMaster reads the master of title slides rec, of the entry e: a layout of its main
// master, of its own shapes.
func (rd *reader) titleMaster(e listEntry, rec record) *master {
	pg := rd.readPage(rec)
	main := rd.masterOf(pg.master).main
	l := &model.Layout{Master: main.model, HideMasterShapes: pg.flags&fMasterObjects == 0}
	m := newMaster(main.lookOf(pg), main.model, main.kept)
	m.main, m.title = main, l
	if m.look != main.look {
		l.Theme = m.theme
	}
	sc := &scope{look: m.look, texts: e.texts, hf: pg.hf, from: main, into: m}
	l.Shapes = sc.drawing(pg.drawing)
	if pg.flags&fMasterBackground == 0 {
		l.Background = sc.background(pg.drawing)
	}
	for _, h := range sc.held {
		sc.takeAfter(l, h)
	}
	l.Master.Add(l)
	return m
}

// takeAfter keeps of the formats of the text and of the look of h, a placeholder of page, a
// master or the layout that a master of title slides is, what those it takes after do not
// give it.
func (sc *scope) takeAfter(page model.Page, h *held) {
	h.Levels = sc.beyond(page, h.Shape, h.typ, h.lead)
	sc.rd.p.TakeAfter(page, h.Shape)
}

// beyond returns the formats that the texts of type typ have in ph, a placeholder of page, a
// master or a layout, and that those it takes after do not give them; lead is what the first
// paragraph of one of a footer sets.
func (lk *look) beyond(page model.Page, ph *model.Shape, typ uint16, lead model.TextLevel) model.TextLevels {
	ls := slices.Clone(lk.levels(typ))
	switch {
	case ph.Placeholder.Footer():
		ls = model.TextLevels{ls[0].Overlay(lead)}
	case ph.Placeholder == model.TitlePlaceholder:
		ls = ls[:1]
	}
	under := lk.rd.p.Under(page, ph)
	for i := range ls {
		ls[i] = ls[i].Beyond(under.At(i))
	}
	return ls.Trim()
}
