package extrusion

import (
	"math"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// looks are 3D looks of shapes, turned by the rotations of turns, which
// LibreOffice 26.2 converted to the extrusions of lo; its light levels
// clamped to 100 percent.
var (
	pt    = int64(model.Point)
	turns = map[int]int32{2: 30 * 60000, 6: 30 * 60000}
	looks = []model.ThreeD{
		{Camera: "perspectiveFront", Rotation: model.Some(model.Rotation3D{Latitude: 20 * 60000, Longitude: 320 * 60000}), Depth: 30 * pt},
		{Camera: "isometricTopUp", Material: "metal", Depth: 20 * pt},
		{Camera: "obliqueBottomRight", Depth: 25 * pt},
		{Camera: "legacyObliqueTopLeft", Depth: 36 * pt, Material: "legacyPlastic", LightRig: "legacyHarsh3"},
		{Camera: "legacyPerspectiveBottomRight", Depth: 36 * pt, LightRig: "legacyNormal2"},
		{Camera: "perspectiveHeroicLeftFacing", FieldOfView: 60 * 60000, Depth: 10 * pt, Material: "plastic", LightRig: "balanced", LightDirection: "tl"},
		{Rotation: model.Some(model.Rotation3D{Latitude: 30 * 60000, Longitude: 40 * 60000, Revolution: 15 * 60000}), Depth: 15 * pt, Material: "softEdge", LightRig: "harsh"},
		{Camera: "isometricOffAxis2Left", Depth: 12 * pt, Material: "dkEdge", LightRig: "sunset"},
		{Camera: "perspectiveRight", Depth: 18 * pt, Material: "clear", LightRig: "brightRoom"},
		{Camera: "isometricLeftDown", Depth: 18 * pt, Material: "powder", LightRig: "chilly"},
		{Camera: "perspectiveAbove", Depth: 18 * pt, Material: "translucentPowder", LightRig: "soft", LightRotation: model.Some(model.Rotation3D{Revolution: 45 * 60000})},
		{Camera: "obliqueTop", Depth: 18 * pt, Material: "matte", LightRig: "twoPt"},
	}
	lo = []struct {
		rotate                            [2]float64
		turn, depth                       float64
		perspective                       bool
		skew                              [2]float64
		view                              [3]float64
		origin                            [2]float64
		diffusion, specularity, shininess float64
		metal                             bool
		brightness                        float64
		levels                            [2]float64
		harsh                             [2]bool
		first, second                     [3]float64
	}{
		{rotate: [2]float64{-20, -40}, turn: 0.0, depth: 1.058, perspective: true, skew: [2]float64{50, -135}, view: [3]float64{0, 0, 38.451}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 30, shininess: 30, metal: false, brightness: 0,
			levels: [2]float64{100, 50}, harsh: [2]bool{true, true}, first: [3]float64{0.249623344772452, -0.367151753865821, 0.89604005232906}, second: [3]float64{0.490349390417702, 0.865546502186304, -0.101915297527121}},
		{rotate: [2]float64{55.0153746712362, 0.0191225943156693}, turn: 0.785747229247847, depth: 0.706, perspective: false, skew: [2]float64{0, 0}, view: [3]float64{}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 100, shininess: 35.8496250072116, metal: true, brightness: 0,
			levels: [2]float64{100, 50}, harsh: [2]bool{true, true}, first: [3]float64{-0.651403193795625, -0.735755858560912, 0.185302983532794}, second: [3]float64{0.774340612687288, -0.140503979409407, 0.616972647135346}},
		{rotate: [2]float64{-0, -0}, turn: -0.523598775598299, depth: 0.882, perspective: false, skew: [2]float64{30, 105}, view: [3]float64{}, origin: [2]float64{0.5, 0.5}, diffusion: 100, specularity: 30, shininess: 30, metal: false, brightness: 0,
			levels: [2]float64{100, 50}, harsh: [2]bool{true, true}, first: [3]float64{0.0925256009098806, -0.698837167870359, 0.70927119353545}, second: [3]float64{-0.21027950432274, 0.858017548111572, 0.468602621839004}},
		{rotate: [2]float64{-0, 0}, turn: 0.0, depth: 1.27, perspective: false, skew: [2]float64{50, -45}, view: [3]float64{}, origin: [2]float64{-0.5, -0.5}, diffusion: 100, specularity: 122.0703125, shininess: 50, metal: false, brightness: 6.1,
			levels: [2]float64{79.3, 21.4}, harsh: [2]bool{true, false}, first: [3]float64{-0.98058067569092, -0, 0.196116135138184}, second: [3]float64{0.98058067569092, -0, 0.196116135138184}},
		{rotate: [2]float64{-0, 0}, turn: 0.0, depth: 1.27, perspective: true, skew: [2]float64{50, -135}, view: [3]float64{3.472, 3.472, 25}, origin: [2]float64{0.5, 0.5}, diffusion: 100, specularity: 30, shininess: 30, metal: false, brightness: 15.3,
			levels: [2]float64{67.1, 36.6}, harsh: [2]bool{true, false}, first: [3]float64{-0.700140042014005, -0.700140042014005, 0.140028008402801}, second: [3]float64{0.98058067569092, -0, 0.196116135138184}},
		{rotate: [2]float64{10.3371625260888, 14.7814200156843}, turn: 0.0460766922526503, depth: 0.353, perspective: true, skew: [2]float64{50, -135}, view: [3]float64{0, 0, 27.6712437017204}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 60, shininess: 35.8496250072116, metal: true, brightness: 13,
			levels: [2]float64{100, 100}, harsh: [2]bool{true, true}, first: [3]float64{-0.080720505937303, 0.51185057866055, 0.855273748601047}, second: [3]float64{-0.457852224088552, -0.85712063188389, -0.236041444022292}},
		{rotate: [2]float64{-17.0615372753077, 46.0560159980702}, turn: -0.328820031075731, depth: 0.529, perspective: false, skew: [2]float64{0, 0}, view: [3]float64{}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 100, shininess: 51.2928301694497, metal: false, brightness: 28,
			levels: [2]float64{88, 88}, harsh: [2]bool{true, true}, first: [3]float64{-0.817033604500427, 0.279101067580378, -0.504538088941294}, second: [3]float64{-0.586113623059988, -0.803789375910592, 0.101948320421453}},
		{rotate: [2]float64{-18, 26}, turn: 0.0, depth: 0.423, perspective: false, skew: [2]float64{0, 0}, view: [3]float64{}, origin: [2]float64{0, 0}, diffusion: 70, specularity: 100, shininess: 51.2928301694497, metal: false, brightness: 0,
			levels: [2]float64{67.2, 76.1}, harsh: [2]bool{true, false}, first: [3]float64{-0.736716620589049, 0.576270761271756, -0.353780483705817}, second: [3]float64{0.874636938605232, -0.33064604423149, 0.354518573647892}},
		{rotate: [2]float64{-0, -20}, turn: 0.0, depth: 0.635, perspective: true, skew: [2]float64{50, -135}, view: [3]float64{0, 0, 38.451}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 60, shininess: 43.2192809488736, metal: false, brightness: 60,
			levels: [2]float64{100, 100}, harsh: [2]bool{false, false}, first: [3]float64{-0.939692620785908, -0, 0.342020143325669}, second: [3]float64{0.939692620785908, -0, -0.342020143325669}},
		{rotate: [2]float64{-35, 45}, turn: 0.0, depth: 0.635, perspective: false, skew: [2]float64{0, 0}, view: [3]float64{}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 30, shininess: 33.2192809488736, metal: false, brightness: 35,
			levels: [2]float64{31, 45}, harsh: [2]bool{true, false}, first: [3]float64{-0.645013233873001, 0.315031415876436, -0.696213426428693}, second: [3]float64{-0.759146397560771, 0.0234529291232143, 0.650497276847525}},
		{rotate: [2]float64{20, -0}, turn: 0.0, depth: 0.635, perspective: true, skew: [2]float64{50, -135}, view: [3]float64{0, 0, 38.451}, origin: [2]float64{0, 0}, diffusion: 100, specularity: 30, shininess: 33.2192809488736, metal: true, brightness: 30,
			levels: [2]float64{80, 0}, harsh: [2]bool{false, false}, first: [3]float64{0.66331674338991, -0.525853677365104, 0.532436670356393}, second: [3]float64{}},
		{rotate: [2]float64{-0, 0}, turn: 0.0, depth: 0.635, perspective: false, skew: [2]float64{30, -90}, view: [3]float64{}, origin: [2]float64{0, -0.5}, diffusion: 100, specularity: 0, shininess: 0, metal: false, brightness: 25,
			levels: [2]float64{84, 30}, harsh: [2]bool{true, true}, first: [3]float64{-0.408873847220767, 0.526566319262548, 0.745352325063242}, second: [3]float64{0.236491569225833, -0.898267977317403, 0.370386795946083}},
	}
)

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

// TestOf converts the 3D looks as LibreOffice does.
func TestOf(t *testing.T) {
	t.Parallel()

	for i, look := range looks {
		x, rotation, ok := Of(look, turns[i])
		want := lo[i]
		if !ok {
			t.Errorf("%d: no extrusion", i)
			continue
		}
		turn := -float64(rotation) / 60000 * degree
		turnErr := math.Abs(math.Remainder(turn-want.turn, 2*math.Pi))
		if !near(x.RotateX, want.rotate[0], 1e-3) || !near(x.RotateY, want.rotate[1], 1e-3) || turnErr > 1e-4 {
			t.Errorf("%d: turned %g %g %g, want %g %g %g", i, x.RotateX, x.RotateY, turn, want.rotate[0], want.rotate[1], want.turn)
		}
		if !near(float64(x.Depth)/model.Centimeter, want.depth, 1e-3) || x.Perspective != want.perspective {
			t.Errorf("%d: depth %d, perspective %v", i, x.Depth, x.Perspective)
		}
		if !want.perspective && (!near(x.SkewAmount, want.skew[0], 1e-6) || !near(math.Remainder(x.SkewAngle-want.skew[1], 360), 0, 1e-6)) {
			t.Errorf("%d: skew %g %g, want %v", i, x.SkewAmount, x.SkewAngle, want.skew)
		}
		for k := range 3 {
			if want.perspective && !near(float64(x.Viewpoint[k])/model.Centimeter, want.view[k], 1e-3) {
				t.Errorf("%d: view point %v, want %v", i, x.Viewpoint, want.view)
			}
		}
		if x.Origin != want.origin || !near(x.Diffusion, want.diffusion, 1e-6) || !near(x.Specularity, want.specularity, 1e-6) ||
			!near(x.Shininess, want.shininess, 1e-6) || x.Metal != want.metal || !near(x.Brightness, want.brightness, 1e-6) {
			t.Errorf("%d: surface %+v", i, x)
		}
		for k, l := range x.Lights {
			wantDir := [...][3]float64{want.first, want.second}[k]
			if !near(min(l.Level, 100), want.levels[k], 1e-6) || l.Level > 0 && l.Harsh != want.harsh[k] || angle(l.Direction, wantDir) > 1e-4 {
				t.Errorf("%d: light %d %+v, want %g %v %v", i, k, l, want.levels[k], want.harsh[k], wantDir)
			}
		}
	}
}

// TestThreeD reads the extrusions back as 3D looks that convert to the
// same extrusions.
func TestThreeD(t *testing.T) {
	t.Parallel()

	for i, look := range looks {
		x, rotation, _ := Of(look, turns[i])
		back := x.ThreeD(rotation)
		y, rotation2, ok := Of(back, rotation)
		if !ok || rotation2 != rotation || !near(x.RotateX, y.RotateX, 1e-3) || !near(x.RotateY, y.RotateY, 1e-3) ||
			x.Perspective != y.Perspective || x.Depth != y.Depth || x.Diffusion != y.Diffusion || x.Specularity != y.Specularity || x.Metal != y.Metal {
			t.Errorf("%d: %+v read back as %+v: %+v, turned %d, %d", i, look, back, y, rotation, rotation2)
		}
		if look.Material != "" && back.Material != look.Material && materials[back.Material] != materials[look.Material] {
			t.Errorf("%d: material %q read back as %q", i, look.Material, back.Material)
		}
		if look.LightRig != "" && look.LightRotation == (model.Opt[model.Rotation3D]{}) && back.LightRig != look.LightRig {
			t.Errorf("%d: light rig %q read back as %q", i, look.LightRig, back.LightRig)
		}
	}
	if _, _, ok := Of(model.ThreeD{BevelTop: model.Bevel{Kind: "circle", Width: 1, Height: 1}}, 0); ok {
		t.Error("an extrusion of a flat 3D look")
	}
}
