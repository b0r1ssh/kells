package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
)

// The shapes of the preset geometries of DrawingML but Rectangle and
// Ellipse, which AddShape adds as it adds those: each is named after its
// preset ("rightArrow" is RightArrow, "roundRect" RoundRectangle), whose
// definition in ECMA-376 Part 1 draws it, in ODF and the binary formats
// too. They hold text.
const (
	AccentBorderCallout1 ShapeKind = iota + CurvedConnector + 1
	AccentBorderCallout2
	AccentBorderCallout3
	AccentCallout1
	AccentCallout2
	AccentCallout3
	ActionButtonBackPrevious
	ActionButtonBeginning
	ActionButtonBlank
	ActionButtonDocument
	ActionButtonEnd
	ActionButtonForwardNext
	ActionButtonHelp
	ActionButtonHome
	ActionButtonInformation
	ActionButtonMovie
	ActionButtonReturn
	ActionButtonSound
	Arc
	BentArrow
	BentUpArrow
	Bevel
	BlockArc
	BorderCallout1
	BorderCallout2
	BorderCallout3
	BracePair
	BracketPair
	Callout1
	Callout2
	Callout3
	Can
	ChartPlus
	ChartStar
	ChartX
	Chevron
	Chord
	CircularArrow
	Cloud
	CloudCallout
	Corner
	CornerTabs
	Cube
	CurvedDownArrow
	CurvedLeftArrow
	CurvedRightArrow
	CurvedUpArrow
	Decagon
	DiagStripe
	Diamond
	Dodecagon
	Donut
	DoubleWave
	DownArrow
	DownArrowCallout
	EllipseRibbon
	EllipseRibbon2
	FlowChartAlternateProcess
	FlowChartCollate
	FlowChartConnector
	FlowChartDecision
	FlowChartDelay
	FlowChartDisplay
	FlowChartDocument
	FlowChartExtract
	FlowChartInputOutput
	FlowChartInternalStorage
	FlowChartMagneticDisk
	FlowChartMagneticDrum
	FlowChartMagneticTape
	FlowChartManualInput
	FlowChartManualOperation
	FlowChartMerge
	FlowChartMultidocument
	FlowChartOfflineStorage
	FlowChartOffpageConnector
	FlowChartOnlineStorage
	FlowChartOr
	FlowChartPredefinedProcess
	FlowChartPreparation
	FlowChartProcess
	FlowChartPunchedCard
	FlowChartPunchedTape
	FlowChartSort
	FlowChartSummingJunction
	FlowChartTerminator
	FoldedCorner
	Frame
	Funnel
	Gear6
	Gear9
	HalfFrame
	Heart
	Heptagon
	Hexagon
	HomePlate
	HorizontalScroll
	IrregularSeal1
	IrregularSeal2
	LeftArrow
	LeftArrowCallout
	LeftBrace
	LeftBracket
	LeftCircularArrow
	LeftRightArrow
	LeftRightArrowCallout
	LeftRightCircularArrow
	LeftRightRibbon
	LeftRightUpArrow
	LeftUpArrow
	LightningBolt
	MathDivide
	MathEqual
	MathMinus
	MathMultiply
	MathNotEqual
	MathPlus
	Moon
	NoSmoking
	NonIsoscelesTrapezoid
	NotchedRightArrow
	Octagon
	Parallelogram
	Pentagon
	Pie
	PieWedge
	Plaque
	PlaqueTabs
	Plus
	QuadArrow
	QuadArrowCallout
	Ribbon
	Ribbon2
	RightArrow
	RightArrowCallout
	RightBrace
	RightBracket
	Round1Rectangle
	Round2DiagRectangle
	Round2SameRectangle
	RoundRectangle
	RightTriangle
	SmileyFace
	Snip1Rectangle
	Snip2DiagRectangle
	Snip2SameRectangle
	SnipRoundRectangle
	SquareTabs
	Star10
	Star12
	Star16
	Star24
	Star32
	Star4
	Star5
	Star6
	Star7
	Star8
	StripedRightArrow
	Sun
	SwooshArrow
	Teardrop
	Trapezoid
	Triangle
	UpArrow
	UpArrowCallout
	UpDownArrow
	UpDownArrowCallout
	UturnArrow
	VerticalScroll
	Wave
	WedgeEllipseCallout
	WedgeRectangleCallout
	WedgeRoundRectangleCallout
)

// presets gives the preset and the name in words of each kind of shape
// from AccentBorderCallout1 on.
var presets = [...]struct{ name, words string }{
	{"accentBorderCallout1", "accent border callout1"},
	{"accentBorderCallout2", "accent border callout2"},
	{"accentBorderCallout3", "accent border callout3"},
	{"accentCallout1", "accent callout1"},
	{"accentCallout2", "accent callout2"},
	{"accentCallout3", "accent callout3"},
	{"actionButtonBackPrevious", "action button back previous"},
	{"actionButtonBeginning", "action button beginning"},
	{"actionButtonBlank", "action button blank"},
	{"actionButtonDocument", "action button document"},
	{"actionButtonEnd", "action button end"},
	{"actionButtonForwardNext", "action button forward next"},
	{"actionButtonHelp", "action button help"},
	{"actionButtonHome", "action button home"},
	{"actionButtonInformation", "action button information"},
	{"actionButtonMovie", "action button movie"},
	{"actionButtonReturn", "action button return"},
	{"actionButtonSound", "action button sound"},
	{"arc", "arc"},
	{"bentArrow", "bent arrow"},
	{"bentUpArrow", "bent up arrow"},
	{"bevel", "bevel"},
	{"blockArc", "block arc"},
	{"borderCallout1", "border callout1"},
	{"borderCallout2", "border callout2"},
	{"borderCallout3", "border callout3"},
	{"bracePair", "brace pair"},
	{"bracketPair", "bracket pair"},
	{"callout1", "callout1"},
	{"callout2", "callout2"},
	{"callout3", "callout3"},
	{"can", "can"},
	{"chartPlus", "chart plus"},
	{"chartStar", "chart star"},
	{"chartX", "chart x"},
	{"chevron", "chevron"},
	{"chord", "chord"},
	{"circularArrow", "circular arrow"},
	{"cloud", "cloud"},
	{"cloudCallout", "cloud callout"},
	{"corner", "corner"},
	{"cornerTabs", "corner tabs"},
	{"cube", "cube"},
	{"curvedDownArrow", "curved down arrow"},
	{"curvedLeftArrow", "curved left arrow"},
	{"curvedRightArrow", "curved right arrow"},
	{"curvedUpArrow", "curved up arrow"},
	{"decagon", "decagon"},
	{"diagStripe", "diag stripe"},
	{"diamond", "diamond"},
	{"dodecagon", "dodecagon"},
	{"donut", "donut"},
	{"doubleWave", "double wave"},
	{"downArrow", "down arrow"},
	{"downArrowCallout", "down arrow callout"},
	{"ellipseRibbon", "ellipse ribbon"},
	{"ellipseRibbon2", "ellipse ribbon2"},
	{"flowChartAlternateProcess", "flow chart alternate process"},
	{"flowChartCollate", "flow chart collate"},
	{"flowChartConnector", "flow chart connector"},
	{"flowChartDecision", "flow chart decision"},
	{"flowChartDelay", "flow chart delay"},
	{"flowChartDisplay", "flow chart display"},
	{"flowChartDocument", "flow chart document"},
	{"flowChartExtract", "flow chart extract"},
	{"flowChartInputOutput", "flow chart input output"},
	{"flowChartInternalStorage", "flow chart internal storage"},
	{"flowChartMagneticDisk", "flow chart magnetic disk"},
	{"flowChartMagneticDrum", "flow chart magnetic drum"},
	{"flowChartMagneticTape", "flow chart magnetic tape"},
	{"flowChartManualInput", "flow chart manual input"},
	{"flowChartManualOperation", "flow chart manual operation"},
	{"flowChartMerge", "flow chart merge"},
	{"flowChartMultidocument", "flow chart multidocument"},
	{"flowChartOfflineStorage", "flow chart offline storage"},
	{"flowChartOffpageConnector", "flow chart offpage connector"},
	{"flowChartOnlineStorage", "flow chart online storage"},
	{"flowChartOr", "flow chart or"},
	{"flowChartPredefinedProcess", "flow chart predefined process"},
	{"flowChartPreparation", "flow chart preparation"},
	{"flowChartProcess", "flow chart process"},
	{"flowChartPunchedCard", "flow chart punched card"},
	{"flowChartPunchedTape", "flow chart punched tape"},
	{"flowChartSort", "flow chart sort"},
	{"flowChartSummingJunction", "flow chart summing junction"},
	{"flowChartTerminator", "flow chart terminator"},
	{"foldedCorner", "folded corner"},
	{"frame", "frame"},
	{"funnel", "funnel"},
	{"gear6", "gear6"},
	{"gear9", "gear9"},
	{"halfFrame", "half frame"},
	{"heart", "heart"},
	{"heptagon", "heptagon"},
	{"hexagon", "hexagon"},
	{"homePlate", "home plate"},
	{"horizontalScroll", "horizontal scroll"},
	{"irregularSeal1", "irregular seal1"},
	{"irregularSeal2", "irregular seal2"},
	{"leftArrow", "left arrow"},
	{"leftArrowCallout", "left arrow callout"},
	{"leftBrace", "left brace"},
	{"leftBracket", "left bracket"},
	{"leftCircularArrow", "left circular arrow"},
	{"leftRightArrow", "left right arrow"},
	{"leftRightArrowCallout", "left right arrow callout"},
	{"leftRightCircularArrow", "left right circular arrow"},
	{"leftRightRibbon", "left right ribbon"},
	{"leftRightUpArrow", "left right up arrow"},
	{"leftUpArrow", "left up arrow"},
	{"lightningBolt", "lightning bolt"},
	{"mathDivide", "math divide"},
	{"mathEqual", "math equal"},
	{"mathMinus", "math minus"},
	{"mathMultiply", "math multiply"},
	{"mathNotEqual", "math not equal"},
	{"mathPlus", "math plus"},
	{"moon", "moon"},
	{"noSmoking", "no smoking"},
	{"nonIsoscelesTrapezoid", "non isosceles trapezoid"},
	{"notchedRightArrow", "notched right arrow"},
	{"octagon", "octagon"},
	{"parallelogram", "parallelogram"},
	{"pentagon", "pentagon"},
	{"pie", "pie"},
	{"pieWedge", "pie wedge"},
	{"plaque", "plaque"},
	{"plaqueTabs", "plaque tabs"},
	{"plus", "plus"},
	{"quadArrow", "quad arrow"},
	{"quadArrowCallout", "quad arrow callout"},
	{"ribbon", "ribbon"},
	{"ribbon2", "ribbon2"},
	{"rightArrow", "right arrow"},
	{"rightArrowCallout", "right arrow callout"},
	{"rightBrace", "right brace"},
	{"rightBracket", "right bracket"},
	{"round1Rect", "round1 rectangle"},
	{"round2DiagRect", "round2 diag rectangle"},
	{"round2SameRect", "round2 same rectangle"},
	{"roundRect", "round rectangle"},
	{"rtTriangle", "right triangle"},
	{"smileyFace", "smiley face"},
	{"snip1Rect", "snip1 rectangle"},
	{"snip2DiagRect", "snip2 diag rectangle"},
	{"snip2SameRect", "snip2 same rectangle"},
	{"snipRoundRect", "snip round rectangle"},
	{"squareTabs", "square tabs"},
	{"star10", "star10"},
	{"star12", "star12"},
	{"star16", "star16"},
	{"star24", "star24"},
	{"star32", "star32"},
	{"star4", "star4"},
	{"star5", "star5"},
	{"star6", "star6"},
	{"star7", "star7"},
	{"star8", "star8"},
	{"stripedRightArrow", "striped right arrow"},
	{"sun", "sun"},
	{"swooshArrow", "swoosh arrow"},
	{"teardrop", "teardrop"},
	{"trapezoid", "trapezoid"},
	{"triangle", "triangle"},
	{"upArrow", "up arrow"},
	{"upArrowCallout", "up arrow callout"},
	{"upDownArrow", "up down arrow"},
	{"upDownArrowCallout", "up down arrow callout"},
	{"uturnArrow", "uturn arrow"},
	{"verticalScroll", "vertical scroll"},
	{"wave", "wave"},
	{"wedgeEllipseCallout", "wedge ellipse callout"},
	{"wedgeRectCallout", "wedge rectangle callout"},
	{"wedgeRoundRectCallout", "wedge round rectangle callout"},
}

// presetOf returns the preset geometry of the shapes of kind k: "" for
// Rectangle; false for a kind of none.
func presetOf(k ShapeKind) (string, bool) {
	switch {
	case k == Rectangle:
		return "", true
	case k == Ellipse:
		return "ellipse", true
	case k >= AccentBorderCallout1 && int(k-AccentBorderCallout1) < len(presets):
		return presets[k-AccentBorderCallout1].name, true
	}
	return "", false
}

// presetKinds gives the kind of the shapes of each preset geometry.
var presetKinds = func() map[string]ShapeKind {
	m := map[string]ShapeKind{"": Rectangle, "ellipse": Ellipse}
	for i, p := range presets {
		m[p.name] = AccentBorderCallout1 + ShapeKind(i)
	}
	return m
}()

// SetAdjustments sets the adjust values of a shape of a preset geometry,
// which its handles move in office suites: the radius of the corners of a
// RoundRectangle, the width of the head of a RightArrow... They come in
// the order and in the units of the definition of its preset: most in
// 100,000ths of the shorter side of its frame, angles in 60,000ths of a
// degree, as Adjustments gives them. Those it leaves out keep their
// defaults, all of them for none. It fails for a shape of no preset
// geometry, and for more values than its preset has.
func (sh *Shape) SetAdjustments(values ...int) error {
	if sh.model.Kind != model.DrawnShape {
		return fmt.Errorf("kells: adjust values for a %v, which has no preset geometry", sh.Kind())
	}
	names, defaults := geom.Adjusts(sh.model.Geometry.Preset)
	if len(values) > len(names) {
		return fmt.Errorf("kells: %d adjust values for a %v, which has %d", len(values), sh.Kind(), len(names))
	}
	sh.model.Geometry.Adjust = nil
	for i, v := range values {
		if int64(v) != defaults[i] {
			if sh.model.Geometry.Adjust == nil {
				sh.model.Geometry.Adjust = map[string]int64{}
			}
			sh.model.Geometry.Adjust[names[i]] = int64(v)
		}
	}
	return nil
}

// Adjustments returns the adjust values of a shape of a preset geometry,
// those it leaves to their defaults included, in the order of the
// definition of its preset, as SetAdjustments takes them; none for another
// shape, a freeform shape or a preset of none.
func (sh *Shape) Adjustments() []int {
	if sh.model.Kind != model.DrawnShape || sh.model.Geometry.Path != nil {
		return nil
	}
	names, defaults := geom.Adjusts(sh.model.Geometry.Preset)
	if len(names) == 0 {
		return nil
	}
	values := make([]int, len(names))
	for i, n := range names {
		v, ok := sh.model.Geometry.Adjust[n]
		if !ok {
			v = defaults[i]
		}
		values[i] = int(v)
	}
	return values
}
