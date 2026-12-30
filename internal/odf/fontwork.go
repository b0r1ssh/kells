package odf

import (
	"encoding/xml"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// fontworkTypes are the draw:type of the Fontwork of LibreOffice of the
// presets of model.Warps, in their order: those of a name, else of the
// shape type of the binary WordArt.
var fontworkTypes = [len(model.Warps)]string{
	"fontwork-plain-text", "fontwork-stop", "fontwork-triangle-up", "fontwork-triangle-down", "fontwork-chevron-up",
	"fontwork-chevron-down", "mso-spt142", "mso-spt143", "fontwork-arch-up-curve", "fontwork-arch-down-curve",
	"fontwork-circle-curve", "fontwork-open-circle-curve", "fontwork-arch-up-pour", "fontwork-arch-down-pour",
	"fontwork-circle-pour", "fontwork-open-circle-pour", "fontwork-curve-up", "fontwork-curve-down",
	"fontwork-fade-up-and-right", "fontwork-fade-up-and-left", "fontwork-wave", "mso-spt157", "mso-spt158",
	"mso-spt159", "fontwork-inflate", "mso-spt161", "mso-spt162", "mso-spt163", "mso-spt164", "mso-spt165",
	"mso-spt166", "mso-spt167", "fontwork-fade-right", "fontwork-fade-left", "fontwork-fade-up", "fontwork-fade-down",
	"fontwork-slant-up", "fontwork-slant-down", "mso-spt174", "mso-spt175",
}

// fontwork reports whether ODF draws sh as Fontwork: a shape of a text
// frame whose text is warped.
func fontwork(sh *model.Shape) bool {
	return sh.Text.Warp.Preset != "" && (sh.Kind == model.TextBoxShape || sh.Kind == model.DrawnShape)
}

// letters is what a graphic style of Fontwork gives its letters, which
// LibreOffice takes from the style alone: the font, bold and italic of the
// first run of text.
type letters struct {
	font         string
	bold, italic bool
}

// lettersOf returns the color and the letters of sh, a shape of Fontwork:
// those of its first run of text, its color that of the first run that
// sets one, black otherwise.
func lettersOf(sh *model.Shape) (model.Color, letters) {
	var c model.Opt[model.Color]
	var l letters
	first := true
	for _, p := range sh.Paragraphs {
		for _, r := range p.Runs {
			if strings.TrimSpace(r.Text) == "" {
				continue
			}
			if first {
				l, first = letters{font: r.Format.Font, bold: r.Format.Bold.Value, italic: r.Format.Italic.Value}, false
			}
			if !c.Set && r.Format.Color.Set {
				c = r.Format.Color
			}
		}
	}
	return c.Value, l
}

// writeFontwork writes the attributes of the draw:enhanced-geometry of sh,
// a shape of Fontwork, as LibreOffice writes those of WordArt: its type,
// whose geometry LibreOffice knows, its text along the path, and its
// modifiers when it sets adjustments.
func writeFontwork(x *xmlx.Writer, sh *model.Shape) {
	w := sh.Text.Warp
	x.Attr("draw:text-path", "true")
	x.Attr("draw:text-path-mode", "path")
	x.Attr("draw:text-path-scale", "path")
	x.Attr("draw:type", fontworkTypes[model.WarpIndex(w.Preset)])
	if values := w.OfficeAdjusts(); values != nil {
		s := make([]string, len(values))
		for i, v := range values {
			s[i] = exact(v)
		}
		x.Attr("draw:modifiers", strings.Join(s, " "))
	}
}

// writeLetters writes the style:text-properties of the letters l of a
// graphic style of Fontwork.
func (g *Graphics) writeLetters(x *xmlx.Writer, l letters) {
	x.Start("style:text-properties")
	if font := g.theme.Font(l.font); font != "" {
		x.Attr("fo:font-family", font)
	}
	if l.bold {
		x.Attr("fo:font-weight", "bold")
	}
	if l.italic {
		x.Attr("fo:font-style", "italic")
	}
	x.End()
}

// readWarp returns the text warp of the draw:enhanced-geometry se of
// Fontwork: the preset of its type, plain text for one of no preset, of
// the adjustments of its modifiers unless they are the defaults; false
// when it is not Fontwork.
func readWarp(se xml.StartElement) (model.TextWarp, bool) {
	if attr(se, NSDraw, "text-path") != "true" {
		return model.TextWarp{}, false
	}
	i := slices.Index(fontworkTypes[:], attr(se, NSDraw, "type"))
	if i < 0 {
		return model.TextWarp{Preset: "textPlain"}, true
	}
	return model.WarpFromOfficeAdjusts(model.Warps[i], numbers(attr(se, NSDraw, "modifiers"))), true
}
