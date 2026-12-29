package msbin

import (
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// The properties of the geometry of a shape ([MS-ODRAW] 2.3.6).
const (
	PropGeoLeft     = 0x0140 // the box of its vertices, left, top, right, bottom
	PropGeoTop      = 0x0141
	PropGeoRight    = 0x0142
	PropGeoBottom   = 0x0143
	PropVertices    = 0x0145
	PropSegmentInfo = 0x0146
	PropAdjust      = 0x0147 // adjustValue, the first adjust value, which the nine others follow
	PropGuides      = 0x0156 // the formulas of its coordinates
)

// SptNotPrimitive is the type of a freeform shape.
const SptNotPrimitive = 0

// Geometry returns the geometry of a shape of the type spt, of the
// properties props and on the frame f: the path of its vertices and
// segments, which a shape of any type may have, or else the preset of its
// type, with its adjust values; a rectangle for a type of none.
func Geometry(spt int, props map[uint16]Prop, f model.Rect) model.Geometry {
	w, h := float64(f.Width), float64(f.Height)
	if spt == SptNotPrimitive || props[PropVertices].Complex != nil && props[PropSegmentInfo].Complex != nil {
		if p, ok := freeform(props, w, h); ok {
			return model.Geometry{Path: p}
		}
	}
	adj := map[int]int32{}
	for i := range 10 {
		if p, ok := props[PropAdjust+uint16(i)]; ok && p.Complex == nil {
			adj[i] = int32(p.Value)
		}
	}
	if g, ok := geom.MSOGeometry(spt, adj, w, h); ok {
		return g
	}
	// A type kells does not know, such as msosptNil, which LibreOffice
	// writes its custom shapes as, is drawn by its vertices if it has some.
	if p, ok := freeform(props, w, h); ok {
		return model.Geometry{Path: p}
	}
	return model.Geometry{}
}

// Drawn reports whether a shape of the type spt and the properties props
// draws something: a type, or the vertices of a freeform shape.
func Drawn(spt int, props map[uint16]Prop) bool {
	return spt != SptNotPrimitive || props[PropVertices].Complex != nil
}

// SetGeometry gives sh, the shape of the SpContainer sp, placed on its
// frame, the geometry of its type and its vertices when it is a shape of
// a preset geometry or a path.
func SetGeometry(sh *model.Shape, sp Record) {
	if sh.Kind != model.DrawnShape {
		return
	}
	typ, _, _ := ShapeType(sp)
	sh.Geometry = Geometry(int(typ), ShapeProps(sp), sh.Frame)
}

// maxVertices bounds the points of a freeform read from a file, and
// maxGuides its guide formulas.
const (
	maxVertices = 1 << 15
	maxGuides   = 128
)

// elementLen returns the length of the elements of the IMsoArray b: a negative one is four
// times the one it stands for, 0xFFF0 is 4 bytes.
func elementLen(b []byte) int64 {
	size := int64(binx.I16(b, 4))
	if size < 0 {
		size = -size >> 2
	}
	return size
}

// msoArray splits an IMsoArray ([MS-ODRAW] 2.2.51) into its elements.
func msoArray(b []byte) [][]byte {
	if len(b) < 6 {
		return nil
	}
	size := int(elementLen(b))
	if size == 0 {
		return nil
	}
	data := b[6:]
	n := min(int(binx.U16(b, 0)), len(data)/size, maxVertices)
	out := make([][]byte, n)
	for i := range out {
		out[i] = data[i*size : (i+1)*size]
	}
	return out
}

// escapes are the commands of ODF enhanced paths of the escapes of the
// paths of OfficeArt, which ODF took over.
var escapes = map[uint16]string{
	0x01: "T", 0x02: "U", 0x03: "A", 0x04: "B", 0x05: "W", 0x06: "V", 0x07: "X", 0x08: "Y", 0x09: "Q",
	0x0A: "F", 0x0B: "S",
}

// freeform returns the path the vertices (pVertices) and the segments
// (pSegmentInfo) of a shape of props draw in its geometry box, on a frame
// of w × h; false for a shape of no vertex. A coordinate may be the
// result of a guide formula (pGuides), as LibreOffice writes the presets
// of DrawingML.
func freeform(props map[uint16]Prop, w, h float64) (*model.Path, bool) {
	val := func(id uint16, def uint32) float64 {
		if p, ok := props[id]; ok && p.Complex == nil {
			return float64(int32(p.Value))
		}
		return float64(int32(def))
	}
	box := [4]float64{val(PropGeoLeft, 0), val(PropGeoTop, 0), val(PropGeoRight, 21600), val(PropGeoBottom, 21600)}
	g := guides(props, box, w, h)
	coord := func(v int32) float64 {
		if u := uint32(v); u >= 0x80000000 && u <= 0x8000007F {
			if i := int(u - 0x80000000); i < len(g) {
				return g[i]
			}
			return 0
		}
		return float64(v)
	}
	var pts [][2]float64
	for _, e := range msoArray(props[PropVertices].Complex) {
		switch len(e) {
		case 4:
			pts = append(pts, [2]float64{float64(binx.I16(e, 0)), float64(binx.I16(e, 2))})
		case 8:
			pts = append(pts, [2]float64{coord(binx.I32(e, 0)), coord(binx.I32(e, 4))})
		}
	}
	if len(pts) == 0 {
		return nil, false
	}
	// The path, as an enhanced path of ODF, which takes over the commands.
	var b strings.Builder
	next := 0
	emit := func(cmd string, n int) {
		b.WriteString(cmd)
		for ; n > 0 && next < len(pts); n-- {
			b.WriteString(" " + strconv.FormatFloat(pts[next][0], 'f', -1, 64) + " " + strconv.FormatFloat(pts[next][1], 'f', -1, 64))
			next++
		}
		b.WriteByte(' ')
	}
	segs := msoArray(props[PropSegmentInfo].Complex)
	if len(segs) == 0 {
		// Without segments, the points make one open line.
		emit("M", 1)
		emit("L", len(pts))
	}
	for _, e := range segs {
		if len(e) < 2 {
			continue
		}
		info := binx.U16(e, 0)
		n := max(int(info&0x1FFF), 1)
		switch info >> 13 {
		case 0:
			emit("L", n)
		case 1:
			emit("C", 3*n)
		case 2:
			emit("M", n)
		case 3:
			emit("Z", 0)
		case 4:
			emit("N", 0)
		case 5, 6:
			count := int(info & 0xFF)
			if cmd, ok := escapes[(info>>8)&0x1F]; ok {
				emit(cmd, count)
			} else {
				next += count // a hint for editing the path
			}
		}
	}
	if box[2] <= box[0] || box[3] <= box[1] {
		box = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, p := range pts {
			box = [4]float64{min(box[0], p[0]), min(box[1], p[1]), max(box[2], p[0]), max(box[3], p[1])}
		}
		box[2], box[3] = max(box[2], box[0]+1), max(box[3], box[1]+1)
	}
	e := geom.Enhanced{ViewBox: [4]float64{box[0], box[1], box[2] - box[0], box[3] - box[1]}, Path: b.String()}
	p, err := e.Eval()
	if err != nil || len(p.SubPaths) == 0 {
		return nil, false
	}
	return &p, true
}

// guides evaluates the guide formulas of a shape of props ([MS-ODRAW]
// 2.2.58), in order, each from those before it: box is its geometry box,
// w × h EMU its size. Angles are degrees in 16.16 fixed point.
func guides(props map[uint16]Prop, box [4]float64, w, h float64) []float64 {
	elems := msoArray(props[PropGuides].Complex)
	if len(elems) == 0 || len(elems[0]) < 8 {
		return nil
	}
	elems = elems[:min(len(elems), maxGuides)]
	out := make([]float64, 0, len(elems))
	val := func(id uint16, def uint32) float64 {
		if p, ok := props[id]; ok && p.Complex == nil {
			return float64(int32(p.Value))
		}
		return float64(int32(def))
	}
	ref := func(v uint16) float64 {
		switch {
		case v == PropGeoLeft:
			return (box[0] + box[2]) / 2
		case v == PropGeoTop:
			return (box[1] + box[3]) / 2
		case v == PropGeoRight:
			return box[2] - box[0]
		case v == PropGeoBottom:
			return box[3] - box[1]
		case v >= PropAdjust && v < PropAdjust+10, v == 0x0153, v == 0x0154: // the adjust values, xLimo, yLimo
			return val(v, 0)
		case v == PropLineBools:
			if l, set := props[PropLineBools].Bool(Lined); l || !set {
				return 1
			}
			return 0
		case v >= 0x0400 && v < 0x0480:
			if i := int(v - 0x0400); i < len(out) {
				return out[i]
			}
		case v == 0x04F7:
			return val(PropLineWidth, 9525) / 9525
		case v == 0x04F8:
			return w / 9525
		case v == 0x04F9:
			return h / 9525
		case v == 0x04FC:
			return w
		case v == 0x04FD:
			return h
		case v == 0x04FE:
			return w / 2
		case v == 0x04FF:
			return h / 2
		}
		return 0
	}
	rad := func(a float64) float64 { return a / 65536 * math.Pi / 180 }
	for _, e := range elems {
		head := binx.U16(e, 0)
		var p [3]float64
		for i := range p {
			v := binx.U16(e, 2+2*i)
			if head&(1<<(13+i)) != 0 {
				p[i] = ref(v)
			} else {
				p[i] = float64(v)
			}
		}
		var r float64
		switch head & 0x1FFF {
		case 0x0: // sum
			r = p[0] + p[1] - p[2]
		case 0x1: // product
			if p[2] != 0 {
				r = p[0] * p[1] / p[2]
			}
		case 0x2: // mid
			r = (p[0] + p[1]) / 2
		case 0x3: // absolute
			r = math.Abs(p[0])
		case 0x4:
			r = min(p[0], p[1])
		case 0x5:
			r = max(p[0], p[1])
		case 0x6: // if
			r = p[2]
			if p[0] > 0 {
				r = p[1]
			}
		case 0x7: // mod: the length of a vector
			r = math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])
		case 0x8: // atan2
			r = math.Atan2(p[1], p[0]) * 180 / math.Pi * 65536
		case 0x9:
			r = p[0] * math.Sin(rad(p[1]))
		case 0xA:
			r = p[0] * math.Cos(rad(p[1]))
		case 0xB: // cosatan2
			r = p[0] * math.Cos(math.Atan2(p[2], p[1]))
		case 0xC: // sinatan2
			r = p[0] * math.Sin(math.Atan2(p[2], p[1]))
		case 0xD:
			r = math.Sqrt(max(p[0], 0))
		case 0xE: // sumangle
			r = p[0] + p[1]*65536 + p[2]*65536
		case 0xF: // ellipse
			if p[1] != 0 {
				r = p[2] * math.Sqrt(max(1-(p[0]/p[1])*(p[0]/p[1]), 0))
			}
		case 0x10:
			r = p[0] * math.Tan(rad(p[1]))
		}
		if math.IsNaN(r) || math.IsInf(r, 0) {
			r = 0
		}
		out = append(out, r)
	}
	return out
}
