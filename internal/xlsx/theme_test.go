package xlsx

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// themedBook returns a workbook of a cell of format f, and its sheet.
func themedBook(f model.CellFormat) (*model.Workbook, *model.Sheet) {
	wb := &model.Workbook{}
	sh := &model.Sheet{Name: "Data"}
	sh.SetCell(0, model.Cell{Type: model.NumberCell, Number: 1, Format: wb.FormatID(f)})
	wb.Sheets = []*model.Sheet{sh}
	return wb, sh
}

// Text, fills, borders and tabs stay linked to the theme, as Excel links them,
// with its fonts.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	line := model.Border{Style: model.BorderThin, Color: model.Tint(th.At(model.Accent2), -0.249977111117893)}
	f := model.CellFormat{Font: model.HeadingFont.Name(), Color: model.Some(th.At(model.Accent1)), Fill: model.Some(model.Tint(th.At(model.Accent1), 0.7999816888943144)), Top: line}
	wb, sh := themedBook(f)
	sh.TabColor = model.Some(th.At(model.Accent6))
	style := &model.TableStyle{Name: "Mine"}
	style.Parts[model.HeaderRow] = model.PartFormat{Fill: model.FillOf(model.Some(th.At(model.Text2))), Run: model.RunFormat{Color: model.Some(th.At(model.Accent1).Changed(model.Shaded, 50000))}}
	wb.TableStyles = model.TableStyles{style}

	parts := partsOf(t, wb)
	holds(t, parts, stylesName, `<font><sz val="11"/><color theme="1"/><name val="Calibri"/><family val="2"/><scheme val="minor"/></font>`,
		`<font><sz val="11"/><color theme="4"/><name val="Calibri Light"/><family val="2"/><scheme val="major"/></font>`,
		`<patternFill patternType="solid"><fgColor theme="4" tint="0.7999816888943144"/><bgColor indexed="64"/></patternFill>`,
		`<top style="thin"><color theme="5" tint="-0.249977111117893"/></top>`,
		`<dxf><font><color rgb="FF2F528F"/></font><fill><patternFill patternType="solid"><fgColor theme="3"/><bgColor theme="3"/></patternFill></fill></dxf>`) // Excel has no such shade
	holds(t, parts, sheetName(0), `<tabColor theme="9"/>`)
	holds(t, parts, themeName, `<a:accent1><a:srgbClr val="4472C4"/>`)

	got := bookOf(t, parts)
	if got.Theme != nil || got.Font != (model.RunFormat{}) {
		t.Errorf("the default theme and font read as %+v and %+v", got.Theme, got.Font)
	}
	if own := got.Shown(got.Sheets[0].Cell(0, 0)); own != f {
		t.Errorf("the cell reads as %+v, want %+v", own, f)
	}
	if got.Sheets[0].TabColor != sh.TabColor {
		t.Errorf("the tab reads as %+v", got.Sheets[0].TabColor)
	}
}

// A font is that of the theme when its scheme says so and its name agrees.
func TestReadScheme(t *testing.T) {
	t.Parallel()

	wb, _ := themedBook(model.CellFormat{Font: "Arial"})
	const own = `<name val="Arial"/><family val="2"/>`
	for _, tt := range []struct{ font, want string }{
		{own, "Arial"}, {own + `<scheme val="minor"/>`, "Arial"}, {own + `<scheme val="none"/>`, "Arial"},
		{`<scheme val="major"/><name val="Calibri Light"/>`, "+mj-lt"},
	} {
		parts := partsOf(t, wb)
		change(t, parts, stylesName, own, tt.font)
		got := bookOf(t, parts)
		if f := got.Shown(got.Sheets[0].Cell(0, 0)).Font; f != tt.want {
			t.Errorf("%s reads as %q, want %q", tt.font, f, tt.want)
		}
	}
	// The default font of the theme is that of a workbook that sets none.
	parts := partsOf(t, wb)
	change(t, parts, stylesName, `<name val="Calibri"/><family val="2"/><scheme val="minor"/>`, `<name val="Calibri"/>`)
	if got := bookOf(t, parts).Font.Font; got != "Calibri" {
		t.Errorf("a default font of no scheme reads as %q", got)
	}
}

// A theme read stays as it is but for what changes in it; a workbook without
// one is of that of Excel, and gets it.
func TestKeptTheme(t *testing.T) {
	t.Parallel()

	fill := func(wb *model.Workbook) model.Color { return wb.Shown(wb.Sheets[0].Cell(0, 0)).Fill.Value }
	wb, _ := themedBook(model.CellFormat{Fill: model.Some((*model.Theme)(nil).At(model.Accent1))})
	parts := partsOf(t, wb)
	change(t, parts, themeName, `<a:clrScheme name="Kells">`, `<a:clrScheme name="Own">`)
	got := bookOf(t, parts)
	if again := partsOf(t, got); again[themeName] != parts[themeName] {
		t.Errorf("the theme is written back as\n%s", again[themeName])
	}
	model.ChangeTheme(got, got.Theme.WithColor(model.Accent1, 0xC0504D))
	again := partsOf(t, got)
	holds(t, again, themeName, `<a:clrScheme name="Own">`, `<a:accent1><a:srgbClr val="C0504D"/></a:accent1><a:accent2><a:srgbClr val="ED7D31"/>`)
	holds(t, again, stylesName, `<fgColor theme="4"/>`)
	if c := fill(bookOf(t, again)); c != fill(got) || c.RGB() != 0xC0504D {
		t.Errorf("the fill reads as %s, want C0504D", c.Hex())
	}

	delete(parts, themeName)
	got = bookOf(t, parts)
	if *got.Theme != excelTheme || fill(got) != excelTheme.At(model.Accent1) {
		t.Errorf("a workbook without a theme is of %+v, its fill %s", got.Theme, fill(got).Hex())
	}
	again = partsOf(t, got)
	holds(t, again, themeName, `<a:accent1><a:srgbClr val="156082"/>`, `<a:latin typeface="Aptos Display"/>`, `<a:latin typeface="Aptos Narrow"/>`)
	if n := strings.Count(again["xl/_rels/workbook.xml.rels"], "relationships/theme"); n != 1 {
		t.Errorf("the workbook points to %d themes", n)
	}
}

// The table styles of Excel stay those of Excel in another theme.
func TestThemeOfTableStyles(t *testing.T) {
	t.Parallel()

	wb, _ := themedBook(model.CellFormat{})
	for _, name := range []string{"TableStyleLight9", "TableStyleMedium2", "TableStyleDark3"} {
		wb.TableStyles = append(wb.TableStyles, model.ExcelTableStyle(name, nil))
	}
	model.ChangeTheme(wb, wb.Theme.WithColor(model.Accent1, 0x9BBB59))
	model.ChangeTheme(wb, wb.Theme.WithColor(model.Accent2, 0x8064A2))
	if parts := partsOf(t, wb); strings.Contains(parts[stylesName], "dxf") {
		t.Errorf("the styles of Excel are defined anew:\n%s", parts[stylesName])
	}
}
