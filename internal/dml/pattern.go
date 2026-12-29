package dml

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// patternNames are the prst of a:pattFill of the patterns, in their order.
var patternNames = [model.Patterns]string{
	"pct5", "pct10", "pct20", "pct25", "pct30", "pct40", "pct50", "pct60", "pct70", "pct75", "pct80", "pct90",
	"horz", "vert", "ltHorz", "ltVert", "dkHorz", "dkVert", "narHorz", "narVert", "dashHorz", "dashVert", "cross",
	"dnDiag", "upDiag", "ltDnDiag", "ltUpDiag", "dkDnDiag", "dkUpDiag", "wdDnDiag", "wdUpDiag", "dashDnDiag",
	"dashUpDiag", "diagCross", "smCheck", "lgCheck", "smGrid", "lgGrid", "dotGrid", "smConfetti", "lgConfetti",
	"horzBrick", "diagBrick", "solidDmnd", "openDmnd", "dotDmnd", "plaid", "sphere", "weave", "divot", "shingle",
	"wave", "trellis", "zigZag",
}

// Pictures gives the pictures of the relationships of a part.
type Pictures struct {
	Zip  *zipx.Reader
	Rels map[string]opc.Rel
	// Seen, when it is not nil, keeps the pictures read by the names of their
	// parts in lower case, for a picture shown several times to be read once.
	Seen map[string]*model.Picture
}

// Picture is Read, nil for a picture that cannot be read.
func (p Pictures) Picture(id string) *model.Picture {
	pic, _ := p.Read(id)
	return pic
}

// Read returns the picture of the relationship id, held in the package: PNG,
// JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT; nil for another.
func (p Pictures) Read(id string) (*model.Picture, error) {
	rel, ok := p.Rels[strings.TrimSpace(id)]
	if !ok || rel.External || p.Zip == nil || p.Zip.File(rel.Target) == nil {
		return nil, nil
	}
	name := strings.ToLower(rel.Target)
	pic, seen := p.Seen[name]
	if seen {
		return pic, nil
	}
	data, err := p.Zip.ReadFile(rel.Target)
	if err != nil {
		return nil, err
	}
	pic, _ = model.DecodePicture(data) // nil for one of another format
	if p.Seen != nil {
		p.Seen[name] = pic
	}
	return pic, nil
}

// readPattern reads the a:pattFill se: its preset, a 5% of black over
// white unless set, as PowerPoint draws one, and the transparency of its
// foreground.
func (t *Theme) readPattern(x *xmlx.Reader, se xml.StartElement) (p *model.PatternFill, transparency float64) {
	p = &model.PatternFill{Background: 0xFFFFFF}
	for i, n := range patternNames {
		if n == attr(se, "prst") {
			p.Pattern = model.Pattern(i)
		}
	}
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("fgClr"):
			if c, ok := t.readSolid(x); ok {
				p.Foreground, transparency = c.resolve(0), c.transparency()
			}
		case an("bgClr"):
			if c, ok := t.readSolid(x); ok {
				p.Background = c.resolve(0)
			}
		}
		return nil
	})
	return p, transparency
}

// readPictureFill reads the a:blipFill x is in: its picture, from pics,
// stretched or tiled, nil without a picture kells takes, and its
// transparency.
func readPictureFill(x *xmlx.Reader, pics Pictures) (*model.PictureFill, float64) {
	f := &model.PictureFill{}
	var transparency float64
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("blip"):
			var embed string
			embed, _, transparency = ReadBlip(x, se)
			f.Picture = pics.Picture(embed)
		case an("tile"):
			f.Tiled = true
		}
		return nil
	})
	if f.Picture == nil {
		return nil, 0
	}
	return f, transparency
}

// ReadBlip reads the a:blip se: the relationships of its picture, held in
// the package and linked to, and the transparency of its a:alphaModFix.
func ReadBlip(x *xmlx.Reader, se xml.StartElement) (embed, link string, transparency float64) {
	embed, _ = xmlx.Attr(se, opc.NSRelationship, "embed")
	link, _ = xmlx.Attr(se, opc.NSRelationship, "link")
	_ = x.Children(func(se xml.StartElement) error {
		if se.Name == an("alphaModFix") {
			transparency = AlphaModFix(se)
		}
		return nil
	})
	return strings.TrimSpace(embed), strings.TrimSpace(link), transparency
}

// AlphaModFix returns the transparency of the a:alphaModFix se.
func AlphaModFix(se xml.StartElement) float64 {
	amt := int64(HundredPercent)
	if v, ok := xmlx.Attr(se, "", "amt"); ok {
		amt, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	return model.Transparency(1 - float64(amt)/HundredPercent)
}

// ReadCrop returns the edges of a picture the a:srcRect se cuts off.
func ReadCrop(se xml.StartElement) model.Crop {
	share := func(local string) float64 { return float64(number(se, local)) / HundredPercent }
	c := model.Crop{Left: share("l"), Top: share("t"), Right: share("r"), Bottom: share("b")}
	model.SettleCrop(&c)
	return c
}

// writePattern writes the a:pattFill of p, of the transparency t.
func writePattern(x *xmlx.Writer, p *model.PatternFill, t float64) {
	x.Start("a:pattFill")
	x.Attr("prst", patternNames[p.Pattern])
	solidFill(x, "a:fgClr", p.Foreground, t)
	solidFill(x, "a:bgClr", p.Background, t)
	x.End()
}

// writePictureFill writes the a:blipFill of f, its picture that of the
// relationship rel, of the transparency t: stretched over the shape, or
// tiled at its own size from the top left corner.
func writePictureFill(x *xmlx.Writer, f *model.PictureFill, rel string, t float64) {
	x.Start("a:blipFill")
	x.Attr("dpi", "0")
	x.Attr("rotWithShape", "1")
	writeBlip(x, "r:embed", rel, t)
	x.Raw(`<a:srcRect/>`)
	if f.Tiled {
		x.Raw(`<a:tile tx="0" ty="0" sx="100000" sy="100000" flip="none" algn="tl"/>`)
	} else {
		x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
	}
	x.End()
}

// writeBlip writes the a:blip of the picture of the relationship rel, of
// attr, r:embed or r:link, and of the transparency t.
func writeBlip(x *xmlx.Writer, attr, rel string, t float64) {
	x.Start("a:blip")
	x.Attr(attr, rel)
	if t > 0 {
		x.Start("a:alphaModFix")
		x.AttrInt("amt", int64(math.Round((1-t)*HundredPercent)))
		x.End()
	}
	x.End()
}

// WritePictureFill writes element, the p:blipFill of a picture sh or
// another, its picture that of the relationship rel, held in the package
// or linked to: of its transparency, its edges cropped, stretched over its
// frame.
func WritePictureFill(x *xmlx.Writer, element string, sh *model.Shape, rel string) {
	x.Start(element)
	attr := "r:embed"
	if sh.Picture == nil {
		attr = "r:link"
	}
	writeBlip(x, attr, rel, sh.PictureTransparency)
	if c := sh.Crop; c != (model.Crop{}) {
		x.Start("a:srcRect")
		for _, side := range []struct {
			name string
			v    float64
		}{{"l", c.Left}, {"t", c.Top}, {"r", c.Right}, {"b", c.Bottom}} {
			if v := int64(math.Round(side.v * HundredPercent)); v != 0 {
				x.AttrInt(side.name, v)
			}
		}
		x.End()
	}
	x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
	x.End()
}
