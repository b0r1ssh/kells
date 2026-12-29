package dml

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// tableTheme returns a theme of the colors of Office 2013 to 2022, but its
// accent 1, with a plain fill and two lines, of half a point and of three.
func tableTheme(t *testing.T, accent1 string) *Theme {
	t.Helper()

	colors := ""
	for name, c := range map[string]string{"dk1": "000000", "lt1": "FFFFFF", "accent1": accent1, "accent2": "ED7D31",
		"accent3": "A5A5A5", "accent4": "FFC000", "accent5": "5B9BD5", "accent6": "70AD47"} {
		colors += `<a:` + name + `><a:srgbClr val="` + c + `"/></a:` + name + `>`
	}
	x := xmlx.NewReader(strings.NewReader(`<a:theme xmlns:a="` + opc.NSDrawing + `"><a:themeElements><a:clrScheme name="C">` + colors + `</a:clrScheme>` +
		`<a:fontScheme name="F"><a:majorFont><a:latin typeface="Head"/><a:ea typeface="HeadEA"/></a:majorFont><a:minorFont><a:latin typeface="Body"/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="S"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst>` +
		`<a:lnStyleLst><a:ln w="6350"/><a:ln w="38100"/></a:lnStyleLst></a:fmtScheme></a:themeElements></a:theme>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	th := NewTheme()
	if err := th.Read(x, DefaultColorMap); err != nil {
		t.Fatal(err)
	}
	return th
}

// readStyles reads part, the content of a part ppt/tableStyles.xml.
func readStyles(t *testing.T, part string) *TableStyles {
	t.Helper()

	x := xmlx.NewRawReader(strings.NewReader(part))
	root, err := x.Root()
	if err != nil {
		t.Fatal(err)
	}
	ts, err := ReadTableStyles(x, root)
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

// styleList returns a part ppt/tableStyles.xml of the given definitions.
func styleList(definitions ...string) string {
	return `<a:tblStyleLst xmlns:a="` + opc.NSDrawing + `" def="{0}">` + strings.Join(definitions, "") + `</a:tblStyleLst>`
}

// The styles of PowerPoint get its English names, the others keep theirs, or
// one close to it when another has it.
func TestReadTableStyles(t *testing.T) {
	t.Parallel()

	style := func(id, name string) string {
		return `<a:tblStyle styleId="` + id + `" styleName="` + name + `"/>`
	}
	ts := readStyles(t, styleList(style("{A}", "Medium Style 2 - Accent 1"), style("{b}", "House"), style("{C}", "HOUSE"), style("{B}", "Again"),
		style("", "No ID"), style("{D}", ""), style(strings.ToLower(newTableStyle), "Style moyen 2 - Accentuation 1")))
	want := map[string]string{newTableStyle: "Medium Style 2 - Accent 1", "{A}": "Medium Style 2 - Accent 1 (2)", "{B}": "House", "{C}": "HOUSE (2)", "{D}": "Table Style"}
	if len(ts.Styles) != len(want) || ts.New != "{0}" {
		t.Errorf("%d styles, %d wanted, %s for new tables", len(ts.Styles), len(want), ts.New)
	}
	for id, name := range want {
		if d := ts.Find(strings.ToLower(id)); d == nil || d.Name != name || ts.Named(strings.ToUpper(name)) != d {
			t.Errorf("style %s is %+v, want %q", id, d, name)
		}
	}

	// A table may name a style of PowerPoint its file does not define.
	const mediumStyle4 = "{D7AC3CCA-C797-4891-BE02-D94E43425B78}"
	if ts.Named("Medium Style 4") != nil {
		t.Error("the file has a style it does not define")
	}
	if d := ts.Find(mediumStyle4); d == nil || ts.Named("Medium Style 4") != d || ts.Find(mediumStyle4) != d || len(ts.Styles) != len(want)+1 {
		t.Errorf("a style of PowerPoint is %+v, of %d", d, len(ts.Styles))
	}
	if d := ts.Find("{E}"); d != nil || ts.Find("") != nil {
		t.Errorf("a style that is none is %+v", d)
	}
}

// What a definition says, in the colors, the fonts, the lines and the fills of
// a theme.
func TestTableStyle(t *testing.T) {
	t.Parallel()

	d := readStyles(t, styleList(`<a:tblStyle styleId="{1}" styleName="All">`+
		`<a:tblBg><a:fillRef idx="1"><a:schemeClr val="accent2"/></a:fillRef></a:tblBg>`+
		`<a:wholeTbl><a:tcTxStyle b="def"><a:fontRef idx="minor"><a:schemeClr val="accent3"/></a:fontRef><a:schemeClr val="tx1"/></a:tcTxStyle>`+
		`<a:tcStyle><a:tcBdr><a:left><a:ln w="28575" cmpd="sng"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:ln></a:left>`+
		`<a:right><a:ln><a:noFill/></a:ln></a:right><a:top><a:lnRef idx="2"><a:schemeClr val="accent1"/></a:lnRef></a:top>`+
		`<a:bottom><a:lnRef idx="0"/></a:bottom><a:insideH><a:ln w="6350"/></a:insideH></a:tcBdr></a:tcStyle></a:wholeTbl>`+
		`<a:band1H><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:srgbClr val="000000"><a:alpha val="50000"/></a:srgbClr></a:solidFill></a:fill></a:tcStyle></a:band1H>`+
		`<a:band2H><a:tcStyle><a:tcBdr/><a:fill><a:noFill/></a:fill></a:tcStyle></a:band2H>`+
		`<a:band1V><a:tcStyle><a:tcBdr/><a:fillRef idx="1"><a:schemeClr val="accent1"/></a:fillRef></a:tcStyle></a:band1V>`+
		`<a:band2V><a:tcStyle><a:tcBdr/><a:fillRef idx="0"/></a:tcStyle></a:band2V><a:firstCol/>`+
		`<a:firstRow><a:tcTxStyle b="on" i="off"><a:fontRef idx="major"/></a:tcTxStyle><a:tcStyle><a:tcBdr/></a:tcStyle></a:firstRow>`+
		`<a:nwCell><a:tcTxStyle i="on"><a:font><a:latin typeface="Arial"/><a:ea typeface="+mj-ea"/><a:cs typeface=""/></a:font></a:tcTxStyle></a:nwCell>`+
		`</a:tblStyle>`)).Find("{1}")
	var office *model.Theme // of the same colors
	accent1 := office.At(model.Accent1)
	want := &model.TableStyle{Name: "All"}
	whole := &want.Parts[model.WholeTable]
	whole.Run.Color = model.Some(office.At(model.Text1))
	whole.Fill = model.FillOf(model.Some(office.At(model.Accent2))) // the background, behind the cells
	whole.Lines[model.LeftLine] = model.Some(model.Border{Style: model.BorderThick, Color: accent1})
	whole.Lines[model.TopLine] = whole.Lines[model.LeftLine]
	whole.Lines[model.ColumnLine] = model.Some(UnsetLine)                            // which the definition does not name
	want.Parts[model.OddRows].Fill = model.FillOf(model.Some[model.Color](0x773F19)) // half a black over it
	want.Parts[model.EvenRows].Fill, want.Parts[model.EvenColumns].Fill = whole.Fill, whole.Fill
	want.Parts[model.OddColumns].Fill = model.FillOf(model.Some(accent1))
	want.Parts[model.HeaderRow].Run = model.RunFormat{Bold: model.Some(true), Italic: model.Some(false), Font: "+mj-lt", EastAsianFont: "+mj-ea", ComplexFont: "+mj-cs"}
	want.Parts[model.TopLeftCell].Run = model.RunFormat{Italic: model.Some(true), Font: "Arial", EastAsianFont: "+mj-ea"}
	blue := tableTheme(t, "4472C4")
	got := d.Style(blue)
	for i := range want.Parts {
		if got.Parts[i] != want.Parts[i] {
			t.Errorf("part %d\n%+v\nwant\n%+v", i, got.Parts[i], want.Parts[i])
		}
	}
	if got.Name != want.Name || d.Style(blue) != got {
		t.Error("the style has another name, or is read again")
	}

	// Another theme shows it in other colors; the file has it as the first
	// slide that uses it shows it.
	red := tableTheme(t, "C00000")
	if f := d.Style(red).Parts[model.OddColumns].Fill; f != model.FillOf(model.Some(red.own.At(model.Accent1))) {
		t.Errorf("another theme fills its columns with %+v", f)
	}
	if d.First(red) != red || d.First(blue) != red {
		t.Error("the style is not of the theme of the first slide that uses it")
	}
	// In a presentation of the other theme, it has no color of its own.
	shown := (&TableStyles{Styles: []*TableStyle{d}}).Shown(blue)[0]
	if f := shown.Parts[model.OddColumns].Fill; f != model.FillOf(model.Some[model.Color](0xC00000)) || shown.Parts[model.WholeTable].Fill != whole.Fill {
		t.Errorf("a presentation of another theme fills its columns with %+v, its cells with %+v", f, shown.Parts[model.WholeTable].Fill)
	}
}

// PowerPoint tells the rows and the columns at the ends of a table from the
// others in the styles that define them, be they empty: it shows the corners
// where two of them cross, and does not band them.
func TestTableStyleEnds(t *testing.T) {
	t.Parallel()

	const (
		// Each part has a color of its own, in the order of a definition.
		lastCol, firstCol, lastRow, firstRow = "<a:lastCol>1</a:lastCol>", "<a:firstCol>2</a:firstCol>", "<a:lastRow>3</a:lastRow>", "<a:firstRow>6</a:firstRow>"
		bottom, top                          = "<a:seCell>4</a:seCell><a:swCell>5</a:swCell>", "<a:neCell>7</a:neCell><a:nwCell>8</a:nwCell>"
	)
	bands := "<a:band1H>A</a:band1H><a:band2H>B</a:band2H>"
	for _, tt := range []struct {
		name, parts string
		want        [4]string // the colors of the cells of each row, 0 for none
	}{
		{"all of them", lastCol + firstCol + lastRow + bottom + firstRow + top, [4]string{"867", "201", "201", "534"}},
		{"without the last column", firstCol + lastRow + bottom + firstRow + top, [4]string{"866", "200", "200", "533"}},
		{"without the last row", lastCol + firstCol + bottom + firstRow + top, [4]string{"867", "201", "201", "201"}},
		{"the corners alone", bottom + top, [4]string{"000", "000", "000", "000"}},
		{"the others empty", "<a:lastCol/><a:firstCol/><a:lastRow/>" + bottom + "<a:firstRow/>" + top, [4]string{"807", "000", "000", "504"}},
		{"bands", bands + lastRow + firstRow, [4]string{"666", "AAA", "BBB", "333"}},
		{"bands alone", bands, [4]string{"AAA", "BBB", "AAA", "BBB"}},
		{"bands between empty rows", bands + "<a:lastRow/><a:firstRow/>", [4]string{"000", "AAA", "BBB", "000"}},
	} {
		parts := regexp.MustCompile(`>(\w)<`).ReplaceAllString(tt.parts, `><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:srgbClr val="00000$1"/></a:solidFill></a:fill></a:tcStyle><`)
		index := readStyles(t, styleList(`<a:tblStyle styleId="{1}" styleName="Ends">`+parts+`</a:tblStyle>`)).Find("{1}").Index(tableTheme(t, "4472C4"))
		tb := &model.Table{Style: "Ends", Look: model.TableLook{HeaderRow: true, TotalRow: true, FirstColumn: true, LastColumn: true, BandedRows: true}}
		for range tt.want {
			tb.Cells = append(tb.Cells, make([]model.TableCell, 3))
		}
		for r, want := range tt.want {
			got := ""
			for c := range want {
				got += fmt.Sprintf("%X", index.Look(tb, r, c).Fill.Color)
			}
			if got != want {
				t.Errorf("%s: row %d is %s, want %s", tt.name, r, got, want)
			}
		}
	}
}

// The definitions a writer writes for the styles of a presentation: those of
// its file and of PowerPoint as long as they show the styles as they are,
// otherwise others, in the colors of the theme where all their slides have
// them.
func TestDefineTableStyles(t *testing.T) {
	t.Parallel()

	const (
		house  = "{0A1B2C3D-0000-4000-8000-000000000001}"
		accent = `<a:schemeClr val="accent1"/>`
	)
	blue, red := tableTheme(t, "4472C4"), tableTheme(t, "C00000")
	old := readStyles(t, styleList(`<a:tblStyle styleId="`+house+`" styleName="House"><a:wholeTbl><a:tcTxStyle><a:fontRef idx="minor"/></a:tcTxStyle>`+
		`<a:tcStyle><a:tcBdr/><a:fill><a:solidFill>`+accent+`</a:solidFill></a:fill></a:tcStyle></a:wholeTbl></a:tblStyle>`))
	old.New = strings.ToLower(house)
	own := regexp.MustCompile(`^\{[0-9A-F]{8}-[0-9A-F]{4}-8[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}\}$`)
	styleOf := func(name, basedOn string, set func(s *model.TableStyle)) *model.TableStyle {
		s := &model.TableStyle{Name: name, BasedOn: basedOn}
		set(s)
		return s
	}
	file := blue.Model()
	asRead := old.Find(house).Style(blue)
	const medium2 = "Medium Style 2 - Accent 1"
	for _, tt := range []struct {
		name   string
		style  *model.TableStyle
		themes []*Theme
		id     string // "" for one of its own
		accent bool   // whether it has the first accent of the theme
	}{
		{"as read", asRead, []*Theme{blue}, house, true},
		{"on slides of two themes", asRead, []*Theme{red, blue}, house, true},
		{"on a slide of another theme", asRead, []*Theme{red}, house, false},
		{"changed", styleOf("house", "", func(s *model.TableStyle) {
			s.Parts[model.WholeTable].Fill = model.Some(model.CellFill{Filled: true, Color: 0x123456, Transparency: 0.5})
			s.Parts[model.TotalRow].Run = model.RunFormat{Bold: model.Some(true), Italic: model.Some(false), Color: model.Some[model.Color](7), Font: "Arial"}
			s.Parts[model.TotalRow].Lines[model.TopLine] = model.Some(model.Border{Style: model.BorderDouble, Color: 8})
			s.Parts[model.BottomLeftCell].Lines[model.LeftLine] = model.Some(model.Border{})
		}), []*Theme{blue}, house, false},
		{"of PowerPoint", model.BuiltinTableStyle(medium2, &file), []*Theme{blue}, newTableStyle, true},
		{"of PowerPoint, on a slide of another theme", model.BuiltinTableStyle(medium2, &file), []*Theme{red}, "", false},
		{"of Word", model.BuiltinTableStyle("Grid Table 4 Accent 1", &file), []*Theme{blue}, "", true},
		{"of Word, on slides of two themes", model.BuiltinTableStyle("Grid Table 4 Accent 1", &file), []*Theme{blue, red}, "", false},
		{"based on another", styleOf("New", medium2, func(s *model.TableStyle) {
			s.Parts[model.TopLeftCell].Fill = model.Some(model.CellFill{})
			s.Parts[model.OddRows] = model.PartFormat{Band: 2, Paragraph: model.ParagraphFormat{Align: model.Some(model.AlignRight)}}
		}), []*Theme{blue}, "", true},
	} {
		styles := model.TableStyles{tt.style, model.BuiltinTableStyle(medium2, &file)}
		out := old.Define(styles, &file, func(string) []*Theme { return tt.themes })
		d := out.Styles[0]
		if tt.id != "" && d.ID != tt.id || tt.id == "" && !own.MatchString(d.ID) || d.Name != tt.style.Name {
			t.Errorf("%s: a definition %s called %q, of ID %q wanted", tt.name, d.ID, d.Name, tt.id)
		}
		if strings.Contains(d.xml, `<a:schemeClr val="accent1"`) != tt.accent {
			t.Errorf("%s: the accent of the theme wanted %v, in %s", tt.name, tt.accent, d.xml)
		}
		if again := old.Define(styles, &file, func(string) []*Theme { return tt.themes }); again.Styles[0].ID != d.ID || again.Styles[0].xml != d.xml {
			t.Errorf("%s: defined in another way the second time", tt.name)
		}

		// Read again, it has all that definitions hold.
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		out.Write(x)
		if err := x.Flush(); err != nil {
			t.Fatal(err)
		}
		read, newTables := readStyles(t, b.String()), newTableStyle // for new tables, once their style is removed
		if d.ID == house {
			newTables = old.New
		}
		if len(read.Styles) != len(out.Styles) || read.New != newTables {
			t.Fatalf("%s: %d styles read again, %s for new tables", tt.name, len(read.Styles), read.New)
		}
		last := tt.themes[len(tt.themes)-1]
		got, want := read.Find(d.ID).Style(last), *styles.Index().Parts(tt.style)
		want = last.own.OwnStyle(&model.TableStyle{Parts: want}, &file).Parts
		for i := range want {
			want[i].Paragraph, want[i].Band = model.ParagraphFormat{}, 0
			if got.Parts[i] != want[i] {
				t.Errorf("%s: part %d read again\n%+v\nwant\n%+v", tt.name, i, got.Parts[i], want[i])
			}
			if lacks := styles.Index().Lacks(tt.style, model.TablePart(i)); got.Undefined[i] != lacks {
				t.Errorf("%s: part %d read again is left out: %v, want %v", tt.name, i, got.Undefined[i], lacks)
			}
		}
	}

	// A file without any gets the style of new tables of PowerPoint, one whose
	// new tables have another of its styles, which need no definition, keeps it.
	const grid = "{5940675A-B579-460E-94D1-54222C63F5DA}" // No Style, Table Grid
	for id, want := range map[string]string{"": newTableStyle, grid: grid, house: newTableStyle} {
		if none := (&TableStyles{New: id}).Define(nil, nil, nil); none.New != want || len(none.Styles) != 0 {
			t.Errorf("no style is defined as %+v", none)
		}
	}
}

// The styles of PowerPoint kells has: one of each ID and name, and with the
// colors of Office 2013 to 2022, those that are ready-made.
func TestBuiltinTableStyles(t *testing.T) {
	t.Parallel()

	ts := builtinTableStyles()
	if len(ts.Styles) != 74 {
		t.Errorf("%d styles, 74 wanted", len(ts.Styles))
	}
	office := tableTheme(t, "4472C4")
	for _, d := range ts.Styles {
		if strings.Contains(d.Name, "(") || !strings.Contains(d.xml, d.ID) {
			t.Errorf("a style called %q, of ID %s", d.Name, d.ID)
		}
		if d.copy().Style(office).Parts == ([model.TableParts]model.PartFormat{}) {
			t.Errorf("%s has no format", d.Name)
		}
	}
	for _, accent := range []string{"", " - Accent 1", " - Accent 2", " - Accent 3", " - Accent 4", " - Accent 5", " - Accent 6"} {
		name := "Medium Style 2" + accent
		d, want := ts.Named(name), model.BuiltinTableStyle(name, nil)
		if d == nil || want == nil {
			t.Errorf("no %s", name)
			continue
		}
		if got := d.copy().Style(office); *got != *want {
			t.Errorf("%s\n%+v\nwant\n%+v", name, got, want)
		}
	}
}

func TestTableBorders(t *testing.T) {
	t.Parallel()

	th := tableTheme(t, "4472C4")
	read := func(s string) (b model.Opt[model.Border]) {
		x := xmlx.NewReader(strings.NewReader(`<r xmlns:a="` + opc.NSDrawing + `">` + s + `</r>`))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		if err := x.Children(func(se xml.StartElement) error { b = th.ReadBorder(x, se); return nil }); err != nil {
			t.Fatal(err)
		}
		return b
	}
	for style := model.NoBorder; style <= model.BorderDouble; style++ {
		border := model.Border{Style: style, Color: 0x123456}
		if style == model.NoBorder {
			border.Color = 0
		}
		var b strings.Builder
		x := xmlx.NewWriter(&b)
		WriteBorder(x, "a:lnB", border)
		if err := x.Flush(); err != nil {
			t.Fatal(err)
		}
		if got := read(b.String()); got != model.Some(border) {
			t.Errorf("border %+v written as %s, read as %+v", border, b.String(), got)
		}
	}
	const fill = `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`
	for s, want := range map[string]model.BorderStyle{
		`<a:lnL w="0">` + fill + `</a:lnL>`:                                      model.BorderThin,
		`<a:lnL w="12700">` + fill + `</a:lnL>`:                                  model.BorderThin,
		`<a:lnL w="25400">` + fill + `</a:lnL>`:                                  model.BorderMedium,
		`<a:lnL w="38100">` + fill + `<a:prstDash val="solid"/></a:lnL>`:         model.BorderThick,
		`<a:lnL w="38100">` + fill + `<a:prstDash val="lgDashDot"/></a:lnL>`:     model.BorderDashed,
		`<a:lnL w="38100">` + fill + `<a:prstDash val="dot"/></a:lnL>`:           model.BorderDotted,
		`<a:lnL w="9525" cmpd="dbl">` + fill + `<a:prstDash val="dot"/></a:lnL>`: model.BorderDouble,
	} {
		if got := read(s); got != model.Some(model.Border{Style: want, Color: th.own.At(model.Accent1)}) {
			t.Errorf("%s is %+v, want style %v", s, got, want)
		}
	}
	// A line that says nothing of its fill is not one taken off.
	if a, b := read(`<a:lnL w="12700"/>`), read(`<a:lnL w="12700"><a:noFill/></a:lnL>`); a.Set || b != model.Some(model.Border{}) {
		t.Errorf("a line without a fill is %+v, one of no fill %+v", a, b)
	}
}

func TestReadTableProperties(t *testing.T) {
	t.Parallel()

	th := tableTheme(t, "4472C4")
	for s, want := range map[string]TableProperties{
		`<a:tblPr/>`: {},
		`<a:tblPr firstRow="1" lastRow="true" firstCol="0" lastCol="1" bandRow="1" bandCol="false"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill>` +
			`<a:tableStyleId> {A} </a:tableStyleId></a:tblPr>`: {Style: "{A}", Background: model.CellFill{Filled: true, Color: th.own.At(model.Accent1)},
			Look: model.TableLook{HeaderRow: true, TotalRow: true, LastColumn: true, BandedRows: true}},
		`<a:tblPr firstCol="1" bandCol="1"><a:noFill/></a:tblPr>`: {Look: model.TableLook{FirstColumn: true, BandedColumns: true}},
	} {
		x := xmlx.NewReader(strings.NewReader(`<r xmlns:a="` + opc.NSDrawing + `">` + s + `</r>`))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		if err := x.Children(func(se xml.StartElement) error {
			got, err := th.ReadTableProperties(x, se)
			if got != want {
				t.Errorf("%s\nis %+v\nwant %+v", s, got, want)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
}
