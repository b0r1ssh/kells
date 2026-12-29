package model

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A color holds the link it has beside its red, green and blue.
func TestColorLink(t *testing.T) {
	t.Parallel()

	for to := range ThemeColors {
		for change := Unchanged; change <= Shaded; change++ {
			for _, amount := range []int{0, 1, 40000, Whole} {
				l := ColorLink{To: to, Change: change, Amount: amount}
				c := Color(0x12AB34).Linked(l)
				if change == Unchanged {
					l.Amount = 0
				}
				if got, ok := c.Link(); !ok || got != l || c.RGB() != 0x12AB34 || c.Hex() != "12AB34" {
					t.Errorf("%+v: a color %s linked by %+v, %t", l, c.Hex(), got, ok)
				}
				if again := c.Linked(ColorLink{To: Text1}); again != Color(0x12AB34).Linked(ColorLink{To: Text1}) {
					t.Errorf("%+v: linked again, %x", l, again)
				}
			}
		}
	}
	if l, ok := Color(0xFFFFFF).Link(); ok || l != (ColorLink{}) {
		t.Errorf("a fixed color has the link %+v", l)
	}
}

// The variants of a color are those of PowerPoint, and a color of the theme
// stays linked to it as long as its variant is one of the menus of Office.
func TestVary(t *testing.T) {
	t.Parallel()

	var th *Theme
	accent := th.At(Accent1)
	lighter := func(rgb Color, amount int) Color {
		return rgb.Linked(ColorLink{To: Accent1, Change: Lighter, Amount: amount})
	}
	darker := func(rgb Color, amount int) Color {
		return rgb.Linked(ColorLink{To: Accent1, Change: Darker, Amount: amount})
	}
	for _, tt := range []struct {
		name string
		got  Color
		want Color
	}{
		{"40% lighter", accent.Vary(0.4), lighter(0x8FAADC, 40000)},
		{"80% lighter", accent.Vary(0.8), lighter(0xDAE3F3, 80000)},
		{"25% darker", accent.Vary(-0.25), darker(0x2F5597, 25000)},
		{"50% darker", accent.Vary(-0.5), darker(0x203864, 50000)},
		{"more than all the way", accent.Vary(3), lighter(0xFFFFFF, Whole)},
		{"to black", accent.Vary(math.Inf(-1)), darker(0, Whole)},
		{"not at all", accent.Vary(0), accent},
		{"by no number", accent.Vary(math.NaN()), accent},
		{"lighter twice", accent.Vary(0.5).Vary(0.6), lighter(accent.Vary(0.8).RGB(), 80000)},
		{"darker twice", accent.Vary(-0.5).Vary(-0.5), darker(accent.Vary(-0.75).RGB(), 75000)},
		{"lighter then darker", accent.Vary(0.5).Vary(-0.1), accent.RGB().Vary(0.5).Vary(-0.1)},
		{"a fixed color", Color(0x4472C4).Vary(0.4), 0x8FAADC},
		{"black", Color(0).Vary(0.35), 0x595959},
		{"the outline of new shapes", th.Color(ColorLink{To: Accent1, Change: Shaded, Amount: 50000}),
			Color(0x2F528F).Linked(ColorLink{To: Accent1, Change: Shaded, Amount: 50000})},
		{"a tint of DrawingML", th.Color(ColorLink{To: Accent1, Change: Tinted, Amount: 40000}),
			Color(0xCFD5EA).Linked(ColorLink{To: Accent1, Change: Tinted, Amount: 40000})},
		{"a tint that is all of it", accent.Changed(Tinted, Whole), accent},
		{"a shade that leaves none of it", accent.Changed(Shaded, 0), Color(0).Linked(ColorLink{To: Accent1, Change: Shaded})},
	} {
		twice := tt.name == "lighter twice" || tt.name == "darker twice" // rounded twice
		if tt.got != tt.want && !twice || !near(tt.got, tt.want) {
			t.Errorf("%s: %s linked by %x, want %s by %x", tt.name, tt.got.Hex(), tt.got>>rgbBits, tt.want.Hex(), tt.want>>rgbBits)
		}
	}
}

// The tints of SpreadsheetML are whole percentages where Excel means them,
// and come back as they were, whatever their step.
func TestTintLink(t *testing.T) {
	t.Parallel()

	accent := DefaultTheme.At(Accent1)
	for _, tt := range []struct {
		tint float64
		want ColorLink
	}{
		{lighter40, ColorLink{Accent1, Lighter, 40000}}, {lighter80, ColorLink{Accent1, Lighter, 80000}},
		{lighter15, ColorLink{Accent1, Lighter, 15000}}, {darker25, ColorLink{Accent1, Darker, 25000}},
		{darker50, ColorLink{Accent1, Darker, 50000}}, {-0.0999786370433668, ColorLink{Accent1, Darker, 10000}},
		{0.4, ColorLink{Accent1, Lighter, 40000}}, {1, ColorLink{Accent1, Lighter, Whole}},
	} {
		l, _ := Tint(accent, tt.tint).Link()
		if tint, ok := l.Tint(); l != tt.want || !ok || tt.tint != 0.4 && tint != tt.tint {
			t.Errorf("a tint of %v is %+v, written %v", tt.tint, l, tint)
		}
	}
	for step := 1; step <= tintSteps; step++ {
		for _, sign := range []float64{1, -1} {
			want := sign * float64(step) / tintSteps
			l, _ := Tint(accent, want).Link()
			if tint, ok := l.Tint(); !ok || tint != want {
				t.Fatalf("a tint of %v is %+v, written %v", want, l, tint)
			}
		}
	}
	if c := Tint(0x4472C4, 0.4); c != c.RGB() {
		t.Errorf("a tint links a fixed color: %x", c)
	}
	if c := Tint(accent.Vary(0.5), 0.4); c != c.RGB() {
		t.Errorf("a tint of a variant keeps its link: %x", c)
	}
	for _, change := range []ColorChange{Tinted, Shaded} {
		if tint, ok := (ColorLink{Change: change, Amount: 50000}).Tint(); ok {
			t.Errorf("change %d is a tint of %v", change, tint)
		}
	}
}

func TestThemeFont(t *testing.T) {
	t.Parallel()

	th := &Theme{Fonts: [...]string{"a", "b", "c", "d", "e", "f"}}
	for f, want := range th.Fonts {
		name := ThemeFont(f).Name()
		if got, ok := ThemeFontNamed(name); !ok || got != ThemeFont(f) || th.Font(name) != want {
			t.Errorf("%s stands for font %d, %t: %q", name, got, ok, th.Font(name))
		}
	}
	var none *Theme
	if got := none.Font(HeadingFont.Name()) + ", " + none.Font(BodyFont.Name()) + ", " + none.Font("Arial"); got != "Calibri Light, Calibri, Arial" {
		t.Errorf("the default theme has the fonts %s", got)
	}
	if f, ok := ThemeFontNamed("+mn-xx"); ok || none.Font("+mn-xx") != "+mn-xx" {
		t.Errorf("+mn-xx stands for font %d", f)
	}
}

// A file holds a color linked to its theme only as its theme gives it, within
// what office suites round otherwise.
func TestThemeOwn(t *testing.T) {
	t.Parallel()

	other := DefaultTheme
	other.Colors[Accent1] = 0xC00000
	accent := DefaultTheme.At(Accent1)
	excel := Tint(accent, lighter40) // a unit away from PowerPoint
	for _, tt := range []struct {
		name    string
		th      *Theme
		c, want Color
	}{
		{"its own", nil, accent, accent},
		{"of the same theme", &DefaultTheme, accent, accent},
		{"rounded otherwise", nil, excel, excel},
		{"of another theme", &other, accent, 0x4472C4},
		{"a variant of another theme", &other, accent.Vary(0.4), 0x8FAADC},
		{"another color of that theme", &other, other.At(Accent2), other.At(Accent2)},
		{"fixed", nil, 0x4472C4, 0x4472C4},
	} {
		if got := tt.th.Own(tt.c); got != tt.want {
			t.Errorf("%s: %x, want %x", tt.name, got, tt.want)
		}
	}
	if th := (*Theme)(nil); th.Gives(th.At(Background1).RGB()) || !th.Gives(th.At(Background1)) {
		t.Error("a theme gives a color that is not linked, or not one that is")
	}
}

// What a file of another theme takes keeps its look, its colors and its fonts
// linked where both themes have the same.
func TestThemeOwnStyle(t *testing.T) {
	t.Parallel()

	other := DefaultTheme
	other.Colors[Accent1], other.Fonts[HeadingFont], other.Fonts[BodyEastAsianFont] = 0xC00000, "Georgia", "SimSun"
	var th *Theme
	s := &TableStyle{Name: "Style"}
	part := &s.Parts[HeaderRow]
	part.Fill, part.Lines[TopLine] = fill(th.At(Accent1)), Some(line(th.At(Accent2)))
	part.Run = RunFormat{Font: "+mj-lt", EastAsianFont: "+mn-ea", ComplexFont: "Arial", Color: Some(th.At(Text1)), Highlight: Some(th.At(Accent1).Vary(0.4))}
	if th.OwnStyle(s, &DefaultTheme) != s {
		t.Error("a style of the same theme is copied")
	}
	want := *part
	want.Fill, want.Run.Font, want.Run.EastAsianFont, want.Run.Highlight = fill(0x4472C4), "Calibri Light", "", Some(Color(0x8FAADC))
	got := other.OwnStyle(s, th)
	if got.Name != "Style" || got.Parts[HeaderRow] != want {
		t.Errorf("another theme has\n%+v\nwant\n%+v", got.Parts[HeaderRow], want)
	}
	if part.Run.Font != "+mj-lt" || part.Fill != fill(th.At(Accent1)) {
		t.Errorf("the style changes: %+v", *part)
	}
}

// Changing a color of the theme changes the colors linked to it, and no
// other.
func TestSetThemeColor(t *testing.T) {
	t.Parallel()

	th := DefaultTheme
	accent, other := th.At(Accent1), th.At(Accent2)
	stray := Color(0x00FF00).Linked(ColorLink{To: Accent1}) // of the theme of another master
	red := Theme{Colors: th.Colors, Fonts: th.Fonts}
	red.Colors[Accent1] = 0xC0504D // whose variants Excel rounds otherwise

	run := func(c Color) *Run { return &Run{Format: RunFormat{Color: Some(c)}} }
	d := &Document{Body: []Block{&Paragraph{Runs: []*Run{run(accent), run(accent.Vary(0.4)), run(other), run(0x4472C4), run(stray), {}}}}}
	SetThemeColor(d, Accent1, Color(0xC0504D).Linked(ColorLink{To: Text1}))
	got := d.Body[0].(*Paragraph).Runs
	want := []Color{red.At(Accent1), red.At(Accent1).Vary(0.4), other, 0x4472C4, stray, 0}
	for i, r := range got {
		if r.Format.Color.Value != want[i] || r.Format.Color.Set != (i < 5) {
			t.Errorf("run %d is of color %x, want %x", i, r.Format.Color.Value, want[i])
		}
	}
	if *d.Theme != red || DefaultTheme != th {
		t.Errorf("the theme is %x, that of the others %x", d.Theme.Colors, DefaultTheme.Colors)
	}

	// A slide of another theme keeps its colors, but for those of its notes.
	fill := func() Filling { return Filling{HasFill: true, Fill: accent} }
	notes := func() []*Paragraph { return []*Paragraph{{Runs: []*Run{run(accent)}}} }
	p := &Presentation{Slides: []*Slide{
		{Background: fill(), Shapes: []*Shape{{Filling: fill()}}, Notes: notes()},
		{Background: fill(), Shapes: []*Shape{{Filling: fill()}}, Notes: notes(), Theme: &th},
	}}
	SetThemeColor(p, Accent1, 0xC0504D)
	for i, want := range []Color{red.At(Accent1), accent} {
		s := p.Slides[i]
		if got := s.Notes[0].Runs[0].Format.Color.Value; s.Background.Fill != want || s.Shapes[0].Fill != want || got != red.At(Accent1) || *p.ThemeOf(s) != []Theme{red, th}[i] {
			t.Errorf("slide %d is of colors %x and %x, its notes %x, its theme %x", i, s.Background.Fill, s.Shapes[0].Fill, got, p.ThemeOf(s).Colors)
		}
	}
	SetThemeColor(p, Accent1, 0x4472C4)
	if p.Theme != nil {
		t.Errorf("the default theme is %+v", p.Theme)
	}

	// The formats of the cells of a workbook change as one.
	wb := &Workbook{}
	id := wb.FormatID(CellFormat{Fill: Some(accent)})
	SetThemeColor(wb, Accent1, 0xC0504D)
	if f := (CellFormat{Fill: Some(red.At(Accent1))}); wb.Format(id) != f || wb.FormatID(f) != id {
		t.Errorf("format %d is %+v, and that color format %d of %d", id, wb.Format(id), wb.FormatID(f), len(wb.Formats))
	}
}

// The ready-made table styles are those of the theme, whatever the order in
// which its colors change, but for the ones something changed, whose colors
// follow it.
func TestReadyMadeStylesOfTheme(t *testing.T) {
	t.Parallel()

	const ready, own = "Medium Style 2 - Accent 1", "Medium Style 2 - Accent 2"
	for _, order := range [][2]ThemeColor{{Background1, Text1}, {Text1, Background1}} {
		p := &Presentation{File: File{TableStyles: TableStyles{BuiltinTableStyle(ready, nil), BuiltinTableStyle(own, nil)}}}
		p.TableStyles[1].Parts[HeaderRow].Run.Bold = Opt[bool]{}
		for _, to := range order {
			SetThemeColor(p, to, map[ThemeColor]Color{Background1: 0x1F2937, Text1: 0xF9FAFB}[to])
		}
		if s := p.TableStyles[0]; *s != *BuiltinTableStyle(ready, p.Theme) || s.Parts[WholeTable].Run.Color != Some(p.Theme.At(Background1)) {
			t.Errorf("%v: the ready-made style is %+v", order, s.Parts[WholeTable])
		}
		if s := p.TableStyles[1]; s.Parts[WholeTable].Run.Color != Some(p.Theme.At(Text1)) || s.Parts[HeaderRow].Run.Bold.Set {
			t.Errorf("%v: the changed style is %+v", order, s.Parts[WholeTable])
		}
	}
}

// A workbook changes its colors as Excel makes them lighter and darker, and
// those of the outlines of shapes as DrawingML does.
func TestSetThemeColorOfWorkbook(t *testing.T) {
	t.Parallel()

	var th *Theme
	accent := th.At(Accent1)
	shape := &Shape{HasLine: true, Line: accent.Changed(Shaded, 50000), Filling: Filling{HasFill: true, Fill: accent.Vary(0.4)}}
	wb := &Workbook{Sheets: []*Sheet{{TabColor: Some(Tint(accent, lighter40)), Drawings: []*Shape{shape}}}}
	SetThemeColor(wb, Accent1, 0xC0504D)
	own := wb.Theme.At(Accent1)
	if got, want := wb.Sheets[0].TabColor.Value, Tint(own, lighter40); got != want {
		t.Errorf("the tab is of %x, want %x", got, want)
	}
	if want := own.Changed(Shaded, 50000); shape.Line != want {
		t.Errorf("the outline is of %x, want %x", shape.Line, want)
	}
	if link, _ := shape.Fill.Link(); link != (ColorLink{To: Accent1, Change: Lighter, Amount: 40000}) || !wb.Theme.Gives(shape.Fill) {
		t.Errorf("the fill is of %x, linked by %+v", shape.Fill, link)
	}
}

// The text of a file of another theme keeps its look: the same paragraphs
// when both have the same.
func TestOwnParagraphs(t *testing.T) {
	t.Parallel()

	other := DefaultTheme
	other.Colors[Accent1], other.Fonts[BodyFont] = 0xC00000, "Verdana"
	f := RunFormat{Font: "+mn-lt", Color: Some(other.At(Accent1)), Highlight: Some(other.At(Accent2))}
	ps := []*Paragraph{{Style: "Style", Runs: []*Run{{Text: "a", Format: f}, {Text: "b"}}}}
	var th *Theme
	if got := th.OwnParagraphs(ps, &DefaultTheme); &got[0] != &ps[0] {
		t.Error("the text of the same theme is copied")
	}
	got := th.OwnParagraphs(ps, &other)
	want := RunFormat{Font: "Verdana", Color: Some(Color(0xC00000)), Highlight: f.Highlight}
	if p := got[0]; p.Style != "Style" || len(p.Runs) != 2 || p.Runs[0].Text != "a" || p.Runs[0].Format != want || p.Runs[1].Format != (RunFormat{}) {
		t.Errorf("in another theme the text is %+v, want one of %+v", p, want)
	}
	if ps[0].Runs[0].Format != f {
		t.Errorf("the text changes to %+v", ps[0].Runs[0].Format)
	}
}

// A presentation of one theme is itself; the slides of another one are copies
// that show the same in it.
func TestInOneTheme(t *testing.T) {
	t.Parallel()

	other := DefaultTheme
	other.Colors[Background1], other.Colors[Text1], other.Colors[Accent1] = 0x203040, 0xF0F0F0, 0xC00000
	other.Fonts[HeadingFont], other.Fonts[BodyFont], other.Fonts[BodyEastAsianFont] = "Georgia", "Verdana", "SimSun"
	run := func(font string) *Paragraph { return &Paragraph{Runs: []*Run{{Format: RunFormat{Font: font}}}} }
	red := run("")
	red.Runs[0].Format.Color = Some(Color(0xFF0000))
	header := &TableStyle{Name: "House"}
	header.Parts[HeaderRow].Run = RunFormat{Font: "Arial", Color: Some(DefaultTheme.At(Accent2))}
	cells := func(ps ...*Paragraph) []TableCell {
		return []TableCell{{Paragraphs: ps, Fill: fill(other.At(Accent1).Vary(0.4))}}
	}
	own := &Slide{Theme: &other, Background: Filling{HasFill: true, Fill: other.At(Accent1)}, Notes: []*Paragraph{run("+mn-lt")}, Shapes: []*Shape{
		{Placeholder: TitlePlaceholder, Paragraphs: []*Paragraph{run("")}},
		{Kind: DrawnShape, Filling: Filling{HasFill: true, Fill: other.At(Accent2)}, Paragraphs: []*Paragraph{run(""), run("+mj-lt"), run("Arial")}},
		{Kind: GroupShape, Shapes: []*Shape{{Paragraphs: []*Paragraph{run("+mn-ea"), red}}}},
		{Kind: TableShape, Table: &Table{Style: "House", Look: TableLook{HeaderRow: true}, Cells: [][]TableCell{cells(run("")), cells(run(""), red)}}},
	}}
	bare := &Slide{Theme: &other}
	first, away := &Slide{Shapes: []*Shape{{Paragraphs: []*Paragraph{run("")}}}}, &Slide{}
	first.Shapes[0].Action, own.Shapes[0].Action = Action{Kind: SlideAction, Slide: own}, Action{Kind: SlideAction, Slide: own}
	own.Shapes[1].Action = Action{Kind: SlideAction, Slide: away} // out of the presentation
	one := &Presentation{Slides: []*Slide{first}}
	if one.InOneTheme() != one {
		t.Error("a presentation of one theme is copied")
	}
	p := &Presentation{Slides: []*Slide{first, own, bare}}
	p.TableStyles = TableStyles{header}
	got := p.InOneTheme()
	s := got.Slides[1]
	if got == p || got.Slides[0] == first || s == own || p.Slides[0] != first || p.Slides[1] != own {
		t.Fatal("the presentation is not a copy")
	}
	if got.Slides[0].Shapes[0].Action.Slide != s || s.Shapes[0].Action.Slide != s || s.Shapes[1].Action.Slide != away || first.Shapes[0].Action.Slide != own {
		t.Error("the clicks do not go to the copies")
	}
	texts := func(ps []*Paragraph) string {
		s := make([]string, 0, len(ps))
		for _, p := range ps {
			f := p.Runs[0].Format
			s = append(s, fmt.Sprintf("%s %v %06X", f.Font, f.Color.Set, uint64(f.Color.Value)))
		}
		return strings.Join(s, ", ")
	}
	table := s.Shapes[3].Table.Cells
	for _, tt := range []struct {
		name string
		ps   []*Paragraph
		want string
	}{
		{"title", s.Shapes[0].Paragraphs, "Georgia true F0F0F0"},
		{"shape", s.Shapes[1].Paragraphs, "Verdana false 000000, Georgia false 000000, Arial false 000000"},
		{"text box", s.Shapes[2].Shapes[0].Paragraphs, "SimSun true F0F0F0, Verdana true FF0000"},
		{"header", table[0][0].Paragraphs, " false 000000"}, // that of the style
		{"cell", table[1][0].Paragraphs, "Verdana true F0F0F0, Verdana true FF0000"},
	} {
		if got := texts(tt.ps); got != tt.want {
			t.Errorf("the text of the %s is %s, want %s", tt.name, got, tt.want)
		}
	}
	if b := got.Slides[2].Background; !b.Plain(0x203040) || got.Slides[0].Background.HasFill || bare.Background.HasFill {
		t.Errorf("the slide without a background shows %+v", b)
	}
	if s.Theme != nil || s.Background.Fill != 0xC00000 || s.Shapes[1].Fill != DefaultTheme.At(Accent2) || s.Shapes[3].Table.Cells[0][0].Fill != fill(other.At(Accent1).Vary(0.4).RGB()) {
		t.Errorf("the slide is of the theme %+v and of the colors %x and %x", s.Theme, s.Background.Fill, s.Shapes[1].Fill)
	}
	if s.Notes[0].Runs[0].Format.Font != "+mn-lt" {
		t.Error("the notes, of the theme of the presentation, change")
	}
	if own.Theme != &other || own.Background.Fill != other.At(Accent1) || own.Shapes[0].Paragraphs[0].Runs[0].Format.Font != "" {
		t.Error("the slide changes")
	}
	// The fonts that both themes have stay unset.
	same := DefaultTheme
	same.Colors[Accent1] = 0xC00000
	own.Theme, bare.Theme = &same, &same
	if first.Shapes[0].Paragraphs[0].Runs[0].Format.Font != "" {
		t.Error("the text of the other slide changes")
	}
	if f := p.InOneTheme().Slides[1].Shapes[0].Paragraphs[0].Runs[0].Format.Font; f != "" {
		t.Errorf("a text of the same font is of %q", f)
	}
	if s := p.InOneTheme().Slides[1]; s.Shapes[0].Paragraphs[0].Runs[0].Format.Color.Set || s.Background.Fill != 0xC00000 {
		t.Errorf("a text of the same color sets %+v", s.Shapes[0].Paragraphs[0].Runs[0].Format.Color)
	}
	if b := p.InOneTheme().Slides[2].Background; b.HasFill {
		t.Errorf("a slide on the same background sets %+v", b)
	}
}

// The fonts of the defaults and of the headings of a document are those of its
// theme, wherever they set them.
func TestLinkFonts(t *testing.T) {
	t.Parallel()

	style := func(name, basedOn, font string) *Style {
		return &Style{Name: name, Kind: ParagraphStyle, BasedOn: basedOn, Run: RunFormat{Font: font}}
	}
	fontsOf := func(d *Document) string {
		fonts := make([]string, 1, 1+len(d.Styles))
		fonts[0] = d.DefaultRun.Font
		for _, s := range d.Styles {
			fonts = append(fonts, s.Run.Font)
		}
		return strings.Join(fonts, ",")
	}
	for _, tt := range []struct {
		name          string
		run           RunFormat
		styles        []*Style
		headings      string // the Latin font of each, and that of the body
		body, written string
	}{
		{"none", RunFormat{}, []*Style{style("Heading 1", "", "")}, "Calibri Light", "Calibri", ","},
		{"the same", RunFormat{Font: "Arial"}, []*Style{style("Normal", "", ""), style("Heading 1", "Normal", "Arial"), style("Quote", "Normal", "Arial")}, "Arial", "Arial", "+mn-lt,,+mj-lt,Arial"},
		{"of LibreOffice", RunFormat{Font: "Liberation Serif"}, []*Style{style("Normal", "", ""), style("Heading", "Normal", "Liberation Sans"), style("Heading 1", "Heading", ""), style("Heading 2", "Heading", "Arial"), style("Title", "Heading", "")},
			"Liberation Sans", "Liberation Serif", "+mn-lt,,+mj-lt,,Arial,"},
		{"of Normal", RunFormat{Font: "Times"}, []*Style{style("Normal", "", "Arial"), style("Heading 1", "Normal", "")}, "Arial", "Arial", "Times,+mn-lt,"},
		{"of a loop of styles", RunFormat{Font: "Arial"}, []*Style{style("Heading 1", "Heading 2", ""), style("Heading 2", "Heading 1", "Georgia")}, "Georgia", "Arial", "+mn-lt,,+mj-lt"},
		{"of headings alone", RunFormat{}, []*Style{style("Heading 1", "", "Georgia")}, "Georgia", "Calibri", ",+mj-lt"},
		{"of a heading over its base", RunFormat{}, []*Style{style("Heading", "", "Arial"), style("Heading 1", "Heading", "Georgia")}, "Georgia", "Calibri", ",Arial,+mj-lt"},
	} {
		d, th := &Document{DefaultRun: tt.run, Styles: tt.styles}, DefaultTheme
		d.LinkFonts(&th)
		if got := fontsOf(d); th.Fonts[HeadingFont] != tt.headings || th.Fonts[BodyFont] != tt.body || got != tt.written {
			t.Errorf("%s: the theme has the fonts %q, the text %q, want %q, %q and %q", tt.name, th.Fonts, got, tt.headings, tt.body, tt.written)
		}
	}

	// One for each kind of script: that of the Latin text where it is the same.
	d, th := &Document{DefaultRun: RunFormat{Font: "Arial", EastAsianFont: "SimSun", ComplexFont: "Arial"}}, DefaultTheme
	d.LinkFonts(&th)
	if want := (RunFormat{Font: "+mn-lt", EastAsianFont: "+mn-ea", ComplexFont: "+mn-lt"}); d.DefaultRun != want || th.Fonts != [...]string{"Arial", "SimSun", "", "Arial", "SimSun", ""} {
		t.Errorf("the text is of %+v, the theme of %q", d.DefaultRun, th.Fonts)
	}
}

// EachColor goes over every color a model may hold: those of a model whose
// every field is filled, found by reflection.
func TestEachColor(t *testing.T) {
	t.Parallel()

	const unseen, seen = Color(0x111111), Color(0x222222)
	blocks := []Block{&Paragraph{}, &Table{}}
	// What holds no color, those of the theme aside, or points to a slide, a
	// shape or a sheet that its model holds elsewhere.
	elsewhere := []reflect.Type{
		reflect.TypeFor[Original](), reflect.TypeFor[Meta](), reflect.TypeFor[Picture](), reflect.TypeFor[Path](), reflect.TypeFor[Theme](),
		reflect.TypeFor[Action](), reflect.TypeFor[Connection](), reflect.TypeFor[Name](),
	}
	// The fields that do so to a list.
	links := []reflect.Type{reflect.TypeFor[*List]()}
	var filled func(v reflect.Value, depth int)
	filled = func(v reflect.Value, depth int) {
		if v.Type() == reflect.TypeFor[Color]() {
			v.Set(reflect.ValueOf(unseen))
			return
		}
		if slices.Contains(elsewhere, v.Type()) || depth > 12 && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Slice) {
			return
		}
		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			v.SetInt(1)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			v.SetUint(1)
		case reflect.Pointer:
			if v.Type() == reflect.TypeFor[*Theme]() {
				return // a slide of its own theme keeps its colors
			}
			p := reflect.New(v.Type().Elem())
			filled(p.Elem(), depth+1)
			v.Set(p)
		case reflect.Slice:
			if v.Type() == reflect.TypeOf(blocks) {
				all := make([]Block, len(blocks))
				for i, b := range blocks {
					p := reflect.New(reflect.TypeOf(b).Elem())
					filled(p.Elem(), depth+1)
					all[i] = p.Interface().(Block)
				}
				v.Set(reflect.ValueOf(all))
				return
			}
			s := reflect.MakeSlice(v.Type(), 1, 1)
			filled(s.Index(0), depth) // which is not nil
			v.Set(s)
		case reflect.Array:
			for i := range v.Len() {
				filled(v.Index(i), depth+1)
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if f := v.Type().Field(i); f.IsExported() && !slices.Contains(links, f.Type) {
					filled(v.Field(i), depth+1)
				}
			}
		}
	}
	var each func(v reflect.Value, path string, fn func(path string, c Color))
	each = func(v reflect.Value, path string, fn func(path string, c Color)) {
		if v.Type() == reflect.TypeFor[Color]() {
			fn(path, Color(v.Uint()))
			return
		}
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() {
				each(v.Elem(), path, fn)
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				each(v.Index(i), fmt.Sprintf("%s[%d]", path, i), fn)
			}
		case reflect.Struct:
			for i := range v.NumField() {
				if f := v.Type().Field(i); f.IsExported() {
					each(v.Field(i), path+"."+f.Name, fn)
				}
			}
		}
	}
	for _, m := range []Colored{&Document{}, &Presentation{}, &Workbook{}} {
		filled(reflect.ValueOf(m).Elem(), 0)
		m.EachColor(func(c *Color) { *c = seen })
		count := 0
		missed := map[string]bool{}
		each(reflect.ValueOf(m).Elem(), fmt.Sprintf("%T", m), func(path string, c Color) {
			if count++; c == unseen {
				missed[path[strings.LastIndex(path, ".Shapes")+1:]] = true
			}
		})
		if len(missed) > 0 || count < 50 {
			t.Errorf("%T: %d colors, these left out: %v", m, count, missed)
		}
	}
}
