package pptx

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The most columns and the most rows a table read keeps, those PowerPoint
// allows, and the longest length DrawingML has.
const (
	maxColumns = 75
	maxRows    = 75 * 40
	maxLength  = 27273042316900
)

// readPicture reads p:pic: its frame, its picture, held in the file or
// linked to, its outline and its alternative text. A picture in a format
// kells does not take, or missing, is left out.
func (r *reader) readPicture(x *xmlx.Reader) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.PictureShape}
	look := dml.Look{Pictures: dml.Pictures{Zip: r.zr, Rels: r.rels}}
	var embed, link string
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvPicPr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("cNvPr"):
					return r.readNonVisual(x, se, sh)
				case pn("nvPr"):
					return r.readPlaceholderRef(x, sh)
				}
				return nil
			})
		case pn("blipFill"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("blip"):
					embed, link, sh.PictureTransparency = dml.ReadBlip(x, se)
				case an("srcRect"):
					sh.Crop = dml.ReadCrop(se)
				}
				return nil
			})
		case pn("spPr"):
			return dml.ReadShapeProperties(x, sh, &look, r.theme)
		case pn("style"):
			return dml.ReadStyle(x, &look, r.theme)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rel, ok := r.rels[embed]; ok && !rel.External && r.zr.File(rel.Target) != nil {
		data, err := r.zr.ReadFile(rel.Target)
		if err != nil {
			return nil, err
		}
		if pic, err := model.DecodePicture(data); err == nil {
			sh.Picture = pic
		}
	}
	if rel, ok := r.rels[link]; ok && rel.External && sh.Picture == nil {
		sh.PictureLink = rel.Target
	}
	if sh.Picture == nil && sh.PictureLink == "" {
		delete(r.placeholders, sh)
		return nil, nil
	}
	if ph, ok := r.placeholders[sh]; ok {
		ph.framed = look.Framed
		r.placeholders[sh] = ph
	}
	look.Apply(sh, r.theme)
	return sh, nil
}

// readGraphicFrame reads p:graphicFrame: of a table, the table in its
// frame; kells reads no other graphic frames yet, such as charts.
func (r *reader) readGraphicFrame(x *xmlx.Reader) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.TableShape}
	framed := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case pn("nvGraphicFramePr"):
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case pn("cNvPr"):
					return r.readNonVisual(x, se, sh)
				case pn("nvPr"):
					return r.readPlaceholderRef(x, sh)
				}
				return nil
			})
		case pn("xfrm"):
			framed = true
			return x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("off"):
					sh.Frame.X, _ = number(se, "x")
					sh.Frame.Y, _ = number(se, "y")
				case an("ext"):
					w, _ := number(se, "cx")
					h, _ := number(se, "cy")
					sh.Frame.Width, sh.Frame.Height = max(w, 0), max(h, 0)
				}
				return nil
			})
		case an("graphic"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("graphicData") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name != an("tbl") {
						return nil
					}
					t, err := r.readTable(x, &sh.Frame)
					sh.Table = t
					return err
				})
			})
		}
		return nil
	})
	if err != nil || sh.Table == nil {
		delete(r.placeholders, sh)
		return nil, err
	}
	if ph, ok := r.placeholders[sh]; ok {
		ph.framed = framed
		r.placeholders[sh] = ph
	}
	return sh, nil
}

// tableCell is a cell read, with the cells it spans.
type tableCell struct {
	cell          model.TableCell
	rows, columns int
	covered       bool
}

// readTable reads a:tbl: its style, its columns, its rows and its cells, with
// their spans, fills, borders and paragraphs. The widths of columns alike
// across frame are none, as the writer writes them; the others make it as wide
// as they are, and its rows at least as high as they are, as PowerPoint shows
// them.
func (r *reader) readTable(x *xmlx.Reader, frame *model.Rect) (*model.Table, error) {
	length := func(se xml.StartElement, local string) int64 {
		v, _ := number(se, local)
		return min(max(v, 0), maxLength)
	}
	var widths []int64
	var width, height int64
	var rows [][]tableCell
	var props dml.TableProperties
	err := x.Children(func(se xml.StartElement) (err error) {
		switch se.Name {
		case an("tblPr"):
			props, err = r.theme.ReadTableProperties(x, se)
			return err
		case an("tblGrid"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == an("gridCol") && len(widths) < maxColumns {
					w := length(se, "w")
					widths, width = append(widths, w), width+w
				}
				return nil
			})
		case an("tr"):
			if len(rows) == maxRows {
				return nil
			}
			var row []tableCell
			err := x.Children(func(se xml.StartElement) error {
				if se.Name != an("tc") || len(row) == maxColumns {
					return nil
				}
				c, err := r.readCell(x, se)
				row = append(row, c)
				return err
			})
			rows, height = append(rows, row), height+length(se, "h")
			return err
		}
		return nil
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	cols := len(widths)
	for _, row := range rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return nil, nil
	}
	style := r.tables.Find(props.Style)
	t := &model.Table{Cells: make([][]model.TableCell, len(rows))}
	for i, row := range rows {
		t.Cells[i] = make([]model.TableCell, cols)
		for j, c := range row {
			if style == nil {
				c.cell.Outline(dml.UnsetLine)
			}
			t.Cells[i][j] = c.cell
			if c.covered || c.rows <= 1 && c.columns <= 1 {
				continue
			}
			m := model.CellRange{Top: i, Left: j, Bottom: min(i+max(c.rows, 1), len(rows)) - 1, Right: min(j+max(c.columns, 1), cols) - 1}
			overlaps := m.Top == m.Bottom && m.Left == m.Right
			for _, o := range t.Merges {
				overlaps = overlaps || o.Overlaps(m)
			}
			if !overlaps {
				t.Merges = append(t.Merges, m)
			}
		}
	}
	if len(widths) == cols && width > 0 {
		alike := true
		for _, w := range widths {
			alike = alike && w == frame.Width/int64(cols)
		}
		if !alike {
			t.ColumnWidths, frame.Width = widths, width
		}
	}
	frame.Height = max(frame.Height, height)
	shareBorders(t)
	return r.styleTable(t, props, style), nil
}

// shareBorders gives the cells of t, which have their borders as read, those
// that PowerPoint shows. A merged range has those of its first cell all along
// the sides of the table. Two cells show one line all along the side they
// share, and both get it: where it starts, that of the cell above it, or on its
// left, when this one starts there too, or else that of the other. The cells a
// range covers get no other look.
func shareBorders(t *model.Table) {
	spans := model.TableIndex{}.Looks(t)
	cells := make([][]model.TableCell, len(t.Cells))
	for r, row := range t.Cells {
		cells[r] = make([]model.TableCell, len(row))
	}
	for r, row := range t.Cells {
		for c := range row {
			cell, m := &cells[r][c], spans.Span(r, c)
			first := &t.Cells[m.Top][m.Left]
			cell.Paragraphs = row[c].Paragraphs
			if r == m.Top && c == m.Left {
				cell.Fill = first.Fill
			}
			if r == 0 {
				cell.Top = first.Top
			}
			if c == 0 {
				cell.Left = first.Left
			}
			if r == m.Bottom {
				cell.Bottom = first.Bottom
				if r+1 < len(cells) {
					if below := spans.Span(r+1, c); c > m.Left && c == below.Left {
						cell.Bottom = t.Cells[r+1][c].Top
					} else if c > m.Left {
						cell.Bottom = cells[r][c-1].Bottom
					}
					cells[r+1][c].Top = cell.Bottom
				}
			}
			if c == m.Right {
				cell.Right = first.Right
				if c+1 < len(row) {
					if beside := spans.Span(r, c+1); r > m.Top && r == beside.Top {
						cell.Right = row[c+1].Left
					} else if r > m.Top {
						cell.Right = cells[r-1][c].Right
					}
					cells[r][c+1].Left = cell.Right
				}
			}
		}
	}
	t.Cells = cells
}

// styleTable gives t, whose cells have what they set, what props gives it, and
// the style d, nil for none. The presentation has the style as the theme of
// the first slide that uses it shows it: where that of this slide shows
// another look, the cells set it.
func (r *reader) styleTable(t *model.Table, props dml.TableProperties, d *dml.TableStyle) *model.Table {
	var styles model.TableIndex
	if d != nil {
		styles, t.Style, t.Look = d.Index(r.theme), d.Name, props.Look
	}
	styles.Settle(t, model.PartFormat{})
	looks := styles.Looks(t)
	if props.Background.Filled {
		for i, row := range t.Cells {
			for j := range row {
				fill := row[j].Show(looks.Cell(i, j)).Fill
				if f := fill.Over(props.Background); f != fill {
					row[j].Fill = model.Some(f)
				}
			}
		}
	}
	if d == nil {
		return t
	}
	first := d.First(r.theme)
	if first == r.theme {
		return t
	}
	own := r.theme.Model()
	return model.FitSlideTable(t, &own, looks.Cell, d.Index(first).Looks(t).Cell)
}

// readCell reads a:tc, se: its spans, its paragraphs, its borders and its
// fill.
func (r *reader) readCell(x *xmlx.Reader, se xml.StartElement) (tableCell, error) {
	var c tableCell
	if v, ok := number(se, "rowSpan"); ok {
		c.rows = int(min(max(v, 1), maxRows))
	}
	if v, ok := number(se, "gridSpan"); ok {
		c.columns = int(min(max(v, 1), maxColumns))
	}
	c.covered = on(attr(se, "hMerge")) || on(attr(se, "vMerge"))
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("txBody"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("p") {
					return nil
				}
				p, err := r.text().ReadParagraph(x)
				c.cell.Paragraphs = append(c.cell.Paragraphs, p)
				return err
			})
		case an("tcPr"):
			return x.Children(func(se xml.StartElement) error {
				var b *model.Opt[model.Border]
				switch se.Name {
				case an("lnL"):
					b = &c.cell.Left
				case an("lnR"):
					b = &c.cell.Right
				case an("lnT"):
					b = &c.cell.Top
				case an("lnB"):
					b = &c.cell.Bottom
				default:
					if f := r.theme.ReadCellFill(x, se); f.Set {
						c.cell.Fill = f
					}
					return nil
				}
				*b = r.theme.ReadBorder(x, se)
				return nil
			})
		}
		return nil
	})
	if len(c.cell.Paragraphs) == 1 && dml.IsEmpty(c.cell.Paragraphs[0]) {
		c.cell.Paragraphs = nil // the paragraph a text body needs
	}
	return c, err
}
