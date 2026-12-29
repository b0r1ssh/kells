package pptx

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// seedPresentation returns a presentation of what the reader reads: text
// boxes of formatted text, rectangles, ellipses and lines with fills,
// outlines and arrowheads.
func seedPresentation() *model.Presentation {
	bold := model.RunFormat{Bold: model.Some(true), Size: model.Some[int64](355600), Color: model.Some[model.Color](0xC00000), Font: "Arial"}
	heading := model.RunFormat{Font: model.HeadingFont.Name(), Color: model.Some((*model.Theme)(nil).At(model.Text1).Vary(0.35))}
	text := func(runs ...*model.Run) []*model.Paragraph {
		return []*model.Paragraph{{Runs: runs, Format: model.ParagraphFormat{Align: model.Some(model.AlignCenter), LineSpacing: model.Some(model.LineSpacing{Multiple: 1.5})}}}
	}
	theme := model.Theme{Colors: model.DefaultTheme.Colors, Fonts: [...]string{model.HeadingFont: "Georgia", model.BodyFont: "Verdana", model.BodyComplexFont: ""}}
	theme.Colors[model.Accent1] = 0xC0504D
	p := &model.Presentation{
		File:       model.File{Theme: &theme, TableStyles: seedTableStyles()},
		SlideWidth: 9144000, SlideHeight: 6858000,
		Slides: []*model.Slide{{Notes: text(&model.Run{Text: "notes", Link: "https://example.com/n"}),
			Background: model.Filling{HasFill: true, FillPicture: &model.PictureFill{Picture: seedPicture()}}, Shapes: []*model.Shape{
				{Kind: model.TextBoxShape, Placeholder: model.TitlePlaceholder, Frame: model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000},
					Filling: model.Filling{HasFill: true, Fill: 0xFFF2CC}, Paragraphs: text(&model.Run{Text: "Title"})},
				{Kind: model.TextBoxShape, Placeholder: model.SubtitlePlaceholder, Frame: model.Rect{X: 360000, Y: 1440000, Width: 3600000, Height: 720000}},
			}}, {Hidden: true, Background: model.Filling{HasFill: true, Fill: 0xDDEBF7}, Shapes: []*model.Shape{
			{Kind: model.TextBoxShape, Placeholder: model.ContentPlaceholder, Frame: model.Rect{X: 360000, Y: 1440000, Width: 3600000, Height: 2160000},
				Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "one"}}}, {ListLevel: 1, Runs: []*model.Run{{Text: "two"}}}}},
		}}, {Shapes: []*model.Shape{
			{Kind: model.TextBoxShape, Frame: model.Rect{X: 360000, Y: 360000, Width: 3600000, Height: 720000},
				Paragraphs: text(&model.Run{Text: "Sales "}, &model.Run{Text: "up\t12%", Format: bold}, &model.Run{Text: " here", Link: "https://example.com", Format: heading})},
			{Kind: model.DrawnShape, Frame: model.Rect{X: 360000, Y: 1440000, Width: 1800000, Height: 900000},
				Filling: model.Filling{HasFill: true, Fill: theme.At(model.Accent1)}, HasLine: true, Line: theme.At(model.Accent1).Changed(model.Shaded, 50000), LineWidth: 12700, Alt: "box", Paragraphs: text(&model.Run{Text: "a\nb"})},
			{Kind: model.DrawnShape, Geometry: model.Geometry{Preset: "ellipse"}, Frame: model.Rect{X: 2520000, Y: 1440000, Width: 900000, Height: 900000}},
			{Kind: model.LineShape, Frame: model.Rect{X: 360000, Y: 2880000, Width: 1800000, Height: 360000}, FlipH: true,
				HasLine: true, Line: 0x008000, LineWidth: 25400, HeadEnd: model.OvalArrowhead, TailEnd: model.TriangleArrowhead},
			{Kind: model.PictureShape, Frame: model.Rect{X: 4320000, Y: 360000, Width: 360000, Height: 360000}, Picture: seedPicture(), Alt: "picture",
				HasLine: true, Line: 0, LineWidth: 12700},
			{Kind: model.PictureShape, Frame: model.Rect{X: 4320000, Y: 1080000, Width: 360000, Height: 360000}, PictureLink: "https://example.com/p.png"},
			{Kind: model.TableShape, Frame: model.Rect{X: 360000, Y: 3600000, Width: 3600000, Height: 1080000}, Table: seedTable()},
			{Kind: model.TableShape, Frame: model.Rect{X: 4320000, Y: 3600000, Width: 3600000, Height: 1080000}, Table: styledTable()},
		}}},
	}
	p.Slides[0].Layout, p.Slides[1].Layout = p.Layout(model.TitleLayout), p.Layout(model.TitleContentLayout)
	seedMasters(p)
	return p
}

// seedMasters gives the first master of p what readers read of one, a background, a shape, a
// footer, numbers and a picture as bullets; and a layout a theme, a background, a shape and
// formats of its own.
func seedMasters(p *model.Presentation) {
	m, th := p.Masters[0], p.Theme
	frame := model.Rect{X: 360000, Y: 6000000, Width: 3600000, Height: 360000}
	drawn := func(c model.Color) *model.Shape {
		return &model.Shape{Kind: model.DrawnShape, Frame: frame, Filling: model.Filling{HasFill: true, Fill: c}}
	}
	m.Background = model.Filling{HasFill: true, Fill: th.At(model.Background2)}
	m.Shapes = append(m.Shapes, drawn(th.At(model.Accent2)), &model.Shape{Placeholder: model.FooterPlaceholder, Index: 3, Frame: frame})
	m.Content[1].Label = model.Some(model.ListLevel{Style: model.NumDecimal, Text: "%2.", Start: 3, Color: model.Some(th.At(model.Accent2)), Size: 80})
	m.Content[2].Label = model.Some(model.ListLevel{Style: model.NumBullet, Picture: seedPicture(), Size: 100})
	l, own := p.Layout(model.TitleContentLayout), *th
	own.Colors[model.Background1], own.Colors[model.Text1] = th.Colors[model.Text1], th.Colors[model.Background1]
	l.Theme, l.HideMasterShapes, l.Background = &own, true, model.Filling{HasFill: true, Fill: own.At(model.Background1)}
	l.Shapes = append(l.Shapes, drawn(own.At(model.Text1)))
	l.Shapes[1].Levels = model.TextLevels{{Run: model.RunFormat{Bold: model.Some(true)}, Label: model.Some(model.ListLevel{Style: model.NoLabel})}}
}

// seedPicture returns a picture of 2 by 2 pixels.
func seedPicture() *model.Picture {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2)))
	pic, _ := model.DecodePicture(b.Bytes())
	return pic
}

// seedTable returns a table of 3 by 3 cells, merged across and down, with
// fills, borders of several styles and widths of its own.
func seedTable() *model.Table {
	thin := model.Some(model.Border{Style: model.BorderThin})
	t := &model.Table{ColumnWidths: []int64{720000, 1080000, 1800000}, Merges: []model.CellRange{{Top: 0, Left: 0, Bottom: 0, Right: 1}, {Top: 1, Left: 2, Bottom: 2, Right: 2}}}
	t.Cells = make([][]model.TableCell, 3)
	for r := range t.Cells {
		t.Cells[r] = make([]model.TableCell, 3)
		for c := range t.Cells[r] {
			t.Cells[r][c] = model.TableCell{Top: thin, Bottom: thin, Left: thin, Right: thin,
				Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "cell"}}}}}
		}
	}
	t.Cells[0][0].Fill = model.Some(model.CellFill{Filled: true, Color: 0x4472C4})
	t.Cells[2][1].Bottom = model.Some(model.Border{Style: model.BorderDouble, Color: 0xC00000})
	t.Cells[2][0].Right = model.Some(model.Border{Style: model.BorderDashed, Color: 0x00C000})
	return t
}

// styledTable returns the table of seedTable in a style, with cells that set
// nothing, or take off what the style gives them.
func styledTable() *model.Table {
	t := seedTable()
	t.Style, t.Look = "Seed", model.TableLook{HeaderRow: true, FirstColumn: true, BandedRows: true}
	t.Cells[0][2], t.Cells[1][0] = model.TableCell{}, model.TableCell{Fill: model.Some(model.CellFill{}), Top: model.Some(model.Border{})}
	return t
}

// seedTableStyles returns the style of styledTable, and the one it is based
// on.
func seedTableStyles() model.TableStyles {
	s := &model.TableStyle{Name: "Seed", BasedOn: "Medium Style 2"}
	s.Parts[model.OddRows].Band = 2
	s.Parts[model.TopLeftCell].Fill = model.Some(model.CellFill{Filled: true, Color: 0xC00000, Transparency: 0.5})
	s.Parts[model.TotalRow].Run = model.RunFormat{Italic: model.Some(true), Font: "Georgia"}
	return model.TableStyles{s, model.BuiltinTableStyle("Medium Style 2", nil)}
}

// FuzzRead fuzzes the presentation, two of its slides, the master, a
// layout, the theme, a notes page and the table styles of a pptx file, in a
// package otherwise sound: reading them, then writing what is read, may not
// panic or hang.
func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	if err := (Codec{}).Write(&b, seedPresentation(), codec.Options{}); err != nil {
		f.Fatal(err)
	}
	seed, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		f.Fatal(err)
	}
	names := []string{"ppt/presentation.xml", "ppt/slides/slide1.xml", "ppt/slides/slide3.xml", "ppt/slideMasters/slideMaster1.xml",
		"ppt/slideLayouts/slideLayout2.xml", "ppt/theme/theme1.xml", "ppt/notesSlides/notesSlide1.xml", "ppt/tableStyles.xml"}
	seeds := make([][]byte, 0, len(names))
	for _, n := range names {
		data, err := seed.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		seeds = append(seeds, data)
	}
	f.Add(seeds[0], seeds[1], seeds[2], seeds[3], seeds[4], seeds[5], seeds[6], seeds[7])
	// The parts of the seed, read once: the runs only change some.
	type part struct {
		name string
		data []byte
	}
	files := make([]part, 0, len(seed.Files()))
	for _, file := range seed.Files() {
		data, err := seed.ReadFile(file.Name)
		if err != nil {
			f.Fatal(err)
		}
		files = append(files, part{file.Name, data})
	}
	f.Fuzz(func(t *testing.T, presentation, slide, shapes, master, layout, themePart, notes, styles []byte) {
		fuzzed := map[string][]byte{}
		for i, data := range [][]byte{presentation, slide, shapes, master, layout, themePart, notes, styles} {
			fuzzed[names[i]] = data
		}
		var pkg bytes.Buffer
		w := zipx.NewWriter(&pkg)
		for _, file := range files {
			data, ok := fuzzed[file.name]
			if !ok {
				data = file.data
			}
			// Stored: deflate is slow under the instrumentation of fuzzing.
			if err := w.Stored(file.name, data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zipx.NewReader(bytes.NewReader(pkg.Bytes()), int64(pkg.Len()), zipx.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		p, err := Codec{}.Read(&codec.Source{Zip: zr})
		if err != nil {
			return // errors are expected: only panics and hangs fail
		}
		_ = Codec{}.Write(io.Discard, p, codec.Options{})
	})
}
