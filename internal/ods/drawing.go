package ods

import (
	"maps"
	"strconv"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The width of the columns of no width of their own, which LibreOffice
// gives them, 1280 twips, and the height of the rows, those of Calibri of
// 11 points, which the cells of kells are written in.
const (
	columnWidth = 812800
	rowHeight   = model.ExcelRowHeight
)

// drawings are what the drawings of the sheets of a workbook need: the
// graphic styles of their shapes, the styles of their text and their
// pictures.
type drawings struct {
	graphics *odf.Graphics
	text     *odf.Styles
	pictures *odf.Pictures
	// z gives each drawing its draw:z-index, its place among those of its
	// sheet, back to front, which the order of the cells it is written in
	// does not tell.
	z     map[*model.Shape]int
	count int // the drawings of the workbook
	// ids gives the shapes connectors join the IDs they join them by.
	ids map[*model.Shape]string
}

// drawingsOf gathers what the drawings of sheets, of a workbook of theme t,
// need.
func drawingsOf(t *model.Theme, sheets []*model.Sheet) *drawings {
	d := &drawings{text: odf.NewStyles(t, ""), pictures: &odf.Pictures{Base: "image"},
		z: map[*model.Shape]int{}, ids: map[*model.Shape]string{}}
	d.graphics = odf.NewGraphics(t, "", false, d.pictures)
	for i, sh := range sheets {
		maps.Copy(d.ids, odf.ConnectionIDs(sh.Drawings, "t"+strconv.Itoa(i+1)+"c"))
		for i, s := range sh.Drawings {
			d.z[s] = i
			d.count++
		}
		for s := range model.AllShapes(sh.Drawings) {
			d.graphics.Add(s)
			if s.Picture != nil {
				d.pictures.Name(s.Picture)
			}
			for _, p := range s.Paragraphs {
				d.text.Add(model.ShapeParagraph(s, p))
			}
		}
	}
	return d
}

// moved gives copy, the shape s moved to where it is written, the ID of
// s, which connectors join it by.
func (d *drawings) moved(s, copy *model.Shape) {
	if id, ok := d.ids[s]; ok {
		d.ids[copy] = id
	}
}

// addFonts adds to fonts those of the text of the drawings of sheets.
func (d *drawings) addFonts(sheets []*model.Sheet, fonts *odf.Fonts) {
	for _, sh := range sheets {
		for s := range model.AllShapes(sh.Drawings) {
			for _, p := range s.Paragraphs {
				for _, r := range model.ShapeParagraph(s, p).Runs {
					fonts.Add(r.Format)
				}
			}
		}
	}
}

// anchorsOf returns the drawings of sh placed in its cells, by row and by
// column, and those placed on the sheet, which keep their place. A turned
// line is placed unturned, as ODF draws lines, by its ends.
func (d *drawings) anchorsOf(sh *model.Sheet) (map[int]map[int][]*model.Shape, []*model.Shape) {
	inCells := map[int]map[int][]*model.Shape{}
	var fixed []*model.Shape
	for _, s := range sh.Drawings {
		if s.Kind == model.LineShape && s.Rotation != 0 && s.Cells.Move != model.Fixed {
			s = d.unturned(sh, s)
		}
		if s.Cells.Move == model.Fixed {
			fixed = append(fixed, s)
			continue
		}
		f := s.Cells.From
		if inCells[f.Row] == nil {
			inCells[f.Row] = map[int][]*model.Shape{}
		}
		inCells[f.Row][f.Col] = append(inCells[f.Row][f.Col], s)
	}
	return inCells, fixed
}

// unturned returns a copy of the turned line s of the sheet sh, unturned,
// over the cells its ends span, mirrored to run between them: turned on
// the frame its cells give with the sizes of Excel, as kells places its
// drawings.
func (d *drawings) unturned(sh *model.Sheet, s *model.Shape) *model.Shape {
	const columnWidth, rowHeight = model.ExcelColumnWidth, model.ExcelRowHeight
	c := s.Cells
	x0, y0 := sh.Place(c.From, columnWidth, rowHeight)
	x1, y1 := sh.Place(c.To, columnWidth, rowHeight)
	if c.Move == model.MoveOnly {
		x1, y1 = x0+s.Frame.Width, y0+s.Frame.Height
	}
	on := *s
	on.Frame = model.Rect{X: x0, Y: y0, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
	ax, ay, bx, by := odf.LinePoints(&on)
	out := *s
	out.Rotation, out.FlipH, out.FlipV = 0, bx < ax, by < ay
	out.Frame = model.Rect{X: min(ax, bx), Y: min(ay, by), Width: max(ax, bx) - min(ax, bx), Height: max(ay, by) - min(ay, by)}
	out.Cells.From = sh.PointAt(out.Frame.X, out.Frame.Y, columnWidth, rowHeight)
	out.Cells.To = sh.PointAt(out.Frame.X+out.Frame.Width, out.Frame.Y+out.Frame.Height, columnWidth, rowHeight)
	d.z[&out] = d.z[s]
	d.moved(s, &out)
	return &out
}

// write writes the drawing s of the sheet sh: in its first cell, from its
// top left corner, up to the point of its last cell when it changes size
// with its cells, as LibreOffice places them, or else on the sheet, from
// its top left corner.
func (d *drawings) write(x *xmlx.Writer, sh *model.Sheet, s *model.Shape) {
	c := s.Cells
	x0, y0 := sh.Place(c.From, columnWidth, rowHeight)
	x1, y1 := sh.Place(c.To, columnWidth, rowHeight)
	if c.Move == model.MoveOnly {
		x1, y1 = x0+s.Frame.Width, y0+s.Frame.Height
	}
	at := *s
	d.moved(s, &at)
	at.Frame = model.Rect{X: c.From.X, Y: c.From.Y, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
	if c.Move == model.Fixed {
		at.Frame.X, at.Frame.Y = x0, y0
	}
	z := d.z[s]
	place := func() {
		if c.Move == model.MoveAndResize {
			x.Attr("table:end-cell-address", formula.QuoteSheet(sh.Name)+"."+cellName(c.To.Row, c.To.Col))
			x.Attr("table:end-x", odf.Length(c.To.X))
			x.Attr("table:end-y", odf.Length(c.To.Y))
		}
		x.AttrInt("draw:z-index", int64(z))
	}
	d.writeShape(x, &at, place, 0)
}

// writeShape writes s at its frame, place writing the attributes that
// place a drawing of the sheet: a group as a draw:g of its shapes, at
// their frames from its top left corner, a picture in a frame, the others
// as odf.WriteShape writes them.
func (d *drawings) writeShape(x *xmlx.Writer, s *model.Shape, place func(), depth int) {
	if place == nil {
		place = func() {}
	}
	if odf.StartLink(x, s) {
		defer x.End()
	}
	switch s.Kind {
	case model.GroupShape:
		x.Start("draw:g")
		x.Attr("draw:style-name", d.graphics.Name(s))
		place()
		odf.WriteDesc(x, s)
		if depth < model.MaxGroupDepth {
			for _, m := range s.Shapes {
				moved := *m
				d.moved(m, &moved)
				moved.Frame.X += s.Frame.X
				moved.Frame.Y += s.Frame.Y
				d.writeShape(x, &moved, nil, depth+1)
			}
		}
		x.End()
		return
	case model.PictureShape:
	default:
		odf.WriteShape(x, s, d.graphics.Name(s), place, nil, true, odf.DrawUnit, d.ids, func(p *model.Paragraph) {
			x.Start("text:p")
			if name := d.text.Paragraph(p); name != "" {
				x.Attr("text:style-name", name)
			}
			d.text.WriteRuns(x, p.Runs)
			x.End()
		})
		return
	}
	href := d.pictures.Href(s)
	if href == "" {
		return
	}
	x.Start("draw:frame")
	x.Attr("draw:style-name", d.graphics.Name(s))
	place()
	odf.WriteID(x, s, d.ids)
	f := s.Frame
	odf.WritePosition(x, f, odf.PictureRotation(s))
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Start("draw:image")
	x.Attr("xlink:href", href)
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:show", "embed")
	x.Attr("xlink:actuate", "onLoad")
	x.End()
	odf.WriteDesc(x, s)
	x.End()
}

// cellName returns the name of the cell at row and col, from 0: A1...
func cellName(row, col int) string {
	var letters [4]byte
	i := len(letters)
	for col++; col > 0; col = (col - 1) / 26 {
		i--
		letters[i] = byte('A' + (col-1)%26)
	}
	return string(letters[i:]) + strconv.Itoa(row+1)
}
