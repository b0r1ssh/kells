package pptx

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The most columns and the most rows a table read keeps, those PowerPoint
// allows.
const (
	maxColumns = 75
	maxRows    = 75 * 40
)

// readPicture reads p:pic: its frame, its picture, held in the file or
// linked to, its outline and its alternative text. A picture in a format
// kells does not take, or missing, is left out.
func (r *reader) readPicture(x *xmlx.Reader) (*model.Shape, error) {
	sh := &model.Shape{Kind: model.PictureShape}
	var look dml.Look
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
				if se.Name == an("blip") {
					embed, _ = xmlx.Attr(se, opc.NSRelationship, "embed")
					link, _ = xmlx.Attr(se, opc.NSRelationship, "link")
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
	sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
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
					t, err := r.readTable(x, sh.Frame.Width)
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

// readTable reads a:tbl, of a frame width wide: its columns, its rows and
// its cells, with their spans, fills, borders and paragraphs. The widths of
// columns alike across the frame are none, as the writer writes them.
func (r *reader) readTable(x *xmlx.Reader, width int64) (*model.Table, error) {
	var widths []int64
	var rows [][]tableCell
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("tblGrid"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == an("gridCol") && len(widths) < maxColumns {
					w, _ := number(se, "w")
					widths = append(widths, max(w, 0))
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
			rows = append(rows, row)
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
	t := &model.Table{Cells: make([][]model.TableCell, len(rows))}
	for i, row := range rows {
		t.Cells[i] = make([]model.TableCell, cols)
		for j, c := range row {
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
	if len(widths) == cols {
		alike := true
		for _, w := range widths {
			alike = alike && w == width/int64(cols)
		}
		if !alike {
			t.ColumnWidths = widths
		}
	}
	return t, nil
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
				var b *model.Border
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
					if known, fills, col := r.theme.Fill(x, se); known && fills {
						c.cell.Fill = model.Some(col)
					}
					return nil
				}
				return r.readBorder(x, se, b)
			})
		}
		return nil
	})
	if len(c.cell.Paragraphs) == 1 && dml.IsEmpty(c.cell.Paragraphs[0]) {
		c.cell.Paragraphs = nil // the paragraph a text body needs
	}
	return c, err
}

// readBorder reads a:lnL, a:lnR, a:lnT or a:lnB, se, into b: its style,
// from its width, compound and dashes, as the writer writes them, and its
// color. A line without fill is none.
func (r *reader) readBorder(x *xmlx.Reader, se xml.StartElement, b *model.Border) error {
	w, _ := number(se, "w")
	style := model.BorderThick
	switch {
	case attr(se, "cmpd") == "dbl":
		style = model.BorderDouble
	case w <= model.Point:
		style = model.BorderThin
	case w <= 2*model.Point:
		style = model.BorderMedium
	}
	fills := false
	var c model.Color
	err := x.Children(func(se xml.StartElement) error {
		if known, f, col := r.theme.Fill(x, se); known {
			fills, c = f, col
			return nil
		}
		if se.Name == an("prstDash") && style != model.BorderDouble {
			switch attr(se, "val") {
			case "dot", "sysDot":
				style = model.BorderDotted
			case "solid":
			default:
				style = model.BorderDashed
			}
		}
		return nil
	})
	if fills {
		*b = model.Border{Style: style, Color: c}
	}
	return err
}
