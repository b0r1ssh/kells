package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// LineDash is the dashes of an outline or a line.
type LineDash int

// The dashes: the short ones in proportion to the width of the line, the
// others to a line of the width office suites give one.
const (
	SolidLine           LineDash = iota
	ShortDashLine                // dashes of three widths of the line
	ShortDotLine                 // dots of a width of the line
	ShortDashDotLine             //
	ShortDashDotDotLine          //
	DotLine                      //
	DashLine                     //
	LongDashLine                 //
	DashDotLine                  //
	LongDashDotLine              //
	LongDashDotDotLine           //
)

// LineJoin is the corners where an outline turns.
type LineJoin int

// The joins.
const (
	RoundJoin LineJoin = iota + 1
	BevelJoin          // cut off
	MiterJoin          // sharp
)

// LineCap is the ends of the lines of an outline, and of a line.
type LineCap int

// The ends of lines.
const (
	FlatCap   LineCap = iota + 1 // at the end of the line
	RoundCap                     // round past it
	SquareCap                    // square past it
)

// ArrowheadSize is the width and the length of an arrowhead, in proportion
// to the width of its line.
type ArrowheadSize struct {
	Width, Length ArrowExtent
}

// ArrowExtent is a width or a length of an arrowhead.
type ArrowExtent int

// The extents of arrowheads.
const (
	MediumArrow ArrowExtent = iota
	SmallArrow
	LargeArrow
)

// outlined fails for a group or a table, which have no outline of their
// own.
func (sh *Shape) outlined(what string) error {
	if sh.model.Kind == model.GroupShape || sh.model.Kind == model.TableShape {
		return fmt.Errorf("kells: %s for a %v, which has no outline of its own", what, sh.Kind())
	}
	return nil
}

// pointed fails for a shape other than a line, which shows no arrowheads.
func (sh *Shape) pointed(what string) error {
	if sh.model.Kind != model.LineShape {
		return fmt.Errorf("kells: %s for a %v, which shows no arrowheads", what, sh.Kind())
	}
	return nil
}

// SetLineDash draws the outline of the shape, or a line, in dashes, or solid
// with SolidLine. It fails for a dash kells does not know, and for a group
// or a table.
func (sh *Shape) SetLineDash(d LineDash) error {
	if d < SolidLine || d > LongDashDotDotLine {
		return fmt.Errorf("kells: unknown line dash %d", d)
	}
	if err := sh.outlined("a line dash"); err != nil {
		return err
	}
	sh.model.Dash = model.LineDash(d)
	return nil
}

// LineDash returns the dashes of the outline of the shape, or of a line.
func (sh *Shape) LineDash() LineDash { return LineDash(sh.model.Dash) }

// SetLineJoin sets the corners where the outline of the shape turns, in
// place of those office suites give, round. It fails for a join kells
// does not know, and for a group or a table.
func (sh *Shape) SetLineJoin(j LineJoin) error {
	if j < RoundJoin || j > MiterJoin {
		return fmt.Errorf("kells: unknown line join %d", j)
	}
	if err := sh.outlined("a line join"); err != nil {
		return err
	}
	sh.model.Join = model.LineJoin(j)
	return nil
}

// LineJoin returns the corners where the outline of the shape turns, and
// whether it sets them: RoundJoin, as office suites draw them, when not.
func (sh *Shape) LineJoin() (LineJoin, bool) {
	if sh.model.Join == model.DefaultJoin {
		return RoundJoin, false
	}
	return LineJoin(sh.model.Join), true
}

// SetLineCap sets the ends of a line, and of the lines of the outline of
// the shape, in place of those office suites give, flat. It fails for an
// end kells does not know, and for a group or a table.
func (sh *Shape) SetLineCap(c LineCap) error {
	if c < FlatCap || c > SquareCap {
		return fmt.Errorf("kells: unknown line cap %d", c)
	}
	if err := sh.outlined("a line cap"); err != nil {
		return err
	}
	sh.model.Cap = model.LineCap(c)
	return nil
}

// LineCap returns the ends of the lines of the shape, and whether it sets
// them: FlatCap, as office suites draw them, when not.
func (sh *Shape) LineCap() (LineCap, bool) {
	if sh.model.Cap == model.DefaultCap {
		return FlatCap, false
	}
	return LineCap(sh.model.Cap), true
}

// SetArrowheadSizes sets the sizes of the arrowheads of a line, at its
// start and at its end. It fails for an extent kells does not know, and
// for a shape other than a line.
func (sh *Shape) SetArrowheadSizes(start, end ArrowheadSize) error {
	for _, s := range []ArrowheadSize{start, end} {
		for _, e := range []ArrowExtent{s.Width, s.Length} {
			if e < MediumArrow || e > LargeArrow {
				return fmt.Errorf("kells: unknown arrowhead extent %d", e)
			}
		}
	}
	if err := sh.pointed("arrowhead sizes"); err != nil {
		return err
	}
	size := func(s ArrowheadSize) model.ArrowSize {
		return model.ArrowSize{Width: model.ArrowExtent(s.Width), Length: model.ArrowExtent(s.Length)}
	}
	sh.model.HeadSize, sh.model.TailSize = size(start), size(end)
	return nil
}

// ArrowheadSizes returns the sizes of the arrowheads of a line, at its
// start and at its end.
func (sh *Shape) ArrowheadSizes() (start, end ArrowheadSize) {
	size := func(s model.ArrowSize) ArrowheadSize {
		return ArrowheadSize{Width: ArrowExtent(s.Width), Length: ArrowExtent(s.Length)}
	}
	return size(sh.model.HeadSize), size(sh.model.TailSize)
}
