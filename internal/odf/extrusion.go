package odf

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/extrusion"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// NSDR3D is the namespace of the 3D scenes of ODF, of which the extrusions
// of custom shapes take their projection and their shading.
const NSDR3D = "urn:oasis:names:tc:opendocument:xmlns:dr3d:1.0"

// extrusionOf returns the extrusion of sh, a custom shape or Fontwork, and the
// rotation of the shape that carries it, as LibreOffice converts its 3D
// look; false for none.
func extrusionOf(sh *model.Shape) (extrusion.Extrusion, int32, bool) {
	if sh.Kind != model.DrawnShape && !fontwork(sh) || sh.ThreeD == (model.ThreeD{}) {
		return extrusion.Extrusion{}, sh.Rotation, false
	}
	return extrusion.Of(sh.ThreeD, sh.Rotation)
}

// exact formats v as ODF numbers, to a millionth.
func exact(v float64) string {
	v = math.Round(v*1e6) / 1e6
	if v == 0 {
		v = 0 // not -0
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// writeExtrusion writes the attributes of the draw:enhanced-geometry of
// the extrusion x, as LibreOffice writes them: light levels of 100 percent
// at most.
func writeExtrusion(x *xmlx.Writer, e extrusion.Extrusion) {
	pct := func(v float64) string { return exact(v) + "%" }
	x.Attr("draw:extrusion", "true")
	x.Attr("draw:extrusion-depth", Length(e.Depth)+" "+exact(e.Fraction))
	x.Attr("draw:extrusion-rotation-angle", exact(e.RotateX)+" "+exact(e.RotateY))
	if e.Perspective {
		x.Attr("dr3d:projection", "perspective")
		x.Attr("draw:extrusion-viewpoint", "("+Length(e.Viewpoint[0])+" "+Length(e.Viewpoint[1])+" "+Length(e.Viewpoint[2])+")")
	} else {
		x.Attr("dr3d:projection", "parallel")
		x.Attr("draw:extrusion-skew", exact(e.SkewAmount)+" "+exact(e.SkewAngle))
	}
	x.Attr("draw:extrusion-origin", exact(e.Origin[0])+" "+exact(e.Origin[1]))
	x.Attr("draw:extrusion-diffusion", pct(e.Diffusion))
	x.Attr("draw:extrusion-specularity", pct(e.Specularity))
	x.Attr("draw:extrusion-shininess", pct(e.Shininess))
	x.Attr("draw:extrusion-metal", strconv.FormatBool(e.Metal))
	if e.Metal {
		if e.MSMetal {
			x.Attr("draw:extrusion-metal-type", "loext:MetalMSCompatible")
		} else {
			x.Attr("draw:extrusion-metal-type", "draw:MetalODF")
		}
	}
	x.Attr("dr3d:shade-mode", map[bool]string{false: "flat", true: "draft"}[e.Wireframe])
	x.Attr("draw:extrusion-color", "true")
	x.Attr("draw:extrusion-brightness", pct(e.Brightness))
	for i, which := range []string{"first", "second"} {
		l := e.Lights[i]
		x.Attr("draw:extrusion-"+which+"-light-level", pct(min(l.Level, 100)))
		if l.Level > 0 {
			x.Attr("draw:extrusion-"+which+"-light-harsh", strconv.FormatBool(l.Harsh))
			x.Attr("draw:extrusion-"+which+"-light-direction", "("+exact(l.Direction[0])+" "+exact(l.Direction[1])+" "+exact(l.Direction[2])+")")
		}
	}
}

// readExtrusion reads the extrusion of the draw:enhanced-geometry se, with
// the defaults of ODF for what it leaves out; false for none.
func readExtrusion(se xml.StartElement) (extrusion.Extrusion, bool) {
	if attr(se, NSDraw, "extrusion") != "true" {
		return extrusion.Extrusion{}, false
	}
	get := func(local, def string) string {
		if v, ok := xmlx.Attr(se, NSDraw, local); ok {
			return v
		}
		return def
	}
	pair := func(local, def string) [2]float64 {
		v := numbers(strings.ReplaceAll(get(local, def), "deg", ""))
		if len(v) < 2 {
			v = numbers(def)
		}
		return [2]float64{v[0], v[1]}
	}
	triple := func(local, def string) [3]string {
		f := strings.Fields(strings.Trim(strings.TrimSpace(get(local, def)), "()"))
		if len(f) != 3 {
			f = strings.Fields(strings.Trim(def, "()"))
		}
		return [3]string{f[0], f[1], f[2]}
	}
	direction := func(local, def string) [3]float64 {
		var d [3]float64
		for i, s := range triple(local, def) {
			d[i], _ = strconv.ParseFloat(s, 64)
		}
		return d
	}
	var e extrusion.Extrusion
	depth := strings.Fields(get("extrusion-depth", "1.27cm 0"))
	if len(depth) > 0 {
		e.Depth, _ = ParseLength(depth[0])
	}
	if len(depth) > 1 {
		e.Fraction, _ = strconv.ParseFloat(depth[1], 64)
	}
	rot := pair("extrusion-rotation-angle", "0 0")
	e.RotateX, e.RotateY = rot[0], rot[1]
	projection, _ := xmlx.Attr(se, NSDR3D, "projection")
	e.Perspective = projection == "perspective"
	skew := pair("extrusion-skew", "50 45")
	e.SkewAmount, e.SkewAngle = skew[0], skew[1]
	for i, s := range triple("extrusion-viewpoint", "(3.5cm -3.5cm 25cm)") {
		e.Viewpoint[i], _ = ParseLength(s)
	}
	e.Origin = pair("extrusion-origin", "0.5 -0.5")
	e.Diffusion = percent(get("extrusion-diffusion", "0%"), 0) * 100
	e.Specularity = percent(get("extrusion-specularity", "0%"), 0) * 100
	e.Shininess = percent(get("extrusion-shininess", "50%"), 0.5) * 100
	e.Metal = get("extrusion-metal", "false") == "true"
	e.MSMetal = strings.HasSuffix(get("extrusion-metal-type", ""), "MetalMSCompatible")
	mode, _ := xmlx.Attr(se, NSDR3D, "shade-mode")
	e.Wireframe = mode == "draft"
	e.Brightness = percent(get("extrusion-brightness", "33%"), 0.33) * 100
	e.Lights[0] = extrusion.Light{Level: percent(get("extrusion-first-light-level", "66%"), 0.66) * 100,
		Harsh: get("extrusion-first-light-harsh", "true") == "true", Direction: direction("extrusion-first-light-direction", "(5 0 1)")}
	e.Lights[1] = extrusion.Light{Level: percent(get("extrusion-second-light-level", "66%"), 0.66) * 100,
		Harsh: get("extrusion-second-light-harsh", "false") == "true", Direction: direction("extrusion-second-light-direction", "(-5 0 1)")}
	return e, true
}
