package dml

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// What a click does, which the action attribute of an a:hlinkClick names
// for PowerPoint; without one, the click opens the target of its
// relationship.
const (
	ppJump    = "ppaction://hlinkshowjump?jump="
	ppSlide   = "ppaction://hlinksldjump"
	ppProgram = "ppaction://program"
	ppFile    = "ppaction://hlinkfile"
	ppPres    = "ppaction://hlinkpres"
)

// jumps are the jumps of the slide show, by their name after ppJump.
var jumps = map[string]model.ActionKind{
	"nextslide": model.NextSlideAction, "previousslide": model.PreviousSlideAction,
	"firstslide": model.FirstSlideAction, "lastslide": model.LastSlideAction,
	"lastslideviewed": model.LastViewedAction, "endshow": model.EndShowAction,
}

// ReadClick returns what the a:hlinkClick se does, rel giving the
// relationship of an ID, its target as written: a link, a program or a
// jump of the slide show; and, for a jump to a slide, the target of the
// relationship to that slide, which the reader of the presentation
// resolves. A macro and the other actions it returns as none.
func ReadClick(se xml.StartElement, rel func(id string) (opc.Rel, bool)) (model.Action, string) {
	action := strings.TrimSpace(attr(se, "action"))
	id, _ := xmlx.Attr(se, opc.NSRelationship, "id")
	r, linked := rel(strings.TrimSpace(id))
	linked = linked && r.Target != ""
	switch {
	case action == "", action == ppFile, strings.HasPrefix(action, ppPres):
		if linked && (r.External || strings.HasPrefix(r.Target, "#")) {
			return model.Action{Kind: model.LinkAction, Target: r.Target}, ""
		}
	case action == ppProgram:
		if linked && r.External {
			return model.Action{Kind: model.ProgramAction, Target: r.Target}, ""
		}
	case action == ppSlide:
		if linked && !r.External {
			return model.Action{}, r.Target
		}
	case strings.HasPrefix(action, ppJump):
		if k, ok := jumps[strings.TrimPrefix(action, ppJump)]; ok {
			return model.Action{Kind: k}, ""
		}
	}
	return model.Action{}, ""
}

// ClickRel returns the relationship of ID id the click a needs, of a link
// or a program: one out of the package, but for a place in the file
// after "#", which Excel writes in it.
func ClickRel(id string, a model.Action) opc.Rel {
	return opc.Rel{ID: id, Type: opc.RelHyperlink, Target: a.Target, External: !strings.HasPrefix(a.Target, "#")}
}

// WriteClick writes the a:hlinkClick of the action a, of relationship rel
// for a link, a program or a slide, empty for a jump of the slide show.
func WriteClick(x *xmlx.Writer, a model.Action, rel string) {
	x.Start("a:hlinkClick")
	x.Attr("r:id", rel)
	switch a.Kind {
	case model.ProgramAction:
		x.Attr("action", ppProgram)
	case model.SlideAction:
		x.Attr("action", ppSlide)
	default:
		for name, k := range jumps {
			if k == a.Kind {
				x.Attr("action", ppJump+name)
			}
		}
	}
	x.End()
}
