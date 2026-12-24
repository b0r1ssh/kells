package kells

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
)

// ActionKind is what a click on a shape does.
type ActionKind int

// The kinds of actions. A slide show does them all; in documents and
// sheets a click opens a link alone.
const (
	NoAction        ActionKind = iota // nothing
	OpenLink                          // opens Target: a URL, a path relative to the file, or a place in it after "#"
	GoToSlide                         // goes to Slide
	NextSlide                         // goes to the next slide
	PreviousSlide                     // goes to the previous slide
	FirstSlide                        // goes to the first slide
	LastSlide                         // goes to the last slide
	LastViewedSlide                   // goes back to the slide shown last
	EndShow                           // ends the slide show
	RunProgram                        // runs the program Target
)

// String returns the name of the kind, such as "GoToSlide".
func (k ActionKind) String() string {
	names := [...]string{"NoAction", "OpenLink", "GoToSlide", "NextSlide", "PreviousSlide", "FirstSlide", "LastSlide",
		"LastViewedSlide", "EndShow", "RunProgram"}
	if k >= 0 && int(k) < len(names) {
		return names[k]
	}
	return fmt.Sprintf("ActionKind(%d)", int(k))
}

// ClickAction is what a click on a shape does.
type ClickAction struct {
	Kind ActionKind
	// Target is the target of OpenLink, or the program RunProgram runs.
	Target string
	// Slide is the slide GoToSlide goes to, of the presentation of the
	// shape.
	Slide *Slide
}

// SetLink makes a click on the shape open target: a URL, a path relative
// to the file, or a place in it after "#", such as "#Sheet2!A1" in a
// workbook. An empty target removes the link, and any action of the
// shape. It fails for a target with control characters.
func (sh *Shape) SetLink(target string) error {
	if target == "" {
		sh.model.Action = model.Action{}
		return nil
	}
	return sh.SetClickAction(ClickAction{Kind: OpenLink, Target: target})
}

// Link returns the target a click on the shape opens, "" for none.
func (sh *Shape) Link() string {
	if sh.model.Action.Kind != model.LinkAction {
		return ""
	}
	return sh.model.Action.Target
}

// SetClickAction sets what a click on the shape does, in place of what it
// did; NoAction makes it do nothing. Only a shape of a slide goes to a
// slide, ends the show or runs a program: in documents and sheets, a
// click opens a link. It fails for an action the shape cannot do, for a
// link or a program empty or with control characters, and for a slide of
// no presentation or of another one.
func (sh *Shape) SetClickAction(a ClickAction) error {
	if a.Kind < NoAction || a.Kind > RunProgram {
		return fmt.Errorf("kells: unknown action %d", a.Kind)
	}
	if sh.pres == nil && a.Kind != NoAction && a.Kind != OpenLink {
		return fmt.Errorf("kells: a click that does %v on the %v of a document or a sheet, which open links alone", a.Kind, sh.Kind())
	}
	m := model.Action{Kind: model.ActionKind(a.Kind)}
	switch a.Kind {
	case OpenLink, RunProgram:
		if strings.TrimSpace(a.Target) == "" || strings.IndexFunc(a.Target, unicode.IsControl) >= 0 {
			return fmt.Errorf("kells: %v %q empty or with control characters", a.Kind, a.Target)
		}
		m.Target = a.Target
	case GoToSlide:
		if a.Slide == nil || a.Slide.pres != sh.pres || !slices.Contains(sh.pres.Slides, a.Slide.model) {
			return fmt.Errorf("kells: a click that goes to a slide of no presentation or of another one")
		}
		m.Slide = a.Slide.model
	}
	sh.model.Action = m
	return nil
}

// ClickAction returns what a click on the shape does. A slide gone from
// the presentation takes the action with it.
func (sh *Shape) ClickAction() ClickAction {
	a := sh.model.Action
	switch {
	case a.Kind == model.SlideAction && (sh.pres == nil || !slices.Contains(sh.pres.Slides, a.Slide)):
		return ClickAction{}
	case a.Kind == model.SlideAction:
		return ClickAction{Kind: GoToSlide, Slide: &Slide{model: a.Slide, pres: sh.pres}}
	}
	return ClickAction{Kind: ActionKind(a.Kind), Target: a.Target}
}
