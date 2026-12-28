package odp

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The most columns and the most rows a table read keeps, those PowerPoint
// allows.
const (
	maxColumns = 75
	maxRows    = 75 * 40
)

// readImage reads draw:image, se, the picture of the frame sh: held in the
// package, in a format kells takes, or linked to, by a target out of the
// package, a URL or a path from the folder of the file.
func (r *reader) readImage(se xml.StartElement, sh *model.Shape) error {
	href := attr(se, odf.NSXLink, "href")
	if href == "" {
		return nil
	}
	if odf.Href(odf.Unhref(href)) == href && !strings.HasPrefix(href, "#") {
		sh.Kind, sh.PictureLink = model.PictureShape, odf.Unhref(href)
		return nil
	}
	f := r.zr.File(strings.TrimPrefix(href, "./"))
	if f == nil {
		return nil // a part of the package that is missing
	}
	data, err := r.zr.ReadFile(f.Name)
	if err != nil {
		return err
	}
	if pic, err := model.DecodePicture(data); err == nil {
		sh.Kind, sh.Picture = model.PictureShape, pic
	}
	return nil
}

// readCellStyle reads the properties of a style of table cells into l:
// its fill and its borders, which Impress writes half as wide as they
// show, the other half in the next cell.
func (r *reader) readCellStyle(x *xmlx.Reader, l *cellLook) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSLoext, "graphic-properties"), name(odf.NSStyle, "graphic-properties"):
			if attr(se, odf.NSDraw, "fill") == "solid" {
				if c, ok := odf.ParseColor(attr(se, odf.NSDraw, "fill-color")); ok {
					l.fill = model.Some(c)
				}
			}
		case name(odf.NSStyle, "paragraph-properties"), name(odf.NSStyle, "table-cell-properties"):
			if v := attr(se, odf.NSFO, "border"); v != "" {
				b := cellBorder(v)
				l.borders = [4]model.Border{b, b, b, b}
			}
			for i, side := range []string{"top", "left", "bottom", "right"} {
				if v := attr(se, odf.NSFO, "border-"+side); v != "" {
					l.borders[i] = cellBorder(v)
				}
			}
		}
		return nil
	})
}

// cellBorder returns the border of a cell of fo:border value v: of the
// style of its line, or of its width, which is half the width it shows.
func cellBorder(v string) model.Border {
	b, ok := odf.ParseBorder(v)
	if !ok || b.Style == model.NoBorder || b.Style == model.BorderDouble || b.Style == model.BorderDashed || b.Style == model.BorderDotted {
		return b
	}
	for f := range strings.FieldsSeq(v) {
		if w, ok := odf.ParseLength(f); ok {
			switch {
			case w <= model.HalfPoint: // up to half a point: 0.25 pt for a thin line
				b.Style = model.BorderThin
			case w <= model.Point:
				b.Style = model.BorderMedium
			default:
				b.Style = model.BorderThick
			}
			break
		}
	}
	return b
}

// readTable reads table:table, in a frame width wide: its columns, its
// rows and its cells, with their spans, fills, borders and paragraphs. The
// widths of columns alike across the frame are none, as the writer writes
// them, a hundredth of a millimetre apart.
func (r *reader) readTable(x *xmlx.Reader, width int64) (*model.Table, error) {
	var widths []int64
	type cell struct {
		c             model.TableCell
		rows, columns int
		covered       bool
	}
	var rows [][]cell
	var readRows func() error
	readRows = func() error {
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case name(odf.NSTable, "table-column"):
				n := 1
				if v, err := strconv.Atoi(attr(se, odf.NSTable, "number-columns-repeated")); err == nil && v > 1 {
					n = v
				}
				for range min(n, maxColumns-len(widths)) {
					widths = append(widths, r.columns[attr(se, odf.NSTable, "style-name")])
				}
			case name(odf.NSTable, "table-columns"), name(odf.NSTable, "table-header-columns"),
				name(odf.NSTable, "table-rows"), name(odf.NSTable, "table-header-rows"):
				return readRows()
			case name(odf.NSTable, "table-row"):
				if len(rows) == maxRows {
					return nil
				}
				var row []cell
				err := x.Children(func(se xml.StartElement) error {
					if len(row) == maxColumns {
						return nil
					}
					switch se.Name {
					case name(odf.NSTable, "covered-table-cell"):
						row = append(row, cell{covered: true})
					case name(odf.NSTable, "table-cell"):
						c := cell{}
						if v, err := strconv.Atoi(attr(se, odf.NSTable, "number-columns-spanned")); err == nil {
							c.columns = min(max(v, 1), maxColumns)
						}
						if v, err := strconv.Atoi(attr(se, odf.NSTable, "number-rows-spanned")); err == nil {
							c.rows = min(max(v, 1), maxRows)
						}
						if l := r.cells[attr(se, odf.NSTable, "style-name")]; l != nil {
							c.c.Fill = l.fill
							c.c.Top, c.c.Left, c.c.Bottom, c.c.Right = l.borders[0].Opt(), l.borders[1].Opt(), l.borders[2].Opt(), l.borders[3].Opt()
						}
						err := r.readParagraphs(x, &c.c.Paragraphs)
						row = append(row, c)
						return err
					}
					return nil
				})
				rows = append(rows, row)
				return err
			}
			return nil
		})
	}
	if err := readRows(); err != nil || len(rows) == 0 {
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
			t.Cells[i][j] = c.c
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
			d := w - width/int64(cols)
			alike = alike && d >= -360 && d <= 360
		}
		if !alike {
			t.ColumnWidths = widths
		}
	}
	return t, nil
}
