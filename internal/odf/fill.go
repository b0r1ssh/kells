package odf

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// namedImage is a picture of a draw:fill-image, by its path, and its name.
type namedImage struct {
	name, href string
}

// writeFillImage writes the draw:fill-image n.
func writeFillImage(x *xmlx.Writer, n namedImage) {
	x.Start("draw:fill-image")
	x.Attr("draw:name", n.name)
	x.Attr("draw:display-name", strings.ReplaceAll(n.name, "_20_", " "))
	x.Attr("xlink:href", n.href)
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:show", "embed")
	x.Attr("xlink:actuate", "onLoad")
	x.End()
}

// AddFillImage keeps the path of the picture of the draw:fill-image se.
func (gs *GraphicStyles) AddFillImage(se xml.StartElement) {
	if gs.fillImages == nil {
		gs.fillImages = map[string]string{}
	}
	gs.fillImages[attr(se, NSDraw, "name")] = attr(se, NSXLink, "href")
}

// FillImage returns the path of the picture of the draw:fill-image called
// name, "" for none.
func (gs *GraphicStyles) FillImage(name string) string { return gs.fillImages[name] }

// Picture returns the picture of the package at href, nil when it is
// missing or in a format kells does not take; each read once.
func (gs *GraphicStyles) Picture(href string) *model.Picture {
	href = strings.TrimPrefix(href, "./")
	if href == "" || gs.Zip == nil || gs.Zip.File(href) == nil {
		return nil
	}
	if pic, ok := gs.pictures[href]; ok {
		return pic
	}
	if gs.pictures == nil {
		gs.pictures = map[string]*model.Picture{}
	}
	data, err := gs.Zip.ReadFile(href)
	if err != nil {
		gs.pictures[href] = nil
		return nil
	}
	pic, _ := model.DecodePicture(data)
	gs.pictures[href] = pic
	return pic
}
