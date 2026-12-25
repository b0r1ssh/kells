package dml

import (
	"encoding/xml"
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
}

// Picture returns the picture of the relationship id, held in the
// package: PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT; nil for
// another.
func (p Pictures) Picture(id string) *model.Picture {
	rel, ok := p.Rels[strings.TrimSpace(id)]
	if !ok || rel.External || p.Zip == nil || p.Zip.File(rel.Target) == nil {
		return nil
	}
	data, err := p.Zip.ReadFile(rel.Target)
	if err != nil {
		return nil
	}
	pic, err := model.DecodePicture(data)
	if err != nil {
		return nil
	}
	return pic
}

// readPattern reads the a:pattFill se: its preset, a 5% of black over
// white unless set, as PowerPoint draws one.
func (t *Theme) readPattern(x *xmlx.Reader, se xml.StartElement) *model.PatternFill {
	p := &model.PatternFill{Background: 0xFFFFFF}
	for i, n := range patternNames {
		if n == attr(se, "prst") {
			p.Pattern = model.Pattern(i)
		}
	}
	_ = x.Children(func(se xml.StartElement) error {
		c := &p.Foreground
		switch se.Name {
		case an("fgClr"):
		case an("bgClr"):
			c = &p.Background
		default:
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			if v, ok := t.Color(x, se); ok {
				*c = v
			}
			return nil
		})
	})
	return p
}

// readPictureFill reads the a:blipFill x is in: its picture, from pics,
// stretched or tiled; nil without a picture kells takes.
func readPictureFill(x *xmlx.Reader, pics Pictures) *model.PictureFill {
	f := &model.PictureFill{}
	_ = x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("blip"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "embed"); ok {
				f.Picture = pics.Picture(id)
			}
		case an("tile"):
			f.Tiled = true
		}
		return nil
	})
	if f.Picture == nil {
		return nil
	}
	return f
}

// writePattern writes the a:pattFill of p.
func writePattern(x *xmlx.Writer, p *model.PatternFill) {
	x.Start("a:pattFill")
	x.Attr("prst", patternNames[p.Pattern])
	SolidFill(x, "a:fgClr", p.Foreground)
	SolidFill(x, "a:bgClr", p.Background)
	x.End()
}

// writePictureFill writes the a:blipFill of f, its picture that of the
// relationship rel: stretched over the shape, or tiled at its own size
// from the top left corner.
func writePictureFill(x *xmlx.Writer, f *model.PictureFill, rel string) {
	x.Start("a:blipFill")
	x.Attr("dpi", "0")
	x.Attr("rotWithShape", "1")
	x.Start("a:blip")
	x.Attr("r:embed", rel)
	x.End()
	x.Raw(`<a:srcRect/>`)
	if f.Tiled {
		x.Raw(`<a:tile tx="0" ty="0" sx="100000" sy="100000" flip="none" algn="tl"/>`)
	} else {
		x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
	}
	x.End()
}
