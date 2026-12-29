package ppt

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The types of the placeholders of the body of notes.
const (
	ptMasterNotesBody = 0x06
	ptNotesBody       = 0x0C
)

// listNotes reads the list of notes list: each by its own id, and by the
// id of the slide it states.
func (rd *reader) listNotes(list []listEntry) {
	for _, e := range list {
		rd.notesByID[e.slideID] = e
		if n, ok := rd.object(e.ref, rtNotes); ok {
			if a, ok := n.Child(rtNotesAtom); ok {
				rd.notesBySlide[binx.U32(a.Data, 0)] = e
			}
		}
	}
}

// notes returns the paragraphs of the notes of the slide of id slideID,
// whose notes are of id notesID, read in the scope sc of the slide: the
// text of the placeholder of their body, without its levels, as pptx reads
// them, with the formats that it sets. Their other text, headers, footers, dates
// and numbers, is left out.
func (rd *reader) notes(slideID, notesID uint32, sc *scope) []*model.Paragraph {
	e, ok := rd.notesByID[notesID]
	if !ok || notesID == 0 {
		if e, ok = rd.notesBySlide[slideID]; !ok {
			return nil
		}
	}
	rec, ok := rd.object(e.ref, rtNotes)
	if !ok || rd.read[e.ref] {
		return nil
	}
	rd.read[e.ref] = true
	scheme := sc.scheme
	if c, ok := childInstance(rec, rtColorSchemeAtom, 1); ok {
		if s := schemeOf(c); s != nil {
			scheme = s
		}
	}
	// They are of the theme of the presentation.
	ns := &scope{look: newLook(rd, rd.p.Theme.OrDefault(), scheme, sc.styles), number: sc.number, texts: e.texts, hf: sc.hf}
	dr, _ := rec.Child(rtDrawing)
	dg, _ := dr.Child(msbin.RecDgContainer)
	g, _ := dg.Child(msbin.RecSpgrContainer)
	var out []*model.Paragraph
	for _, c := range shapesOf(g) {
		if c.Type != msbin.RecSpContainer {
			continue
		}
		s := parseSp(c)
		if s.ph != ptNotesBody && s.ph != ptMasterNotesBody || s.flags&fspDeleted != 0 {
			continue
		}
		if text := ns.textOf(s); text != nil {
			for _, p := range ns.paragraphs(text) {
				if p.ListLevel = 0; p.Label.Style == model.NoLabel {
					p.Label = nil
				}
				out = append(out, p)
			}
		}
	}
	return out
}
