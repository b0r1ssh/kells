package ods

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// change replaces, in the part called name, each old by the new after it.
func change(t *testing.T, parts map[string]string, name string, oldnew ...string) {
	t.Helper()
	for i := 0; i < len(oldnew); i += 2 {
		if strings.Count(parts[name], oldnew[i]) != 1 {
			t.Fatalf("%s does not hold %q once:\n%s", name, oldnew[i], parts[name])
		}
		parts[name] = strings.Replace(parts[name], oldnew[i], oldnew[i+1], 1)
	}
}

// holds checks that the part called name holds each of wants, in order.
func holds(t *testing.T, parts map[string]string, name string, wants ...string) {
	t.Helper()
	rest := parts[name]
	for _, w := range wants {
		var ok bool
		if _, rest, ok = strings.Cut(rest, w); !ok {
			t.Errorf("%s lacks, or has out of order,\n%s\nin\n%s", name, w, parts[name])
			return
		}
	}
}

// Text, fills, borders and shapes stay linked to the theme, as LibreOffice
// links them, and the font of the cells is that of its body.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Fonts[model.BodyFont] = "Verdana"
	line := model.Border{Style: model.BorderThin, Color: model.Tint(th.At(model.Accent2), -0.249977111117893)}
	f := model.CellFormat{Font: "Georgia", Color: model.Some(th.At(model.Accent1)), Fill: model.Some(model.Tint(th.At(model.Accent1), 0.7999816888943144)), Top: line, Right: line}
	box := &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000},
		Filling: model.Filling{HasFill: true, Fill: th.At(model.Accent5)}, HasLine: true, Line: th.At(model.Accent5).Changed(model.Shaded, 50000), LineWidth: 12700}
	wb := &model.Workbook{File: model.File{Theme: &th}}
	sh := &model.Sheet{Name: "Data", Drawings: []*model.Shape{box}}
	sh.SetCell(0, model.Cell{Type: model.NumberCell, Number: 1, Format: wb.FormatID(f)})
	sh.SetCell(1, model.Cell{Type: model.NumberCell, Number: 2})
	wb.Sheets = []*model.Sheet{sh}

	parts := partsOf(t, wb)
	holds(t, parts, "styles.xml", `<office:styles><loext:theme loext:name="Kells">`, `style:font-name="Verdana"`)
	holds(t, parts, "content.xml",
		`<loext:background-complex-color loext:theme-type="accent1" loext:color-type="theme"><loext:transformation loext:type="lummod" loext:value="2000"/><loext:transformation loext:type="lumoff" loext:value="8000"/></loext:background-complex-color>`,
		`<loext:border-top-complex-color loext:theme-type="accent2" loext:color-type="theme"><loext:transformation loext:type="lummod" loext:value="7500"/></loext:border-top-complex-color><loext:border-right-complex-color `,
		`<loext:char-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:text-properties>`, `<loext:stroke-complex-color loext:theme-type="accent5"`)

	got := bookOf(t, parts)
	if *got.Theme.OrDefault() != th || got.Font != (model.RunFormat{}) {
		t.Errorf("the theme and the font read as %+v and %+v", got.Theme, got.Font)
	}
	if own := got.Shown(got.Sheets[0].Cell(0, 0)); own != f {
		t.Errorf("the cell reads as %+v, want %+v", own, f)
	}
	if own := got.Shown(got.Sheets[0].Cell(1, 0)); own != (model.CellFormat{}) {
		t.Errorf("a cell of no format reads as %+v", own)
	}
	if own := got.Sheets[0].Drawings[0]; own.Fill != box.Fill || own.Line != box.Line {
		t.Errorf("the shape reads as of a fill %x and a line %x", own.Fill, own.Line)
	}

	// The colors follow those of the theme of the file, or lose their links.
	change(t, parts, "styles.xml", `loext:name="accent1" loext:color="#4472C4"`, `loext:name="accent1" loext:color="#C0504D"`)
	got = bookOf(t, parts)
	if own := got.Shown(got.Sheets[0].Cell(0, 0)); own.Color.Value != 0x4472C4 || own.Fill.Value != f.Fill.Value.RGB() || own.Top != line {
		t.Errorf("the cell of another theme reads as %+v", own)
	}
}

// A workbook without a theme is of the default one but for its font.
func TestNoTheme(t *testing.T) {
	t.Parallel()

	wb := &model.Workbook{Sheets: []*model.Sheet{{Name: "Data"}}}
	parts := partsOf(t, wb)
	start := strings.Index(parts["styles.xml"], "<loext:theme ")
	end := strings.Index(parts["styles.xml"], "</loext:theme>") + len("</loext:theme>")
	if start < 0 {
		t.Fatalf("no theme in\n%s", parts["styles.xml"])
	}
	parts["styles.xml"] = parts["styles.xml"][:start] + parts["styles.xml"][end:]
	if got := bookOf(t, parts); got.Theme != nil {
		t.Errorf("the theme reads as %+v", got.Theme)
	}
	parts["styles.xml"] = strings.ReplaceAll(parts["styles.xml"], "Calibri", "Liberation Sans")
	if got := bookOf(t, parts); got.Theme.Font("+mn-lt") != "Liberation Sans" || got.Theme.At(model.Accent1) != (*model.Theme)(nil).At(model.Accent1) || got.Font.Font != "" {
		t.Errorf("the theme reads as %+v, the font as %+v", got.Theme, got.Font)
	}
}
