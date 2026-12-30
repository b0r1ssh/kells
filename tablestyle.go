package kells

import (
	"fmt"
	"slices"

	"github.com/b0r1ssh/kells/internal/model"
)

// The names of the ready-made table styles, which SetStyle adds to a file
// that has none of that name: those of Word, a plain grid and a grid with a
// dark header row and banded rows, those of PowerPoint, white lines between
// filled cells, a dark header row and banded rows, and those Excel gives its
// tables, a dark header row and banded rows between thin lines. They come in
// black or in an accent color of the theme of the file, which is at first the
// color given here, for files of every kind alike. SetStyle takes the names of
// all the styles of Excel: "TableStyleLight1" to 21, "TableStyleMedium1" to 28
// and "TableStyleDark1" to 11.
const (
	StyleTableGrid           StyleName = model.TableGridStyle
	StyleGridTable4          StyleName = "Grid Table 4"
	StyleGridTable4Accent1   StyleName = "Grid Table 4 Accent 1" // blue
	StyleGridTable4Accent2   StyleName = "Grid Table 4 Accent 2" // orange
	StyleGridTable4Accent3   StyleName = "Grid Table 4 Accent 3" // gray
	StyleGridTable4Accent4   StyleName = "Grid Table 4 Accent 4" // gold
	StyleGridTable4Accent5   StyleName = "Grid Table 4 Accent 5" // light blue
	StyleGridTable4Accent6   StyleName = "Grid Table 4 Accent 6" // green
	StyleMediumStyle2        StyleName = "Medium Style 2"
	StyleMediumStyle2Accent1 StyleName = "Medium Style 2 - Accent 1" // blue
	StyleMediumStyle2Accent2 StyleName = "Medium Style 2 - Accent 2" // orange
	StyleMediumStyle2Accent3 StyleName = "Medium Style 2 - Accent 3" // gray
	StyleMediumStyle2Accent4 StyleName = "Medium Style 2 - Accent 4" // gold
	StyleMediumStyle2Accent5 StyleName = "Medium Style 2 - Accent 5" // light blue
	StyleMediumStyle2Accent6 StyleName = "Medium Style 2 - Accent 6" // green
	StyleTableMedium1        StyleName = "TableStyleMedium1"
	StyleTableMedium2        StyleName = "TableStyleMedium2" // blue
	StyleTableMedium3        StyleName = "TableStyleMedium3" // orange
	StyleTableMedium4        StyleName = "TableStyleMedium4" // gray
	StyleTableMedium5        StyleName = "TableStyleMedium5" // gold
	StyleTableMedium6        StyleName = "TableStyleMedium6" // light blue
	StyleTableMedium7        StyleName = "TableStyleMedium7" // green
)

// TablePart is a part of a table that a table style formats.
type TablePart int

// The parts of a table. A cell takes the formats of all the parts it is in,
// those of the last ones here over the others: a header row over the whole
// table, a corner over its row and its column. A workbook shows the first column
// over the last one, and banded rows over banded columns. Banded rows and columns
// alternate between odd and even ones, counted from the first one after the
// header row and the first column that show, in a workbook from the first column
// of the table.
const (
	TableWhole TablePart = iota
	TableOddRows
	TableEvenRows
	TableOddColumns
	TableEvenColumns
	TableFirstColumn
	TableLastColumn
	TableHeaderRow
	TableTotalRow
	TableTopLeftCell
	TableTopRightCell
	TableBottomLeftCell
	TableBottomRightCell
)

var tablePartNames = [model.TableParts]string{
	"whole table", "odd rows", "even rows", "odd columns", "even columns", "first column", "last column", "header row", "total row",
	"top left cell", "top right cell", "bottom left cell", "bottom right cell",
}

// String returns the name of the part, such as "header row".
func (p TablePart) String() string {
	if p < 0 || int(p) >= len(tablePartNames) {
		return fmt.Sprintf("TablePart(%d)", int(p))
	}
	return tablePartNames[p]
}

// TableStyle is a named look of tables, such as Table Grid or one
// AddTableStyle adds: a format for each of their parts, which Part returns.
// SetStyle gives it to a table, whose SetHeaderRow, SetBandedRows and so on
// tell the parts that show. A style of Excel that is changed has another name in
// an xlsx file, "TableStyleMedium2 2" for TableStyleMedium2: Excel shows its own
// under theirs, whatever the file defines.
type TableStyle struct {
	owner anyModel // the model of its file
	model *model.TableStyle
}

// Name returns the name of the style.
func (s *TableStyle) Name() StyleName { return StyleName(s.model.Name) }

// BasedOn returns the name of the style this one inherits from, "" for
// none.
func (s *TableStyle) BasedOn() StyleName { return StyleName(s.model.BasedOn) }

// SetBasedOn makes the style inherit what its parts do not set from those
// of the table style called name, or from none when name is "". It fails
// when there is no such style, or when that style inherits from this one.
func (s *TableStyle) SetBasedOn(name StyleName) error {
	if name == "" {
		s.model.BasedOn = ""
		return nil
	}
	styles := s.owner.Shared().TableStyles
	index := styles.Index()
	base := index.Style(string(name))
	if base == nil {
		return fmt.Errorf("kells: style %q: no table style %q to base it on", s.model.Name, name)
	}
	for b, n := base, 0; b != nil && n <= len(styles); b, n = index.Style(b.BasedOn), n+1 {
		if b == s.model {
			return fmt.Errorf("kells: style %q: %q inherits from it", s.model.Name, name)
		}
	}
	s.model.BasedOn = base.Name
	return nil
}

// TableStylePart is the format a table style gives a part of its tables: it
// has the setters and getters of paragraph formatting (SetAlignment,
// SetSpacing...) and of text formatting (SetFont, SetBold...), which the
// text of the cells takes where neither its style nor itself sets them, and
// those of the fill and the borders of the cells, which the cells take
// where they set none. The cells of a workbook take, of the formats of the text,
// those a Range has: its alignment, its font, size and color, bold, italic,
// underline and strikethrough. Excel does not make rows higher for the size of
// the text of a style: SetRowHeight does.
type TableStylePart struct {
	paragraphFormatting
	runFormatting
	owner anyModel // the model of its file
	model *model.PartFormat
}

// Part returns the format the style gives part, to read and to change. It
// fails for a part kells does not know.
func (s *TableStyle) Part(part TablePart) (*TableStylePart, error) {
	if part < TableWhole || part > TableBottomRightCell {
		return nil, fmt.Errorf("kells: unknown %v", part)
	}
	f := &s.model.Parts[part]
	_, document := s.owner.(*model.Document)
	return &TableStylePart{
		paragraphFormatting: paragraphFormatting{format: func() *model.ParagraphFormat { return &f.Paragraph }},
		runFormatting:       runFormatting{themed: themed{file: s.owner.Shared()}, format: func() *model.RunFormat { return &f.Run }, document: document},
		owner:               s.owner, model: f,
	}, nil
}

// maxBand is the most rows or columns of a band, as Excel takes.
const maxBand = 9

// SetBandSizes gives each band of rows of the style rows rows, and each band
// of columns columns columns, from 1 to 9: at first, as many as the style it
// is based on, or 1, for rows and columns that alternate one by one.
func (s *TableStyle) SetBandSizes(rows, columns int) error {
	if rows < 1 || rows > maxBand || columns < 1 || columns > maxBand {
		return fmt.Errorf("kells: style %q: bands of %d rows and %d columns, out of 1 to %d", s.model.Name, rows, columns, maxBand)
	}
	s.model.Parts[model.OddRows].Band, s.model.Parts[model.EvenRows].Band = rows, rows
	s.model.Parts[model.OddColumns].Band, s.model.Parts[model.EvenColumns].Band = columns, columns
	return nil
}

// BandSizes returns how many rows each band of rows of the style has, and
// how many columns each band of columns, 0 when the style does not set it.
func (s *TableStyle) BandSizes() (rows, columns int) {
	return s.model.Parts[model.OddRows].Band, s.model.Parts[model.OddColumns].Band
}

// SetFillColor fills the cells of the part with color c.
func (p *TableStylePart) SetFillColor(c Color) { setCellFill(&p.model.Fill, p.own(c)) }

// RemoveFill leaves the cells of the part without fill, even that of the
// parts under it: banded rows, for a header row.
func (p *TableStylePart) RemoveFill() { p.model.Fill = model.Some(model.CellFill{}) }

// FillColor returns the color the part fills its cells with, and false when
// it fills them with none.
func (p *TableStylePart) FillColor() (Color, bool) { return cellFillColor(p.model.Fill.Value) }

// SetFillTransparency makes the fill of the part show what is behind the
// table, from 0, opaque, to 1, invisible. It fails out of that range, for a
// part that fills its cells with none, and for the style of a document, whose
// cells have opaque fills.
func (p *TableStylePart) SetFillTransparency(t float64) error {
	return setCellTransparency(&p.model.Fill, p.model.Fill.Value, t, p.owner)
}

// FillTransparency returns the transparency of the fill of the part, 0 for an
// opaque fill or none.
func (p *TableStylePart) FillTransparency() float64 { return p.model.Fill.Value.Transparency }

// partLines are the lines of a part of a table that the sides stand for.
var partLines = [model.PartLines]BorderSides{
	model.TopLine: BorderTop | BorderOutline, model.LeftLine: BorderLeft | BorderOutline,
	model.BottomLine: BorderBottom | BorderOutline, model.RightLine: BorderRight | BorderOutline,
	model.RowLine: BorderInsideHorizontal, model.ColumnLine: BorderInsideVertical,
}

// SetBorder draws the lines of the part in style and color c: BorderTop,
// BorderBottom, BorderLeft and BorderRight are its outer sides, as
// BorderOutline is all four, BorderInsideHorizontal and BorderInsideVertical
// the lines between its rows and between its columns, and BorderAll all of
// them. Style BorderNone removes them, even those of the parts under it.
func (p *TableStylePart) SetBorder(sides BorderSides, style BorderStyle, c Color) error {
	b, err := borderOf(sides, style, p.own(c))
	if err != nil {
		return err
	}
	for i, side := range partLines {
		if sides&side != 0 {
			p.model.Lines[i] = model.Some(b)
		}
	}
	return nil
}

// Border returns the style and the color of a line of the part, BorderTop,
// BorderBottom, BorderLeft, BorderRight, BorderInsideHorizontal or
// BorderInsideVertical, and whether the part sets it (true) or leaves it to
// the parts under it (false).
func (p *TableStylePart) Border(side BorderSides) (style BorderStyle, c Color, set bool) {
	i := slices.IndexFunc(partLines[:], func(s BorderSides) bool { return s&^BorderOutline == side })
	if i < 0 {
		return BorderNone, Color{}, false
	}
	line := p.model.Lines[i]
	style, c = borderStyle(line.Value)
	return style, c, line.Set
}

// AddTableStyle adds a table style called name to the file, which sets nothing
// yet. It fails when name is empty or holds a control character, or when the
// file has a style of that name, whatever the case.
func (f *file) AddTableStyle(name StyleName) (*TableStyle, error) {
	if err := checkNewStyle(f.anyModel, string(name)); err != nil {
		return nil, err
	}
	s := &model.TableStyle{Name: string(name)}
	shared := f.anyModel.Shared()
	shared.TableStyles = append(shared.TableStyles, s)
	return &TableStyle{owner: f.anyModel, model: s}, nil
}

// TableStyle returns the table style of the file called name, whatever the
// case, and whether it has one: a ready-made one, such as StyleTableGrid, once a
// table has it.
func (f *file) TableStyle(name StyleName) (*TableStyle, bool) {
	s := f.anyModel.Shared().TableStyles.Index().Style(string(name))
	if s == nil {
		return nil, false
	}
	return &TableStyle{owner: f.anyModel, model: s}, true
}

// TableStyles returns the table styles of the file.
func (f *file) TableStyles() []*TableStyle {
	shared := f.anyModel.Shared()
	styles := make([]*TableStyle, len(shared.TableStyles))
	for i, s := range shared.TableStyles {
		styles[i] = &TableStyle{owner: f.anyModel, model: s}
	}
	return styles
}

// RemoveTableStyle removes the table style called name, whatever the case: its
// tables lose the look it gives them, but not what their cells set themselves,
// and the styles based on it take the style it is based on. It fails when the
// file has no such style.
func (f *file) RemoveTableStyle(name StyleName) error {
	s := f.anyModel.Shared().TableStyles.Index().Style(string(name))
	if s == nil {
		return fmt.Errorf("kells: no table style %q", name)
	}
	f.anyModel.RemoveTableStyle(s)
	return nil
}

// tableStyleOf returns the name of the table style of m called name, whatever
// the case, "" for none: a ready-made one is added to m. It fails when there is
// no such style.
func tableStyleOf(m anyModel, name StyleName) (StyleName, error) {
	if name == "" {
		return "", nil
	}
	f := m.Shared()
	s := f.TableStyles.Index().Style(string(name))
	if s == nil {
		if s = model.BuiltinTableStyle(string(name), f.Theme); s == nil {
			return "", fmt.Errorf("kells: no table style %q", name)
		}
		if err := checkNewStyle(m, s.Name); err != nil {
			return "", err
		}
		f.TableStyles = append(f.TableStyles, s)
	}
	return StyleName(s.Name), nil
}

// tableParts has what tables of every kind share: the name of their style, and
// the parts that show as it formats them.
type tableParts struct {
	style *string
	shown *model.TableLook
}

// Style returns the name of the style of the table, "" for none.
func (t tableParts) Style() StyleName { return StyleName(*t.style) }

// SetFirstColumn shows the first column of the table as its style formats
// it, or as the others.
func (t tableParts) SetFirstColumn(on bool) { t.shown.FirstColumn = on }

// SetLastColumn shows the last column of the table as its style formats it,
// or as the others.
func (t tableParts) SetLastColumn(on bool) { t.shown.LastColumn = on }

// SetBandedRows shows the rows of the table, but its header and total ones,
// alternately as its style formats odd and even rows, or all alike.
func (t tableParts) SetBandedRows(on bool) { t.shown.BandedRows = on }

// SetBandedColumns shows the columns of the table alternately as its style
// formats odd and even columns, or all alike: in a document or a presentation,
// those but its first and last ones when they show as such.
func (t tableParts) SetBandedColumns(on bool) { t.shown.BandedColumns = on }

// HeaderRow returns whether the first row shows as a header row.
func (t tableParts) HeaderRow() bool { return t.shown.HeaderRow }

// TotalRow returns whether the last row shows as a total row.
func (t tableParts) TotalRow() bool { return t.shown.TotalRow }

// FirstColumn returns whether the first column shows as such.
func (t tableParts) FirstColumn() bool { return t.shown.FirstColumn }

// LastColumn returns whether the last column shows as such.
func (t tableParts) LastColumn() bool { return t.shown.LastColumn }

// BandedRows returns whether the rows show alternately.
func (t tableParts) BandedRows() bool { return t.shown.BandedRows }

// BandedColumns returns whether the columns show alternately.
func (t tableParts) BandedColumns() bool { return t.shown.BandedColumns }

// SetStyle gives the table the look of the table style called name: one of
// its file, or a ready-made one, such as StyleGridTable4Accent1, which is
// added to it. The cells lose the fills and the borders they set, which
// would hide those of the style. Without a style before, the table shows its
// header row and its banded rows; SetHeaderRow, SetTotalRow and so on
// change that. "" takes the style off. It fails when there is no such style.
func (t *Table) SetStyle(name StyleName) error {
	name, err := tableStyleOf(t.owner, name)
	if err != nil {
		return err
	}
	switch {
	case name == "":
		t.model.Look = model.TableLook{}
	case t.model.Style == "":
		t.model.Look = model.TableLook{HeaderRow: true, BandedRows: true}
	}
	t.model.Style = string(name)
	for r := range t.model.Cells {
		for c := range t.model.Cells[r] {
			t.model.Cells[r][c] = model.TableCell{Paragraphs: t.model.Cells[r][c].Paragraphs}
		}
	}
	return nil
}

// SetHeaderRow shows the first row of the table as its style formats header
// rows, or as the others. The rows SetRepeatedHeaderRows repeats are all
// header rows.
func (t *Table) SetHeaderRow(on bool) { t.model.Look.HeaderRow = on }

// SetTotalRow shows the last row of the table as its style formats total
// rows, or as the others.
func (t *Table) SetTotalRow(on bool) { t.model.Look.TotalRow = on }

// SetRepeatedHeaderRows repeats the first count rows of the table at the top
// of each page it goes on to; 0 repeats none. It fails for a count out of
// the rows of the table, and for the table of a slide, which has one page.
func (t *Table) SetRepeatedHeaderRows(count int) error {
	if t.doc == nil {
		return fmt.Errorf("kells: the table of a slide repeats no rows")
	}
	if count < 0 || count > t.Rows() {
		return fmt.Errorf("kells: %d rows to repeat, out of 0 to %d", count, t.Rows())
	}
	t.model.HeaderRows = count
	return nil
}

// RepeatedHeaderRows returns how many rows of the table repeat at the top of
// each page it goes on to.
func (t *Table) RepeatedHeaderRows() int { return t.model.HeaderRows }
