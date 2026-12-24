package docx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The relativeFrom of wp:positionH and wp:positionV, by what a drawing is
// placed from, across and down.
var (
	fromAcross = [...]string{model.FromText: "column", model.FromMargin: "margin", model.FromPage: "page",
		model.FromCharacter: "character", model.FromStartMargin: "leftMargin", model.FromEndMargin: "rightMargin"}
	fromDown = [...]string{model.FromText: "paragraph", model.FromMargin: "margin", model.FromPage: "page",
		model.FromCharacter: "line", model.FromStartMargin: "topMargin", model.FromEndMargin: "bottomMargin"}
)

// froms are what a drawing is placed from by the relativeFrom of its
// positions; Word's inside and outside margins are those of its start and
// its end on a page of its own.
var froms = map[string]model.PlaceFrom{
	"column": model.FromText, "paragraph": model.FromText, "margin": model.FromMargin, "page": model.FromPage,
	"character": model.FromCharacter, "line": model.FromCharacter,
	"leftMargin": model.FromStartMargin, "topMargin": model.FromStartMargin, "insideMargin": model.FromStartMargin,
	"rightMargin": model.FromEndMargin, "bottomMargin": model.FromEndMargin, "outsideMargin": model.FromEndMargin,
}

// The wp:align of positions, across and down, by how a drawing is placed.
var (
	alignAcross = [...]string{model.PlaceStart: "left", model.PlaceCenter: "center", model.PlaceEnd: "right",
		model.PlaceInside: "inside", model.PlaceOutside: "outside"}
	alignDown = [...]string{model.PlaceStart: "top", model.PlaceCenter: "center", model.PlaceEnd: "bottom",
		model.PlaceInside: "inside", model.PlaceOutside: "outside"}
)

// placeAligns are how a drawing is placed by the wp:align of its positions.
var placeAligns = map[string]model.PlaceAlign{
	"left": model.PlaceStart, "top": model.PlaceStart, "center": model.PlaceCenter,
	"right": model.PlaceEnd, "bottom": model.PlaceEnd, "inside": model.PlaceInside, "outside": model.PlaceOutside,
}

// writePosition writes the wp:positionH or wp:positionV, element, of the
// placement p of a drawing along one axis, at offset or aligned; across
// tells which axis.
func writePosition(x *xmlx.Writer, element string, p model.Placement, offset int64, across bool) {
	from, align := fromDown, alignDown
	if across {
		from, align = fromAcross, alignAcross
	}
	x.Start(element)
	x.Attr("relativeFrom", from[p.From])
	if p.Align == model.PlaceOffset {
		x.Raw(`<wp:posOffset>` + strconv.FormatInt(offset, 10) + `</wp:posOffset>`)
	} else {
		x.Raw(`<wp:align>` + align[p.Align] + `</wp:align>`)
	}
	x.End()
}

// readPosition reads the wp:positionH or wp:positionV se into p and
// offset: what from, and its offset or its alignment.
func readPosition(x *xmlx.Reader, se xml.StartElement, p *model.Placement, offset *int64) error {
	p.From = froms[attrNS(se, "relativeFrom")]
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case wp("posOffset"):
			text, err := x.Text()
			*offset, _ = strconv.ParseInt(strings.TrimSpace(text), 10, 64)
			p.Align = model.PlaceOffset
			return err
		case wp("align"):
			text, err := x.Text()
			p.Align = placeAligns[strings.TrimSpace(text)]
			return err
		}
		return nil
	})
}
