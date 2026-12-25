package extrusion

import (
	"math"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Extrusion is the 3D look of the custom shapes of ODF and of the shapes of
// the binary formats ([MS-ODRAW] 3D Object and 3D Style, which ODF's
// draw:extrusion-* took): the shape pushed back into a solid, turned,
// projected in parallel or in perspective, and lit by an ambient light and
// two others.
type Extrusion struct {
	// Depth is how far the solid extends, in EMUs, Fraction the part of it
	// in front of the shape.
	Depth    int64
	Fraction float64
	// RotateX and RotateY turn the solid, in degrees, about the axis across
	// then the axis down.
	RotateX, RotateY float64
	// Perspective projects it from Viewpoint, in EMUs, x across, y down and
	// z toward the viewer; a parallel projection draws its depth SkewAmount
	// percent long toward SkewAngle, in degrees.
	Perspective           bool
	Viewpoint             [3]int64
	SkewAmount, SkewAngle float64
	// Origin is the point of the shape the projection keeps in place, in
	// proportions of its size from its center.
	Origin [2]float64
	// Diffusion and Specularity are the light the surface scatters and
	// reflects, Shininess how sharp its highlights are, in percent; Metal
	// makes it a metal, as Office draws one when MSMetal; Wireframe draws
	// its edges alone.
	Diffusion, Specularity, Shininess float64
	Metal, MSMetal, Wireframe         bool
	// Brightness is the ambient light, in percent; Lights the two others.
	Brightness float64
	Lights     [2]Light
}

// Light is a light of an extrusion: its level, in percent, whether it is
// harsh, and the direction it comes from, x across, y down and z toward
// the viewer; a level of 0 is no light.
type Light struct {
	Level     float64
	Harsh     bool
	Direction [3]float64
}

// matrix is a rotation in 3D.
type matrix [3][3]float64

func rotX(a float64) matrix {
	c, s := math.Cos(a), math.Sin(a)
	return matrix{{1, 0, 0}, {0, c, -s}, {0, s, c}}
}

func rotY(a float64) matrix {
	c, s := math.Cos(a), math.Sin(a)
	return matrix{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}

func rotZ(a float64) matrix {
	c, s := math.Cos(a), math.Sin(a)
	return matrix{{c, -s, 0}, {s, c, 0}, {0, 0, 1}}
}

func (m matrix) times(n matrix) matrix {
	var p matrix
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				p[i][j] += m[i][k] * n[k][j]
			}
		}
	}
	return p
}

func (m matrix) apply(v [3]float64) [3]float64 {
	var p [3]float64
	for i := range 3 {
		for k := range 3 {
			p[i] += m[i][k] * v[k]
		}
	}
	return p
}

// angles returns the turns about the axes across and down, then about the
// axis toward the viewer, of the rotation m, as LibreOffice decomposes
// it, in radians.
func (m matrix) angles() (x, y, z float64) {
	y = math.Asin(max(-1, min(1, -m[0][2])))
	c := math.Cos(y)
	if math.Abs(c) < 1e-12 {
		return 0, y, math.Atan2(m[2][1], m[1][1])
	}
	return math.Atan2(-m[1][2]/c, m[2][2]/c), y, math.Atan2(m[0][1]/c, m[0][0]/c)
}

// fromAngles returns the rotation whose angles are x, y and z, as angles
// decomposes it: m02 = -sin y, m12 = -sin x cos y, m22 = cos x cos y,
// m01 = sin z cos y, m00 = cos z cos y.
func fromAngles(x, y, z float64) matrix { return rotX(x).times(rotY(-y)).times(rotZ(-z)) }

const (
	degree = math.Pi / 180
	// hmm is a hundredth of a millimeter, in EMUs.
	hmm = 360
)

// Of returns the extrusion that draws t on a shape turned clockwise by
// rotation, in 60,000ths of a degree, the rotation of the shape that
// carries it, and whether there is one, as LibreOffice converts a 3D look
// of DrawingML: one turned, or in perspective of some depth, or slanted;
// a flat one looks better without. Bevels and contours are lost.
func Of(t model.ThreeD, rotation int32) (Extrusion, int32, bool) {
	name := t.Camera
	if name == "" {
		name = "orthographicFront"
	}
	cam, ok := cameras[name]
	if !ok {
		return Extrusion{}, rotation, false
	}
	lat, lon, rev := cam.rotX, cam.rotY, cam.rotZ
	if t.Rotation.Set {
		lat, lon, rev = t.Rotation.Value.Latitude, t.Rotation.Value.Longitude, t.Rotation.Value.Revolution
	}
	switch cam.kind {
	case legacyView:
		rev = 0
	case perspective:
		if rotation != 0 && lat > 5400000 && lat <= 16200000 {
			rev += 10800000
		}
	}
	isLegacy := cam.kind == legacy || cam.kind == legacyView
	if !isLegacy {
		rev -= rotation
	}
	rad := func(v int32) float64 { return float64(v) / 60000 * degree }
	fX, fY, fZ := rotZ(-rad(rev)).times(rotX(-rad(lat))).times(rotY(-rad(lon))).angles()
	if isLegacy {
		fZ -= rad(rotation)
	}
	x := Extrusion{Depth: t.Depth, RotateX: fX / degree, RotateY: fY / degree, Perspective: !cam.parallel, Origin: [2]float64{cam.originX, cam.originY}}
	slanted := cam.parallel && cam.kind != front && name != "legacyObliqueFront"
	if fX == 0 && fY == 0 && (cam.parallel || t.Depth == 0) && !slanted {
		return Extrusion{}, rotation, false
	}
	if cam.parallel {
		x.SkewAmount, x.SkewAngle = cam.skewAmount, cam.skewAngle
		if cam.kind == oblique {
			x.SkewAngle -= float64(rotation) / 60000
		}
	} else {
		z := cam.viewZ
		if t.FieldOfView > 0 {
			fov := min(max(float64(t.FieldOfView)/60000, 0.5), 179.5)
			z = 15976 / math.Tan(fov/2*degree)
		}
		x.Viewpoint = [3]int64{int64(math.Round(cam.viewX * hmm)), int64(math.Round(cam.viewY * hmm)), int64(math.Round(z * hmm))}
	}
	x.setMaterial(t.Material)
	x.setLights(t, !isLegacy, fX, fY, fZ)
	return x, model.Turn(int32(math.Round(-fZ/degree*60000)), 0), true
}

// setMaterial gives x the surface of the preset material name, warmMatte
// for "".
func (x *Extrusion) setMaterial(name string) {
	if name == "legacyWireframe" {
		x.Wireframe = true
		name = "legacyMatte"
	}
	m, ok := materials[name]
	if !ok {
		m = materials["warmMatte"]
	}
	x.Diffusion, x.Specularity, x.Metal, x.MSMetal = m.diffusion, m.specularity, m.metal, m.msMetal
	if m.power > 0 {
		x.Shininess = 10 * math.Log2(m.power)
	}
}

// setLights gives x the lights of the light rig of t, turned by its
// direction or its rotation, then with the solid by fX, fY and fZ when
// turned, in radians, as LibreOffice lights an extrusion: the first two
// lights, but brightRoom and sunset, whose fourth comes second.
func (x *Extrusion) setLights(t model.ThreeD, turned bool, fX, fY, fZ float64) {
	name := t.LightRig
	if name == "" {
		name = "threePt"
	}
	r, ok := rigs[name]
	if !ok {
		r = rigs["threePt"]
	}
	lights := append([]msoLight(nil), r.lights...)
	ambient := max(r.ambient, 0)
	switch name {
	case "brightRoom":
		lights[1], lights[3] = lights[3], lights[1]
		lights[1].level = 1
		ambient = 0.6
	case "chilly", "flood":
		ambient = 0.35
	case "freezing", "morning", "sunrise":
		ambient = 0.4
	case "sunset":
		lights[1], lights[3] = lights[3], lights[1]
	case "soft":
		lights[0].specular = false
	}
	m := rotZ(lightAngles[t.LightDirection] * degree)
	if r := t.LightRotation; r.Set {
		rad := func(v int32) float64 { return float64(v) / 60000 * degree }
		m = rotY(rad(r.Value.Longitude)).times(rotX(rad(r.Value.Latitude))).times(rotZ(rad(r.Value.Revolution)))
	}
	if turned {
		m = fromAngles(fX, fY, fZ).times(m)
	}
	x.Brightness = ambient * 100
	for i := range min(len(lights), 2) {
		l := lights[i]
		v := [3]float64{-l.y, -l.x, l.z}
		n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		for k := range v {
			v[k] /= n
		}
		v = m.apply(v)
		x.Lights[i] = Light{Level: l.level * 100, Harsh: l.specular, Direction: [3]float64{-v[0], -v[1], -v[2]}}
	}
}

// ThreeD returns the 3D look of DrawingML whose extrusion is x, on a shape
// turned clockwise by rotation, in 60,000ths of a degree: the camera of
// its slant or its view point, or one in front, turned as x is; the
// material and the light rig of LibreOffice of the nearest values.
func (x Extrusion) ThreeD(rotation int32) model.ThreeD {
	t := model.ThreeD{Depth: max(x.Depth, 0)}
	fZ := -float64(rotation) / 60000 * degree
	fX, fY := x.RotateX*degree, x.RotateY*degree
	turned := math.Abs(x.RotateX) > 1e-6 || math.Abs(x.RotateY) > 1e-6
	switch {
	case !turned && !x.Perspective && x.SkewAmount != 0:
		t.Camera = nearestSlant(x.SkewAmount, x.Origin)
	case !turned && x.Perspective && (x.Viewpoint[0] != 0 || x.Viewpoint[1] != 0):
		t.Camera = nearestView(x.Viewpoint)
	default:
		t.Camera = "orthographicFront"
		if x.Perspective {
			t.Camera = "perspectiveFront"
			if z := float64(x.Viewpoint[2]) / hmm; z > 0 && math.Abs(z-38451) > 1 {
				t.FieldOfView = int32(math.Round(2 * math.Atan(15976/z) / degree * 60000))
			}
		}
		if turned {
			// The rotation Rz(-rev)·Rx(-lat)·Ry(-lon) of the camera, the
			// shape turned by the rest.
			m := fromAngles(fX, fY, fZ)
			lat := math.Asin(max(-1, min(1, m[2][1])))
			lon := math.Atan2(-m[2][0], m[2][2])
			rev := math.Atan2(-m[0][1], m[1][1])
			deg := func(v float64) int32 { return model.Turn(int32(math.Round(-v/degree*60000)), 0) }
			t.Rotation = model.Some(model.Rotation3D{Latitude: deg(lat), Longitude: deg(lon), Revolution: model.Turn(deg(rev), rotation)})
		}
	}
	t.Material = x.nearestMaterial()
	t.LightRig, t.LightDirection = x.nearestRig(t, rotation)
	model.SettleThreeD(&t)
	return t
}

// nearestSlant returns the oblique camera of the slant amount, in percent,
// and the origin o: a legacy one but of 30 percent.
func nearestSlant(amount float64, o [2]float64) string {
	prefix := "legacyOblique"
	if math.Abs(amount-30) < math.Abs(amount-50) {
		prefix = "oblique"
	}
	return prefix + side(o[0], o[1])
}

// nearestView returns the legacy camera in perspective of the view point
// v.
func nearestView(v [3]int64) string {
	return "legacyPerspective" + side(float64(v[0]), float64(v[1]))
}

// side names the side of a shape (x, y) points to, x across and y down:
// Top, BottomRight and the like, Front for none.
func side(x, y float64) string {
	sign := func(v float64) int {
		switch {
		case v > 1e-9:
			return 1
		case v < -1e-9:
			return -1
		}
		return 0
	}
	vertical := [...]string{"Top", "", "Bottom"}[sign(y)+1]
	horizontal := [...]string{"Left", "", "Right"}[sign(x)+1]
	if vertical == "" && horizontal == "" {
		return "Front"
	}
	return vertical + horizontal
}

// nearestMaterial returns the preset material of the surface of x, or the
// nearest.
func (x Extrusion) nearestMaterial() string {
	if x.Wireframe {
		return "legacyWireframe"
	}
	best, bestD := "warmMatte", math.Inf(1)
	for _, name := range sortedKeys(materials) {
		m := materials[name]
		var shininess float64
		if m.power > 0 {
			shininess = 10 * math.Log2(m.power)
		}
		// The highlights shine as much as the surface reflects: none
		// without.
		shine := min(max(m.specularity, x.Specularity)/100, 1)
		d := math.Abs(m.diffusion-x.Diffusion) + math.Abs(m.specularity-x.Specularity) + math.Abs(shininess-x.Shininess)*shine
		// Whether it is a metal, and of which kind, are flags, which
		// outweigh the measures.
		if m.metal != x.Metal {
			d += 1000
		}
		if m.metal && m.msMetal != x.MSMetal {
			d += 500
		}
		if d < bestD-1e-9 {
			best, bestD = name, d
		}
	}
	return best
}

// nearestRig returns the light rig and the direction whose lights, on the
// 3D look t of a shape turned by rotation, are the nearest those of x.
func (x Extrusion) nearestRig(t model.ThreeD, rotation int32) (rig, direction string) {
	bestD := math.Inf(1)
	for _, name := range sortedKeys(rigs) {
		for _, dir := range []string{"t", "tl", "tr", "l", "r", "bl", "b", "br"} {
			if strings.HasPrefix(name, "legacy") && dir != "t" {
				continue // their lights have a side of their own
			}
			u := t
			u.LightRig, u.LightDirection, u.LightRotation = name, dir, model.Opt[model.Rotation3D]{}
			y, _, ok := Of(u, rotation)
			if !ok {
				return "", ""
			}
			d := math.Abs(y.Brightness-x.Brightness) / 100
			for i := range 2 {
				a, b := x.Lights[i], y.Lights[i]
				d += math.Abs(a.Level-b.Level) / 100
				if a.Harsh != b.Harsh {
					d += 0.5
				}
				d += angle(a.Direction, b.Direction)
			}
			if d < bestD-1e-9 {
				rig, direction, bestD = name, dir, d
			}
		}
	}
	return rig, direction
}

// angle returns the angle between the directions a and b, in radians, 0
// when either is none.
func angle(a, b [3]float64) float64 {
	na := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	nb := math.Sqrt(b[0]*b[0] + b[1]*b[1] + b[2]*b[2])
	if na == 0 || nb == 0 {
		return 0
	}
	return math.Acos(max(-1, min(1, (a[0]*b[0]+a[1]*b[1]+a[2]*b[2])/na/nb)))
}
