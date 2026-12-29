package xlsx

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestPalette checks the colors that cells take by their index in the palette of the
// workbook, which styles.xml states after the fonts, the fills and the borders.
func TestPalette(t *testing.T) {
	t.Parallel()

	const palette = `<colors><indexedColors><rgbColor rgb="00010203"/><rgbColor rgb="FF040506"/><rgbColor rgb="00070809"/></indexedColors>` +
		`<mruColors><color rgb="FF0A0B0C"/></mruColors></colors>`
	parts := partsOf(t, seedWorkbook())
	change(t, parts, stylesName,
		`<color rgb="FF336699"/>`, `<color indexed="0"/>`,
		`<fgColor rgb="FFFFFF00"/><bgColor indexed="64"/>`, `<fgColor indexed="1"/><bgColor indexed="64"/>`,
		`<top style="thin"><color rgb="FFFF0000"/></top><bottom style="thin"><color theme="4" tint="0.3999755851924192"/></bottom>`,
		`<top style="thin"><color indexed="2"/></top><bottom style="thin"><color indexed="3"/></bottom>`,
		`</tableStyles>`, `</tableStyles>`+palette)
	wb := bookOf(t, parts)
	f := wb.Format(wb.Sheets[0].FormatAt(0, 0))
	got := [...]model.Color{f.Color.Value, f.Fill.Value, f.Top.Color, f.Bottom.Color}
	// The palette of Excel gives the color this one leaves out.
	if want := [...]model.Color{0x010203, 0x040506, 0x070809, 0x00FF00}; got != want {
		t.Errorf("the text, the fill, the top and the bottom are of colors %06X, want %06X", got, want)
	}
	holds(t, partsOf(t, wb), stylesName, palette)
}
