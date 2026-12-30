package kells

import (
	"fmt"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// cellPoint returns the top left corner of the cell ref.
func cellPoint(ref string) (model.CellPoint, error) {
	row, col, err := parseCellRef(ref)
	return model.CellPoint{Col: col, Row: row}, err
}

// cellCorners returns the corners of the cells of rng, one cell, such as
// "B2", or a rectangle given by two of them, such as "B2:D5": the top left
// corner of its first cell and the bottom right corner of its last, which
// is the top left corner of the cell after it.
func cellCorners(rng string) (from, to model.CellPoint, err error) {
	first, last, isRange := strings.Cut(rng, ":")
	if from, err = cellPoint(first); err != nil {
		return from, to, err
	}
	to = from
	if isRange {
		if to, err = cellPoint(last); err != nil {
			return from, to, err
		}
	}
	from, to = model.CellPoint{Col: min(from.Col, to.Col), Row: min(from.Row, to.Row)},
		model.CellPoint{Col: max(from.Col, to.Col) + 1, Row: max(from.Row, to.Row) + 1}
	return from, to, nil
}

// placeCells places a drawing of a sheet, of a frame just set, over the
// cells under its frame.
func (sh *Shape) placeCells() {
	if sh.sheet != nil && sh.group == nil {
		c := &sh.model.Cells
		c.From, c.To = sh.sheet.CornersOf(sh.model.Frame)
	}
}

// placeFrame gives a drawing of a sheet the frame its cells give it now, a
// group sizing its shapes with it.
func (sh *Shape) placeFrame() {
	if sh.sheet == nil || sh.group != nil {
		return
	}
	if f := sh.sheet.FrameOf(sh.model); f != sh.model.Frame {
		sh.model.SetFrame(f)
	}
}

// shape returns sh, a drawing of the sheet out of its groups.
func (s *Sheet) shape(sh *model.Shape) *Shape {
	return &Shape{themed: s.themed(), model: sh, sheet: s.model, in: &s.model.Drawings}
}

func (s *Sheet) themed() themed { return themed{file: &s.book.File} }

// addDrawing adds sh at the front of the drawings of the sheet.
func (s *Sheet) addDrawing(sh *model.Shape) *Shape {
	s.model.Drawings = append(s.model.Drawings, sh)
	return s.shape(sh)
}

// AddPicture adds a picture, PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or
// PICT, in front of the other drawings of the sheet, its top left corner at
// that of the cell ref, of its own size, 96 pixels an inch, as Excel adds
// one: it moves with its cell, keeping its size when the cells change
// theirs.
func (s *Sheet) AddPicture(ref string, picture []byte) (*Shape, error) {
	from, err := cellPoint(ref)
	if err != nil {
		return nil, err
	}
	pic, err := decodePicture(picture)
	if err != nil {
		return nil, err
	}
	sh := &model.Shape{Kind: model.PictureShape, Picture: pic, Frame: modelRect(pictureFrame(Rect{}, pic))}
	sh.Cells = model.CellAnchor{From: from, Move: model.MoveOnly}
	sh.Frame = s.model.FrameOf(sh)
	_, sh.Cells.To = s.model.CornersOf(sh.Frame)
	return s.addDrawing(sh), nil
}

// AddLinkedPicture adds a picture kept out of the file, at target, a URL
// or a path, relative to the file or full, over the cells of rng, as AddShape
// adds a shape: kells cannot take its size from a picture it does not read.
// Office suites show it when they find it; Save writes a full path in an xlsx
// file. It fails for an empty target.
func (s *Sheet) AddLinkedPicture(rng, target string) (*Shape, error) {
	if err := checkTarget(target); err != nil {
		return nil, err
	}
	from, to, err := cellCorners(rng)
	if err != nil {
		return nil, err
	}
	return s.addDrawing(&model.Shape{Kind: model.PictureShape, PictureLink: target, Cells: model.CellAnchor{From: from, To: to}}), nil
}

// AddShape adds a shape of kind over the cells of rng, one cell, such as
// "B2", or a rectangle given by two of them, such as "B2:D5", in front of
// the other drawings of the sheet, as Excel adds one: a rectangle, an
// ellipse or another shape of a preset geometry, filled in the first accent
// color of the theme, blue at first, with a darker outline, their text white
// and centered; a text box, in the first background color of the theme, white
// at first, with a black outline; or a line across the cells, from their top
// left to their bottom right. It moves with its cells and keeps their size as
// they change theirs. A kind kells does not know adds a rectangle, as do
// Picture and TableFrame.
func (s *Sheet) AddShape(kind ShapeKind, rng string) (*Shape, error) {
	from, to, err := cellCorners(rng)
	if err != nil {
		return nil, err
	}
	sh := newDrawing(kind, Rect{}, s.book.Theme)
	sh.Cells = model.CellAnchor{From: from, To: to}
	return s.addDrawing(sh), nil
}

// AddTextBox adds a text box over the cells of rng, holding text, one
// paragraph per line, as AddShape adds it.
func (s *Sheet) AddTextBox(rng, text string) (*Shape, error) {
	sh, err := s.AddShape(TextBox, rng)
	if err == nil {
		sh.model.Paragraphs = textLines(text)
	}
	return sh, err
}

// AddLine adds a straight line from the top left corner of the cell from
// to that of the cell to, in front of the other drawings of the sheet, as
// AddShape adds it.
func (s *Sheet) AddLine(from, to string) (*Shape, error) {
	start, err := cellPoint(from)
	if err != nil {
		return nil, err
	}
	end, err := cellPoint(to)
	if err != nil {
		return nil, err
	}
	sh := newShape(Line, Rect{}, s.book.Theme)
	sh.Cells = model.CellAnchor{
		From: model.CellPoint{Col: min(start.Col, end.Col), Row: min(start.Row, end.Row)},
		To:   model.CellPoint{Col: max(start.Col, end.Col), Row: max(start.Row, end.Row)},
	}
	sh.FlipH, sh.FlipV = end.Col < start.Col, end.Row < start.Row
	return s.addDrawing(sh), nil
}

// Shapes returns the drawings of the sheet, its pictures and its shapes,
// from back to front.
func (s *Sheet) Shapes() []*Shape {
	shapes := make([]*Shape, len(s.model.Drawings))
	for i, sh := range s.model.Drawings {
		shapes[i] = s.shape(sh)
	}
	return shapes
}

// RemoveShape removes the drawing sh from the sheet. It fails for a shape
// of another sheet, of a slide or of a document.
func (s *Sheet) RemoveShape(sh *Shape) error {
	i := -1
	if sh != nil {
		i = slices.Index(s.model.Drawings, sh.model)
	}
	if i < 0 {
		return fmt.Errorf("kells: not a drawing of sheet %q", s.model.Name)
	}
	s.model.Drawings = slices.Delete(s.model.Drawings, i, i+1)
	return nil
}

// Cells returns the cells of the corners of a drawing of a sheet: from,
// the cell of its top left corner, and to, that of its bottom right, which
// is the cell after those it covers when the corner is at its edge, as
// "D2" and "G7" for a shape over D2:F6. It returns "" for the shapes of
// slides and documents, and for those of groups.
func (sh *Shape) Cells() (from, to string) {
	if sh.sheet == nil || sh.group != nil {
		return "", ""
	}
	c := sh.model.Cells
	return cellRef(c.From.Row, c.From.Col), cellRef(c.To.Row, c.To.Col)
}

// SetCells places a drawing of a sheet over the cells of rng, one cell,
// such as "B2", or a rectangle given by two of them, such as "B2:D5": it
// moves with them and keeps their size as they change theirs, a picture
// too, and a group sizes its shapes with it. It fails for the shapes of
// slides and documents, and for those of groups, which their group places.
func (sh *Shape) SetCells(rng string) error {
	if sh.sheet == nil || sh.group != nil {
		return fmt.Errorf("kells: cells for the %v of a slide, a document or a group", sh.Kind())
	}
	from, to, err := cellCorners(rng)
	if err != nil {
		return err
	}
	sh.model.Cells = model.CellAnchor{From: from, To: to}
	sh.placeFrame()
	return nil
}
