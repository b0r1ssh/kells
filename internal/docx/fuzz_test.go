package docx

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// seedDocument returns a document of paragraphs, formats, styles and
// lists, to seed the fuzzing of the reader.
func seedDocument() *model.Document {
	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1, Indent: 457200, Hanging: 228600}
	}
	footer := &model.HeaderFooter{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "page "}, {Field: model.PageNumber}, {Text: " of "}, {Field: model.PageCount}}}}}
	theme := model.Theme{Fonts: [...]string{model.HeadingFont: "Aptos Display", model.BodyFont: "Aptos", model.BodyComplexFont: "Arial"}, Colors: model.DefaultTheme.Colors}
	theme.Colors[model.Accent1] = 0x156082
	return &model.Document{
		Page:      model.PageSetup{Width: 7560000, Height: 10692000, Columns: 2, ColumnGap: model.Some[int64](360000)},
		Headers:   [model.HeaderKinds]*model.HeaderFooter{{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: "header"}}}}}, {Body: []model.Block{seedTable()}}},
		Footers:   [model.HeaderKinds]*model.HeaderFooter{footer, nil, footer},
		Watermark: "DRAFT",
		File: model.File{Theme: &theme, TableStyles: seedTableStyles(), Original: &model.Original{Format: formatName, Main: documentName, Links: []model.OriginalLink{
			{Kind: opc.RelTheme, Target: "word/theme/theme1.xml"}, {Kind: opc.RelCustomXML, Target: "customXml/item1.xml"},
		}, Parts: []model.OriginalPart{
			{Name: "word/theme/theme1.xml", MediaType: "application/vnd.openxmlformats-officedocument.theme+xml", Data: []byte(`<a:theme xmlns:a="` + opc.NSDrawing +
				`"><a:themeElements><a:fontScheme><a:majorFont><a:latin typeface="Aptos Display"/></a:majorFont><a:minorFont><a:latin typeface="Aptos"/><a:cs typeface="Arial"/></a:minorFont></a:fontScheme></a:themeElements></a:theme>`)},
			{Name: "customXml/item1.xml", MediaType: "application/xml", Data: []byte("<item/>"), Links: []model.OriginalLink{
				{ID: "rId1", Kind: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXmlProps", Target: "customXml/itemProps1.xml"},
				{ID: "rId2", Kind: opc.RelHyperlink, Target: documentName}}},
			{Name: "customXml/itemProps1.xml", MediaType: "application/vnd.openxmlformats-officedocument.customXmlProperties+xml", Data: []byte("<props/>")},
		}}},
		Styles: append(model.BuiltinStyles(), &model.Style{Name: "Strong", Kind: model.CharacterStyle, Run: model.RunFormat{Bold: model.Some(true)}}),
		Lists:  []*model.List{l},
		Body: []model.Block{
			&model.Paragraph{Style: model.HeadingStyle(1), Runs: []*model.Run{{Text: "Heading"}}},
			&model.Paragraph{Format: model.ParagraphFormat{Align: model.Some(model.AlignCenter)}, Runs: []*model.Run{
				{Text: "plain\ttab"}, {Text: "of the theme", Format: model.RunFormat{Font: model.HeadingFont.Name(), EastAsianFont: model.BodyEastAsianFont.Name(),
					Color: model.Some(theme.At(model.Accent1).Vary(-0.25)), Highlight: model.Some(theme.At(model.Accent2).Vary(0.8))}}, {Text: "bold", Style: "Strong", Format: model.RunFormat{Size: model.Some[int64](152400)}},
				{Text: "link", Link: "https://example.com"},
			}},
			&model.Paragraph{List: l, ListLevel: 1, Restart: 3, Runs: []*model.Run{{Text: "item"}}},
			seedTable(), styledTable(),
			&model.Paragraph{Runs: []*model.Run{
				{Shape: &model.Shape{Kind: model.PictureShape, Frame: model.Rect{Width: 190500, Height: 95250}, Picture: seedPicture(), Alt: "alt"}},
				{Shape: &model.Shape{Kind: model.PictureShape, Frame: model.Rect{X: 360000, Y: 180000, Width: 720000, Height: 360000},
					Picture: seedPicture(), Wrap: model.WrapSquare, HasLine: true, LineWidth: 12700}},
				{Shape: &model.Shape{Kind: model.PictureShape, Frame: model.Rect{Width: 720000, Height: 360000}, PictureLink: "https://example.com/a.png"}},
			}},
		},
	}
}

// seedTable returns a table of three by two cells, two merged, with
// borders and a fill.
func seedTable() *model.Table {
	thin := model.Some(model.Border{Style: model.BorderThin})
	t := &model.Table{Cells: make([][]model.TableCell, 2), Merges: []model.CellRange{{Top: 0, Left: 0, Bottom: 0, Right: 1}}}
	for r := range t.Cells {
		t.Cells[r] = make([]model.TableCell, 3)
		for c := range t.Cells[r] {
			t.Cells[r][c] = model.TableCell{Top: thin, Bottom: thin, Left: thin, Right: thin,
				Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "cell"}}}}}
		}
	}
	t.Cells[1][2].Fill = model.FillOf(model.Some(model.Color(0xDDEBF7)))
	t.Cells[1][2].Bottom = model.Some(model.Border{Style: model.BorderDouble, Color: 0xC00000})
	t.Cells[1][1].Fill = model.FillOf(model.Some((*model.Theme)(nil).At(model.Accent6)))
	t.Cells[1][1].Bottom = model.Some(model.Border{Style: model.BorderThin, Color: (*model.Theme)(nil).At(model.Text2).Vary(0.6)})
	return t
}

// styledTable returns the table of seedTable in a style, with a header row
// that repeats and a cell that takes off what the style gives it.
func styledTable() *model.Table {
	t := seedTable()
	t.Style, t.Look, t.HeaderRows = "Seed", model.TableLookOf(0x1E0), 1
	t.Cells[0][2], t.Cells[1][0] = model.TableCell{}, model.TableCell{Fill: model.Some(model.CellFill{}), Top: model.Some(model.Border{})}
	return t
}

// seedTableStyles returns the style of styledTable, and the one it is based
// on.
func seedTableStyles() model.TableStyles {
	s := &model.TableStyle{Name: "Seed", BasedOn: "Grid Table 4"}
	s.Parts[model.OddRows].Band = 2
	s.Parts[model.TopLeftCell].Fill = model.Some(model.CellFill{})
	return model.TableStyles{s, model.BuiltinTableStyle("Grid Table 4", nil)}
}

// seedPicture returns a picture of 2 by 2 pixels.
func seedPicture() *model.Picture {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2)))
	pic, _ := model.DecodePicture(b.Bytes())
	return pic
}

// FuzzRead fuzzes the XML parts of a docx file that the reader reads, the
// relationships of the document, which name the parts kept, and the theme,
// in a package otherwise sound: reading them, then writing what is read, may
// not panic or hang.
func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	if err := (Codec{}).Write(&b, seedDocument(), codec.Options{}); err != nil {
		f.Fatal(err)
	}
	seed, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		f.Fatal(err)
	}
	partData := func(name string) []byte {
		data, err := seed.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		return data
	}
	rels, theme := opc.RelsName(documentName), "word/theme/theme1.xml"
	f.Add(partData(documentName), partData("word/styles.xml"), partData("word/numbering.xml"), partData(rels), partData(theme))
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
	f.Fuzz(func(t *testing.T, document, styles, numbering, docRels, themePart []byte) {
		var pkg bytes.Buffer
		w := zipx.NewWriter(&pkg)
		for _, file := range files {
			data := file.data
			switch file.name {
			case documentName:
				data = document
			case "word/styles.xml":
				data = styles
			case "word/numbering.xml":
				data = numbering
			case rels:
				data = docRels
			case theme:
				data = themePart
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
		d, err := Codec{}.Read(&codec.Source{Zip: zr})
		if err != nil {
			return // errors are expected: only panics and hangs fail
		}
		_ = Codec{}.Write(io.Discard, d, codec.Options{})
	})
}
