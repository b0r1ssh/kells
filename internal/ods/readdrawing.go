package ods

import (
	"cmp"
	"encoding/xml"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// readDrawing reads a drawing of a sheet, se: a picture in a frame, held
// or linked, or a text box, a rectangle, an ellipse or a line, with the
// outline, the fill and the arrowheads of its graphic style and its
// paragraphs, plain; nil for another element, or a frame of something else,
// such as a chart. Its frame is where se places it, from the top left of
// its cell or of the sheet.
func (r *reader) readDrawing(x *xmlx.Reader, se xml.StartElement) (*model.Shape, error) {
	return r.readShape(x, se, 0)
}

// readShape reads the drawing se at depth among groups: a draw:g as a
// group of its shapes, from its top left corner, with its description,
// the others as readDrawing reads them.
func (r *reader) readShape(x *xmlx.Reader, se xml.StartElement, depth int) (*model.Shape, error) {
	if se.Name == name(odf.NSDraw, "a") {
		// The shape a click on which opens its link.
		href := odf.Unhref(strings.TrimSpace(attr(se, odf.NSXLink, "href")))
		var linked *model.Shape
		err := x.Children(func(se xml.StartElement) error {
			if linked != nil {
				return nil
			}
			var err error
			linked, err = r.readShape(x, se, depth)
			return err
		})
		if linked != nil && linked.Action.Kind == model.NoAction && href != "" {
			linked.Action = model.Action{Kind: model.LinkAction, Target: href}
		}
		return linked, err
	}
	if se.Name == name(odf.NSDraw, "g") {
		if depth >= model.MaxGroupDepth {
			return nil, nil
		}
		var members []*model.Shape
		alt := ""
		err := x.Children(func(se xml.StartElement) error {
			if se.Name == name(odf.NSSVG, "desc") {
				t, err := x.Text()
				alt = strings.TrimSpace(t)
				return err
			}
			sh, err := r.readShape(x, se, depth+1)
			if sh != nil {
				members = append(members, sh)
			}
			return err
		})
		if len(members) == 0 {
			return nil, err
		}
		g := model.GroupOf(members)
		g.Alt = alt
		return g, err
	}
	kind, ok := odf.ShapeKinds[se.Name]
	if !ok {
		return nil, nil
	}
	look := r.graphics.Look(attr(se, odf.NSDraw, "style-name"))
	s, textBox, err := odf.ReadShape(x, se, kind,
		func(sh *model.Shape, se xml.StartElement) error { return readShapeText(x, sh, se) },
		func(sh *model.Shape, se xml.StartElement) error { return odf.ReadImage(r.zr, sh, se) })
	if err != nil {
		return nil, err
	}
	r.conns.Read(se, s)
	switch {
	case s.Kind == model.PictureShape:
		s.Paragraphs = nil
		if look.HasBorder {
			s.HasLine, s.Line, s.LineWidth = true, look.Border.Color, look.BorderWidth
		}
		look.Apply(s)
		s.HasFill = false
	case kind == model.TextBoxShape && !textBox:
		return nil, nil
	default:
		look.Apply(s)
		model.SettleText(s)
		align, color := look.Text(s, model.Filling{})
		for _, p := range s.Paragraphs {
			model.SettleParagraph(s, p, align, color)
		}
		if s.Kind == model.LineShape {
			s.Paragraphs = nil
		}
	}
	return s, nil
}

// readShapeText reads the paragraphs of the shape sh that se holds, plain:
// those of a text box or a list, or one paragraph.
func readShapeText(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	if se.Name == name(odf.NSText, "p") || se.Name == name(odf.NSText, "h") {
		line, link, err := readLine(x)
		p := &model.Paragraph{}
		if line != "" {
			p.Runs = []model.Run{{Text: line, Link: link}}
		}
		sh.Paragraphs = append(sh.Paragraphs, p)
		return err
	}
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSText, "p"), name(odf.NSText, "h"), name(odf.NSText, "list"), name(odf.NSText, "list-item"):
			return readShapeText(x, sh, se)
		}
		return nil
	})
}

// order keeps the draw:z-index of the drawing s, read from se, which
// places it among the others, back to front.
func (t *table) order(s *model.Shape, se xml.StartElement) {
	z, err := strconv.Atoi(attr(se, odf.NSDraw, "z-index"))
	if err != nil {
		return
	}
	if t.z == nil {
		t.z = map[*model.Shape]int{}
	}
	t.z[s] = z
}

// settleDrawings orders the drawings of a sheet sh, read in the order of
// their cells, by their draw:z-index z, those of none in front, and gives
// the drawings placed, read, the cells of their corners: of both for those
// placed on the sheet, of the last for those that keep their size, as the
// sizes of sh place them.
func settleDrawings(sh *model.Sheet, placed []*model.Shape, z map[*model.Shape]int) {
	if len(z) > 0 {
		slices.SortStableFunc(sh.Drawings, func(a, b *model.Shape) int {
			za, oka := z[a]
			zb, okb := z[b]
			switch {
			case oka && okb:
				return cmp.Compare(za, zb)
			case oka:
				return -1
			case okb:
				return 1
			}
			return 0
		})
	}
	for _, s := range placed {
		c := &s.Cells
		f := s.Frame
		if c.Move == model.Fixed {
			c.From = sh.PointAt(f.X, f.Y, columnWidth, rowHeight)
		}
		x0, y0 := sh.Place(c.From, columnWidth, rowHeight)
		c.To = sh.PointAt(x0+f.Width, y0+f.Height, columnWidth, rowHeight)
	}
}

// parseCellName returns the cell of an address such as Sheet1.B2 or
// 'My sheet'.$B$2, from 0; false for another.
func parseCellName(addr string) (model.CellPoint, bool) {
	ref := addr[strings.LastIndexByte(addr, '.')+1:]
	ref = strings.ReplaceAll(ref, "$", "")
	i := 0
	col := 0
	for i < len(ref) && i < 4 {
		c := ref[i] | 0x20
		if c < 'a' || c > 'z' {
			break
		}
		col = col*26 + int(c-'a'+1)
		i++
	}
	row, err := strconv.Atoi(ref[i:])
	if i == 0 || err != nil || row < 1 || row > maxRows || col > maxColumns {
		return model.CellPoint{}, false
	}
	return model.CellPoint{Col: col - 1, Row: row - 1}, true
}
