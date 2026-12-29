package docx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// backgroundRel is the relationship of the document to the picture of its
// background.
const backgroundRel = "rIdBackground"

// backgroundPicture returns the picture of the background f: that of its
// picture fill, or the tile of its pattern, which VML fills with, white
// on black, that Word paints in its colors; nil for none.
func backgroundPicture(f *model.Filling) *model.Picture {
	if pic := f.FilledPicture(); pic != nil {
		return pic
	}
	if f.HasFill && f.Pattern != nil {
		return msbin.PatternPicture(f.Pattern.Pattern)
	}
	return nil
}

// vmlBackground reports whether the background f needs VML: whether it is
// more than a color.
func vmlBackground(f *model.Filling) bool {
	return f.HasFill && (f.Gradient != nil || f.Pattern != nil || f.FillPicture != nil)
}

// writeBackground writes the w:background of the background f, when it has
// one: its color, or the v:background of its fill, as Word writes its fill
// effects, its picture that of the relationship backgroundRel. VML runs a
// gradient from color2 to the color of the fill, as vmlGradient reads it.
func writeBackground(x *xmlx.Writer, f *model.Filling) {
	if !f.HasFill {
		return
	}
	x.Start("w:background")
	writeColor(x, "w:color", linkOfColor, f.Fill)
	if vmlBackground(f) {
		g := f.Gradient
		fill := f.Fill
		if g != nil {
			fill = g.Stops[len(g.Stops)-1].Color
		}
		x.Start("v:background")
		x.Attr("id", "_x0000_s1025")
		x.Attr("o:bwmode", "white")
		x.Attr("fillcolor", vmlHex(fill))
		x.Attr("o:targetscreensize", "1024,768")
		x.Start("v:fill")
		switch {
		case g != nil:
			x.Attr("color2", vmlHex(g.Stops[0].Color))
			if len(g.Stops) > 2 {
				parts := make([]string, len(g.Stops))
				for i, s := range g.Stops {
					parts[len(g.Stops)-1-i] = strconv.FormatFloat(1-s.Position, 'f', -1, 64) + " #" + s.Color.Hex()
				}
				x.Attr("colors", strings.Join(parts, ";"))
			}
			if g.Kind == model.LinearGradient {
				if a := model.Turn(90*60000-g.Angle, 0); a != 0 {
					x.Attr("angle", strconv.FormatFloat(float64(a)/60000, 'f', -1, 64))
				}
				x.Attr("type", "gradient")
			} else {
				x.Attr("focusposition", strconv.FormatFloat(g.FocusX, 'f', -1, 64)+","+strconv.FormatFloat(g.FocusY, 'f', -1, 64))
				x.Attr("type", "gradientRadial")
			}
		case f.Pattern != nil:
			x.Attr("r:id", backgroundRel)
			x.Attr("o:title", f.Pattern.Pattern.String())
			x.Attr("color2", vmlHex(f.Pattern.Background))
			x.Attr("type", "pattern")
		default:
			x.Attr("r:id", backgroundRel)
			x.Attr("o:title", "Picture")
			if f.FillPicture.Tiled {
				x.Attr("type", "tile")
			} else {
				x.Attr("type", "frame")
			}
		}
		x.End()
		x.End()
	}
	x.End()
}

// readBackground reads the w:background se of the document: its color, or the
// fill of its v:background.
func (r *reader) readBackground(x *xmlx.Reader, se xml.StartElement) error {
	f := &r.d.Background
	if c, ok := r.color(se, "color", linkOfColor); ok {
		*f = model.Filling{HasFill: true, Fill: c}
	}
	return x.Children(func(se xml.StartElement) error {
		if se.Name != v("background") {
			return nil
		}
		fill := f.Fill
		if c, ok := r.vmlColor(attrNS(se, "fillcolor")); ok && c != fill.RGB() { // that of the theme stays linked to it
			fill = c
		}
		if vmlOn(attrNS(se, "filled"), true) {
			*f = model.Filling{HasFill: true, Fill: fill}
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != v("fill") || !f.HasFill {
				return nil
			}
			if g := r.vmlGradient(se, fill); g != nil {
				f.Gradient, f.Fill = g, g.Stops[0].Color
			}
			f.Pattern, f.FillPicture = r.vmlPictureFill(se, fill)
			return nil
		})
	})
}
