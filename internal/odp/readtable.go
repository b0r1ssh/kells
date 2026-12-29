package odp

import (
	"cmp"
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

// readCellStyle reads the properties of a style of table cells into s:
// its fill, its borders, which Impress writes half as wide as they show,
// the other half in the next cell, and the formats of the text.
func (r *reader) readCellStyle(x *xmlx.Reader, s *cellStyle) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSLoext, "graphic-properties"), name(odf.NSStyle, "graphic-properties"):
			return s.fill.ReadProperties(x, se, nil)
		case name(odf.NSStyle, "text-properties"):
			return odf.ReadTextProperties(x, se, r.fonts, &s.run)
		case name(odf.NSStyle, "paragraph-properties"), name(odf.NSStyle, "table-cell-properties"):
			odf.ReadParagraphProperties(se, &s.paragraph)
			if v := attr(se, odf.NSFO, "border"); v != "" {
				b := cellBorder(v)
				s.lined, s.sides = true, [4]model.Border{b, b, b, b}
			}
			for i, side := range []string{"top", "left", "bottom", "right"} {
				if v := attr(se, odf.NSFO, "border-"+side); v != "" {
					s.lined, s.sides[i] = true, cellBorder(v)
				}
			}
			return odf.ReadCellLinks(x, &model.Opt[model.Color]{}, [4]*model.Border{&s.sides[0], &s.sides[1], &s.sides[2], &s.sides[3]})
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

// readTable reads table:table, se, in a frame width wide: its style, its
// columns, its rows and its cells, with their spans, looks and paragraphs.
// The widths of columns alike across the frame are none, as the writer
// writes them, a hundredth of a millimetre apart.
func (r *reader) readTable(x *xmlx.Reader, se xml.StartElement, width int64) (*model.Table, error) {
	t := &model.Table{Style: attr(se, odf.NSTable, "template-name")}
	for i, on := range lookFlags(&t.Look) {
		*on = attr(se, odf.NSTable, flagNames[i]) == "true"
	}
	var widths []int64
	var styles []string // of the cells of each column that name none
	type cell struct {
		c             model.TableCell
		style         string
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
					styles = append(styles, attr(se, odf.NSTable, "default-cell-style-name"))
				}
			case name(odf.NSTable, "table-columns"), name(odf.NSTable, "table-header-columns"),
				name(odf.NSTable, "table-rows"), name(odf.NSTable, "table-header-rows"):
				return readRows()
			case name(odf.NSTable, "table-row"):
				if len(rows) == maxRows {
					return nil
				}
				var row []cell
				style := attr(se, odf.NSTable, "default-cell-style-name")
				err := x.Children(func(se xml.StartElement) error {
					if len(row) == maxColumns {
						return nil
					}
					switch se.Name {
					case name(odf.NSTable, "covered-table-cell"):
						row = append(row, cell{covered: true})
					case name(odf.NSTable, "table-cell"):
						c := cell{style: cmp.Or(attr(se, odf.NSTable, "style-name"), style)}
						if col := len(row); c.style == "" && col < len(styles) {
							c.style = styles[col]
						}
						if v, err := strconv.Atoi(attr(se, odf.NSTable, "number-columns-spanned")); err == nil {
							c.columns = min(max(v, 1), maxColumns)
						}
						if v, err := strconv.Atoi(attr(se, odf.NSTable, "number-rows-spanned")); err == nil {
							c.rows = min(max(v, 1), maxRows)
						}
						err := r.text.Paragraphs(x, &c.c.Paragraphs)
						odf.SettleText(c.c.Paragraphs, r.on.theme, model.AutoColor(r.behind), nil)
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
	t.Cells = make([][]model.TableCell, len(rows))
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
	// The cells set what they show that the style does not give them, as the
	// model shows it.
	tt := cmp.Or(r.templates[t.Style], &templateStyles{})
	if r.tables.Style(t.Style) == nil {
		t.Style, t.Look = "", model.TableLook{}
	}
	looks := r.tables.Looks(t)
	return model.FitSlideTable(t, r.p.Theme, r.inTheme(r.p.Theme, func(row, col int) model.CellLook {
		m := looks.Span(row, col)
		own := ""
		if m.Left < len(rows[m.Top]) {
			own = rows[m.Top][m.Left].style
		}
		return r.cellLook(tt.styles[partOf(t, m.Top, m.Left, &tt.has)], own, r.behind).In(m, row, col)
	}), r.inTheme(r.on.theme, looks.Cell)), nil
}

// inTheme returns look, which gives the looks of the cells of a table of the page read,
// with their text that of the theme t where they leave it so: as they are on a page of the
// theme of the presentation.
func (r *reader) inTheme(t *model.Theme, look func(row, col int) model.CellLook) func(row, col int) model.CellLook {
	if *r.on.theme == *r.p.Theme.OrDefault() {
		return look
	}
	return textInTheme(t, look)
}
