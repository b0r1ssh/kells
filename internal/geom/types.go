package geom

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// The shape types of the binary formats ([MS-ODRAW] MSOSPT) are also the
// built-in custom shapes of LibreOffice, which names them in ODF files
// ("right-arrow" is msosptArrow, 13). Their adjust values live in a space
// of 21600 × 21600 stretched over the frame, or are angles in degrees;
// the presets of DrawingML measure most lengths in 100,000ths of the
// shorter side of the frame. The table below gives, for each type, the
// preset Office converts it to and how its adjust values convert.

// msoType is a shape type of the binary formats.
type msoType struct {
	lo     string    // its name in LibreOffice, when it has one
	preset string    // its preset in DrawingML
	def    []float64 // its default adjust values
	// angles flags the adjust values that are angles, which the binary
	// formats store in 16.16 fixed point.
	angles uint16
	// conv converts the adjust values m, defaults filled in, on a frame of
	// w × h, to those of the preset, in the order of its avLst. Without
	// conv, the preset keeps its defaults.
	conv func(m []float64, w, h float64) []float64
	// path draws the shape when no preset has its outline.
	path func(m []float64) model.Path
}

// fr converts a length in the 21600 space to hundred-thousandths.
func fr(v float64) float64 { return v / 21600 * 100000 }

// aspect returns the ratios of w and h to the shorter side.
func aspect(w, h float64) (xs, ys float64) {
	ss := math.Min(w, h)
	if ss <= 0 {
		return 1, 1
	}
	return w / ss, h / ss
}

func fracs(m []float64, _, _ float64) []float64 {
	out := make([]float64, len(m))
	for i, v := range m {
		out[i] = fr(v)
	}
	return out
}

func wedge(m []float64, _, _ float64) []float64 {
	return []float64{fr(m[0] - 10800), fr(m[1] - 10800)}
}

// callout converts the points of a line callout, (x, y) pairs from the end
// of the line to the box, to the (y, x) pairs of DrawingML, from the box.
func callout(m []float64, _, _ float64) []float64 {
	out := make([]float64, 0, len(m))
	for i := len(m) - 2; i >= 0; i -= 2 {
		out = append(out, fr(m[i+1]), fr(m[i]))
	}
	return out
}

// star converts the distance of the inner points from the frame, which the
// binary stars take on the horizontal axis, to the ratio of their radius
// to the outer one, which presets give out of 50000.
func star(m []float64, _, _ float64) []float64 {
	return []float64{(10800 - m[0]) / 10800 * 50000}
}

// horizontal arrows: m[0] is where the head starts, m[1] where the shaft
// starts from the top.
func rightArrow(m []float64, w, h float64) []float64 {
	xs, _ := aspect(w, h)
	return []float64{fr(21600 - 2*m[1]), fr(21600-m[0]) * xs}
}

// polygon returns the closed polygon of the points pts, x then y, in the
// space of 21600 × 21600 of the binary formats.
func polygon(pts ...float64) model.Path {
	var b builder
	for i := 0; i+1 < len(pts); i += 2 {
		p := model.PathPoint{X: pts[i], Y: pts[i+1]}
		if i == 0 {
			b.moveTo(p)
		} else {
			b.lineTo(p)
		}
	}
	b.close()
	return model.Path{Width: 21600, Height: 21600, SubPaths: []model.SubPath{b.sp}}
}

var msoTypes = map[int]msoType{
	1: {lo: "rectangle", preset: "rect"},
	2: {lo: "round-rectangle", preset: "roundRect", def: []float64{3600}, conv: fracs},
	3: {lo: "ellipse", preset: "ellipse"},
	4: {lo: "diamond", preset: "diamond"},
	5: {lo: "isosceles-triangle", preset: "triangle", def: []float64{10800}, conv: fracs},
	6: {lo: "right-triangle", preset: "rtTriangle"},
	7: {lo: "parallelogram", preset: "parallelogram", def: []float64{5400}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(m[0]) * xs}
	}},
	// The binary trapezoid is wide at the top, the preset at the bottom.
	8: {lo: "trapezoid", def: []float64{5400}, path: func(m []float64) model.Path {
		p := polygon(0, 0, 21600, 0, 21600-m[0], 21600, m[0], 21600)
		p.TextArea = [4]float64{m[0] / 2, m[0] / 2, 21600 - m[0]/2, 21600 - m[0]/2}
		return p
	}},
	9: {lo: "hexagon", preset: "hexagon", def: []float64{5400}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(m[0]) * xs, 115470}
	}},
	10: {lo: "octagon", preset: "octagon", def: []float64{6326}, conv: fracs},
	11: {lo: "cross", preset: "plus", def: []float64{5400}, conv: fracs},
	12: {lo: "star5", preset: "star5"},
	13: {lo: "right-arrow", preset: "rightArrow", def: []float64{16200, 5400}, conv: rightArrow},
	14: {preset: "rightArrow", def: []float64{16200, 5400}, conv: rightArrow},
	15: {lo: "pentagon-right", preset: "homePlate", def: []float64{16200}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(21600-m[0]) * xs}
	}},
	16: {lo: "cube", preset: "cube", def: []float64{5400}, conv: fracs},
	17: {preset: "wedgeRoundRectCallout", def: []float64{1400, 25920}, conv: wedge},
	18: {preset: "star16", def: []float64{2500}, conv: star},
	19: {preset: "arc", def: []float64{270, 0}, angles: 3, conv: func(m []float64, w, h float64) []float64 {
		return []float64{visual(m[0], w, h), visual(m[1], w, h)}
	}},
	20: {preset: "line"},
	21: {preset: "plaque", def: []float64{3600}, conv: fracs},
	22: {lo: "can", preset: "can", def: []float64{5400}, conv: func(m []float64, w, h float64) []float64 {
		_, ys := aspect(w, h)
		return []float64{fr(m[0]) * ys}
	}},
	23: {lo: "ring", preset: "donut", def: []float64{5400}, conv: fracs},
	32: {preset: "straightConnector1"},
	33: {preset: "bentConnector2"},
	34: {preset: "bentConnector3", def: []float64{10800}, conv: fracs},
	35: {preset: "bentConnector4", def: []float64{10800, 10800}, conv: fracs},
	36: {preset: "bentConnector5", def: []float64{10800, 10800, 10800}, conv: fracs},
	37: {preset: "curvedConnector2"},
	38: {preset: "curvedConnector3", def: []float64{10800}, conv: fracs},
	39: {preset: "curvedConnector4", def: []float64{10800, 10800}, conv: fracs},
	40: {preset: "curvedConnector5", def: []float64{10800, 10800, 10800}, conv: fracs},
	41: {preset: "callout1", def: callout1, conv: callout},
	42: {preset: "callout2", def: callout2, conv: callout},
	43: {preset: "callout3", def: callout3, conv: callout},
	44: {preset: "accentCallout1", def: callout1, conv: callout},
	45: {preset: "accentCallout2", def: callout2, conv: callout},
	46: {preset: "accentCallout3", def: callout3, conv: callout},
	47: {lo: "line-callout-1", preset: "borderCallout1", def: callout1, conv: callout},
	48: {lo: "line-callout-2", preset: "borderCallout2", def: callout2, conv: callout},
	49: {preset: "borderCallout3", def: callout3, conv: callout},
	50: {preset: "accentBorderCallout1", def: callout1, conv: callout},
	51: {preset: "accentBorderCallout2", def: callout2, conv: callout},
	52: {preset: "accentBorderCallout3", def: callout3, conv: callout},
	53: {preset: "ribbon", def: []float64{5400, 2700}},
	54: {preset: "ribbon2", def: []float64{5400, 18900}},
	55: {lo: "chevron", preset: "chevron", def: []float64{16200}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(21600-m[0]) * xs}
	}},
	56: {lo: "pentagon", preset: "pentagon"},
	57: {lo: "forbidden", preset: "noSmoking", def: []float64{2700}, conv: fracs},
	58: {lo: "star8", preset: "star8", def: []float64{2500}, conv: star},
	59: {preset: "star16", def: []float64{2500}, conv: star},
	60: {preset: "star32", def: []float64{2500}, conv: star},
	61: {lo: "rectangular-callout", preset: "wedgeRectCallout", def: []float64{1400, 25920}, conv: wedge},
	62: {lo: "round-rectangular-callout", preset: "wedgeRoundRectCallout", def: []float64{1400, 25920}, conv: wedge},
	63: {lo: "round-callout", preset: "wedgeEllipseCallout", def: []float64{1350, 25920}, conv: wedge},
	64: {preset: "wave", def: []float64{1400, 10800}},
	65: {lo: "paper", preset: "foldedCorner", def: []float64{18900}, conv: func(m []float64, _, _ float64) []float64 {
		return []float64{fr(21600 - m[0])}
	}},
	66: {lo: "left-arrow", preset: "leftArrow", def: []float64{5400, 5400}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(21600 - 2*m[1]), fr(m[0]) * xs}
	}},
	67: {lo: "down-arrow", preset: "downArrow", def: []float64{16200, 5400}, conv: func(m []float64, w, h float64) []float64 {
		_, ys := aspect(w, h)
		return []float64{fr(21600 - 2*m[1]), fr(21600-m[0]) * ys}
	}},
	68: {lo: "up-arrow", preset: "upArrow", def: []float64{5400, 5400}, conv: func(m []float64, w, h float64) []float64 {
		_, ys := aspect(w, h)
		return []float64{fr(21600 - 2*m[1]), fr(m[0]) * ys}
	}},
	69: {lo: "left-right-arrow", preset: "leftRightArrow", def: []float64{4300, 5400}, conv: func(m []float64, w, h float64) []float64 {
		xs, _ := aspect(w, h)
		return []float64{fr(21600 - 2*m[1]), fr(m[0]) * xs}
	}},
	70: {lo: "up-down-arrow", preset: "upDownArrow", def: []float64{5400, 4300}, conv: func(m []float64, w, h float64) []float64 {
		_, ys := aspect(w, h)
		return []float64{fr(21600 - 2*m[0]), fr(m[1]) * ys}
	}},
	71: {preset: "irregularSeal1"},
	72: {lo: "bang", preset: "irregularSeal2"},
	73: {lo: "lightning", preset: "lightningBolt"},
	74: {lo: "heart", preset: "heart"},
	75: {preset: "rect"}, // a picture frame
	76: {lo: "quad-arrow", preset: "quadArrow", def: []float64{6500, 8600, 4300}, conv: func(m []float64, _, _ float64) []float64 {
		return []float64{fr(21600 - 2*m[1]), fr(10800 - m[0]), fr(m[2])}
	}},
	77: {lo: "left-arrow-callout", preset: "leftArrowCallout", def: []float64{7200, 5400, 3600, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * ys, fr(10800-m[1]) * ys, fr(m[2]) * xs, fr(21600 - m[0])}
	}},
	78: {lo: "right-arrow-callout", preset: "rightArrowCallout", def: []float64{14400, 5400, 18000, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * ys, fr(10800-m[1]) * ys, fr(21600-m[2]) * xs, fr(m[0])}
	}},
	79: {lo: "up-arrow-callout", preset: "upArrowCallout", def: []float64{7200, 5400, 3600, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * xs, fr(10800-m[1]) * xs, fr(m[2]) * ys, fr(21600 - m[0])}
	}},
	80: {lo: "down-arrow-callout", preset: "downArrowCallout", def: []float64{14400, 5400, 18000, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * xs, fr(10800-m[1]) * xs, fr(21600-m[2]) * ys, fr(m[0])}
	}},
	81: {lo: "left-right-arrow-callout", preset: "leftRightArrowCallout", def: []float64{5400, 5500, 2700, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * ys, fr(10800-m[1]) * ys, fr(m[2]) * xs, fr(21600 - 2*m[0])}
	}},
	82: {lo: "up-down-arrow-callout", preset: "upDownArrowCallout", def: []float64{5400, 5500, 2700, 8100}, conv: func(m []float64, w, h float64) []float64 {
		xs, ys := aspect(w, h)
		return []float64{fr(21600-2*m[3]) * xs, fr(10800-m[1]) * xs, fr(m[2]) * ys, fr(21600 - 2*m[0])}
	}},
	83: {lo: "quad-arrow-callout", preset: "quadArrowCallout", def: []float64{5400, 8100, 2700, 9400}, conv: func(m []float64, _, _ float64) []float64 {
		return []float64{fr(21600 - 2*m[3]), fr(10800 - m[1]), fr(m[2]), fr(21600 - 2*m[0])}
	}},
	84: {lo: "quad-bevel", preset: "bevel", def: []float64{2700}, conv: fracs},
	85: {lo: "left-bracket", preset: "leftBracket", def: []float64{1800}, conv: bracket},
	86: {lo: "right-bracket", preset: "rightBracket", def: []float64{1800}, conv: bracket},
	87: {lo: "left-brace", preset: "leftBrace", def: []float64{1800, 10800}, conv: brace},
	88: {lo: "right-brace", preset: "rightBrace", def: []float64{1800, 10800}, conv: brace},
	89: {preset: "leftUpArrow", def: []float64{9340, 18500, 6200}},
	90: {preset: "bentUpArrow", def: []float64{9340, 18500, 7200}},
	91: {preset: "bentArrow", def: []float64{15100, 2900}},
	92: {lo: "star24", preset: "star24", def: []float64{2500}, conv: star},
	93: {lo: "striped-right-arrow", preset: "stripedRightArrow", def: []float64{16200, 5400}, conv: rightArrow},
	94: {lo: "notched-right-arrow", preset: "notchedRightArrow", def: []float64{16200, 5400}, conv: rightArrow},
	95: {lo: "block-arc", preset: "blockArc", def: []float64{180, 5400}, angles: 1, conv: func(m []float64, w, h float64) []float64 {
		return []float64{visual(m[0], w, h), visual(180-m[0], w, h), fr(10800 - m[1])}
	}},
	96: {lo: "smiley", preset: "smileyFace", def: []float64{17520}, conv: func(m []float64, _, _ float64) []float64 {
		return []float64{fr(m[0] - 16515)}
	}},
	97:  {lo: "vertical-scroll", preset: "verticalScroll", def: []float64{2700}, conv: fracs},
	98:  {lo: "horizontal-scroll", preset: "horizontalScroll", def: []float64{2700}, conv: fracs},
	99:  {lo: "circular-arrow", preset: "circularArrow", def: []float64{180, 0, 5500}, angles: 3},
	100: {preset: "circularArrow", def: []float64{270, 0, 5500}, angles: 3},
	101: {preset: "uturnArrow"},
	102: {preset: "curvedRightArrow", def: []float64{12960, 19440, 14400}},
	103: {preset: "curvedLeftArrow", def: []float64{12960, 19440, 7200}},
	104: {preset: "curvedUpArrow", def: []float64{12960, 19440, 7200}},
	105: {preset: "curvedDownArrow", def: []float64{12960, 19440, 14400}},
	106: {lo: "cloud-callout", preset: "cloudCallout", def: []float64{1350, 25920}, conv: wedge},
	107: {preset: "ellipseRibbon", def: []float64{5400, 5400, 18900}},
	108: {preset: "ellipseRibbon2", def: []float64{5400, 16200, 2700}},
	109: {lo: "flowchart-process", preset: "flowChartProcess"},
	110: {lo: "flowchart-decision", preset: "flowChartDecision"},
	111: {lo: "flowchart-data", preset: "flowChartInputOutput"},
	112: {lo: "flowchart-predefined-process", preset: "flowChartPredefinedProcess"},
	113: {lo: "flowchart-internal-storage", preset: "flowChartInternalStorage"},
	114: {lo: "flowchart-document", preset: "flowChartDocument"},
	115: {lo: "flowchart-multidocument", preset: "flowChartMultidocument"},
	116: {lo: "flowchart-terminator", preset: "flowChartTerminator"},
	117: {lo: "flowchart-preparation", preset: "flowChartPreparation"},
	118: {lo: "flowchart-manual-input", preset: "flowChartManualInput"},
	119: {lo: "flowchart-manual-operation", preset: "flowChartManualOperation"},
	120: {lo: "flowchart-connector", preset: "flowChartConnector"},
	121: {lo: "flowchart-card", preset: "flowChartPunchedCard"},
	122: {lo: "flowchart-punched-tape", preset: "flowChartPunchedTape"},
	123: {lo: "flowchart-summing-junction", preset: "flowChartSummingJunction"},
	124: {lo: "flowchart-or", preset: "flowChartOr"},
	125: {lo: "flowchart-collate", preset: "flowChartCollate"},
	126: {lo: "flowchart-sort", preset: "flowChartSort"},
	127: {lo: "flowchart-extract", preset: "flowChartExtract"},
	128: {lo: "flowchart-merge", preset: "flowChartMerge"},
	129: {preset: "flowChartOfflineStorage"},
	130: {lo: "flowchart-stored-data", preset: "flowChartOnlineStorage"},
	131: {lo: "flowchart-sequential-access", preset: "flowChartMagneticTape"},
	132: {lo: "flowchart-magnetic-disk", preset: "flowChartMagneticDisk"},
	133: {lo: "flowchart-direct-access-storage", preset: "flowChartMagneticDrum"},
	134: {lo: "flowchart-display", preset: "flowChartDisplay"},
	135: {lo: "flowchart-delay", preset: "flowChartDelay"},
	176: {lo: "flowchart-alternate-process", preset: "flowChartAlternateProcess"},
	177: {lo: "flowchart-off-page-connector", preset: "flowChartOffpageConnector"},
	178: {preset: "callout1", def: callout90, conv: callout},
	179: {preset: "accentCallout1", def: callout90, conv: callout},
	180: {preset: "borderCallout1", def: callout90, conv: callout},
	181: {lo: "line-callout-3", preset: "accentBorderCallout1", def: callout90, conv: callout},
	182: {preset: "leftRightUpArrow", def: []float64{6500, 8600, 6200}},
	183: {lo: "sun", preset: "sun", def: []float64{5400}, conv: fracs},
	184: {lo: "moon", preset: "moon", def: []float64{10800}, conv: fracs},
	185: {lo: "bracket-pair", preset: "bracketPair", def: []float64{3700}, conv: fracs},
	186: {lo: "brace-pair", preset: "bracePair", def: []float64{1800}, conv: fracs},
	187: {lo: "star4", preset: "star4", def: []float64{8100}, conv: func(m []float64, _, _ float64) []float64 {
		// The inner points sit on the diagonals, 7600·√2 from the center
		// at most.
		return []float64{(10800 - m[0]) / 10800 * 7600 * math.Sqrt2 / 10800 * 50000}
	}},
	188: {preset: "doubleWave", def: []float64{1400, 10800}},
	189: {preset: "actionButtonBlank"},
	190: {preset: "actionButtonHome"},
	191: {preset: "actionButtonHelp"},
	192: {preset: "actionButtonInformation"},
	193: {preset: "actionButtonForwardNext"},
	194: {preset: "actionButtonBackPrevious"},
	195: {preset: "actionButtonEnd"},
	196: {preset: "actionButtonBeginning"},
	197: {preset: "actionButtonReturn"},
	198: {preset: "actionButtonDocument"},
	199: {preset: "actionButtonSound"},
	200: {preset: "actionButtonMovie"},
	201: {preset: "rect"}, // a host control
	202: {preset: "rect"}, // a text box
}

var (
	callout1  = []float64{-8300, 24500, -1800, 4000}
	callout2  = []float64{-10000, 24500, -3600, 4000, -1800, 4000}
	callout3  = []float64{23400, 24500, 25200, 21600, 25200, 4000, 23400, 4000}
	callout90 = []float64{-1800, 24500, -1800, 4000}
)

func bracket(m []float64, w, h float64) []float64 {
	_, ys := aspect(w, h)
	return []float64{fr(m[0]) * ys}
}

func brace(m []float64, w, h float64) []float64 {
	_, ys := aspect(w, h)
	return []float64{fr(m[0]) * ys, fr(m[1])}
}

// degrees converts an angle in degrees to the 60,000ths of a degree of
// DrawingML, between 0 and 360 degrees.
func degrees(a float64) float64 {
	a = math.Mod(a, 360)
	if a < 0 {
		a += 360
	}
	if a*60000 >= 21600000-0.5 {
		// Just below a full turn, as a rounding leaves 0.
		return 0
	}
	return a * 60000
}

// visual converts the angle a, in degrees, of a point of an ellipse
// drawn in a square space stretched to w × h, to the angle at which the
// point appears, in the 60,000ths of a degree of DrawingML.
func visual(a, w, h float64) float64 {
	r := a * math.Pi / 180
	if w <= 0 || h <= 0 {
		return degrees(a)
	}
	return degrees(math.Atan2(h*math.Sin(r), w*math.Cos(r)) * 180 / math.Pi)
}

// loTypes gives the shape type of each name of LibreOffice.
var loTypes = func() map[string]int {
	m := map[string]int{}
	for spt, t := range msoTypes {
		if t.lo != "" {
			m[t.lo] = spt
		}
	}
	return m
}()

// IsLine reports whether the preset geometry name draws a line: a
// straight one, or a connector, which shapes of a preset geometry are not.
func IsLine(name string) bool {
	return name == "line" || name == "lineInv" || strings.HasPrefix(name, "straightConnector") || IsConnector(name)
}

// IsConnector reports whether the preset geometry name is that of a bent
// or a curved connector, which a line takes.
func IsConnector(name string) bool {
	return strings.HasPrefix(name, "bentConnector") || strings.HasPrefix(name, "curvedConnector")
}

// MSOGeometry returns the geometry of a shape of type spt of the binary
// formats, on a frame of w × h, with the adjust values its properties set
// (adj[0] is adjustValue, adj[1] adjust2Value...) as they are stored;
// the path of a type that no preset draws; false for a freeform shape,
// WordArt, or a line.
func MSOGeometry(spt int, adj map[int]int32, w, h float64) (model.Geometry, bool) {
	t, ok := msoTypes[spt]
	if !ok || IsLine(t.preset) {
		return model.Geometry{}, false
	}
	return t.stored(adj, w, h), true
}

// MSOConnector returns the geometry of a line of the type spt of the
// binary formats, with the adjust values its properties set: that of a
// bent or a curved connector, or none for a straight line; false for a
// type of no line.
func MSOConnector(spt int, adj map[int]int32, w, h float64) (model.Geometry, bool) {
	t, ok := msoTypes[spt]
	if !ok || !IsLine(t.preset) {
		return model.Geometry{}, false
	}
	if !IsConnector(t.preset) {
		return model.Geometry{}, true
	}
	return t.stored(adj, w, h), true
}

// stored returns the geometry of a shape of type t with the adjust values
// adj as they are stored, defaults filled in.
func (t msoType) stored(adj map[int]int32, w, h float64) model.Geometry {
	m := make([]float64, len(t.def))
	for i := range m {
		v, set := adj[i]
		switch {
		case !set:
			m[i] = t.def[i]
		case t.angles&(1<<i) != 0:
			m[i] = float64(v) / 65536
		default:
			m[i] = float64(v)
		}
	}
	return t.geometry(m, w, h)
}

// ODFGeometry returns the geometry of an ODF custom shape of the
// draw:type typ with the draw:modifiers m, on a frame of w × h: the
// presets of DrawingML that LibreOffice carries over ("ooxml-rightArrow"),
// and its own types, which are those of the binary formats. False for
// another type, or a line.
func ODFGeometry(typ string, m []float64, w, h float64) (model.Geometry, bool) {
	if name, found := strings.CutPrefix(typ, "ooxml-"); found {
		names, defs := Adjusts(name)
		if Preset(name) == nil || IsLine(name) {
			return model.Geometry{}, false
		}
		g := model.Geometry{Preset: name}
		for i, v := range m {
			if i < len(names) && int64(math.Round(v)) != defs[i] {
				if g.Adjust == nil {
					g.Adjust = map[string]int64{}
				}
				g.Adjust[names[i]] = int64(math.Round(v))
			}
		}
		return settle(g), true
	}
	spt, found := loTypes[typ]
	if n, err := strconv.Atoi(strings.TrimPrefix(typ, "mso-spt")); !found && err == nil && strings.HasPrefix(typ, "mso-spt") {
		spt, found = n, true
	}
	t, known := msoTypes[spt]
	if !found || !known || t.conv == nil && t.path == nil && len(t.def) > 0 || IsLine(t.preset) {
		return model.Geometry{}, false
	}
	full := make([]float64, len(t.def))
	for i := range full {
		if i < len(m) {
			full[i] = m[i]
		} else {
			full[i] = t.def[i]
		}
	}
	return t.geometry(full, w, h), true
}

// geometry converts the adjust values m of t, defaults filled in, or draws
// its path.
func (t msoType) geometry(m []float64, w, h float64) model.Geometry {
	if t.path != nil {
		p := t.path(m)
		return model.Geometry{Path: &p}
	}
	g := model.Geometry{Preset: t.preset}
	if t.conv == nil || len(m) == 0 {
		return settle(g)
	}
	names, defs := Adjusts(t.preset)
	// The binary formats store whole values: a value of the preset that
	// lies within half a stored unit of its default is the default, which
	// they could not store more nearly.
	vals := t.conv(m, w, h)
	lo, hi := slices.Clone(vals), slices.Clone(vals)
	for j := range m {
		step := 0.5
		if t.angles&(1<<j) != 0 {
			step /= 65536
		}
		for _, dv := range []float64{-step, step} {
			pm := slices.Clone(m)
			pm[j] += dv
			for i, v := range t.conv(pm, w, h) {
				if i < len(lo) {
					// An angle near 0 turns to near 360 degrees: keep it
					// on the side of the value.
					if d := v - vals[i]; math.Abs(d) > 10800000 {
						v -= math.Copysign(21600000, d)
					}
					lo[i], hi[i] = min(lo[i], v), max(hi[i], v)
				}
			}
		}
	}
	for i, v := range vals {
		if i >= len(names) {
			break
		}
		if def := float64(defs[i]); def >= math.Floor(lo[i]) && def <= math.Ceil(hi[i]) {
			continue
		}
		if n := int64(math.Round(v)); n != defs[i] {
			if g.Adjust == nil {
				g.Adjust = map[string]int64{}
			}
			g.Adjust[names[i]] = n
		}
	}
	return settle(g)
}

// settle makes the geometry of a rectangle the zero Geometry.
func settle(g model.Geometry) model.Geometry {
	if g.Preset == "rect" {
		return model.Geometry{}
	}
	return g
}

// ODFType returns the draw:type and the draw:modifiers of an ODF custom
// shape of the preset geometry g, by which LibreOffice knows the preset:
// its adjust values in the order of its definition, defaults filled in;
// "non-primitive", LibreOffice's own, for a path.
func ODFType(g model.Geometry) (typ string, modifiers []int64) {
	if g.Path != nil {
		return "non-primitive", nil
	}
	names, defs := Adjusts(g.Preset)
	for i, n := range names {
		v, ok := g.Adjust[n]
		if !ok {
			v = defs[i]
		}
		modifiers = append(modifiers, v)
	}
	return "ooxml-" + g.Preset, modifiers
}
