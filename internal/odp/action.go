package odp

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// A click on a shape does what the presentation:event-listener of its
// office:event-listeners for dom:click says: its presentation:action, and
// for "show" its xlink:href, a page as "#" and its name, or a link; for
// "execute" the program its xlink:href names.

// pageActions are the presentation:action of the jumps of the slide show.
var pageActions = map[model.ActionKind]string{
	model.NextSlideAction: "next-page", model.PreviousSlideAction: "previous-page",
	model.FirstSlideAction: "first-page", model.LastSlideAction: "last-page",
	model.LastViewedAction: "last-visited-page", model.EndShowAction: "stop",
}

// writeEvents writes the office:event-listeners of what a click does, a,
// nothing for none; pages names the page of each slide.
func writeEvents(x *xmlx.Writer, a model.Action, pages map[*model.Slide]string) {
	action, href := pageActions[a.Kind], ""
	switch a.Kind {
	case model.NoAction:
		return
	case model.LinkAction:
		action, href = "show", odf.Href(a.Target)
	case model.ProgramAction:
		action, href = "execute", odf.Href(a.Target)
	case model.SlideAction:
		name := pages[a.Slide]
		if name == "" {
			return // a slide no longer in the presentation
		}
		action, href = "show", "#"+name
	}
	x.Start("office:event-listeners")
	x.Start("presentation:event-listener")
	x.Attr("script:event-name", "dom:click")
	x.Attr("presentation:action", action)
	if href != "" {
		x.Attr("xlink:href", href)
		x.Attr("xlink:type", "simple")
	}
	x.End()
	x.End()
}

// link makes a click on sh, which does nothing yet, open href: a jump to the
// page of the name after "#" when there is one, once the pages are read.
func (r *reader) link(sh *model.Shape, href string) {
	if sh.Action.Kind != model.NoAction {
		return
	}
	sh.LinkTo(odf.Unhref(href))
	if page, ok := strings.CutPrefix(href, "#"); ok {
		r.jumps[sh] = page
	}
}

// readEvents reads the office:event-listeners of the shape sh: what a
// click on it does.
func (r *reader) readEvents(x *xmlx.Reader, sh *model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name(odf.NSPresentation, "event-listener") || !strings.HasSuffix(attr(se, odf.NSScript, "event-name"), ":click") {
			return nil
		}
		href := strings.TrimSpace(attr(se, odf.NSXLink, "href"))
		switch action := attr(se, odf.NSPresentation, "action"); action {
		case "show":
			r.link(sh, href)
		case "execute":
			if href != "" {
				sh.Action = model.Action{Kind: model.ProgramAction, Target: odf.Unhref(href)}
			}
		default:
			for k, a := range pageActions {
				if a == action {
					sh.Action = model.Action{Kind: k}
				}
			}
		}
		return nil
	})
}
