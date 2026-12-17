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
// its top left.
type Range struct {
	sheet                    *Sheet
	top, left, bottom, right int // from 0
}

// Range returns the cells of ref: one cell, such as "B2", or a rectangle
// given by two corners, such as "A1:C3", of 1048576 cells at most.
func (s *Sheet) Range(ref string) (*Range, error) {
	first, last, isRange := strings.Cut(ref, ":")
	r1, c1, err := parseCellRef(first)
	if err != nil {
		return nil, err
	}
	r2, c2 := r1, c1
	if isRange {
		if r2, c2, err = parseCellRef(last); err != nil {
			return nil, err
		}
	}
	r := &Range{sheet: s, top: min(r1, r2), left: min(c1, c2), bottom: max(r1, r2), right: max(c1, c2)}
	if n := (r.bottom - r.top + 1) * (r.right - r.left + 1); n > maxRangeCells {
		return nil, fmt.Errorf("kells: range %s of %d cells, over the %d kells formats at once", ref, n, maxRangeCells)
	}
	return r, nil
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

// each calls fn with the format of each cell of the range, row by row.
func (r *Range) each(fn func(f *model.CellFormat, row, col int)) {
	for row := r.top; row <= r.bottom; row++ {
		for col := r.left; col <= r.right; col++ {
			fn(&r.sheet.model.Touch(row, col).Format, row, col)
		}
	}
}

// first returns the format of the first cell of the range.
func (r *Range) first() model.CellFormat {
	if c := r.sheet.model.Cell(r.top, r.left); c != nil {
		return c.Format
	}
	return model.CellFormat{}
}

// SetFont sets the font of the text of the cells, such as "Arial".
func (r *Range) SetFont(name string) { r.each(func(f *model.CellFormat, _, _ int) { f.Font = name }) }

// SetSize sets the size of the font of the cells, from 1 to 409 points, as
// Excel allows.
func (r *Range) SetSize(size Length) error {
	if size < Pt(1) || size > Pt(409) {
		return fmt.Errorf("kells: font size %v out of the range of 1 to 409 points", size)
	}
	r.each(func(f *model.CellFormat, _, _ int) { f.Size = model.Some(int64(size)) })
	return nil
}

// SetBold makes the text of the cells bold, or not bold.
func (r *Range) SetBold(on bool) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Bold = model.Some(on) })
}

// SetItalic makes the text of the cells italic, or not italic.
func (r *Range) SetItalic(on bool) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Italic = model.Some(on) })
}

// SetStrikethrough draws a line through the text of the cells, or none.
func (r *Range) SetStrikethrough(on bool) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Strike = model.Some(on) })
}

// SetUnderline underlines the text of the cells: UnderlineSingle,
// UnderlineDouble, or UnderlineNone; Excel has no other underline for
// cells.
func (r *Range) SetUnderline(u Underline) error {
	if u != UnderlineNone && u != UnderlineSingle && u != UnderlineDouble {
		return fmt.Errorf("kells: underline %d: cells take UnderlineNone, UnderlineSingle or UnderlineDouble", u)
	}
	r.each(func(f *model.CellFormat, _, _ int) { f.Underline = model.Some(model.Underline(u)) })
	return nil
}

// SetFontColor sets the color of the text of the cells.
func (r *Range) SetFontColor(c Color) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Color = model.Some(model.Color(c.rgb())) })
}

// SetFillColor fills the cells with color c.
func (r *Range) SetFillColor(c Color) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Fill = model.Some(model.Color(c.rgb())) })
}

// RemoveFill leaves the cells without fill.
func (r *Range) RemoveFill() {
	r.each(func(f *model.CellFormat, _, _ int) { f.Fill = model.Opt[model.Color]{} })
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
// BorderOutline draws one rectangle around the range.
const (
	BorderTop BorderSides = 1 << iota
	BorderBottom
	BorderLeft
	BorderRight
	BorderOutline
	BorderAll = BorderTop | BorderBottom | BorderLeft | BorderRight
)

// SetBorder draws the sides of the cells in style and color c: those of
// each cell, or with BorderOutline the outer sides of the range. Style
// BorderNone removes them.
func (r *Range) SetBorder(sides BorderSides, style BorderStyle, c Color) error {
	if style < BorderNone || style > BorderDouble {
		return fmt.Errorf("kells: unknown border style %d", style)
	}
	if sides <= 0 || sides > BorderAll|BorderOutline {
		return fmt.Errorf("kells: unknown border sides %d", sides)
	}
	b := model.Border{Style: model.BorderStyle(style), Color: model.Color(c.rgb())}
	if style == BorderNone {
		b = model.Border{}
	}
	r.each(func(f *model.CellFormat, row, col int) {
		outline := sides&BorderOutline != 0
		if sides&BorderTop != 0 || outline && row == r.top {
			f.Top = b
		}
		if sides&BorderBottom != 0 || outline && row == r.bottom {
			f.Bottom = b
		}
		if sides&BorderLeft != 0 || outline && col == r.left {
			f.Left = b
		}
		if sides&BorderRight != 0 || outline && col == r.right {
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
	r.each(func(f *model.CellFormat, _, _ int) { f.Align = model.Some(model.Align(a)) })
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
	r.each(func(f *model.CellFormat, _, _ int) { f.VAlign = model.Some(model.VAlign(v)) })
	return nil
}

// SetWrapText wraps the text of the cells on several lines, or keeps it
// on one.
func (r *Range) SetWrapText(on bool) {
	r.each(func(f *model.CellFormat, _, _ int) { f.Wrap = model.Some(on) })
}

// SetNumberFormat shows the numbers and dates of the cells in code, a
// number format of Excel such as "#,##0.00", "0.0%" or "dd/mm/yyyy", which
// ods files get translated; "" or "General" for the general format. A code
// holds 255 characters at most.
func (r *Range) SetNumberFormat(code string) error {
	if n := utf8.RuneCountInString(code); n > 255 {
		return fmt.Errorf("kells: number format of %d characters, over the 255 Excel takes", n)
	}
	if strings.EqualFold(code, "General") {
		code = ""
	}
	r.each(func(f *model.CellFormat, _, _ int) { f.NumFmt = code })
	return nil
}

// The getters read the format of the first cell of the range: a value,
// and whether the cell sets it (true) or leaves the default (false).

// Font returns the font of the text of the first cell, "" for the default.
func (r *Range) Font() string { return r.first().Font }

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

// FillColor returns the fill of the first cell, and false when it has none.
func (r *Range) FillColor() (Color, bool) { return color(r.first().Fill) }

// Border returns the border of side, BorderTop, BorderBottom, BorderLeft
// or BorderRight, of the first cell: BorderNone when it has none.
func (r *Range) Border(side BorderSides) (BorderStyle, Color) {
	f := r.first()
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
	c, _ := color(model.Some(b.Color))
	return BorderStyle(b.Style), c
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
