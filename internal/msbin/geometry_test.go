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
	sh := &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: 4000, Height: 3000}}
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

// msoArrayOf returns an IMsoArray of elements of size bytes, a negative
// size standing for a quarter of it.
func msoArrayOf(size int16, elems ...[]byte) []byte {
	b := le.AppendUint16(nil, uint16(len(elems)))
	b = le.AppendUint16(b, uint16(len(elems)))
	b = le.AppendUint16(b, uint16(size))
	for _, e := range elems {
		b = append(b, e...)
	}
	return b
}

func TestFreeformGeometry(t *testing.T) {
	t.Parallel()

	pt := func(x, y int16) []byte { return le.AppendUint16(le.AppendUint16(nil, uint16(x)), uint16(y)) }
	seg := func(v uint16) []byte { return le.AppendUint16(nil, v) }
	// A triangle of vertices of 4 bytes in a box of 100 by 100: a move,
	// two lines, a close, an end.
	vertices := msoArrayOf(-16, pt(0, 0), pt(100, 0), pt(50, 100))
	segments := msoArrayOf(2, seg(0x4001), seg(0x0002), seg(0x6001), seg(0x8000))
	sp := rec(0, RecSpContainer,
		rec(SptNotPrimitive, RecFSP, make([]byte, 8)),
		rec(4, RecFOPT, fopt(PropGeoRight, uint32(100), PropGeoBottom, uint32(100), PropVertices, vertices, PropSegmentInfo, segments)),
	)
	r, _, _ := ReadRecord(sp, 0)
	sh := &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: 2000, Height: 1000}}
	SetGeometry(sh, r)
	p := sh.Geometry.Path
	if p == nil || p.Width != 100 || len(p.SubPaths) != 1 || len(p.SubPaths[0].Commands) != 4 || p.SubPaths[0].Commands[2].Pts[0] != (model.PathPoint{X: 50, Y: 100}) {
		t.Fatalf("path %+v", p)
	}
	if !Drawn(SptNotPrimitive, ShapeProps(r)) || Drawn(SptNotPrimitive, nil) {
		t.Error("what a freeform shape draws")
	}
	// Vertices of 8 bytes, one of them the result of a guide: the sum of
	// the width of the box and 10, then without segments, an open line.
	guide := le.AppendUint16(nil, 0x2000) // sum, its first value a property
	guide = le.AppendUint16(guide, PropGeoRight)
	guide = le.AppendUint16(guide, 10)
	guide = le.AppendUint16(guide, 0)
	v8 := func(x, y uint32) []byte { return le.AppendUint32(le.AppendUint32(nil, x), y) }
	props := ShapeProps(func() Record {
		r, _, _ := ReadRecord(rec(0, RecSpContainer, rec(0, RecFSP, make([]byte, 8)),
			rec(3, RecFOPT, fopt(PropVertices, msoArrayOf(8, v8(0, 0), v8(0x80000000, 50)), PropGuides, msoArrayOf(8, guide), PropGeoRight, uint32(200))),
		), 0)
		return r
	}())
	g := Geometry(SptNotPrimitive, props, model.Rect{Width: 100, Height: 100})
	if g.Path == nil || len(g.Path.SubPaths[0].Commands) != 2 || g.Path.SubPaths[0].Commands[1].Pts[0].X != 210 {
		t.Errorf("guided path %+v", g.Path)
	}
}
