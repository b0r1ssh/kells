package odt

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// partsOf returns the parts of the file d is written in, by name.
func partsOf(t *testing.T, d *model.Document) map[string]string {
	t.Helper()

	var b bytes.Buffer
	if err := (Codec{}).Write(&b, d, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.Files() {
		data, err := zr.ReadFile(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(data)
	}
	return parts
}

// documentOf returns the document of the file of parts.
func documentOf(t *testing.T, parts map[string]string) *model.Document {
	t.Helper()

	var b bytes.Buffer
	w := zipx.NewWriter(&b)
	for name, data := range parts {
		if err := w.Stored(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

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

// Text, cells, shapes and the background of the pages stay linked to the
// theme, as LibreOffice links them.
func TestThemeLinks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	f := model.RunFormat{Color: model.Some(th.At(model.Accent1).Vary(-0.25)), Highlight: model.Some(th.At(model.Text2).Vary(0.8))}
	line := model.Some(model.Border{Style: model.BorderThin, Color: th.At(model.Text1).Vary(0.5)})
	cell := model.TableCell{Fill: model.FillOf(model.Some(th.At(model.Accent6).Vary(0.4))), Top: line, Bottom: model.Some(model.Border{Style: model.BorderThick, Color: 0xC00000})}
	box := &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000}, Wrap: model.WrapTopBottom,
		Filling: model.Filling{HasFill: true, Fill: th.At(model.Accent1)}, HasLine: true, Line: th.At(model.Accent1).Changed(model.Shaded, 50000), LineWidth: 12700}
	d := &model.Document{Body: []model.Block{
		&model.Paragraph{Runs: []*model.Run{{Text: "a", Format: f}, {Shape: box}}},
		&model.Table{Cells: [][]model.TableCell{{cell}}},
	}, Background: model.Filling{HasFill: true, Fill: th.At(model.Background2)}, Page: model.PageSetup{Columns: 2}}
	parts := partsOf(t, d)
	holds(t, parts, "styles.xml", `<office:styles><loext:theme loext:name="Kells">`, `<loext:color loext:name="accent1" loext:color="#4472C4"/>`,
		`draw:background-size="full"><loext:fill-complex-color loext:theme-type="light2" loext:color-type="theme"/><style:columns `)
	holds(t, parts, "content.xml",
		`<loext:char-complex-color loext:theme-type="accent1" loext:color-type="theme"><loext:transformation loext:type="lummod" loext:value="7500"/></loext:char-complex-color><loext:background-complex-color loext:theme-type="dark2"`,
		`<loext:background-complex-color loext:theme-type="accent6"`, `<loext:border-top-complex-color loext:theme-type="dark1"`,
		`<loext:stroke-complex-color loext:theme-type="accent1" loext:color-type="theme"><loext:transformation loext:type="shade" loext:value="5000"/></loext:stroke-complex-color><loext:fill-complex-color loext:theme-type="accent1" loext:color-type="theme"/></style:graphic-properties>`)

	got := documentOf(t, parts)
	if got.Theme != nil {
		t.Errorf("the default theme reads as %+v", got.Theme)
	}
	p, ok := got.Body[0].(*model.Paragraph)
	if !ok || len(p.Runs) != 2 || p.Runs[1].Shape == nil {
		t.Fatalf("the document starts with %+v", got.Body[0])
	}
	if p.Runs[0].Format != f {
		t.Errorf("the text reads as %+v, want %+v", p.Runs[0].Format, f)
	}
	if sh := p.Runs[1].Shape; sh.Fill != box.Fill || sh.Line != box.Line {
		t.Errorf("the shape reads as of a fill %x and a line %x", sh.Fill, sh.Line)
	}
	if !reflect.DeepEqual(got.Background, d.Background) {
		t.Errorf("the background reads as %+v, want %+v", got.Background, d.Background)
	}
	tbl, ok := got.Body[1].(*model.Table)
	if !ok || tbl.Cells[0][0].Fill != cell.Fill || tbl.Cells[0][0].Top != cell.Top || tbl.Cells[0][0].Bottom != cell.Bottom {
		t.Errorf("the cell reads as %+v, want %+v", got.Body[1], cell)
	}

	// The colors follow those of the theme of the file, or lose their links.
	change(t, parts, "styles.xml", `loext:name="accent1" loext:color="#4472C4"`, `loext:name="accent1" loext:color="#C0504D"`)
	got = documentOf(t, parts)
	if c := got.Theme.At(model.Accent1).RGB(); c != 0xC0504D {
		t.Errorf("the theme reads as of %x", c)
	}
	if p, ok = got.Body[0].(*model.Paragraph); !ok || p.Runs[0].Format.Color.Value != f.Color.Value.RGB() || p.Runs[1].Shape.Fill != 0x4472C4 {
		t.Errorf("the text of another theme reads as %+v", got.Body[0])
	}
}

// The fonts of the theme are those of the default text and of the headings,
// which take them from it.
func TestThemeFonts(t *testing.T) {
	t.Parallel()

	th := model.DefaultTheme
	th.Fonts = [...]string{model.HeadingFont: "Georgia", model.BodyFont: "Verdana", model.BodyEastAsianFont: "SimSun", model.BodyComplexFont: ""}
	th.Fonts[model.HeadingEastAsianFont] = "SimSun"
	body := model.RunFormat{Font: "+mn-lt", EastAsianFont: "+mn-ea", ComplexFont: "+mn-lt"}
	d := &model.Document{File: model.File{Theme: &th}, DefaultRun: body, Styles: model.BuiltinStyles()}
	for _, s := range d.Styles {
		if s.Outline > 0 || s.Name == model.TitleStyle {
			s.Run.Font = "+mj-lt"
		}
	}
	d.Style(model.HeadingStyle(3), model.ParagraphStyle).Run.Font = "Arial"
	d.Body = []model.Block{&model.Paragraph{Style: model.HeadingStyle(1), Runs: []*model.Run{{Text: "a", Format: model.RunFormat{Font: "Georgia"}}}}}
	parts := partsOf(t, d)
	holds(t, parts, "styles.xml", `<style:font-face style:name="SimSun"`, `<style:font-face style:name="Georgia"`, `style:font-name="Verdana" style:font-name-asian="SimSun" style:font-name-complex="Verdana"`)

	got := documentOf(t, parts)
	if *got.Theme.OrDefault() != th || got.DefaultRun != body {
		t.Errorf("the fonts read as %q, the text as %+v, want %q and %+v", got.Theme.OrDefault().Fonts, got.DefaultRun, th.Fonts, body)
	}
	for name, want := range map[string]string{model.NormalStyle: "", model.HeadingStyle(1): "+mj-lt", model.HeadingStyle(2): "+mj-lt", model.HeadingStyle(3): "Arial", model.TitleStyle: "+mj-lt"} {
		if s := got.Style(name, model.ParagraphStyle); s == nil || s.Run.Font != want {
			t.Errorf("the style %s reads as %+v, want one of the font %q", name, s, want)
		}
	}
	if p, ok := got.Body[0].(*model.Paragraph); !ok || p.Runs[0].Format.Font != "Georgia" {
		t.Errorf("the text of a font of its own reads as %+v", got.Body[0])
	}
}
