package dml

import (
	"encoding/xml"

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
// or another, into f: its insets, where its text sits, whether it wraps,
// its direction and its fit; and returns the font scale and the line
// spacing reduction of a fit that shrinks the text, HundredPercent and 0
// for none.
func ReadBodyProperties(x *xmlx.Reader, se xml.StartElement, f *model.TextFrame) (scale, reduction int64, err error) {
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
	f.Direction = textDirections[attr(se, "vert")]
	scale = HundredPercent
	err = x.Children(func(se xml.StartElement) error {
		switch se.Name {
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
		}
		return nil
	})
	return scale, reduction, err
}

// WriteBodyProperties writes the body properties of sh, element, a:bodyPr
// or wps:bodyPr: its insets, those office suites give when it sets none,
// where its text sits, a text box from its top and the other shapes in
// their middle unless it says otherwise, whether it wraps, its direction
// and its fit. A placeholder, which takes what its layout gives, has only
// what it sets.
func WriteBodyProperties(x *xmlx.Writer, element string, sh *model.Shape) {
	insets, anchor := model.TextLayout(sh)
	if sh.Placeholder != model.NoPlaceholder {
		writeOwnBody(x, element, sh.Text)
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
	switch sh.Text.AutoFit {
	case model.ShrinkText:
		x.Raw(`<a:normAutofit/>`)
	case model.GrowShape:
		x.Raw(`<a:spAutoFit/>`)
	default:
		x.Raw(`<a:noAutofit/>`)
	}
	x.End()
}

// writeOwnBody writes the body properties of a placeholder, element, of
// what its text frame f sets alone.
func writeOwnBody(x *xmlx.Writer, element string, f model.TextFrame) {
	x.Start(element)
	switch f.Direction {
	case model.Vertical:
		x.Attr("vert", "vert")
	case model.Vertical270:
		x.Attr("vert", "vert270")
	}
	if f.NoWrap {
		x.Attr("wrap", "none")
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
	switch f.AutoFit {
	case model.ShrinkText:
		x.Raw(`<a:normAutofit/>`)
	case model.GrowShape:
		x.Raw(`<a:spAutoFit/>`)
	}
	x.End()
}
