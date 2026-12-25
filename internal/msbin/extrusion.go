package msbin

import (
	"github.com/b0r1ssh/kells/internal/extrusion"
	"github.com/b0r1ssh/kells/internal/model"
)

// The properties of the 3D look of shapes ([MS-ODRAW] 2.3.17 to 2.3.20):
// the 3D object, its solid and its surface, and the 3D style, its turn,
// its projection and its lights.
const (
	prop3DSpecular      = 0x0280 // 16.16 fixed point proportions
	prop3DDiffuse       = 0x0281
	prop3DShininess     = 0x0282
	prop3DForward       = 0x0284 // in EMU
	prop3DBackward      = 0x0285
	prop3DColor         = 0x0287
	prop3DBools         = 0x02BF // f3D, fc3DMetallic, fc3DUseExtrusionColor
	prop3DRotateY       = 0x02C0 // 16.16 fixed point degrees
	prop3DRotateX       = 0x02C1
	prop3DRenderMode    = 0x02C9
	prop3DViewX         = 0x02CB // in EMU, then y and z
	prop3DOriginX       = 0x02CE // 16.16 fixed point proportions, then y
	prop3DSkewAngle     = 0x02D0
	prop3DSkewAmount    = 0x02D1 // in percent
	prop3DAmbient       = 0x02D2
	prop3DKeyX          = 0x02D3 // then y and z
	prop3DKeyIntensity  = 0x02D6
	prop3DFillX         = 0x02D7 // then y and z
	prop3DFillIntensity = 0x02DA
	prop3DStyleBools    = 0x02FF // fc3DFillHarsh, fc3DKeyHarsh, fc3DParallel
)

// The booleans of prop3DBools and prop3DStyleBools.
const (
	solid       = 1 << 3 // f3D: the shape is extruded
	metallic    = 1 << 2
	ownColor    = 1 << 1 // its sides are of prop3DColor
	fillHarsh   = 1 << 0
	keyHarsh    = 1 << 1
	parallel    = 1 << 2
	wireframe   = 1 // the render mode of a wireframe
	fixedPoint  = 65536.0
	percentUnit = fixedPoint / 100
)

// readThreeD gives sh, a drawn shape or WordArt of props, the 3D look its extrusion
// draws, as LibreOffice reads it, its colors of the scheme picked from
// scheme, of the defaults of [MS-ODRAW] for what props leaves out.
func readThreeD(sh *model.Shape, props map[uint16]Prop, scheme []model.Color) {
	val := func(id uint16, def uint32) uint32 {
		if p, ok := props[id]; ok && p.Complex == nil {
			return p.Value
		}
		return def
	}
	signed := func(id uint16, def int32) float64 { return float64(int32(val(id, uint32(def)))) }
	bools := val(prop3DBools, 0)
	wordArt := sh.Kind == model.TextBoxShape && props[PropGText].Text() != ""
	if sh.Kind != model.DrawnShape && !wordArt || bools&solid == 0 {
		return
	}
	style := val(prop3DStyleBools, 0)
	back, fore := signed(prop3DBackward, 457200), signed(prop3DForward, 0)
	x := extrusion.Extrusion{
		Depth:       int64(back + fore),
		RotateX:     signed(prop3DRotateX, 0) / fixedPoint,
		RotateY:     signed(prop3DRotateY, 0) / fixedPoint,
		Perspective: style&parallel == 0,
		SkewAmount:  signed(prop3DSkewAmount, 50),
		SkewAngle:   signed(prop3DSkewAngle, -135*fixedPoint) / fixedPoint,
		Viewpoint:   [3]int64{int64(signed(prop3DViewX, 1250000)), int64(signed(prop3DViewX+1, -1250000)), int64(signed(prop3DViewX+2, 9000000))},
		Origin:      [2]float64{signed(prop3DOriginX, 32768) / fixedPoint, signed(prop3DOriginX+1, -32768) / fixedPoint},
		Diffusion:   signed(prop3DDiffuse, fixedPoint) / percentUnit,
		Specularity: signed(prop3DSpecular, 0) / percentUnit,
		Shininess:   signed(prop3DShininess, 5) * 10,
		Metal:       bools&metallic != 0,
		MSMetal:     true,
		Wireframe:   val(prop3DRenderMode, 0) == wireframe,
		Brightness:  signed(prop3DAmbient, 20000) / percentUnit,
		Lights: [2]extrusion.Light{
			{Level: signed(prop3DKeyIntensity, 38000) / percentUnit, Harsh: style&keyHarsh != 0,
				Direction: [3]float64{signed(prop3DKeyX, 50000), signed(prop3DKeyX+1, 0), signed(prop3DKeyX+2, 10000)}},
			{Level: signed(prop3DFillIntensity, 38000) / percentUnit, Harsh: style&fillHarsh != 0,
				Direction: [3]float64{signed(prop3DFillX, -50000), signed(prop3DFillX+1, 0), signed(prop3DFillX+2, 10000)}},
		},
	}
	if x.Depth > 0 {
		x.Fraction = fore / float64(x.Depth)
	}
	sh.ThreeD = x.ThreeD(Rotation(props))
	if _, ok := props[prop3DColor]; ok && bools&ownColor != 0 {
		sh.ThreeD.DepthColor = model.Some(Color(val(prop3DColor, 0), props, scheme))
	}
}
