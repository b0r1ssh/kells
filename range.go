package kells

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
)

// maxRangeCells is the most cells a Range formats at once.
const maxRangeCells = 1 << 20

// Range is a rectangle of cells of a sheet, which its setters format all
// at once, values kept. Its getters read the format of its first cell, at
// its top left. In a table, the fill and the borders of its style show where
// the cells have none themselves.
type Range struct {
	sheet                    *Sheet
	top, left, bottom, right int // from 0
}

// Range returns the cells of ref: one cell, such as "B2", or a rectangle
// given by two corners, such as "A1:C3", of 1048576 cells at most.
func (s *Sheet) Range(ref string) (*Range, error) {
	at, err := parseRange(ref)
	if err != nil {
		return nil, err
	}
	r := &Range{sheet: s, top: at.Top, left: at.Left, bottom: at.Bottom, right: at.Right}
	if n := (r.bottom - r.top + 1) * (r.right - r.left + 1); n > maxRangeCells {
		return nil, fmt.Errorf("kells: range %s of %d cells, over the %d kells formats at once", ref, n, maxRangeCells)
	}
	return r, nil
}

// parseRange returns the cells of ref: one cell, such as "B2", or a rectangle
// given by two corners, such as "A1:C3".
func parseRange(ref string) (model.CellRange, error) {
	first, last, isRange := strings.Cut(ref, ":")
	r1, c1, err := parseCellRef(first)
	if err != nil {
		return model.CellRange{}, err
	}
	r2, c2 := r1, c1
	if isRange {
		if r2, c2, err = parseCellRef(last); err != nil {
			return model.CellRange{}, err
		}
	}
	return model.CellRange{Top: min(r1, r2), Left: min(c1, c2), Bottom: max(r1, r2), Right: max(c1, c2)}, nil
}

// Ref returns the reference of the range: "A1:C3", or "B2" for one cell.
func (r *Range) Ref() string {
	first := cellRef(r.top, r.left)
	if r.top == r.bottom && r.left == r.right {
		return first
	}
	return first + ":" + cellRef(r.bottom, r.right)
}

// cellRef returns the reference of the cell at row and col, from 0.
func cellRef(row, col int) string {
	var letters [3]byte
	i := len(letters)
	for col++; col > 0; col = (col - 1) / 26 {
		i--
		letters[i] = byte('A' + (col-1)%26)
	}
	return fmt.Sprintf("%s%d", letters[i:], row+1)
}

// edges are the outer sides of a range a cell lies on.
type edges uint8

const (
	onTop edges = 1 << iota
	onBottom
	onLeft
	onRight
)

// edgesOf returns the outer sides of a range of rows by columns cells that
// the cell at row and col of it, from 0, lies on.
func edgesOf(row, col, rows, columns int) edges {
	var e edges
	if row == 0 {
		e |= onTop
	}
	if row == rows-1 {
		e |= onBottom
	}
	if col == 0 {
		e |= onLeft
	}
	if col == columns-1 {
		e |= onRight
	}
	return e
}

// each changes with fn the format of each cell of the range, given the
// outer sides of the range the cell lies on. Cells of the same format on
// the same sides get the same one, which fn makes once.
func (r *Range) each(fn func(f *model.CellFormat, e edges)) {
	type key struct {
		id uint32
		e  edges
	}
	book := r.sheet.book
	made := map[key]uint32{}
	for row := r.top; row <= r.bottom; row++ {
		for col := r.left; col <= r.right; col++ {
			e := edgesOf(row-r.top, col-r.left, r.bottom-r.top+1, r.right-r.left+1)
			c := r.sheet.model.Touch(row, col)
			k := key{c.Format, e}
			id, ok := made[k]
			if !ok {
				f := book.Format(c.Format)
				fn(&f, e)
				id = book.FormatID(f)
				made[k] = id
			}
			c.Format = id
		}
	}
}

// first returns the format of the first cell of the range.
func (r *Range) first() model.CellFormat {
	return r.sheet.book.Format(r.sheet.model.FormatAt(r.top, r.left))
}

// drawn returns the format the first cell of the range shows, by itself or by
// the style of its table.
func (r *Range) drawn() model.CellFormat {
	return r.sheet.book.DrawnAt(r.sheet.model, r.top, r.left)
}

// SetFont sets the font of the text of the cells, such as "Arial".
func (r *Range) SetFont(name string) { r.each(func(f *model.CellFormat, _ edges) { f.Font = name }) }

// SetThemeFont gives the text of the cells the font font of the theme of the
// workbook, which SetThemeFonts changes: they have that of the body at first,
// see SetDefaultFont. It fails for a font of the theme kells does not know.
func (r *Range) SetThemeFont(font ThemeFont) error {
	name, err := font.name()
	if err == nil {
		r.SetFont(name)
	}
	return err
}

// SetSize sets the size of the font of the cells, from 1 to 409 points, as
// Excel allows.
func (r *Range) SetSize(size Length) error {
	if size < Pt(1) || size > Pt(409) {
		return fmt.Errorf("kells: font size %v out of the range of 1 to 409 points", size)
	}
	r.each(func(f *model.CellFormat, _ edges) { f.Size = model.Some(int64(size)) })
	return nil
}

// SetBold makes the text of the cells bold, or not bold.
func (r *Range) SetBold(on bool) {
	r.each(func(f *model.CellFormat, _ edges) { f.Bold = model.Some(on) })
}

// SetItalic makes the text of the cells italic, or not italic.
func (r *Range) SetItalic(on bool) {
	r.each(func(f *model.CellFormat, _ edges) { f.Italic = model.Some(on) })
}

// SetStrikethrough draws a line through the text of the cells, or none.
func (r *Range) SetStrikethrough(on bool) {
	r.each(func(f *model.CellFormat, _ edges) { f.Strike = model.Some(on) })
}

// SetUnderline underlines the text of the cells: UnderlineSingle,
// UnderlineDouble, or UnderlineNone; Excel has no other underline for
// cells.
func (r *Range) SetUnderline(u Underline) error {
	if u != UnderlineNone && u != UnderlineSingle && u != UnderlineDouble {
		return fmt.Errorf("kells: underline %d: cells take UnderlineNone, UnderlineSingle or UnderlineDouble", u)
	}
	r.each(func(f *model.CellFormat, _ edges) { f.Underline = model.Some(model.Underline(u)) })
	return nil
}

// SetFontColor sets the color of the text of the cells.
func (r *Range) SetFontColor(c Color) {
	own := model.Some(r.sheet.themed().own(c))
	r.each(func(f *model.CellFormat, _ edges) { f.Color = own })
}

// SetFillColor fills the cells with color c.
func (r *Range) SetFillColor(c Color) {
	own := model.Some(r.sheet.themed().own(c))
	r.each(func(f *model.CellFormat, _ edges) { f.Fill = own })
}

// RemoveFill leaves the cells without fill: those of a table show that of its
// style, which a cell cannot take off.
func (r *Range) RemoveFill() {
	r.each(func(f *model.CellFormat, _ edges) { f.Fill = model.Opt[model.Color]{} })
}

// BorderStyle is the line of a side of a cell.
type BorderStyle int

// The border styles. BorderNone removes the line.
const (
	BorderNone BorderStyle = iota
	BorderThin
	BorderMedium
	BorderThick
	BorderDashed
	BorderDotted
	BorderDouble
)

// BorderSides says which sides of the cells of a range a border goes on.
type BorderSides int

// The sides of the cells. BorderAll gives every cell all four sides;
// BorderOutline draws one rectangle around the range,
// BorderInsideHorizontal and BorderInsideVertical the lines between its rows
// and between its columns.
const (
	BorderTop BorderSides = 1 << iota
	BorderBottom
	BorderLeft
	BorderRight
	BorderOutline
	BorderInsideHorizontal
	BorderInsideVertical
	BorderAll = BorderTop | BorderBottom | BorderLeft | BorderRight | BorderInsideHorizontal | BorderInsideVertical
)

// borderOf returns the border of style and color c for sides, after
// checking them, those of ranges and tables alike.
func borderOf(sides BorderSides, style BorderStyle, c model.Color) (model.Border, error) {
	if style < BorderNone || style > BorderDouble {
		return model.Border{}, fmt.Errorf("kells: unknown border style %d", style)
	}
	if sides <= 0 || sides > BorderAll|BorderOutline {
		return model.Border{}, fmt.Errorf("kells: unknown border sides %d", sides)
	}
	if style == BorderNone {
		return model.Border{}, nil
	}
	return model.Border{Style: model.BorderStyle(style), Color: c}, nil
}

// borderStyle returns the style and the color of b, black for BorderNone.
func borderStyle(b model.Border) (BorderStyle, Color) {
	if b.Style == model.NoBorder {
		return BorderNone, Color{}
	}
	return BorderStyle(b.Style), colorOf(b.Color)
}

// on returns the sides of a cell, BorderTop, BorderBottom, BorderLeft and
// BorderRight, that sides draws on it, at the outer sides e of its range.
func (sides BorderSides) on(e edges) BorderSides {
	cell := sides & (BorderTop | BorderBottom | BorderLeft | BorderRight)
	for _, s := range [...]struct {
		edge         edges
		side, inside BorderSides
	}{{onTop, BorderTop, BorderInsideHorizontal}, {onBottom, BorderBottom, BorderInsideHorizontal},
		{onLeft, BorderLeft, BorderInsideVertical}, {onRight, BorderRight, BorderInsideVertical}} {
		if e&s.edge != 0 && sides&BorderOutline != 0 || e&s.edge == 0 && sides&s.inside != 0 {
			cell |= s.side
		}
	}
	return cell
}

// SetBorder draws the sides of the cells in style and color c: those of
// each cell, with BorderOutline the outer sides of the range, or with
// BorderInsideHorizontal and BorderInsideVertical the lines inside it. Style
// BorderNone removes them: the cells of a table show those of its style, which
// a cell cannot take off.
func (r *Range) SetBorder(sides BorderSides, style BorderStyle, c Color) error {
	b, err := borderOf(sides, style, r.sheet.themed().own(c))
	if err != nil {
		return err
	}
	r.each(func(f *model.CellFormat, e edges) {
		on := sides.on(e)
		if on&BorderTop != 0 {
			f.Top = b
		}
		if on&BorderBottom != 0 {
			f.Bottom = b
		}
		if on&BorderLeft != 0 {
			f.Left = b
		}
		if on&BorderRight != 0 {
			f.Right = b
		}
	})
	return nil
}

// SetAlignment aligns the content of the cells across them.
func (r *Range) SetAlignment(a Alignment) error {
	if a < AlignLeft || a > AlignJustify {
		return fmt.Errorf("kells: unknown alignment %d", a)
	}
	r.each(func(f *model.CellFormat, _ edges) { f.Align = model.Some(model.Align(a)) })
	return nil
}

// VerticalAlignment is the alignment of the content of a cell from top to
// bottom.
type VerticalAlignment int

// The vertical alignments.
const (
	AlignTop VerticalAlignment = iota
	AlignMiddle
	AlignBottom
)

// SetVerticalAlignment aligns the content of the cells from top to bottom.
func (r *Range) SetVerticalAlignment(v VerticalAlignment) error {
	if v < AlignTop || v > AlignBottom {
		return fmt.Errorf("kells: unknown vertical alignment %d", v)
	}
	r.each(func(f *model.CellFormat, _ edges) { f.VAlign = model.Some(model.VAlign(v)) })
	return nil
}

// SetWrapText wraps the text of the cells on several lines, or keeps it
// on one.
func (r *Range) SetWrapText(on bool) {
	r.each(func(f *model.CellFormat, _ edges) { f.Wrap = model.Some(on) })
}

// SetNumberFormat shows the numbers and dates of the cells in code, a
// number format of Excel such as "#,##0.00", "0.0%" or "dd/mm/yyyy", which
// ods files get translated; "" or "General" for the general format. Two
// codes stand for the short date of the language of whoever opens the file,
// as Excel names them: "mm-dd-yy", and "m/d/yy h:mm" with the time. A code
// holds 255 characters at most.
func (r *Range) SetNumberFormat(code string) error {
	if n := utf8.RuneCountInString(code); n > 255 {
		return fmt.Errorf("kells: number format of %d characters, over the 255 Excel takes", n)
	}
	if strings.EqualFold(code, "General") {
		code = ""
	}
	r.each(func(f *model.CellFormat, _ edges) { f.NumFmt = code })
	return nil
}

// The getters read the format of the first cell of the range: a value,
// and whether the cell sets it (true) or leaves the default (false).

// Font returns the font of the text of the first cell, by its name, "" for the
// default: see ThemeFont.
func (r *Range) Font() string { return r.sheet.book.Theme.Font(r.first().Font) }

// ThemeFont returns the font of the theme that Font names, and false when the
// first cell sets a font of its own or none.
func (r *Range) ThemeFont() (ThemeFont, bool) { return themeFontOf(r.first().Font) }

// Size returns the size of the font of the first cell.
func (r *Range) Size() (Length, bool) {
	s := r.first().Size
	return Length(s.Value), s.Set
}

// Bold returns whether the text of the first cell is bold.
func (r *Range) Bold() (on, set bool) { return opt(r.first().Bold) }

// Italic returns whether the text of the first cell is italic.
func (r *Range) Italic() (on, set bool) { return opt(r.first().Italic) }

// Strikethrough returns whether a line goes through the text of the first
// cell.
func (r *Range) Strikethrough() (on, set bool) { return opt(r.first().Strike) }

// Underline returns the underline of the text of the first cell.
func (r *Range) Underline() (Underline, bool) {
	u := r.first().Underline
	return Underline(u.Value), u.Set
}

// FontColor returns the color of the text of the first cell.
func (r *Range) FontColor() (Color, bool) { return color(r.first().Color) }

// FillColor returns the color the first cell is filled with, by itself or by
// the style of its table, and false when it has no fill.
func (r *Range) FillColor() (Color, bool) { return color(r.drawn().Fill) }

// Border returns the style and the color of side of the first cell, BorderTop,
// BorderBottom, BorderLeft or BorderRight, which it has by itself or by the
// style of its table: BorderNone for none.
func (r *Range) Border(side BorderSides) (BorderStyle, Color) {
	f := r.drawn()
	var b model.Border
	switch side {
	case BorderTop:
		b = f.Top
	case BorderBottom:
		b = f.Bottom
	case BorderLeft:
		b = f.Left
	case BorderRight:
		b = f.Right
	}
	return borderStyle(b)
}

// Alignment returns the alignment of the content of the first cell across
// it.
func (r *Range) Alignment() (Alignment, bool) {
	a := r.first().Align
	return Alignment(a.Value), a.Set
}

// VerticalAlignment returns the alignment of the content of the first cell
// from top to bottom.
func (r *Range) VerticalAlignment() (VerticalAlignment, bool) {
	v := r.first().VAlign
	return VerticalAlignment(v.Value), v.Set
}

// WrapText returns whether the text of the first cell wraps on several
// lines.
func (r *Range) WrapText() (on, set bool) { return opt(r.first().Wrap) }

// NumberFormat returns the number format of the first cell, "" for the
// general one.
func (r *Range) NumberFormat() string { return r.first().NumFmt }
