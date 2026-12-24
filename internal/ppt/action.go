package ppt

import (
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// A click on a shape does what the InteractiveInfo container of instance
// 0 of its client data says: its InteractiveInfoAtom names the action,
// the jump and the hyperlink, an external hyperlink of the document,
// whose place "slide id,number,title" names a slide of the presentation,
// as PowerPoint, LibreOffice and Apache POI write them; its CString of
// instance 2 the program it runs.

// The actions of an InteractiveInfoAtom.
const (
	iiRunProgram = 2
	iiJump       = 3
	iiHyperlink  = 4
)

// iiJumps are the jumps of an InteractiveInfoAtom, from 1.
var iiJumps = [...]model.ActionKind{model.NextSlideAction, model.PreviousSlideAction, model.FirstSlideAction,
	model.LastSlideAction, model.LastViewedAction, model.EndShowAction}

// linkJumps are the hyperlink types of an InteractiveInfoAtom that go to
// a slide near the one shown.
var linkJumps = map[uint8]model.ActionKind{0: model.NextSlideAction, 1: model.PreviousSlideAction,
	2: model.FirstSlideAction, 3: model.LastSlideAction}

// action returns what the InteractiveInfo container ii does, and for a
// jump to a slide of the presentation the place of that slide, which the
// reader resolves once the slides are read.
func (rd *reader) action(ii record) (model.Action, string) {
	a, ok := ii.Child(rtInteractiveInfoAtom)
	if !ok || len(a.Data) < 13 {
		return model.Action{}, ""
	}
	switch binx.U8(a.Data, 8) {
	case iiHyperlink:
		id := binx.U32(a.Data, 4)
		if t := rd.links[id]; t != "" {
			return model.Action{Kind: model.LinkAction, Target: t}, ""
		}
		if place := rd.places[id]; place != "" {
			return model.Action{}, place
		}
		if k, ok := linkJumps[binx.U8(a.Data, 12)]; ok {
			return model.Action{Kind: k}, ""
		}
	case iiJump:
		if j := int(binx.U8(a.Data, 10)); j >= 1 && j <= len(iiJumps) {
			return model.Action{Kind: iiJumps[j-1]}, ""
		}
	case iiRunProgram:
		for _, c := range ii.Children() {
			if c.Type == rtCString && c.Instance == 2 {
				if p := binx.UTF16Z(c.Data); p != "" {
					return model.Action{Kind: model.ProgramAction, Target: p}, ""
				}
			}
		}
	}
	// No action, a macro, a clip played, the verb of an OLE object, a
	// custom show: none the model keeps.
	return model.Action{}, ""
}

// resolveJumps gives the shapes a click on which goes to a slide that
// slide: by its id in the place of their hyperlink, or by its number when
// no slide has that id. slides are the entries of the list of slides,
// read into the slides of the presentation in order.
func (rd *reader) resolveJumps(slides []listEntry) {
	byID := make(map[uint32]*model.Slide, len(slides))
	for i, e := range slides {
		if i < len(rd.p.Slides) {
			byID[e.slideID] = rd.p.Slides[i]
		}
	}
	for sh, place := range rd.jumps {
		parts := strings.SplitN(place, ",", 3)
		if len(parts) < 2 {
			continue
		}
		var s *model.Slide
		if id, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 32); err == nil {
			s = byID[uint32(id)]
		}
		if n, err := strconv.Atoi(strings.TrimSpace(parts[1])); s == nil && err == nil && n >= 1 && n <= len(rd.p.Slides) {
			s = rd.p.Slides[n-1]
		}
		if s != nil {
			sh.Action = model.Action{Kind: model.SlideAction, Slide: s}
		}
	}
}
