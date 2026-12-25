package extrusion

import "slices"

// The tables of LibreOffice, by which it converts the 3D looks of
// DrawingML to extrusions (oox/source/drawingml/scene3dhelper.cxx): its
// cameras, its materials and its light rigs, those of [MS-OI29500].

// cameraKind is the kind of a preset camera.
type cameraKind uint8

const (
	modern      cameraKind = iota // turned with the shape
	legacy                        // the obliques of PowerPoint 2003, not turned with the shape
	legacyView                    // its cameras in perspective, of no revolution
	oblique                       // whose slant turns with the shape
	front                         // orthographicFront
	perspective                   // seen in perspective, turned half a turn more when upside down
)

// camera is a preset camera: whether it projects in parallel, its turn in
// 60,000ths of a degree, the point of the shape it keeps in place, in
// proportions of its size from its center, the slant of the depth of a
// parallel one, in percent and degrees, and the view point of one in
// perspective, in hundredths of a millimeter.
type camera struct {
	kind                  cameraKind
	parallel              bool
	rotX, rotY, rotZ      int32
	originX, originY      float64
	skewAmount, skewAngle float64
	viewX, viewY, viewZ   float64
}

var cameras = map[string]camera{
	"isometricBottomDown":                 {modern, true, 2124000, 18882000, 17988000, 0, 0, 0, 0, 0, 0, 0},
	"isometricBottomUp":                   {modern, true, 2124000, 2718000, 3612000, 0, 0, 0, 0, 0, 0, 0},
	"isometricLeftDown":                   {modern, true, 2100000, 2700000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricLeftUp":                     {modern, true, 19500000, 2700000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis1Left":               {modern, true, 1080000, 3840000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis1Right":              {modern, true, 1080000, 20040000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis1Top":                {modern, true, 18078000, 18390000, 3456000, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis2Left":               {modern, true, 1080000, 1560000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis2Right":              {modern, true, 1080000, 17760000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis2Top":                {modern, true, 18078000, 3210000, 18144000, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis3Bottom":             {modern, true, 3522000, 18390000, 18144000, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis3Left":               {modern, true, 20520000, 3840000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis3Right":              {modern, true, 20520000, 20040000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis4Bottom":             {modern, true, 3522000, 3210000, 3456000, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis4Left":               {modern, true, 20520000, 1560000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricOffAxis4Right":              {modern, true, 20520000, 17760000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricRightDown":                  {modern, true, 19500000, 18900000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricRightUp":                    {modern, true, 2100000, 18900000, 0, 0, 0, 0, 0, 0, 0, 0},
	"isometricTopDown":                    {modern, true, 19476000, 2718000, 17988000, 0, 0, 0, 0, 0, 0, 0},
	"isometricTopUp":                      {modern, true, 19476000, 18882000, 3612000, 0, 0, 0, 0, 0, 0, 0},
	"legacyObliqueBottom":                 {legacy, true, 0, 0, 0, 0, 0.5, 50, 90, 0, 0, 0},
	"legacyObliqueBottomLeft":             {legacy, true, 0, 0, 0, -0.5, 0.5, 50, 45, 0, 0, 0},
	"legacyObliqueBottomRight":            {legacy, true, 0, 0, 0, 0.5, 0.5, 50, 135, 0, 0, 0},
	"legacyObliqueFront":                  {legacy, true, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	"legacyObliqueLeft":                   {legacy, true, 0, 0, 0, -0.5, 0, 50, -360, 0, 0, 0},
	"legacyObliqueRight":                  {legacy, true, 0, 0, 0, 0.5, 0, 50, 180, 0, 0, 0},
	"legacyObliqueTop":                    {legacy, true, 0, 0, 0, 0, -0.5, 50, -90, 0, 0, 0},
	"legacyObliqueTopLeft":                {legacy, true, 0, 0, 0, -0.5, -0.5, 50, -45, 0, 0, 0},
	"legacyObliqueTopRight":               {legacy, true, 0, 0, 0, 0.5, -0.5, 50, -135, 0, 0, 0},
	"legacyPerspectiveBottom":             {legacyView, false, 0, 0, 0, 0, 0.5, 50, 90, 0, 3472, 25000},
	"legacyPerspectiveBottomLeft":         {legacyView, false, 0, 0, 0, -0.5, 0.5, 50, 45, -3472, 3472, 25000},
	"legacyPerspectiveBottomRight":        {legacyView, false, 0, 0, 0, 0.5, 0.5, 50, 135, 3472, 3472, 25000},
	"legacyPerspectiveFront":              {legacyView, false, 0, 0, 0, 0, 0, 0, 0, 0, 0, 25000},
	"legacyPerspectiveLeft":               {legacyView, false, 0, 0, 0, -0.5, 0, 50, -360, -3472, 0, 25000},
	"legacyPerspectiveRight":              {legacyView, false, 0, 0, 0, 0.5, 0, 50, 180, 3472, 0, 25000},
	"legacyPerspectiveTop":                {legacyView, false, 0, 0, 0, 0, -0.5, 50, -90, 0, -3472, 25000},
	"legacyPerspectiveTopLeft":            {legacyView, false, 0, 0, 0, -0.5, -0.5, 50, -45, -3472, -3472, 25000},
	"legacyPerspectiveTopRight":           {legacyView, false, 0, 0, 0, 0.5, -0.5, 50, -135, 3472, -3472, 25000},
	"obliqueBottom":                       {oblique, true, 0, 0, 0, 0, 0.5, 30, 90, 0, 0, 0},
	"obliqueBottomLeft":                   {oblique, true, 0, 0, 0, -0.5, 0.5, 30, 45, 0, 0, 0},
	"obliqueBottomRight":                  {oblique, true, 0, 0, 0, 0.5, 0.5, 30, 135, 0, 0, 0},
	"obliqueLeft":                         {oblique, true, 0, 0, 0, -0.5, 0, 30, -360, 0, 0, 0},
	"obliqueRight":                        {oblique, true, 0, 0, 0, 0.5, 0, 30, 180, 0, 0, 0},
	"obliqueTop":                          {oblique, true, 0, 0, 0, 0, -0.5, 30, -90, 0, 0, 0},
	"obliqueTopLeft":                      {oblique, true, 0, 0, 0, -0.5, -0.5, 30, -45, 0, 0, 0},
	"obliqueTopRight":                     {oblique, true, 0, 0, 0, 0.5, -0.5, 30, -135, 0, 0, 0},
	"orthographicFront":                   {front, true, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	"perspectiveAbove":                    {perspective, false, 20400000, 0, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveAboveLeftFacing":          {perspective, false, 2358000, 858000, 20466000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveAboveRightFacing":         {perspective, false, 2358000, 20742000, 1134000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveBelow":                    {perspective, false, 1200000, 0, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveContrastingLeftFacing":    {perspective, false, 624000, 2634000, 21384000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveContrastingRightFacing":   {perspective, false, 624000, 18966000, 216000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveFront":                    {perspective, false, 0, 0, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveHeroicExtremeLeftFacing":  {perspective, false, 486000, 2070000, 21426000, 0, 0, 0, 0, 0, 0, 18981},
	"perspectiveHeroicExtremeRightFacing": {perspective, false, 486000, 19530000, 174000, 0, 0, 0, 0, 0, 0, 18981},
	"perspectiveHeroicLeftFacing":         {perspective, false, 20940000, 858000, 156000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveHeroicRightFacing":        {perspective, false, 20940000, 20742000, 21444000, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveLeft":                     {perspective, false, 0, 1200000, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveRelaxed":                  {perspective, false, 18576000, 0, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveRelaxedModerately":        {perspective, false, 19488000, 0, 0, 0, 0, 0, 0, 0, 0, 38451},
	"perspectiveRight":                    {perspective, false, 0, 20400000, 0, 0, 0, 0, 0, 0, 0, 38451},
}

// material is a preset material: the light its surface scatters and
// reflects, in percent, the power of its highlights, of which the
// shininess of an extrusion is 10 times the logarithm in base 2, and
// whether it is a metal, as Office draws one when msMetal.
type material struct {
	diffusion, specularity float64
	power                  float64
	metal, msMetal         bool
}

var materials = map[string]material{
	"clear":             {100, 60, 20, false, false},
	"dkEdge":            {70, 100, 35, false, false},
	"flat":              {100, 80, 50, false, false},
	"legacyMatte":       {100, 0, 0, false, false},
	"legacyMetal":       {66.69921875, 122.0703125, 32, true, true},
	"legacyPlastic":     {100, 122.0703125, 32, false, false},
	"matte":             {100, 0, 0, false, false},
	"metal":             {100, 100, 12, true, false},
	"plastic":           {100, 60, 12, true, false},
	"powder":            {100, 30, 10, false, false},
	"softEdge":          {100, 100, 35, false, false},
	"softmetal":         {100, 100, 8, true, false},
	"translucentPowder": {100, 30, 10, true, false},
	"warmMatte":         {100, 30, 8, false, false},
}

// msoLight is a light of a light rig: its intensity, that of its red, and
// the direction it shines toward, x across, y up and z toward the viewer,
// and whether it is specular, which an extrusion makes harsh.
type msoLight struct {
	level    float64
	x, y, z  float64
	specular bool
}

// rig is a preset light rig: its ambient light, in proportion, -1 for
// none, and its lights, one to four.
type rig struct {
	ambient float64
	lights  []msoLight
}

var rigs = map[string]rig{
	"balanced":      {0.13, []msoLight{{1.05, 0.5263, -0.4092, -0.7453, true}, {1, -0.9386, 0.3426, -0.041, true}, {0.5, 0.0934, 0.763, 0.6396, true}}},
	"brightRoom":    {1.5, []msoLight{{1, 0, -1, 0, false}, {1, 0.8227, -0.1882, -0.5364, true}, {-0.5, 0, 0, -1, false}, {0.5, 0, 1, 0, false}}},
	"chilly":        {0.11, []msoLight{{0.31, 0.6574, -0.7316, -0.1806, true}, {0.45, -0.3539, -0.1505, -0.9231, false}, {1.03, 0.672, -0.6185, -0.4073, false}, {0.41, -0.5781, 0.7976, 0.1722, true}}},
	"contrasting":   {1, []msoLight{{1, 0, -1, 0, true}, {1, 0, 1, 0, true}}},
	"flat":          {1, []msoLight{{0.821, -0.9546, -0.1619, -0.2502, true}, {2.072, 0.0009, 0.8605, 0.5095, true}, {3.843, 0.6574, -0.7316, -0.1806, true}}},
	"flood":         {0.13, []msoLight{{1.1, 0.5685, -0.7651, -0.3022, true}, {1.1, -0.2366, -0.9595, -0.1531, true}, {0.55, -0.8982, 0.1386, -0.4171, true}}},
	"freezing":      {-1, []msoLight{{0.53, 0.6574, -0.7316, -0.1806, true}, {0.37, -0.2781, -0.4509, -0.8482, false}, {0.649, 0.672, -0.6185, -0.4073, false}, {0.971, -0.1825, 0.968, 0.1722, true}}},
	"glow":          {1, []msoLight{{1, 0, -1, 0, true}, {0.7, 0, 1, 0, true}}},
	"harsh":         {0.28, []msoLight{{0.88, 0.6689, -0.6755, -0.3104, true}, {0.88, -0.592, -0.7371, -0.326, true}}},
	"legacyFlat1":   {0.305, []msoLight{{0.58, 0, 0, -0.2, true}, {0.58, 0, 0, -0.2, false}}},
	"legacyFlat2":   {0.305, []msoLight{{0.58, -1, -1, -0.2, true}, {0.58, 0, 1, -0.2, false}}},
	"legacyFlat3":   {0.305, []msoLight{{0.58, 0, -1, -0.2, true}, {0.58, 0, 1, -0.2, false}}},
	"legacyFlat4":   {0.305, []msoLight{{0.58, 1, -1, -0.2, true}, {0.58, 0, 1, -0.2, false}}},
	"legacyHarsh1":  {0.061, []msoLight{{0.793, 0, 0, -0.2, true}, {0.214, 0, 0, -0.2, false}}},
	"legacyHarsh2":  {0.061, []msoLight{{0.793, -1, -1, -0.2, true}, {0.214, 0, 1, -0.2, false}}},
	"legacyHarsh3":  {0.061, []msoLight{{0.793, 0, -1, -0.2, true}, {0.214, 0, 1, -0.2, false}}},
	"legacyHarsh4":  {0.061, []msoLight{{0.793, 1, -1, -0.2, true}, {0.214, 0, 1, -0.2, false}}},
	"legacyNormal1": {0.153, []msoLight{{0.671, 0, 0, -0.2, true}, {0.366, 0, 0, -0.2, false}}},
	"legacyNormal2": {0.153, []msoLight{{0.671, -1, -1, -0.2, true}, {0.366, 0, 1, -0.2, false}}},
	"legacyNormal3": {0.153, []msoLight{{0.671, 0, -1, -0.2, true}, {0.366, 0, 1, -0.2, false}}},
	"legacyNormal4": {0.153, []msoLight{{0.671, 1, -1, -0.2, true}, {0.366, 0, 1, -0.2, false}}},
	"morning":       {-1, []msoLight{{0.669, 0.6574, -0.7316, -0.1806, true}, {0.459, -0.2781, -0.4509, -0.8482, false}, {0.9, 0.672, -0.6185, -0.4073, false}, {0.911, -0.1825, 0.968, 0.1722, true}}},
	"soft":          {0.3, []msoLight{{0.8, -0.6897, 0.2484, -0.6802, true}}},
	"sunrise":       {-1, []msoLight{{0.667, 0.6574, -0.7316, -0.1806, true}, {0.459, -0.2781, -0.4509, -0.8482, false}, {0.826, 0.672, -0.6185, -0.4073, false}, {1.511, -0.1825, 0.968, 0.1722, false}}},
	"sunset":        {-1, []msoLight{{0.672, 0.6574, -0.7316, -0.1806, true}, {0.459, 0.0922, -0.3551, -0.9303, false}, {0.775, 0.672, -0.6185, -0.4073, false}, {0.761, -0.424, 0.8891, 0.1722, false}}},
	"threePt":       {-1, []msoLight{{1.141, -0.6515, -0.2693, -0.7093, true}, {0.5, 0.8482, 0.2469, -0.4686, true}, {1, 0.5634, -0.2812, 0.7769, true}}},
	"twoPt":         {0.25, []msoLight{{0.84, 0.5266, -0.4089, -0.7454, true}, {0.3, -0.8983, 0.2365, -0.3704, true}}},
}

// lightAngles are the turns about the axis toward the viewer of the
// directions of light rigs, in degrees.
var lightAngles = map[string]float64{"t": 0, "tr": 45, "r": 90, "br": 135, "b": 180, "bl": -135, "l": -90, "tl": -45}

// sortedKeys returns the keys of m in order, for searches that do not
// depend on the order of a map.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
