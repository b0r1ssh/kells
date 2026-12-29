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

// The flags of a SlideAtom read.
const fMasterScheme = 0x0002 // the slide takes the color scheme of its master

// The flags of a SlideAtom read, besides fMasterScheme.
const fMasterBackground = 0x0004 // the slide shows the background of its master

// The layouts of slides read (SlideLayoutType).
const slTitleSlide = 0x00

// fHidden is the flag of a SlideShowSlideInfoAtom of a slide the slide
// show skips.
const fHidden = 0x0004

// slide reads the slide of the entry e, numbered n: its shapes, their
// colors given by index from its color scheme, the placeholders among
// them, which give its layout; whether the slide show skips it; its
// background, or that of its master; its notes. A slide the file lost, or
// lists again, is an empty one, so that the others keep their numbers.
func (rd *reader) slide(n int, e listEntry) *model.Slide {
	s := &model.Slide{}
	rec, ok := rd.object(e.ref, rtSlide)
	if !ok || rd.read[e.ref] {
		return s
	}
	rd.read[e.ref] = true
	var masterID, notesID uint32
	geom := uint32(0x10) // blank, for a slide that states none
	var flags uint16
	var scheme []model.Color
	var drawing record
	hasDrawing := false
	hf := rd.hf
	for _, c := range rec.Children() {
		switch c.Type {
		case rtSlideAtom:
			geom, masterID, notesID, flags = binx.U32(c.Data, 0), binx.U32(c.Data, 12), binx.U32(c.Data, 16), binx.U16(c.Data, 20)
			if rd.firstMaster == 0 {
				rd.firstMaster = masterID
				rd.setTheme()
			}
		case rtSlideShowSlideInfoAtom:
			s.Hidden = binx.U16(c.Data, 10)&fHidden != 0
		case rtDrawing:
			drawing, hasDrawing = c, true
		case rtColorSchemeAtom:
			if c.Instance == 1 {
				scheme = schemeOf(c)
			}
		case rtHeadersFooters:
			hf = readHeadersFooters(c, hf)
		}
	}
	if flags&fMasterScheme != 0 || scheme == nil {
		if ms := rd.masterScheme(masterID); ms != nil {
			scheme = ms
		}
	}
	if scheme == nil {
		scheme = defaultScheme
	}
	sc := &scope{rd: rd, number: n, scheme: rd.link(scheme), master: masterID, texts: e.texts, hf: hf, used: map[int]bool{}}
	if hasDrawing {
		s.Shapes = sc.drawing(drawing)
	}
	s.Layout = sc.layout(geom)
	own := false
	if hasDrawing && flags&fMasterBackground == 0 {
		own = sc.background(drawing, s)
	}
	if m, ok := rd.master(masterID); ok && !own {
		if dr, ok := m.Child(rtDrawing); ok {
			// That of its master, when it is a picture or another color than
			// that of the theme, as pptx reads them: the slide then looks as
			// it does with a master of kells.
			var bg model.Slide
			sc.background(dr, &bg)
			if f := bg.Background; f.HasFill && !f.Plain(rd.p.Theme.At(model.Background1)) {
				s.Background = f
			}
		}
	}
	s.Notes = rd.notes(e.slideID, notesID, sc)
	return s
}
