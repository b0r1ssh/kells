package ppt

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// listEntry is a slide or a master of a list of slides, with the text its
// placeholders refer to.
type listEntry struct {
	ref     uint32 // the persist id of its container
	slideID uint32
	texts   []textGroup
}

// slideList returns the entries of the list of slides c: each a
// SlidePersistAtom, then the text of its placeholders.
func slideList(c record) []listEntry {
	var out []listEntry
	for _, r := range c.Children() {
		switch {
		case r.Type == rtSlidePersistAtom:
			out = append(out, listEntry{ref: binx.U32(r.Data, 0), slideID: binx.U32(r.Data, 12)})
		case len(out) == 0:
		case r.Type == rtTextHeaderAtom:
			e := &out[len(out)-1]
			e.texts = append(e.texts, textGroup{typ: binx.U16(r.Data, 0)})
		default:
			if e := &out[len(out)-1]; len(e.texts) > 0 {
				g := &e.texts[len(e.texts)-1]
				g.recs = append(g.recs, r)
			}
		}
	}
	return out
}

// headerFooter is what a HeadersFootersContainer gives the slides: the
// fixed date, the header and the footer, and which show.
type headerFooter struct {
	date, header, footer string
	flags                uint16
}

// The bits of a HeadersFootersAtom read.
const (
	hfTodayDate = 1 << 1 // fHasTodayDate: the date is that of the day
	hfUserDate  = 1 << 2 // fHasUserDate: the date is the fixed one
)

// readHeadersFooters returns what the HeadersFootersContainer c gives in
// place of what hf gives.
func readHeadersFooters(c record, hf headerFooter) headerFooter {
	for _, s := range c.Children() {
		switch {
		case s.Type == rtHeadersFootersAtom && len(s.Data) >= 4:
			hf.flags = binx.U16(s.Data, 2)
		case s.Type == rtCString && s.Instance == 0:
			hf.date = binx.UTF16Z(s.Data)
		case s.Type == rtCString && s.Instance == 1:
			hf.header = binx.UTF16Z(s.Data)
		case s.Type == rtCString && s.Instance == 2:
			hf.footer = binx.UTF16Z(s.Data)
		}
	}
	return hf
}

// fixedDate returns the date the fields of dates show, when it is the
// fixed date the user gave, not that of the day the slides are shown.
func (hf headerFooter) fixedDate() string {
	if hf.flags&hfUserDate != 0 && hf.flags&hfTodayDate == 0 {
		return hf.date
	}
	return ""
}

// slide reads the slide of the entry e, numbered n: its shapes, their
// colors given by index from its color scheme, the placeholders among
// them, which with its type give its layout; whether the slide show skips it;
// its background, unless it is that of its master; its notes. A slide the file
// lost, or lists again, is an empty one, so that the others keep their numbers.
func (rd *reader) slide(n int, e listEntry) *model.Slide {
	s := &model.Slide{}
	rec, ok := rd.object(e.ref, rtSlide)
	if !ok || rd.read[e.ref] {
		return s
	}
	rd.read[e.ref] = true
	pg := rd.readPage(rec)
	m := rd.masterOf(pg.master)
	s.Name, s.Hidden, s.HideMasterShapes = pg.name, pg.hidden, pg.flags&fMasterObjects == 0
	sc := &scope{look: m.lookOf(pg), number: n, texts: e.texts, hf: pg.hf, from: m}
	if sc.look != m.look {
		s.Theme = sc.theme
	}
	s.Shapes = sc.drawing(pg.drawing)
	if pg.flags&fMasterBackground == 0 {
		s.Background = sc.background(pg.drawing)
	}
	sc.settlePlaceholders(s, pg)
	s.Notes = rd.notes(e.slideID, pg.notes, sc)
	return s
}
