package msbin

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestSetGeometry(t *testing.T) {
	t.Parallel()

	// A rounded rectangle, type 2, of corners of a quarter of its shorter
	// side, 5400 out of 21600.
	sp := rec(0, RecSpContainer,
		rec(2, RecFSP, make([]byte, 8)),
		rec(1, RecFOPT, fopt(PropAdjust, uint32(5400))),
	)
	r, _, _ := ReadRecord(sp, 0)
	sh := &model.Shape{Kind: model.PresetShape, Frame: model.Rect{Width: 4000, Height: 3000}}
	SetGeometry(sh, r)
	if sh.Geometry.Preset != "roundRect" || sh.Geometry.Adjust["adj"] != 25000 {
		t.Errorf("geometry %+v", sh.Geometry)
	}
	line := &model.Shape{Kind: model.LineShape}
	if SetGeometry(line, r); line.Geometry.Preset != "" {
		t.Errorf("a line of geometry %+v", line.Geometry)
	}
	// A type of no preset is a rectangle.
	if g := Geometry(0, nil, model.Rect{Width: 1, Height: 1}); g.Preset != "" || g.Adjust != nil {
		t.Errorf("a freeform of geometry %+v", g)
	}
}
