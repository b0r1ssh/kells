package odp

import (
	"cmp"
	"encoding/xml"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// maxParents is how many styles a style of cells takes formats from, for
// those that inherit from each other not to go on.
const maxParents = 50

// templatePart is a part of a table template, by which Impress formats the
// tables that name it. A cell takes one part alone, the first of them that it
// is in and that the template has, where a table style of the model lays all
// the parts a cell is in over each other.
type templatePart int

const (
	firstRow templatePart = iota
	lastRow
	firstColumn
	lastColumn
	evenRows // from the first row of the table, whatever its header
	oddRows
	evenColumns
	oddColumns
	bodyCells
	templateParts // their number
)

// partOf returns the part of the template that has some of them that the cell
// at row and col, from 0, of t takes.
func partOf(t *model.Table, row, col int, has *[templateParts]bool) templatePart {
	in := [templateParts]bool{
		firstRow: t.Look.HeaderRow && row == 0, lastRow: t.Look.TotalRow && row == len(t.Cells)-1,
		firstColumn: t.Look.FirstColumn && col == 0, lastColumn: t.Look.LastColumn && col == t.Columns()-1,
		evenRows: t.Look.BandedRows && row%2 == 0, oddRows: t.Look.BandedRows && row%2 == 1,
		evenColumns: t.Look.BandedColumns && col%2 == 0, oddColumns: t.Look.BandedColumns && col%2 == 1,
	}
	for part := range bodyCells {
		if in[part] && has[part] {
			return part
		}
	}
	return bodyCells
}

// templateElements are the elements of the parts of a template, and what each
// stands for in a table style: a part of the table, in which is the cell at
// row and col of a table of seven rows and columns that shows look, one that
// touches no side of the table the part does not, and no other part than the
// bands. A part of one row, or of one column, has no line of the kind missing
// between its cells.
var templateElements = [templateParts]struct {
	name     string
	part     model.TablePart
	look     model.TableLook
	row, col int
	missing  int
}{
	firstRow:    {"first-row", model.HeaderRow, model.TableLook{HeaderRow: true}, 0, 3, model.RowLine},
	lastRow:     {"last-row", model.TotalRow, model.TableLook{TotalRow: true}, 6, 3, model.RowLine},
	firstColumn: {"first-column", model.FirstColumn, model.TableLook{FirstColumn: true}, 3, 0, model.ColumnLine},
	lastColumn:  {"last-column", model.LastColumn, model.TableLook{LastColumn: true}, 3, 6, model.ColumnLine},
	// The bands of a table with a header, or a first column.
	evenRows:    {"even-rows", model.EvenRows, model.TableLook{HeaderRow: true, BandedRows: true}, 4, 3, model.RowLine},
	oddRows:     {"odd-rows", model.OddRows, model.TableLook{HeaderRow: true, BandedRows: true}, 3, 3, model.RowLine},
	evenColumns: {"even-columns", model.EvenColumns, model.TableLook{FirstColumn: true, BandedColumns: true}, 3, 4, model.ColumnLine},
	oddColumns:  {"odd-columns", model.OddColumns, model.TableLook{FirstColumn: true, BandedColumns: true}, 3, 3, model.ColumnLine},
	bodyCells:   {"body", model.WholeTable, model.TableLook{}, 3, 3, model.PartLines},
}

// template is a table template: the looks of the cells of its parts, those
// has tells, the body among them.
type template struct {
	name  string // that of the table style it stands for
	has   [templateParts]bool
	looks [templateParts]model.CellLook
}

// templateOf returns the template that stands for s, a table style of index.
func templateOf(s *model.TableStyle, index model.TableIndex) *template {
	single := &model.TableStyle{Name: s.Name, Parts: *index.Parts(s)}
	for i := range single.Parts {
		single.Parts[i].Band = 0 // the bands of a template are of one row, or of one column
	}
	// They start at the first one, as those of s where it is as the others.
	if index.Lacks(s, model.HeaderRow) {
		single.Parts[model.OddRows], single.Parts[model.EvenRows] = single.Parts[model.EvenRows], single.Parts[model.OddRows]
	}
	if index.Lacks(s, model.FirstColumn) {
		single.Parts[model.OddColumns], single.Parts[model.EvenColumns] = single.Parts[model.EvenColumns], single.Parts[model.OddColumns]
	}
	sample := &model.Table{Style: s.Name, Cells: make([][]model.TableCell, 7)}
	for r := range sample.Cells {
		sample.Cells[r] = make([]model.TableCell, 7)
	}
	index = model.TableStyles{single}.SlideIndex()
	tt := &template{name: s.Name}
	for i, e := range templateElements {
		if templatePart(i) == bodyCells || single.Parts[e.part] != (model.PartFormat{}) {
			sample.Look = e.look
			look := index.Look(sample, e.row, e.col)
			if !look.Run.Color.Set && autoColor(look.Fill, model.Filling{}).Set {
				look.Run.Color = model.Some[model.Color](0) // black all the same
			}
			tt.has[i], tt.looks[i] = true, look
		}
	}
	return tt
}

// autoColor returns the color Impress gives the text of a cell of fill that
// sets none, on a slide of the given background: not set for black.
func autoColor(fill model.CellFill, background model.Filling) model.Opt[model.Color] {
	c := model.AutoColor(model.Filling{HasFill: fill.Filled, Fill: fill.Color, FillTransparency: fill.Transparency}, background)
	return model.Opt[model.Color]{Value: c, Set: c != 0}
}

// writeTemplates writes templates in office:styles, each after the styles of
// the cells of its parts.
func writeTemplates(x *xmlx.Writer, templates []*template) {
	for i, tt := range templates {
		prefix := "table" + strconv.Itoa(i+1) + "."
		for part, e := range templateElements {
			if tt.has[part] {
				l := &tt.looks[part]
				writeCellStyle(x, prefix+e.name, cellLook{fill: model.Some(l.Fill), lined: true, sides: l.Sides}, l.Paragraph, l.Run)
			}
		}
		x.Start("table:table-template")
		x.Attr("table:name", tt.name)
		for part, e := range templateElements {
			if tt.has[part] {
				x.Start("table:" + e.name)
				x.Attr("table:style-name", prefix+e.name)
				x.End()
			}
		}
		x.End()
	}
}

// cellStyle is what a style of table cells sets.
type cellStyle struct {
	parent    string
	fill      odf.GraphicStyle
	lined     bool // whether it sets borders, those it does not name then none
	sides     [4]model.Border
	paragraph model.ParagraphFormat
	run       model.RunFormat
}

// inherit gives s what base sets where s sets nothing.
func (s *cellStyle) inherit(base *cellStyle) {
	s.fill.Inherit(&base.fill)
	if !s.lined {
		s.lined, s.sides = base.lined, base.sides
	}
	s.paragraph, s.run = base.paragraph.Overlay(s.paragraph), base.run.Overlay(s.run)
}

// templateStyles are the styles of the cells of a table template, by part.
type templateStyles struct {
	has    [templateParts]bool
	styles [templateParts]string
}

// readTemplate reads table:table-template, se, and adds the table style of its
// name to the presentation, which tableStyle fills.
func (r *reader) readTemplate(x *xmlx.Reader, se xml.StartElement) error {
	// Older versions of LibreOffice name it by text:style-name.
	template := cmp.Or(attr(se, odf.NSTable, "name"), attr(se, odf.NSText, "style-name"))
	tt := &templateStyles{}
	if template != "" && r.templates[template] == nil {
		r.templates[template] = tt
		r.p.TableStyles = append(r.p.TableStyles, &model.TableStyle{Name: template})
	}
	return x.Children(func(se xml.StartElement) error {
		for part, e := range templateElements {
			if se.Name == name(odf.NSTable, e.name) {
				tt.has[part], tt.styles[part] = true, attr(se, odf.NSTable, "style-name")
			}
		}
		return nil
	})
}

// cellLook returns the look of a cell of the style called own, in a part of a
// template whose cells have that called part, "" for none, on a slide of the
// given background.
func (r *reader) cellLook(part, own string, background model.Filling) model.CellLook {
	key := [2]string{part, own}
	look, ok := r.cellLooks[key]
	if !ok {
		var s cellStyle
		for _, name := range []string{own, part} {
			for range maxParents {
				base := r.cells[name]
				if base == nil {
					break
				}
				s.inherit(base)
				name = base.parent
			}
		}
		var fill model.Filling
		r.graphics.Resolve(s.fill).ApplyFill(&fill)
		look = model.CellLook{Fill: fill.OfCell(), Sides: s.sides, Paragraph: s.paragraph, Run: s.run}
		r.cellLooks[key] = look
	}
	if !look.Run.Color.Set {
		look.Run.Color = autoColor(look.Fill, background)
	}
	return look
}

// tableStyle gives s the formats of the template of its name: what its body
// sets beside text, the formats of text without any, and what its other parts
// set beside its body.
func (r *reader) tableStyle(s *model.TableStyle, text model.CellLook) {
	// lines are those of a part whose cells have sides.
	lines := func(sides [4]model.Border) [model.PartLines]model.Border {
		return [...]model.Border{
			model.TopLine: sides[model.TopLine], model.LeftLine: sides[model.LeftLine],
			model.BottomLine: sides[model.BottomLine], model.RightLine: sides[model.RightLine],
			model.RowLine:    model.LineBetween(sides[model.BottomLine], sides[model.TopLine]),
			model.ColumnLine: model.LineBetween(sides[model.RightLine], sides[model.LeftLine]),
		}
	}
	tt := r.templates[s.Name]
	for i, e := range templateElements {
		if !tt.has[i] {
			continue
		}
		f, look, base := &s.Parts[e.part], r.cellLook(tt.styles[i], "", model.Filling{}), model.CellLook{}
		if templatePart(i) != bodyCells {
			base = r.cellLook(tt.styles[bodyCells], "", model.Filling{})
		}
		if look.Fill != base.Fill {
			f.Fill = model.Some(look.Fill)
		}
		has, had := lines(look.Sides), lines(base.Sides)
		if line, ok := e.part.Inner(); ok { // it shares that one with the body
			if beside := had[(line+2)%4]; line == model.BottomLine || line == model.RightLine {
				has[line] = model.LineBetween(has[line], beside)
			} else {
				has[line] = model.LineBetween(beside, has[line])
			}
		}
		for line := range f.Lines {
			if line != e.missing && has[line] != had[line] {
				f.Lines[line] = model.Some(has[line])
			}
		}
		f.Paragraph = text.Paragraph.Overlay(look.Paragraph).Minus(text.Paragraph.Overlay(base.Paragraph))
		f.Run = text.Run.Overlay(look.Run).Unlike(text.Run.Overlay(base.Run))
	}
}
