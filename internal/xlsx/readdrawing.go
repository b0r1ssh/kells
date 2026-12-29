package xlsx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsXDR      = "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"
	relDrawing = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing"
)

// modeledKey is the key of the fragment that lists the anchors of the
// drawing of a sheet read into its drawings, by their places among the
// children of the drawing, which the writer leaves out of those it keeps.
const modeledKey = "drawing@modeled"

func xdr(local string) xml.Name { return xml.Name{Space: nsXDR, Local: local} }

// readDrawing reads the drawing part called part of the sheet sh: the
// pictures and the shapes of its anchors kells models, into the drawings
// of sh, and their places among the children of the drawing. The other
// anchors, of charts, groups or objects, stay in the part, which the sheet
// keeps.
func (r *reader) readDrawing(part string, sh *model.Sheet) ([]int, error) {
	rels, err := opc.ReadRels(r.zr, part)
	if err != nil {
		return nil, err
	}
	byID := map[string]opc.Rel{}
	for _, rel := range rels {
		if !rel.External && !strings.HasPrefix(rel.Target, "#") { // a place in the workbook stays as it is
			rel.Target = opc.Resolve(part, rel.Target)
		}
		byID[rel.ID] = rel
	}
	r.drawingRels = byID
	text := dml.TextReader{Theme: r.theme, Link: func(id string) string {
		if rel, ok := byID[id]; ok && rel.External && rel.Type == opc.RelHyperlink {
			return rel.Target
		}
		return ""
	}}
	var modeled []int
	i := -1
	err = opc.ReadXML(r.zr, part, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			i++
			var cells model.CellAnchor
			switch se.Name {
			case xdr("twoCellAnchor"):
				switch attr(se, "editAs") {
				case "oneCell":
					cells.Move = model.MoveOnly
				case "absolute":
					cells.Move = model.Fixed
				}
			case xdr("oneCellAnchor"):
				cells.Move = model.MoveOnly
			case xdr("absoluteAnchor"):
				cells.Move = model.Fixed
			default:
				return nil // an mc:AlternateContent or another
			}
			var s *model.Shape
			var pos, ext [2]int64
			err := x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case xdr("from"), xdr("to"):
					p, err := readCellPoint(x)
					if se.Name == xdr("from") {
						cells.From = p
					} else {
						cells.To = p
					}
					return err
				case xdr("pos"):
					pos = [2]int64{number(se, "x"), number(se, "y")}
				case xdr("ext"):
					ext = [2]int64{max(number(se, "cx"), 0), max(number(se, "cy"), 0)}
				case xdr("sp"), xdr("cxnSp"):
					var err error
					s, err = r.readShape(x, se.Name == xdr("cxnSp"), text)
					return err
				case xdr("pic"):
					var err error
					s, err = r.readPicture(x, byID)
					return err
				case xdr("grpSp"):
					var err error
					s, err = r.readGroup(x, byID, text, 0)
					return err
				}
				return nil
			})
			if err != nil || s == nil {
				return err
			}
			switch se.Name {
			case xdr("twoCellAnchor"):
				// The frame from the cells, which some writers give no
				// other: POI writes a frame of no size for its pictures.
				x0, y0 := sh.Place(cells.From, model.ExcelColumnWidth, model.ExcelRowHeight)
				x1, y1 := sh.Place(cells.To, model.ExcelColumnWidth, model.ExcelRowHeight)
				s.Frame = model.Rect{X: x0, Y: y0, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
			case xdr("oneCellAnchor"):
				x0, y0 := sh.Place(cells.From, model.ExcelColumnWidth, model.ExcelRowHeight)
				s.Frame = model.Rect{X: x0, Y: y0, Width: ext[0], Height: ext[1]}
				cells.To = sh.PointAt(x0+ext[0], y0+ext[1], model.ExcelColumnWidth, model.ExcelRowHeight)
			case xdr("absoluteAnchor"):
				s.Frame = model.Rect{X: pos[0], Y: pos[1], Width: ext[0], Height: ext[1]}
				cells.From = sh.PointAt(pos[0], pos[1], model.ExcelColumnWidth, model.ExcelRowHeight)
				cells.To = sh.PointAt(pos[0]+ext[0], pos[1]+ext[1], model.ExcelColumnWidth, model.ExcelRowHeight)
			}
			if model.TurnsBox(s.Rotation) {
				// Anchored by the box it covers, turned about a quarter
				// turn, as Excel anchors it: its frame is that box turned.
				f := model.SwapBox(s.Frame)
				s.Frame = f
				cells.From = sh.PointAt(f.X, f.Y, model.ExcelColumnWidth, model.ExcelRowHeight)
				cells.To = sh.PointAt(f.X+f.Width, f.Y+f.Height, model.ExcelColumnWidth, model.ExcelRowHeight)
			}
			s.Cells = cells
			sh.Drawings = append(sh.Drawings, s)
			modeled = append(modeled, i)
			return nil
		})
	})
	r.conns.Resolve()
	return modeled, err
}

// number returns the attribute local of se as an integer, 0 for none.
func number(se xml.StartElement, local string) int64 {
	v, _ := strconv.ParseInt(attr(se, local), 10, 64)
	return v
}

// readCellPoint reads an xdr:from or an xdr:to: a cell and the offset into
// it.
func readCellPoint(x *xmlx.Reader) (model.CellPoint, error) {
	var p model.CellPoint
	err := x.Children(func(se xml.StartElement) error {
		t, err := x.Text()
		v, _ := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		switch se.Name {
		case xdr("col"):
			p.Col = int(min(max(v, 0), model.MaxColumns-1))
		case xdr("row"):
			p.Row = int(min(max(v, 0), model.MaxRows-1))
		case xdr("colOff"):
			p.X = max(v, 0)
		case xdr("rowOff"):
			p.Y = max(v, 0)
		}
		return err
	})
	return p, err
}

// readShape reads an xdr:sp, or an xdr:cxnSp when connector: its kind, its
// frame, its fill and its outline, from its properties or the style of the
// theme, its arrowheads, its alternative text and its paragraphs.
func (r *reader) readShape(x *xmlx.Reader, connector bool, text dml.TextReader) (*model.Shape, error) {
	sh := &model.Shape{}
	look := dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: r.drawingRels}, GroupFill: r.groupFill}
	textBox := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case xdr("nvSpPr"), xdr("nvCxnSpPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case xdr("cNvPr"):
					return r.readNonVisual(x, se, sh)
				case xdr("cNvSpPr"):
					textBox = on(attr(se, "txBox"))
				case xdr("cNvCxnSpPr"):
					return r.conns.ReadEnds(x, sh)
				}
				return nil
			})
		case xdr("spPr"):
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		case xdr("style"):
			return dml.ReadStyle(x, &look, r.theme)
		case xdr("txBody"):
			return text.ReadTextBody(x, sh, &look)
		}
		return nil
	})
	look.SetKind(sh, connector, textBox)
	model.SettleText(sh)
	look.Apply(sh, r.theme)
	if sh.Kind == model.LineShape {
		sh.HasFill, sh.Fill, sh.Paragraphs = false, 0, nil
	}
	return sh, err
}

// readNonVisual reads the xdr:cNvPr se of the shape sh: its ID, which
// connectors join it by, its alternative text, and the link a click on it
// opens.
func (r *reader) readNonVisual(x *xmlx.Reader, se xml.StartElement, sh *model.Shape) error {
	sh.Alt = attr(se, "descr")
	r.conns.Shape(attr(se, "id"), sh)
	return x.Children(func(se xml.StartElement) error {
		if se.Name != (xml.Name{Space: opc.NSDrawing, Local: "hlinkClick"}) {
			return nil
		}
		a, _ := dml.ReadClick(se, func(id string) (opc.Rel, bool) {
			rel, ok := r.drawingRels[id]
			return rel, ok
		})
		if a.Kind == model.LinkAction {
			sh.Action = a
		}
		return nil
	})
}

// readGroup reads an xdr:grpSp, at depth among groups: its frame and its
// shapes, from its top left corner, turned and flipped as it is; nil for a
// group of no shape, or of one kells does not read, as a chart, which the
// drawing then keeps as it is.
func (r *reader) readGroup(x *xmlx.Reader, rels map[string]opc.Rel, text dml.TextReader, depth int) (*model.Shape, error) {
	g, outer := &model.Shape{Kind: model.GroupShape}, r.groupFill
	var gs dml.GroupSpace
	whole := depth < model.MaxGroupDepth
	err := x.Children(func(se xml.StartElement) error {
		var sh *model.Shape
		var err error
		switch se.Name {
		case xdr("nvGrpSpPr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == xdr("cNvPr") {
					return r.readNonVisual(x, se, g)
				}
				return nil
			})
		case xdr("grpSpPr"):
			gs, err = dml.ReadGroupProperties(x, r.theme, dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: rels}, GroupFill: outer})
			r.groupFill = gs.Fill
			return err
		case xdr("sp"), xdr("cxnSp"):
			sh, err = r.readShape(x, se.Name == xdr("cxnSp"), text)
		case xdr("pic"):
			sh, err = r.readPicture(x, rels)
		case xdr("grpSp"):
			if whole {
				sh, err = r.readGroup(x, rels, text, depth+1)
			}
		}
		if sh == nil {
			whole = false
		} else {
			g.Shapes = append(g.Shapes, sh)
		}
		return err
	})
	r.groupFill = outer
	if err != nil || !whole || len(g.Shapes) == 0 {
		return nil, err
	}
	gs.Settle(g)
	return g, nil
}

// readPicture reads an xdr:pic: its picture, held in the package or linked
// to by the relationships rels, its frame, its outline and its alternative
// text; nil for a picture of a format kells does not take.
func (r *reader) readPicture(x *xmlx.Reader, rels map[string]opc.Rel) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.PictureShape}
	look := dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: rels}}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case xdr("nvPicPr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == xdr("cNvPr") {
					return r.readNonVisual(x, se, sh)
				}
				return nil
			})
		case xdr("blipFill"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case xml.Name{Space: opc.NSDrawing, Local: "srcRect"}:
					sh.Crop = dml.ReadCrop(se)
					return nil
				case xml.Name{Space: opc.NSDrawing, Local: "blip"}:
				default:
					return nil
				}
				embed, link, transparency := dml.ReadBlip(x, se)
				sh.PictureTransparency = transparency
				if rel, ok := rels[embed]; ok && !rel.External && r.zr.File(rel.Target) != nil {
					data, err := r.zr.ReadFile(rel.Target)
					if err != nil {
						return err
					}
					if pic, err := model.DecodePicture(data); err == nil {
						sh.Picture = pic
					}
				}
				if rel, ok := rels[link]; ok && rel.External && sh.Picture == nil {
					sh.PictureLink = rel.Target
				}
				return nil
			})
		case xdr("spPr"):
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		}
		return nil
	})
	if err != nil || sh.Picture == nil && sh.PictureLink == "" {
		return nil, err
	}
	look.Apply(sh, r.theme)
	sh.HasFill, sh.Fill = false, 0
	return sh, nil
}
