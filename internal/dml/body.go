package dml

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The anchors of text of a:bodyPr, by their value; just and dist, which
// spread the lines, sit at the top.
var textAnchors = map[string]model.VAlign{"t": model.VAlignTop, "ctr": model.VAlignMiddle, "b": model.VAlignBottom,
	"just": model.VAlignTop, "dist": model.VAlignTop}

// The directions of text of a:bodyPr, by their value; those of East Asian
// text run down, as vert does.
var textDirections = map[string]model.TextDirection{"vert": model.Vertical, "eaVert": model.Vertical,
	"wordArtVert": model.Vertical, "mongolianVert": model.Vertical, "vert270": model.Vertical270}

// ReadBodyProperties reads the body properties se, a:bodyPr, wps:bodyPr
// or another, into the text frame of sh: its insets, where its text sits,
// whether it wraps, its direction, its warp and its fit, those that a
// placeholder clears noted; and the 3D look of its text, that of WordArt,
// into t3, its colors from t; and returns the font scale and the line
// spacing reduction of a fit that shrinks the text, HundredPercent and 0
// for none.
func (t *Theme) ReadBodyProperties(x *xmlx.Reader, se xml.StartElement, sh *model.Shape, t3 *model.ThreeD) (scale, reduction int64, err error) {
	f := &sh.Text
	clears := func(part model.Clears, on bool) {
		if on && sh.Placeholder != model.NoPlaceholder {
			sh.Clears |= part
		}
	}
	insets, set := model.DefaultInsets, false
	for _, side := range []struct {
		name string
		v    *int64
	}{{"lIns", &insets.Left}, {"tIns", &insets.Top}, {"rIns", &insets.Right}, {"bIns", &insets.Bottom}} {
		if v, ok := numberOK(se, side.name); ok {
			*side.v, set = max(v, 0), true
		}
	}
	if set {
		f.Insets = model.Some(insets)
	}
	if a, ok := textAnchors[attr(se, "anchor")]; ok {
		f.Anchor = model.Some(a)
	}
	f.NoWrap = attr(se, "wrap") == "none"
	clears(model.ClearsNoWrap, attr(se, "wrap") == "square")
	f.Direction = textDirections[attr(se, "vert")]
	clears(model.ClearsDirection, attr(se, "vert") == "horz")
	scale = HundredPercent
	err = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("prstTxWarp"):
			f.Warp = model.TextWarp{Preset: attr(se, "prst")}
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("avLst") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					n, ok := guideValue(se)
					switch attr(se, "name") {
					case "adj", "adj1":
						f.Warp.Adjust[0] = model.Opt[int64]{Value: n, Set: ok}
					case "adj2":
						f.Warp.Adjust[1] = model.Opt[int64]{Value: n, Set: ok}
					}
					return nil
				})
			})
		case an("normAutofit"):
			f.AutoFit = model.ShrinkText
			if v, ok := numberOK(se, "fontScale"); ok && v > 0 && v < HundredPercent {
				scale = v
			}
			if v, ok := numberOK(se, "lnSpcReduction"); ok && v > 0 && v < HundredPercent {
				reduction = v
			}
		case an("spAutoFit"):
			f.AutoFit = model.GrowShape
		case an("noAutofit"):
			clears(model.ClearsAutoFit, true)
		case an("scene3d"), an("sp3d"):
			t.Read3D(x, se, t3)
		}
		return nil
	})
	model.SettleWarp(&f.Warp)
	return scale, reduction, err
}

// guideValue returns the value of the a:gd se of a value, "val n"; false
// for another.
func guideValue(se xml.StartElement) (int64, bool) {
	v, ok := strings.CutPrefix(attr(se, "fmla"), "val ")
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n, se.Name == an("gd") && ok && err == nil
}

// writeWarp writes the a:prstTxWarp of the text warp w, when it has one,
// with the adjustments it sets.
func writeWarp(x *xmlx.Writer, w model.TextWarp) {
	if w.Preset == "" {
		return
	}
	x.Start("a:prstTxWarp")
	x.Attr("prst", w.Preset)
	x.Start("a:avLst")
	for i, a := range w.Adjust {
		if a.Set {
			x.Start("a:gd")
			x.Attr("name", model.WarpGuide(w.Preset, i))
			x.Attr("fmla", "val "+strconv.FormatInt(a.Value, 10))
			x.End()
		}
	}
	x.End()
	x.End()
}

// WriteBodyProperties writes the body properties of sh, element, a:bodyPr
// or wps:bodyPr: its insets, those office suites give when it sets none,
// where its text sits, a text box from its top and the other shapes in
// their middle unless it says otherwise, whether it wraps, its direction,
// its warp and its fit. A placeholder, which takes what its layout gives, has only
// what it sets.
func WriteBodyProperties(x *xmlx.Writer, element string, sh *model.Shape) {
	insets, anchor := model.TextLayout(sh)
	if sh.Placeholder != model.NoPlaceholder {
		writeOwnBody(x, element, sh)
		return
	}
	x.Start(element)
	switch sh.Text.Direction {
	case model.Vertical:
		x.Attr("vert", "vert")
	case model.Vertical270:
		x.Attr("vert", "vert270")
	}
	if sh.Text.NoWrap {
		x.Attr("wrap", "none")
	} else {
		x.Attr("wrap", "square")
	}
	if sh.Text.Insets.Set {
		x.AttrInt("lIns", insets.Left)
		x.AttrInt("tIns", insets.Top)
		x.AttrInt("rIns", insets.Right)
		x.AttrInt("bIns", insets.Bottom)
	}
	x.Attr("rtlCol", "0")
	x.Attr("anchor", [...]string{model.VAlignTop: "t", model.VAlignMiddle: "ctr", model.VAlignBottom: "b"}[anchor])
	writeWarp(x, sh.Text.Warp)
	switch sh.Text.AutoFit {
	case model.ShrinkText:
		x.Raw(`<a:normAutofit/>`)
	case model.GrowShape:
		x.Raw(`<a:spAutoFit/>`)
	default:
		x.Raw(`<a:noAutofit/>`)
	}
	if WordArt(sh) {
		write3D(x, &sh.ThreeD)
	}
	x.End()
}

// WordArt reports whether sh is a text box of WordArt, whose text is
// warped: its 3D look is that of its text, in its body properties, as
// Office draws the 3D look of WordArt, not that of its box.
func WordArt(sh *model.Shape) bool {
	return sh.Kind == model.TextBoxShape && sh.Text.Warp.Preset != ""
}

// writeOwnBody writes the body properties of sh, a placeholder, element: what
// its text frame sets or clears alone.
func writeOwnBody(x *xmlx.Writer, element string, sh *model.Shape) {
	f := sh.Text
	x.Start(element)
	switch {
	case f.Direction == model.Vertical:
		x.Attr("vert", "vert")
	case f.Direction == model.Vertical270:
		x.Attr("vert", "vert270")
	case sh.Clears&model.ClearsDirection != 0:
		x.Attr("vert", "horz")
	}
	switch {
	case f.NoWrap:
		x.Attr("wrap", "none")
	case sh.Clears&model.ClearsNoWrap != 0:
		x.Attr("wrap", "square")
	}
	if i := f.Insets; i.Set {
		x.AttrInt("lIns", i.Value.Left)
		x.AttrInt("tIns", i.Value.Top)
		x.AttrInt("rIns", i.Value.Right)
		x.AttrInt("bIns", i.Value.Bottom)
	}
	if a := f.Anchor; a.Set {
		x.Attr("anchor", [...]string{model.VAlignTop: "t", model.VAlignMiddle: "ctr", model.VAlignBottom: "b"}[a.Value])
	}
	writeWarp(x, f.Warp)
	switch {
	case f.AutoFit == model.ShrinkText:
		x.Raw(`<a:normAutofit/>`)
	case f.AutoFit == model.GrowShape:
		x.Raw(`<a:spAutoFit/>`)
	case sh.Clears&model.ClearsAutoFit != 0:
		x.Raw(`<a:noAutofit/>`)
	}
	x.End()
}
