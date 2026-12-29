package model

// ActionKind is what a click on a shape does.
type ActionKind uint8

// The kinds of actions. A slide show does them all; documents and sheets
// open links alone.
const (
	NoAction            ActionKind = iota
	LinkAction                     // opens Target: a URL, a path relative to the file, or a place in it after "#"
	SlideAction                    // goes to Slide
	NextSlideAction                // goes to the next slide
	PreviousSlideAction            // goes to the previous slide
	FirstSlideAction               // goes to the first slide
	LastSlideAction                // goes to the last slide
	LastViewedAction               // goes back to the slide shown last
	EndShowAction                  // ends the slide show
	ProgramAction                  // runs the program Target
)

// Action is what a click on a shape does.
type Action struct {
	Kind ActionKind
	// Target is the target of a link, or the program run.
	Target string
	// Slide is the slide a SlideAction goes to, which stays the same as
	// slides move; one no longer in the presentation is gone, and the
	// action with it.
	Slide *Slide
}

// LinkTo makes a click on s open target, "" for none, unless it does something
// already.
func (s *Shape) LinkTo(target string) {
	if target != "" && s.Action.Kind == NoAction {
		s.Action = Action{Kind: LinkAction, Target: target}
	}
}
