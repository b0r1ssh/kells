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

// readDrawing reads the drawing se of a sheet, at depth among groups, or
// those of the link se, which a click on them opens, and gives each to add
// with its element, which places it.
func (r *reader) readDrawing(x *xmlx.Reader, se xml.StartElement, depth int, add func(s *model.Shape, se xml.StartElement)) error {
	if se.Name == name(odf.NSDraw, "a") {
		href := odf.Unhref(strings.TrimSpace(attr(se, odf.NSXLink, "href")))
		return x.Children(func(se xml.StartElement) error {
			return r.readDrawing(x, se, depth, func(s *model.Shape, se xml.StartElement) {
				s.LinkTo(href)
				add(s, se)
			})
		})
	}
	s, err := r.readShape(x, se, depth)
	if s != nil {
		add(s, se)
	}
	return err
}

// readShape reads the drawing se at depth among groups: a draw:g as a
// group of its shapes, from its top left corner, with its description and
// whether it is hidden, or a picture in a frame, held or linked, a text box, a
// rectangle, an ellipse or a line, with the outline, the fill and the
// arrowheads of its graphic style and its paragraphs; nil for another element,
// or a frame of something else, such as a chart. Its frame is where se places
// it, from the top left of its cell or of the sheet.
func (r *reader) readShape(x *xmlx.Reader, se xml.StartElement, depth int) (*model.Shape, error) {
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
			return r.readDrawing(x, se, depth+1, func(sh *model.Shape, _ xml.StartElement) { members = append(members, sh) })
		})
		if len(members) == 0 {
			return nil, err
		}
		g := model.GroupOf(members)
		g.Alt, g.Hidden = alt, odf.IsHidden(se)
		return g, err
	}
	kind, ok := odf.ShapeKinds[se.Name]
	if !ok {
		return nil, nil
	}
	look := r.graphics.Look(attr(se, odf.NSDraw, "style-name"))
	s, textBox, err := odf.ReadShape(x, se, kind,
		func(sh *model.Shape, se xml.StartElement) error { return r.text.ShapeText(x, sh, se) },
		func(sh *model.Shape, se xml.StartElement) error { return odf.ReadImage(r.zr, sh, se) })
	if err != nil {
		return nil, err
	}
	r.conns.Read(se, s)
	switch {
	case s.Kind == model.PictureShape:
		s.Paragraphs = nil
		look.Apply(s)
	case kind == model.TextBoxShape && !textBox:
		return nil, nil
	default:
		look.Apply(s)
		model.SettleText(s)
		align, color := look.Text(s, model.Filling{})
		for _, p := range s.Paragraphs {
			p.ListLevel = 0 // the level of content of slides only
			model.SettleParagraph(s, p, align, color)
		}
		if s.Kind == model.LineShape {
			s.Paragraphs = nil
		}
	}
	return s, nil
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

// settleDrawings orders the drawings of the sheet sh, read in the order of
// their cells, by their draw:z-index, those of none in front, and gives
// those placed the cells of their corners, as the sizes of sh place them.
func (t *table) settleDrawings(sh *model.Sheet) {
	if len(t.z) > 0 {
		slices.SortStableFunc(sh.Drawings, func(a, b *model.Shape) int {
			za, oka := t.z[a]
			zb, okb := t.z[b]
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
	width := cmp.Or(t.width, model.ExcelColumnWidth)
	// at returns the point of the sheet at x, y: the edge of a cell when it
	// is one but for the thousandth of a centimeter files round lengths to.
	at := func(x, y int64) model.CellPoint {
		const near = model.Centimeter / 1000
		p := sh.PointAt(x+near, y+near, width, model.ExcelRowHeight)
		if p.X -= near; max(p.X, -p.X) < near {
			p.X = 0
		}
		if p.Y -= near; max(p.Y, -p.Y) < near {
			p.Y = 0
		}
		return p
	}
	for _, s := range t.placed {
		f, c := s.Frame, &s.Cells
		if c.Move != model.Fixed {
			x, y := sh.Place(c.From, width, model.ExcelRowHeight)
			f.X, f.Y = f.X+x, f.Y+y
		}
		c.From, c.To = at(f.X, f.Y), at(f.X+f.Width, f.Y+f.Height)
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
