package ods

import (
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
}

// drawingsOf gathers what the drawings of sheets need.
func drawingsOf(sheets []*model.Sheet) *drawings {
	d := &drawings{graphics: odf.NewGraphics("", false), text: odf.NewStyles(""), pictures: &odf.Pictures{Base: "image"},
		z: map[*model.Shape]int{}}
	for _, sh := range sheets {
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
// column, and those placed on the sheet, which keep their place.
func anchorsOf(sh *model.Sheet) (map[int]map[int][]*model.Shape, []*model.Shape) {
	inCells := map[int]map[int][]*model.Shape{}
	var fixed []*model.Shape
	for _, s := range sh.Drawings {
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
				moved.Frame.X += s.Frame.X
				moved.Frame.Y += s.Frame.Y
				d.writeShape(x, &moved, nil, depth+1)
			}
		}
		x.End()
		return
	case model.PictureShape:
	default:
		odf.WriteShape(x, s, d.graphics.Name(s), place, nil, true, odf.DrawUnit, func(p *model.Paragraph) {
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
