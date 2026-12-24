package msbin

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestConnect(t *testing.T) {
	t.Parallel()

	rule := func(spidA, spidB, spidC, cptiA, cptiB uint32) []byte {
		b := make([]byte, 0, 24)
		for _, v := range []uint32{1, spidA, spidB, spidC, cptiA, cptiB} {
			b = le.AppendUint32(b, v)
		}
		return b
	}
	// A connector of 3 from 1, at its right site, to 2, at a site past its
	// last; another of 4 from 1 to a line; one of a shape left out.
	dg := rec(0, RecDgContainer, rec(0, recSolverContainer,
		rec(0, recConnectorRule, rule(1, 2, 3, 3, 99)),
		rec(0, recConnectorRule, rule(1, 4, 5, 0, 0)),
		rec(0, recConnectorRule, rule(1, 2, 9, 0, 0)),
		rec(0, recConnectorRule, []byte{1, 2, 3}),
	))
	r, _, _ := ReadRecord(dg, 0)
	a, b := &model.Shape{Kind: model.DrawnShape}, &model.Shape{Kind: model.DrawnShape, Geometry: model.Geometry{Preset: "ellipse"}}
	c, line, d := &model.Shape{Kind: model.LineShape}, &model.Shape{Kind: model.LineShape}, &model.Shape{Kind: model.LineShape}
	Connect(r, map[uint32]*model.Shape{1: a, 2: b, 3: c, 4: line, 5: d})
	if c.Start != (model.Connection{Shape: a, Site: 3}) || c.End != (model.Connection{Shape: b, Site: 0}) {
		t.Errorf("connector joins %+v and %+v", c.Start, c.End)
	}
	if d.Start.Shape != a || d.End.Shape != nil {
		t.Errorf("a connector joins a line: %+v", d.End)
	}
	// A drawing of no rule joins nothing.
	Connect(Record{Type: RecDgContainer}, nil)
}

func TestLineGeometry(t *testing.T) {
	t.Parallel()

	f := model.Rect{Width: 100, Height: 100}
	if g := LineGeometry(SptStraightConnector, nil, f); g.Preset != "" {
		t.Errorf("straight connector %+v", g)
	}
	if g := LineGeometry(34, map[uint16]Prop{PropAdjust: {Value: 5400}}, f); g.Preset != "bentConnector3" || g.Adjust["adj1"] != 25000 {
		t.Errorf("bent connector %+v", g)
	}
	if g := LineGeometry(38, nil, f); g.Preset != "curvedConnector3" {
		t.Errorf("curved connector %+v", g)
	}
}
