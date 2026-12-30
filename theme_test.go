package kells

import (
	"bytes"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// themedFile is a file of any kind, with what the tests of its theme need.
type themedFile interface {
	File
	ThemeColor(c ThemeColor) Color
	SetThemeColor(c ThemeColor, color Color) error
	ThemeFonts() (headings, body string)
	SetThemeFonts(headings, body string) error
	AddTableStyle(name StyleName) (*TableStyle, error)
	TableStyle(name StyleName) (*TableStyle, bool)
}

// themedFiles returns a new file of each format kells writes.
func themedFiles(t *testing.T) []themedFile {
	t.Helper()
	made := files(t)
	all := make([]themedFile, len(made))
	for i, f := range made {
		all[i] = f.(themedFile)
	}
	return all
}

// savedAs returns f saved in the format called ext, and read again.
func savedAs(t *testing.T, f File, ext string) themedFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file."+ext)
	check(t, f.Save(path))
	read, err := Open(path)
	check(t, err)
	return read.(themedFile)
}

func TestThemeColors(t *testing.T) {
	t.Parallel()

	names := []string{"background 1", "text 1", "background 2", "text 2", "accent 1", "accent 2",
		"accent 3", "accent 4", "accent 5", "accent 6", "hyperlink", "followed hyperlink"}
	colors := []string{"FFFFFF", "000000", "E7E6E6", "44546A", "4472C4", "ED7D31",
		"A5A5A5", "FFC000", "5B9BD5", "70AD47", "0563C1", "954F72"}
	for _, f := range themedFiles(t) {
		for i, want := range colors {
			c := f.ThemeColor(ThemeColor(i))
			if to, linked := c.Theme(); c.Hex() != want || !linked || to != ThemeColor(i) || to.String() != names[i] {
				t.Errorf("%v: the color %v is %v, linked to %v", f.Format(), ThemeColor(i), c.Hex(), to)
			}
		}
		for _, unknown := range []ThemeColor{-1, 12} {
			if c := f.ThemeColor(unknown); c != (Color{}) {
				t.Errorf("%v: %v is %v", f.Format(), unknown, c)
			}
			if err := f.SetThemeColor(unknown, RGB(1, 2, 3)); err == nil {
				t.Errorf("%v: %v set", f.Format(), unknown)
			}
		}
	}
	if s := ThemeColor(12).String(); s != "ThemeColor(12)" {
		t.Errorf("an unknown color is named %s", s)
	}
}

// The variants of a color are those of the menus of Office, linked or not.
func TestColorVariants(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	for _, c := range []Color{doc.ThemeColor(Accent1), RGB(0x44, 0x72, 0xC4)} {
		_, linked := c.Theme()
		for want, got := range map[string]Color{
			"DAE3F3": c.Lighter(0.8), "B4C7E7": c.Lighter(0.6), "8FAADC": c.Lighter(0.4), "2F5597": c.Darker(0.25), "203864": c.Darker(0.5),
			"FFFFFF": c.Lighter(2), "000000": c.Darker(1), "4472C4": c.Lighter(-1).Darker(-1).Lighter(math.NaN()).Darker(0),
		} {
			if to, still := got.Theme(); got.Hex() != want || still != linked || linked && to != Accent1 {
				t.Errorf("a variant %s, linked %v, want %s, linked %v", got.Hex(), still, want, linked)
			}
		}
	}

	// Its parts changed by hand, a color is one of its own.
	c := doc.ThemeColor(Accent1)
	c.G++
	if _, linked := c.Theme(); linked || c.Hex() != "4473C4" {
		t.Errorf("a color changed by hand is %s, linked %v", c.Hex(), linked)
	}
}

// paintedFile returns a file of format whose colors, wherever one goes, are
// variants of the first accent of its theme: see colorsOf.
func paintedFile(t *testing.T, format Format) themedFile {
	t.Helper()

	made, err := newFile(format.kind(), format)
	check(t, err)
	f := made.(themedFile)
	c := f.ThemeColor(Accent1)
	frame := Rect{X: Cm(1), Y: Cm(4), Width: Cm(3), Height: Cm(2)}
	var shapes []*Shape
	add := func(sh *Shape, err error) {
		check(t, err)
		shapes = append(shapes, sh)
	}
	style, err := f.AddTableStyle("Painted")
	check(t, err)
	whole, err := style.Part(TableWhole)
	check(t, err)
	whole.SetColor(c.Darker(0.25))
	whole.SetFillColor(c.Lighter(0.8))
	check(t, whole.SetBorder(BorderTop, BorderThin, c))
	switch f := made.(type) {
	case *Document:
		f.SetBackgroundColor(c.Lighter(0.8))
		p := f.AddParagraph("text")
		p.Runs()[0].SetColor(c)
		p.Runs()[0].SetHighlight(c.Lighter(0.8))
		tb, err := f.AddTable(1, 2)
		check(t, err)
		paintTable(t, tb, c)
		for range 3 {
			add(p.AddShape(Rectangle, frame))
		}
	case *Presentation:
		s := f.AddSlide()
		s.SetBackgroundColor(c.Lighter(0.8))
		r := s.AddTextBox(frame, "text").Paragraphs()[0].Runs()[0]
		r.SetColor(c)
		r.SetHighlight(c.Lighter(0.8))
		tb, err := s.AddTable(frame, 1, 2)
		check(t, err)
		paintTable(t, tb, c)
		for range 3 {
			add(s.AddShape(Rectangle, frame), nil)
		}
	case *Workbook:
		s, err := f.AddSheet("Sheet")
		check(t, err)
		s.SetTabColor(c.Lighter(0.4))
		check(t, s.SetCellText("A1", "text"))
		cell, err := s.Range("A1")
		check(t, err)
		cell.SetFontColor(c)
		cell.SetFillColor(c.Lighter(0.6))
		check(t, cell.SetBorder(BorderBottom, BorderThick, c.Darker(0.25)))
		tb, err := s.AddTable("C1:D3", "Table")
		check(t, err)
		check(t, tb.SetStyle("Painted"))
		for range 3 {
			add(s.AddShape(Rectangle, "B5:D9"))
		}
	}

	plain, gradient, pattern := shapes[0], shapes[1], shapes[2]
	check(t, plain.SetFillColor(c.Lighter(0.4)))
	check(t, plain.SetOutline(c.Darker(0.5), Pt(2)))
	addParagraph(t, plain, "shape").Runs()[0].SetColor(c.Lighter(0.8))
	check(t, plain.SetShadow(Shadow{Color: c.Darker(0.25), Distance: Pt(3), Angle: 45}))
	check(t, plain.SetGlow(Glow{Radius: Pt(5), Color: c.Lighter(0.4)}))
	check(t, gradient.SetGradient(Gradient{Stops: []GradientStop{{Color: c}, {Position: 1, Color: c.Lighter(0.8)}}}))
	depth, contour := c.Darker(0.25), c.Lighter(0.8)
	check(t, gradient.SetThreeD(ThreeD{Camera: "obliqueTopRight", Depth: Pt(20), DepthColor: &depth, Contour: Pt(1), ContourColor: &contour}))
	check(t, pattern.SetPattern(CrossPattern, c, c.Lighter(0.8)))
	return f
}

// paintTable gives tb the style Painted, and paints its first cell in variants
// of c.
func paintTable(t *testing.T, tb *Table, c Color) {
	t.Helper()
	check(t, tb.SetStyle("Painted"))
	cell, err := tb.Cell(1, 1)
	check(t, err)
	cell.SetFillColor(c.Lighter(0.6))
	check(t, cell.SetBorder(BorderBottom, BorderThick, c.Darker(0.25)))
}

// colorsOf returns the colors of a file of paintedFile, by where they are.
func colorsOf(t *testing.T, f themedFile) map[string]Color {
	t.Helper()

	got := map[string]Color{}
	put := func(name string, c Color, ok bool) {
		if ok {
			got[name] = c
		}
	}
	var shapes []*Shape
	text := func(r *Run) {
		c, ok := r.Color()
		put("text", c, ok)
		c, ok = r.Highlight()
		put("highlight", c, ok)
	}
	table := func(tb *Table) {
		cell, err := tb.Cell(1, 1)
		check(t, err)
		c, ok := cell.FillColor()
		put("cell fill", c, ok)
		_, c = cell.Border(BorderBottom)
		put("cell line", c, true)
		cell, err = tb.Cell(1, 2)
		check(t, err)
		c, ok = cell.FillColor()
		put("style fill", c, ok)
		_, c = cell.Border(BorderTop)
		put("style line", c, true)
	}
	switch f := f.(type) {
	case *Document:
		c, ok := f.BackgroundColor()
		put("background", c, ok)
		text(f.Paragraphs()[0].Runs()[0])
		table(f.Tables()[0])
		shapes = f.Paragraphs()[0].Shapes()
	case *Presentation:
		s := f.Slides()[0]
		c, ok := s.BackgroundColor()
		put("background", c, ok)
		text(s.Shapes()[0].Paragraphs()[0].Runs()[0])
		tb, _ := s.Shapes()[1].Table()
		table(tb)
		shapes = s.Shapes()[2:]
	case *Workbook:
		s := f.Sheets()[0]
		c, ok := s.TabColor()
		put("tab", c, ok)
		cells, err := s.Range("A1")
		check(t, err)
		c, ok = cells.FontColor()
		put("text", c, ok)
		c, ok = cells.FillColor()
		put("cell fill", c, ok)
		_, c = cells.Border(BorderBottom)
		put("cell line", c, true)
		cells, err = s.Range("C1")
		check(t, err)
		c, ok = cells.FillColor()
		put("style fill", c, ok)
		_, c = cells.Border(BorderTop)
		put("style line", c, true)
		shapes = s.Shapes()
	}
	if len(shapes) != 3 {
		t.Fatalf("%v: %d shapes", f.Format(), len(shapes))
	}

	c, ok := shapes[0].FillColor()
	put("fill", c, ok)
	c, _, ok = shapes[0].Outline()
	put("outline", c, ok)
	c, ok = shapes[0].Paragraphs()[0].Runs()[0].Color()
	put("shape text", c, ok)
	shadow, _ := shapes[0].Shadow()
	put("shadow", shadow.Color, true)
	glow, _ := shapes[0].Glow()
	put("glow", glow.Color, true)
	gradient, _ := shapes[1].Gradient()
	for i, s := range gradient.Stops {
		put([]string{"first stop", "last stop"}[i], s.Color, true)
	}
	solid, _ := shapes[1].ThreeD()
	if solid.DepthColor != nil {
		put("depth", *solid.DepthColor, true)
	}
	if solid.ContourColor != nil {
		put("contour", *solid.ContourColor, true)
	}
	_, fore, back, ok := shapes[2].Pattern()
	put("pattern", fore, ok)
	put("behind the pattern", back, ok)

	if style, ok := f.TableStyle("Painted"); ok {
		whole, err := style.Part(TableWhole)
		check(t, err)
		c, ok = whole.Color()
		put("style text", c, ok)
	}
	return got
}

// variants are the colors that colorsOf returns, by the variant of the first
// accent each is: lighter by its amount, or darker when it is negative.
var variants = map[float64][]string{
	0:     {"text", "first stop", "pattern", "style line"},
	0.4:   {"fill", "glow", "tab"},
	0.6:   {"cell fill"},
	0.8:   {"highlight", "background", "shape text", "last stop", "contour", "behind the pattern", "style fill"},
	-0.25: {"cell line", "shadow", "depth", "style text"},
	-0.5:  {"outline"},
}

// unlinked are the colors that a file of each format keeps without their links,
// which LibreOffice gives some only. unread are those it does not keep at all:
// ODF draws no contour, and odt and ods have no table styles.
var (
	unlinked = map[Format][]string{
		Odt: {"shadow", "glow", "first stop", "last stop", "depth", "behind the pattern"},
		Odp: {"shadow", "glow", "first stop", "last stop", "depth", "behind the pattern"},
		Ods: {"shadow", "glow", "first stop", "last stop", "depth", "behind the pattern", "tab"},
	}
	unread = map[Format][]string{Odt: {"contour", "style text"}, Odp: {"contour"}, Ods: {"contour", "style text"}}
)

// checkPaint checks that the colors of f, a file of paintedFile, are the
// variants of the first accent that want gives, linked to it. Those that lost
// their links as f was read are the variants of was.
func checkPaint(t *testing.T, step string, f themedFile, want map[float64]string, was map[float64]string) {
	t.Helper()

	none := []string{"tab"}
	if _, ok := f.(*Workbook); ok {
		none = []string{"highlight", "background"}
	}
	var fixed []string
	if was != nil {
		none, fixed = append(none, unread[f.Format()]...), unlinked[f.Format()]
	}
	got := colorsOf(t, f)
	for by, places := range variants {
		for _, place := range places {
			c, ok := got[place]
			if ok == slices.Contains(none, place) {
				t.Errorf("%s: the %s is there: %v", step, place, ok)
			}
			if !ok {
				continue
			}
			shows, linked := want[by], !slices.Contains(fixed, place)
			if !linked {
				shows = was[by]
			}
			hex, _ := model.ParseHex(shows)
			if to, is := c.Theme(); !c.model().Near(hex) || is != linked || linked && to != Accent1 {
				t.Errorf("%s: the %s is %s, linked %v, want %s, linked %v", step, place, c.Hex(), is, shows, linked)
			}
		}
	}
}

// The variants of the first accents that TestThemeOfFiles gives its files, as
// the menus of PowerPoint show them.
var (
	blues  = map[float64]string{0: "4472C4", 0.4: "8FAADC", 0.6: "B4C7E7", 0.8: "DAE3F3", -0.25: "2F5597", -0.5: "203864"}
	reds   = map[float64]string{0: "C00000", 0.4: "FF4040", 0.6: "FF8080", 0.8: "FFBFBF", -0.25: "900000", -0.5: "600000"}
	greens = map[float64]string{0: "00B050", 0.4: "37FF91", 0.6: "7AFFB6", 0.8: "BCFFDA", -0.25: "00843C", -0.5: "005828"}
)

// The colors of a file follow its theme as it changes, before and after it is
// saved, in its format or converted to the other of its kind.
func TestThemeOfFiles(t *testing.T) {
	t.Parallel()

	for format, other := range map[Format]Format{Docx: Odt, Odt: Docx, Pptx: Odp, Odp: Pptx, Xlsx: Ods, Ods: Xlsx} {
		t.Run(format.String(), func(t *testing.T) {
			t.Parallel()

			f := paintedFile(t, format)
			checkPaint(t, "new", f, blues, nil)
			check(t, f.SetThemeColor(Accent1, RGB(0xC0, 0, 0)))
			checkPaint(t, "changed", f, reds, nil)

			for _, to := range []Format{format, other} {
				read := savedAs(t, f, to.String())
				checkPaint(t, "read as "+to.String(), read, reds, reds)
				if c := read.ThemeColor(Accent1); c.Hex() != "C00000" {
					t.Errorf("the accent read as %v is %v", to, c.Hex())
				}
				check(t, read.SetThemeColor(Accent1, RGB(0, 0xB0, 0x50)))
				checkPaint(t, "changed as "+to.String(), read, greens, reds)
				again := savedAs(t, read, to.String())
				checkPaint(t, "changed and saved as "+to.String(), again, greens, reds)
			}
		})
	}
}

// What kells makes follows the theme too: new shapes, their outlines, lines,
// links and the text boxes of documents and sheets.
func TestThemeOfNewShapes(t *testing.T) {
	t.Parallel()

	frame := Rect{X: Cm(1), Y: Cm(1), Width: Cm(3), Height: Cm(2)}
	for _, f := range themedFiles(t) {
		var shape, line, box *Shape
		var link *Run
		var err error
		switch f := f.(type) {
		case *Document:
			p := f.AddParagraph("")
			link = p.AddLink("link", "https://example.com")
			shape, err = p.AddShape(Rectangle, frame)
			check(t, err)
			line, err = p.AddLine(Point{}, Point{X: Cm(3)})
			check(t, err)
			box, err = p.AddTextBox(frame, "box")
			check(t, err)
		case *Presentation:
			s := f.AddSlide()
			shape, line = s.AddShape(Rectangle, frame), s.AddLine(Point{}, Point{X: Cm(3)})
			link = addParagraph(t, shape, "").AddLink("link", "https://example.com")
		case *Workbook:
			s, err := f.AddSheet("Sheet")
			check(t, err)
			shape, err = s.AddShape(Rectangle, "A1:B3")
			check(t, err)
			line, err = s.AddLine("A1", "C3")
			check(t, err)
			box, err = s.AddTextBox("A5:B8", "box")
			check(t, err)
			link = addParagraph(t, shape, "").AddLink("link", "https://example.com")
		}
		check(t, f.SetThemeColor(Accent1, RGB(0xC0, 0, 0)))
		check(t, f.SetThemeColor(Hyperlink, RGB(0, 0x80, 0)))
		check(t, f.SetThemeColor(Background1, RGB(0xFF, 0xF2, 0xCC)))
		fill, _ := shape.FillColor()
		outline, _, _ := shape.Outline()
		across, _, _ := line.Outline()
		text, _ := link.Color()
		// The outline is the accent at half its light, 0.5271 of C0 in sRGB.
		if fill.Hex() != "C00000" || outline.Hex() != "8C0000" || across.Hex() != "C00000" || text.Hex() != "008000" {
			t.Errorf("%v: a fill %v, an outline %v, a line %v, a link %v", f.Format(), fill.Hex(), outline.Hex(), across.Hex(), text.Hex())
		}
		if box != nil {
			if c, _ := box.FillColor(); c.Hex() != "FFF2CC" {
				t.Errorf("%v: a text box filled with %v", f.Format(), c.Hex())
			}
		}
	}
}

// In a dark theme, the cells of the ready-made styles of slides keep a dark text
// on their light bands, whichever comes first of the style and of the colors.
func TestStylesOfDarkTheme(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		for _, first := range []bool{true, false} {
			pres, err := NewPresentation(format)
			check(t, err)
			tb := slideTable(t, pres, 3, 2)
			if first {
				check(t, tb.SetStyle(StyleMediumStyle2Accent1))
			}
			check(t, pres.SetThemeColor(Background1, RGB(0x1F, 0x29, 0x37)))
			check(t, pres.SetThemeColor(Text1, RGB(0xF9, 0xFA, 0xFB)))
			if !first {
				check(t, tb.SetStyle(StyleMediumStyle2Accent1))
			}
			for _, pres := range []*Presentation{pres, savedAs(t, pres, format.String()).(*Presentation)} {
				s, ok := pres.TableStyle(StyleMediumStyle2Accent1)
				if !ok {
					t.Fatalf("%v: no style %s", format, StyleMediumStyle2Accent1)
				}
				for part, want := range map[TablePart]string{TableWhole: "1F2937", TableHeaderRow: "F9FAFB"} {
					p, err := s.Part(part)
					check(t, err)
					if c, ok := p.Color(); !ok || c.Hex() != want {
						t.Errorf("%v, style first %v: the text of %v is %s, want %s", format, first, part, c.Hex(), want)
					}
				}
			}
		}
	}
}

// The ready-made styles of tables are in the colors of the theme, even where a
// format has no table styles and the cells take what theirs gives them.
func TestThemeOfReadyMadeStyles(t *testing.T) {
	t.Parallel()

	for _, f := range themedFiles(t) {
		// header returns the fill of the first cell, of a header row.
		var header func(f themedFile) (Color, bool)
		switch f := f.(type) {
		case *Document:
			tb, err := f.AddTable(2, 2)
			check(t, err)
			check(t, tb.SetStyle(StyleGridTable4Accent1))
			header = func(f themedFile) (Color, bool) {
				c, err := f.(*Document).Tables()[0].Cell(1, 1)
				check(t, err)
				return c.FillColor()
			}
		case *Presentation:
			tb, err := f.AddSlide().AddTable(Rect{Width: Cm(4), Height: Cm(2)}, 2, 2)
			check(t, err)
			check(t, tb.SetStyle(StyleMediumStyle2Accent1))
			header = func(f themedFile) (Color, bool) {
				c, err := slideTables(f.(*Presentation))[0].Cell(1, 1)
				check(t, err)
				return c.FillColor()
			}
		case *Workbook:
			s, err := f.AddSheet("Sheet")
			check(t, err)
			tb, err := s.AddTable("A1:B3", "Table")
			check(t, err)
			check(t, tb.SetStyle(StyleTableMedium2))
			header = func(f themedFile) (Color, bool) {
				r, err := f.(*Workbook).Sheets()[0].Range("A1")
				check(t, err)
				return r.FillColor()
			}
		}
		check(t, f.SetThemeColor(Accent1, RGB(0xC0, 0, 0)))
		for _, f := range []themedFile{f, savedAs(t, f, f.Format().String())} {
			c, _ := header(f)
			if to, linked := c.Theme(); c.Hex() != "C00000" || !linked || to != Accent1 {
				t.Errorf("%v: the header row is filled with %v, linked to %v, %v", f.Format(), c.Hex(), to, linked)
			}
		}
	}
}

// A color linked to the theme of another file stays linked where the theme
// gives the same, and shows as it does elsewhere.
func TestColorOfAnotherTheme(t *testing.T) {
	t.Parallel()

	from, _ := NewWorkbook(Xlsx)
	check(t, from.SetThemeColor(Accent1, RGB(0xC0, 0, 0)))
	pres, _ := NewPresentation(Pptx)
	sh := pres.AddSlide().AddShape(Ellipse, Rect{Width: Cm(1), Height: Cm(1)})
	for _, test := range []struct {
		c      Color
		hex    string
		linked bool
	}{
		{from.ThemeColor(Accent1), "C00000", false},
		{from.ThemeColor(Accent1).Darker(0.25), "900000", false},
		{from.ThemeColor(Accent2), "ED7D31", true},
		{pres.ThemeColor(Accent1), "4472C4", true},
	} {
		check(t, sh.SetFillColor(test.c))
		c, _ := sh.FillColor()
		if _, linked := c.Theme(); c.Hex() != test.hex || linked != test.linked {
			t.Errorf("a fill %v, linked %v, want %s, linked %v", c.Hex(), linked, test.hex, test.linked)
		}
	}
}

// The slides of another theme than that of the presentation keep it, and what
// they are given is in it.
func TestSlideOfAnotherTheme(t *testing.T) {
	t.Parallel()

	src := themedPptx(t, "", "", "")
	pres, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	frame := Rect{Width: Cm(2), Height: Cm(2)}
	one, two := pres.Slides()[0], pres.Slides()[1]
	shapes := []*Shape{one.AddShape(Rectangle, frame), one.AddShape(Rectangle, frame), two.AddShape(Rectangle, frame), two.AddShape(Rectangle, frame)}
	check(t, shapes[1].SetFillColor(pres.ThemeColor(Accent1)))
	check(t, shapes[3].SetFillColor(pres.ThemeColor(Accent1)))
	fills := func(shapes []*Shape) (hex []string) {
		for _, sh := range shapes {
			c, _ := sh.FillColor()
			hex = append(hex, c.Hex())
		}
		return hex
	}
	if got, want := fills(shapes), []string{"C00000", "C00000", "4472C4", "C00000"}; !slices.Equal(got, want) {
		t.Errorf("fills %v, want %v", got, want)
	}
	check(t, pres.SetThemeColor(Accent1, RGB(0, 0xB0, 0x50)))
	want := []string{"00B050", "00B050", "4472C4", "C00000"}
	if got := fills(shapes); !slices.Equal(got, want) {
		t.Errorf("fills %v once the theme changed, want %v", got, want)
	}
	for _, ext := range []string{"pptx", "odp"} {
		shapes = nil
		for _, s := range savedAs(t, pres, ext).(*Presentation).Slides() {
			shapes = append(shapes, s.Shapes()...)
		}
		if got := fills(shapes); !slices.Equal(got, want) {
			t.Errorf("fills %v once saved in %s, want %v", got, ext, want)
		}
	}
}

func TestThemeFonts(t *testing.T) {
	t.Parallel()

	for _, f := range themedFiles(t) {
		want := "Calibri Light"
		if _, ok := f.(*Document); ok {
			want = "Calibri"
		}
		if headings, body := f.ThemeFonts(); headings != want || body != "Calibri" {
			t.Errorf("%v: the fonts of a new file are %q and %q", f.Format(), headings, body)
		}
		for _, fonts := range [][2]string{{"", "Arial"}, {"Arial", " "}, {"Arial\n", "Arial"}, {"Arial", "+mj-lt"}} {
			if err := f.SetThemeFonts(fonts[0], fonts[1]); err == nil {
				t.Errorf("%v: theme fonts %q", f.Format(), fonts)
			}
		}

		// The font of the title, that of the text, and that of the text in the
		// font of the headings.
		var shown func(f themedFile) []string
		switch f := f.(type) {
		case *Document:
			f.AddHeading("Title", 1)
			p := f.AddParagraph("text")
			setThemeFont(t, p.AddText("title"), HeadingFont)
			setThemeFont(t, p.AddText("body"), BodyFont)
			shown = func(f themedFile) []string {
				doc := f.(*Document)
				heading, _ := doc.ParagraphStyle(StyleHeading1)
				runs := doc.Paragraphs()[1].Runs()
				return []string{heading.Font(), runs[2].Font(), runs[1].Font()}
			}
		case *Presentation:
			s, err := f.AddSlideWithLayout(TitleContentLayout)
			check(t, err)
			check(t, s.SetTitle("Title"))
			p, err := s.AddContentParagraph("text", 1)
			check(t, err)
			setThemeFont(t, p.AddText("title"), HeadingFont)
			setThemeFont(t, p.AddText("body"), BodyFont)
			shown = func(f themedFile) []string {
				s := f.(*Presentation).Slides()[0]
				headings, _ := f.ThemeFonts()
				runs := s.ContentParagraphs()[0].Runs()
				return []string{headings, runs[2].Font(), runs[1].Font()}
			}
		case *Workbook:
			s, err := f.AddSheet("Sheet")
			check(t, err)
			check(t, s.SetCellText("A1", "title"))
			r, err := s.Range("A1")
			check(t, err)
			check(t, r.SetThemeFont(HeadingFont))
			if font, ok := r.ThemeFont(); !ok || font != HeadingFont || r.Font() != "Calibri Light" {
				t.Errorf("the font of A1 is %v %v, %s", font, ok, r.Font())
			}
			if err := r.SetThemeFont(2); err == nil {
				t.Error("an unknown font of the theme on cells")
			}
			shown = func(f themedFile) []string {
				wb := f.(*Workbook)
				body, _ := wb.DefaultFont()
				r, err := wb.Sheets()[0].Range("A1")
				check(t, err)
				return []string{r.Font(), body, r.Font()}
			}
		}
		check(t, f.SetThemeFonts("Georgia", "Verdana"))
		fonts := []string{"Georgia", "Verdana", "Georgia"}
		if got := shown(f); !slices.Equal(got, fonts) {
			t.Errorf("%v: fonts %q, want %q", f.Format(), got, fonts)
		}

		read := savedAs(t, f, f.Format().String())
		if got := shown(read); !slices.Equal(got, fonts) {
			t.Errorf("%v: fonts %q read, want %q", f.Format(), got, fonts)
		}
		headings, body := read.ThemeFonts()
		if f.Format() == Ods {
			headings = "Georgia" // which the files have no place for
		}
		if headings != "Georgia" || body != "Verdana" {
			t.Errorf("%v: the fonts read are %q and %q", f.Format(), headings, body)
		}
	}
	if HeadingFont.String() != "heading font" || BodyFont.String() != "body font" || ThemeFont(2).String() != "ThemeFont(2)" {
		t.Errorf("fonts named %v, %v, %v", HeadingFont, BodyFont, ThemeFont(2))
	}
}

// setThemeFont gives r the font font of the theme and checks that it has it.
func setThemeFont(t *testing.T, r *Run, font ThemeFont) {
	t.Helper()
	check(t, r.SetThemeFont(font))
	if got, ok := r.ThemeFont(); !ok || got != font {
		t.Errorf("the font of a text is %v %v, want %v", got, ok, font)
	}
	if err := r.SetThemeFont(-1); err == nil {
		t.Error("an unknown font of the theme on a text")
	}
	if got, ok := r.ThemeFont(); !ok || got != font {
		t.Errorf("the font of a text is %v %v, want %v still", got, ok, font)
	}
	if name := r.Font(); name == "" || name[0] == '+' {
		t.Errorf("a font named %q", name)
	}
}
