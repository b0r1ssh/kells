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
			e.texts = append(e.texts, textGroup{typ: binx.U32(r.Data, 0)})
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

// defaultScheme is the color scheme of a slide that states none, that of
// PowerPoint: the background, the text and lines, shadows, the text of
// titles, fills, then three accents.
var defaultScheme = []model.Color{0xFFFFFF, 0x000000, 0x808080, 0x000000, 0xBBE0E3, 0x333399, 0x009999, 0x99CC00}

// schemeOf returns the colors of the ColorSchemeAtom c, nil for a damaged
// one.
func schemeOf(c record) []model.Color {
	if len(c.Data) < 32 {
		return nil
	}
	out := make([]model.Color, 8)
	for i := range out {
		b := c.Data[4*i:]
		out[i] = model.Color(b[0])<<16 | model.Color(b[1])<<8 | model.Color(b[2])
	}
	return out
}

// masterScheme returns the color scheme of the master whose slide id is
// id, nil for none: a main master, or a master of title slides.
func (rd *reader) masterScheme(id uint32) []model.Color {
	if s, ok := rd.schemes[id]; ok {
		return s
	}
	var s []model.Color
	if m, ok := rd.master(id); ok {
		if c, ok := childInstance(m, rtColorSchemeAtom, 1); ok {
			s = schemeOf(c)
		}
	}
	rd.schemes[id] = s
	return s
}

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
	sc := &scope{rd: rd, number: n, scheme: scheme, texts: e.texts, hf: hf, used: map[int]bool{}}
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
			// That of its master, when it is a picture or a color but
			// white, as pptx reads them: the slide then looks as it does
			// with a master of kells.
			var bg model.Slide
			sc.background(dr, &bg)
			if bg.BackgroundPicture != nil {
				s.BackgroundPicture = bg.BackgroundPicture
			} else if bg.BackgroundColor.Set && bg.BackgroundColor.Value != 0xFFFFFF {
				s.BackgroundColor = bg.BackgroundColor
			}
		}
	}
	s.Notes = rd.notes(e.slideID, notesID, sc)
	return s
}
