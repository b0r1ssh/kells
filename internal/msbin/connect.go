package msbin

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// The records of the rules that join connectors to shapes ([MS-ODRAW]
// 2.2.12, 2.2.36).
const (
	recSolverContainer = 0xF005
	recConnectorRule   = 0xF012
)

// LineGeometry returns the geometry of a line of the type spt and the
// properties props on the frame f: that of a bent or a curved connector,
// with its adjust values, or none for a straight line.
func LineGeometry(spt int, props map[uint16]Prop, f model.Rect) model.Geometry {
	adj := map[int]int32{}
	for i := range 10 {
		if p, ok := props[PropAdjust+uint16(i)]; ok && p.Complex == nil {
			adj[i] = int32(p.Value)
		}
	}
	g, _ := geom.MSOConnector(spt, adj, float64(f.Width), float64(f.Height))
	return g
}

// Connect joins the connectors of the drawing of the DgContainer dg to the
// shapes they join, by the rules of its solver container: shapes gives the
// shape of each spid. A rule of a connector or a shape left out joins
// nothing; a site past those of the geometry of a shape is its first.
func Connect(dg Record, shapes map[uint32]*model.Shape) {
	solver, ok := dg.Child(recSolverContainer)
	if !ok {
		return
	}
	for _, r := range solver.Children() {
		if r.Type != recConnectorRule || len(r.Data) < 24 {
			continue
		}
		c := shapes[binx.U32(r.Data, 12)] // spidC
		if c == nil || c.Kind != model.LineShape {
			continue
		}
		for _, e := range []struct {
			end  *model.Connection
			spid uint32
			site uint32
		}{{&c.Start, binx.U32(r.Data, 4), binx.U32(r.Data, 16)}, {&c.End, binx.U32(r.Data, 8), binx.U32(r.Data, 20)}} {
			sh := shapes[e.spid]
			if sh == nil || sh.Kind == model.LineShape || sh.Kind == model.GroupShape || sh.Kind == model.TableShape {
				continue
			}
			site := int(min(e.site, 1<<16))
			if site >= len(geom.Sites(sh.Geometry, 1, 1)) {
				site = 0
			}
			*e.end = model.Connection{Shape: sh, Site: site}
		}
	}
}
