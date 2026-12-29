package odf

import (
	"encoding/xml"
	"fmt"
	"math"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// opacityKey returns what tells the transparencies of the stops of g apart
// from those of other gradients.
func opacityKey(g *model.Gradient) string {
	var k strings.Builder
	fmt.Fprint(&k, g.Kind, g.Angle, g.FocusX, g.FocusY)
	for _, s := range g.Stops {
		fmt.Fprint(&k, " ", s.Position, s.Transparency)
	}
	return k.String()
}

// Opacity returns the percentage of the opacity of the transparency t.
func Opacity(t float64) string { return number((1-t)*100) + "%" }

// transparencyOf returns the transparency of a percentage of opacity: none
// for one out of 0 to 100, which LibreOffice leaves out.
func transparencyOf(opacity string) float64 {
	p := percent(opacity, 1)
	if p < 0 || p > 1 {
		return 0
	}
	return model.Transparency(1 - p)
}

// PictureLook is how a frame shows its picture: its transparency, and the
// edges it cuts off, in lengths of the natural size of the picture,
// width by height, which ODF crops by.
type PictureLook struct {
	transparency  float64
	crop          model.Crop
	width, height int64
}

// PictureLookOf returns how the frame of the picture sh shows it; a linked
// picture, of no natural size kells knows, uncropped.
func PictureLookOf(sh *model.Shape) PictureLook {
	l := PictureLook{transparency: sh.PictureTransparency}
	if sh.Picture != nil && sh.Crop != (model.Crop{}) {
		l.crop = sh.Crop
		l.width, l.height = sh.Picture.NaturalSize()
	}
	return l
}

// Write writes the draw:image-opacity and the fo:clip of l.
func (l PictureLook) Write(x *xmlx.Writer) {
	if l.transparency > 0 {
		x.Attr("draw:image-opacity", Opacity(l.transparency))
	}
	if l.crop != (model.Crop{}) {
		w, h := float64(l.width), float64(l.height)
		x.Attr("fo:clip", "rect("+Length(int64(math.Round(l.crop.Top*h)))+", "+Length(int64(math.Round(l.crop.Right*w)))+", "+
			Length(int64(math.Round(l.crop.Bottom*h)))+", "+Length(int64(math.Round(l.crop.Left*w)))+")")
	}
}

// AddOpacity reads the draw:opacity se, which styles name.
func (gs *GraphicStyles) AddOpacity(x *xmlx.Reader, se xml.StartElement) {
	if gs.opacities == nil {
		gs.opacities = map[string]*model.Gradient{}
	}
	gs.opacities[attr(se, NSDraw, "name")] = readOpacity(x, se)
}

// ApplyPicture gives the picture sh the effects, the transparency and the
// crop of g, its lengths measured on the natural size of its picture.
func (g GraphicStyle) ApplyPicture(sh *model.Shape) {
	sh.Effects = g.effects.model()
	if g.imageOpacity.Set {
		sh.PictureTransparency = transparencyOf(g.imageOpacity.Value)
	}
	v, ok := strings.CutPrefix(strings.TrimSpace(g.clip.Value), "rect(")
	v, closed := strings.CutSuffix(v, ")")
	if !ok || !closed || sh.Picture == nil {
		return
	}
	sides := strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
	if len(sides) != 4 {
		return
	}
	var lengths [4]float64 // top, right, bottom, left
	for i, s := range sides {
		n, _ := ParseLength(s) // auto, or a length kells does not read, cuts nothing
		lengths[i] = float64(n)
	}
	w, h := sh.Picture.NaturalSize()
	if w <= 0 || h <= 0 {
		return
	}
	c := model.Crop{Top: lengths[0] / float64(h), Right: lengths[1] / float64(w), Bottom: lengths[2] / float64(h), Left: lengths[3] / float64(w)}
	model.SettleCrop(&c)
	sh.Crop = c
}
