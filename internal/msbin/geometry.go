package msbin

import (
	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// PropAdjust is adjustValue, the first adjust value of a shape, which the
// nine others follow ([MS-ODRAW] 2.3.5).
const PropAdjust = 0x0147

// Geometry returns the preset geometry of a shape of the type spt, of the
// properties props and on the frame f: that of its type, with its adjust
// values; a rectangle for a type of none.
func Geometry(spt int, props map[uint16]Prop, f model.Rect) model.Geometry {
	adj := map[int]int32{}
	for i := range 10 {
		if p, ok := props[PropAdjust+uint16(i)]; ok {
			adj[i] = int32(p.Value)
		}
	}
	g, _ := geom.MSOGeometry(spt, adj, float64(f.Width), float64(f.Height))
	return g
}

// SetGeometry gives sh, the shape of the SpContainer sp, placed on its
// frame, the preset geometry of its type when it is a shape of a preset
// geometry.
func SetGeometry(sh *model.Shape, sp Record) {
	if sh.Kind != model.PresetShape {
		return
	}
	typ, _, _ := ShapeType(sp)
	sh.Geometry = Geometry(int(typ), ShapeProps(sp), sh.Frame)
}
