package pptx

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The names PowerPoint gives the shapes it adds, before their number.
var shapeNames = [...]string{
	model.TextBoxShape: "TextBox", model.RectangleShape: "Rectangle",
	model.EllipseShape: "Oval", model.LineShape: "Straight Connector", model.PictureShape: "Picture",
}

// writeShape writes sh, of shape ID id: a line as a connector, the others
// as shapes holding their text, wrapped in their frame; that of a text box
// from its top, that of the others white and centered both ways.
func writeShape(x *xmlx.Writer, sh *model.Shape, id int, links map[string]string) {
	name := shapeNames[sh.Kind] + " " + strconv.Itoa(id-1)
	if sh.Kind == model.LineShape {
		x.Start("p:cxnSp")
		x.Start("p:nvCxnSpPr")
		writeNonVisual(x, id, name, sh.Alt)
		x.Start("p:cNvCxnSpPr")
		x.End()
		x.Start("p:nvPr")
		x.End()
		x.End()
		dml.WriteShapeProperties(x, "p:spPr", sh)
		x.End()
		return
	}
	x.Start("p:sp")
	x.Start("p:nvSpPr")
	writeNonVisual(x, id, name, sh.Alt)
	x.Start("p:cNvSpPr")
	if sh.Kind == model.TextBoxShape {
		x.Attr("txBox", "1")
	}
	x.End()
	x.Start("p:nvPr")
	x.End()
	x.End()
	dml.WriteShapeProperties(x, "p:spPr", sh)
	x.Start("p:txBody")
	x.Start("a:bodyPr")
	x.Attr("wrap", "square")
	x.Attr("rtlCol", "0")
	if sh.Kind != model.TextBoxShape {
		x.Attr("anchor", "ctr")
	}
	x.Raw(`<a:noAutofit/>`)
	x.End()
	if sh.Kind == model.TextBoxShape {
		x.Raw(`<a:lstStyle/>`)
	} else {
		// As PowerPoint makes shapes: their text white and centered,
		// which the paragraphs and runs may change.
		x.Raw(`<a:lstStyle><a:lvl1pPr algn="ctr"><a:defRPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle>`)
	}
	for _, p := range sh.Paragraphs {
		dml.WriteParagraph(x, p, links)
	}
	if len(sh.Paragraphs) == 0 {
		x.Start("a:p") // a text body holds a paragraph at least
		x.End()
	}
	x.End()
	x.End()
}

// writeNonVisual writes p:cNvPr: the ID and the name of a shape, and its
// alternative text.
func writeNonVisual(x *xmlx.Writer, id int, name, alt string) {
	x.Start("p:cNvPr")
	x.AttrInt("id", int64(id))
	x.Attr("name", name)
	if alt != "" {
		x.Attr("descr", alt)
	}
	x.End()
}
