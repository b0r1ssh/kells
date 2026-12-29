package model

import (
	"strconv"
	"strings"
)

// The tints of the colors of the table styles of Excel, as it has them.
const (
	lighter80 = 0.7999816888943144
	lighter60 = 0.5999938962981048
	lighter45 = 0.449995422223579
	lighter40 = 0.3999755851924192
	lighter25 = 0.249977111117893
	lighter15 = 0.1499984740745262
	darker15  = -0.1499984740745262
	darker25  = -0.249977111117893
	darker35  = -0.3499862666707358
	darker50  = -0.499984740745262
)

// excelTableStyles are the names of the table styles of Excel, before their
// number, from 1, with how many there are.
var excelTableStyles = [...]struct {
	name  string
	count int
}{{"TableStyleLight", 21}, {"TableStyleMedium", 28}, {"TableStyleDark", 11}}

// excelTableStyle returns the place among excelTableStyles and the number of the
// table style of Excel called name, whatever the case, -1 when it has none of
// that name.
func excelTableStyle(name string) (kind, n int) {
	for i, k := range excelTableStyles {
		if len(name) > len(k.name) && strings.EqualFold(name[:len(k.name)], k.name) {
			if v, err := strconv.Atoi(name[len(k.name):]); err == nil && v > 0 && v <= k.count && strconv.Itoa(v) == name[len(k.name):] {
				return i, v
			}
		}
	}
	return -1, 0
}

// IsExcelTableStyle reports whether Excel has a table style called name,
// whatever the case, which it shows whatever a file defines under that name.
func IsExcelTableStyle(name string) bool {
	kind, _ := excelTableStyle(name)
	return kind >= 0
}

// ExcelTableStyle returns the table style of Excel called name, whatever the
// case, in the colors of th, nil for DefaultTheme; nil when it has none of that
// name. They come by seven alike, the first in black and gray, the others in the
// accent colors ([ECMA-376], presetTableStyles.xml).
func ExcelTableStyle(name string, th *Theme) *TableStyle {
	kind, n := excelTableStyle(name)
	if kind < 0 {
		return nil
	}
	const (
		light = iota
		medium
		dark
	)
	white, black := th.At(Background1), th.At(Text1)
	accent := func(k int) Color { return th.At(Text2 + ThemeColor(k)) } // from 1
	color, line, band, strong := black, black, Tint(white, darker15), Tint(white, darker35)
	if k := (n - 1) % 7; k > 0 {
		color = accent(k)
		line, band, strong = Tint(color, lighter40), Tint(color, lighter80), Tint(color, lighter60)
	}
	s := &TableStyle{Name: excelTableStyles[kind].name + strconv.Itoa(n)}
	fill := func(c Color, parts ...TablePart) {
		for _, p := range parts {
			s.Parts[p].Fill = FillOf(Some(c))
		}
	}
	text := func(c Color, bold bool, parts ...TablePart) {
		for _, p := range parts {
			s.Parts[p].Run = RunFormat{Color: Some(c), Bold: Opt[bool]{Value: bold, Set: bold}}
		}
	}
	draw := func(part TablePart, style BorderStyle, c Color, lines ...int) {
		for _, l := range lines {
			s.Parts[part].Lines[l] = Some(Border{Style: style, Color: c})
		}
	}
	// What most of them share: black text, bold at the ends of the table.
	text(black, false, WholeTable)
	text(black, true, HeaderRow, TotalRow, FirstColumn, LastColumn)
	switch family := (n - 1) / 7; {
	case kind == light && family == 0:
		if n > 1 {
			color := Tint(color, darker25)
			text(color, false, WholeTable)
			text(color, true, HeaderRow, TotalRow, FirstColumn, LastColumn)
		}
		draw(WholeTable, BorderThin, color, TopLine, BottomLine)
		draw(HeaderRow, BorderThin, color, BottomLine)
		draw(TotalRow, BorderThin, color, TopLine)
		fill(band, OddRows, OddColumns)
	case kind == light && family == 1:
		draw(WholeTable, BorderThin, color, TopLine, LeftLine, BottomLine, RightLine)
		text(white, true, HeaderRow)
		fill(color, HeaderRow)
		draw(TotalRow, BorderDouble, color, TopLine)
		for _, p := range []TablePart{OddRows, EvenRows} {
			draw(p, BorderThin, color, TopLine)
			draw(p+2, BorderThin, color, LeftLine) // the columns
		}
	case kind == light:
		draw(WholeTable, BorderThin, color, TopLine, LeftLine, BottomLine, RightLine, RowLine, ColumnLine)
		draw(HeaderRow, BorderMedium, color, BottomLine)
		draw(TotalRow, BorderDouble, color, TopLine)
		fill(band, OddRows, OddColumns)
	case kind == medium && family == 0:
		draw(WholeTable, BorderThin, line, TopLine, LeftLine, BottomLine, RightLine, RowLine)
		text(white, true, HeaderRow)
		fill(color, HeaderRow)
		draw(TotalRow, BorderDouble, color, TopLine)
		fill(band, OddRows, OddColumns)
	case kind == medium && family == 1:
		fill(band, WholeTable)
		draw(WholeTable, BorderThin, white, RowLine, ColumnLine)
		text(white, true, HeaderRow, TotalRow, FirstColumn, LastColumn)
		fill(color, HeaderRow, TotalRow, FirstColumn, LastColumn)
		draw(HeaderRow, BorderThick, white, BottomLine)
		draw(TotalRow, BorderThick, white, TopLine)
		fill(strong, OddRows, OddColumns)
	case kind == medium && family == 2:
		draw(WholeTable, BorderMedium, black, TopLine, BottomLine)
		if n == 15 {
			draw(WholeTable, BorderThin, black, LeftLine, RightLine, RowLine, ColumnLine)
		}
		text(white, true, HeaderRow, FirstColumn, LastColumn)
		fill(color, HeaderRow, FirstColumn, LastColumn)
		draw(HeaderRow, BorderMedium, black, BottomLine)
		s.Parts[TotalRow].Run = RunFormat{}
		draw(TotalRow, BorderDouble, black, TopLine)
		fill(Tint(white, darker15), OddRows, OddColumns)
	case kind == medium:
		fill(band, WholeTable)
		draw(WholeTable, BorderThin, line, TopLine, LeftLine, BottomLine, RightLine, RowLine, ColumnLine)
		draw(TotalRow, BorderMedium, color, TopLine)
		fill(strong, OddRows, OddColumns)
	case family == 0:
		text(white, false, WholeTable)
		text(white, true, HeaderRow, TotalRow, FirstColumn, LastColumn)
		whole, total, dim := color, Tint(color, darker50), Tint(color, darker25)
		if n == 1 {
			whole, total, dim = Tint(black, lighter45), Tint(black, lighter15), Tint(black, lighter25)
		}
		fill(whole, WholeTable)
		fill(black, HeaderRow)
		fill(total, TotalRow)
		fill(dim, OddRows, OddColumns, FirstColumn, LastColumn)
		draw(HeaderRow, BorderMedium, white, BottomLine)
		draw(TotalRow, BorderMedium, white, TopLine)
		draw(FirstColumn, BorderMedium, white, RightLine)
		draw(LastColumn, BorderMedium, white, LeftLine)
	default: // the last four, in two colors
		cells, head := Tint(white, darker15), black
		strong := Tint(white, darker35)
		if k := 2*(n-9) + 1; k > 0 {
			cells, strong, head = Tint(accent(k), lighter80), Tint(accent(k), lighter60), accent(k+1)
		}
		s.Parts[WholeTable].Run = RunFormat{}
		fill(cells, WholeTable)
		text(white, false, HeaderRow)
		fill(head, HeaderRow)
		draw(TotalRow, BorderDouble, black, TopLine)
		fill(strong, OddRows, OddColumns)
	}
	return s
}
