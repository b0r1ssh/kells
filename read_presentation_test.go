package kells

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// readablePresentation returns a presentation of what P1 and P2 write:
// slides of 4:3, text boxes of formatted text, shapes with fills, outlines
// and arrowheads, alternative text.
func readablePresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres := formattedPresentation(t, format)
	check(t, pres.SetSlideSize(Cm(25.4), Cm(19.05)))
	check(t, pres.SetProperties(Properties{Title: "Slides"}))
	shapes := shapesPresentation(t, format)
	pres.model.Slides = append(pres.model.Slides, shapes.model.Slides...)
	s := pres.AddSlide()
	r := s.AddShape(Rectangle, Rect{X: Cm(2), Y: Cm(2), Width: Cm(6), Height: Cm(3)})
	r.SetAltText("A red box")
	r.SetFillColor(RGB(0xC0, 0, 0))
	check(t, r.SetOutline(RGB(0, 0, 0x80), Pt(1)))
	r.AddParagraph("first")
	r.AddParagraph("second\tline").Runs()[0].SetBold(true)
	l := s.AddLine(Point{Cm(10), Cm(2)}, Point{Cm(12), Cm(8)})
	check(t, l.SetArrowheads(ArrowStealth, ArrowDiamond))
	check(t, l.SetOutline(RGB(0, 0x80, 0), Pt(2)))
	s.AddLine(Point{Cm(20), Cm(8)}, Point{Cm(14), Cm(2)}) // flipped both ways
	s.AddTextBox(Rect{X: Cm(2), Y: Cm(10), Width: Cm(10), Height: Cm(3)}, "one\ntwo")
	return pres
}

// normalizeSlides returns the slides of p as a format writes, then reads
// them: lengths in ODF to the 36 EMU of its hundredths of a millimetre,
// capitals and small capitals in DrawingML as one, the paragraphs of
// rectangles and ellipses centered and their runs white in ODF, as the
// writer writes them for LibreOffice.
func normalizeSlides(p *model.Presentation, format Format) []*model.Slide {
	q := func(v int64) int64 { return int64(math.Round(float64(v)/36)) * 36 }
	qo := func(o *model.Opt[int64]) {
		if o.Set {
			o.Value = q(o.Value)
		}
	}
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if !sh.HasFill {
				sh.Fill = 0
			}
			if !sh.HasLine {
				sh.Line, sh.LineWidth = 0, 0
			}
			if format == Odp {
				sh.Frame = model.Rect{X: q(sh.Frame.X), Y: q(sh.Frame.Y), Width: q(sh.Frame.Width), Height: q(sh.Frame.Height)}
				sh.LineWidth = q(sh.LineWidth)
			}
			for _, para := range sh.Paragraphs {
				f := &para.Format
				if format == Odp {
					for _, o := range []*model.Opt[int64]{&f.IndentLeft, &f.IndentRight, &f.FirstLine, &f.SpaceBefore, &f.SpaceAfter} {
						qo(o)
					}
					f.LineSpacing.Value.Height = q(f.LineSpacing.Value.Height)
					if sh.Kind == model.DrawnShape && !f.Align.Set {
						f.Align = model.Some(model.AlignCenter)
					}
				}
				for i := range para.Runs {
					rf := &para.Runs[i].Format
					if format == Odp && sh.Kind == model.DrawnShape && !rf.Color.Set {
						rf.Color = model.Some[model.Color](0xFFFFFF)
					}
					if format == Pptx && rf.SmallCaps.Set && rf.SmallCaps.Value && rf.Caps.Set && rf.Caps.Value {
						rf.SmallCaps = model.Opt[bool]{}
					}
					if format == Odp {
						qo(&rf.LetterSpacing)
						if rf.Caps.Set || rf.SmallCaps.Set { // one property in LibreOffice
							rf.Caps, rf.SmallCaps = model.Some(rf.Caps.Value), model.Some(rf.SmallCaps.Value && !rf.Caps.Value)
						}
					}
				}
			}
		}
	}
	return p.Slides
}

func TestReadPresentationRoundTrip(t *testing.T) {
	t.Parallel()

	parts := map[Format][]string{
		Pptx: {"ppt/slides/slide1.xml", "ppt/slides/slide2.xml", "ppt/slides/slide3.xml"},
		Odp:  {"content.xml", "styles.xml"},
	}
	for format, names := range parts {
		written := readablePresentation(t, format)
		var first bytes.Buffer
		check(t, written.Write(&first))
		read, err := ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		if read.Format() != format {
			t.Errorf("%v: read as %v", format, read.Format())
		}
		if w, h := read.SlideSize(); w != Cm(25.4) || h != Cm(19.05) {
			t.Errorf("%v: slide size %v by %v", format, w, h)
		}
		if read.Properties().Title != "Slides" {
			t.Errorf("%v: title %q", format, read.Properties().Title)
		}
		want, got := normalizeSlides(written.model, format), read.model.Slides
		if len(got) != len(want) {
			t.Fatalf("%v: %d slides, want %d", format, len(got), len(want))
		}
		for i := range want {
			for j := range max(len(want[i].Shapes), len(got[i].Shapes)) {
				var w, g *model.Shape
				if j < len(want[i].Shapes) {
					w = want[i].Shapes[j]
				}
				if j < len(got[i].Shapes) {
					g = got[i].Shapes[j]
				}
				if !reflect.DeepEqual(w, g) {
					t.Errorf("%v: slide %d, shape %d read differs:\n got %s\nwant %s", format, i+1, j+1, dumpShape(g), dumpShape(w))
				}
			}
		}

		// Written again, what is read writes the same parts; in ODF, once
		// its lengths are those it writes, in hundredths of a millimetre,
		// which a width three times a line rounds otherwise.
		var again bytes.Buffer
		check(t, read.Write(&again))
		if format == Odp {
			first = again
			read, err = ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
			check(t, err)
			again = bytes.Buffer{}
			check(t, read.Write(&again))
		}
		wantParts, _ := readZip(t, first.Bytes())
		gotParts, _ := readZip(t, again.Bytes())
		for _, n := range names {
			if len(wantParts[n]) == 0 {
				t.Errorf("%v: no %s written", format, n)
			}
			if !bytes.Equal(wantParts[n], gotParts[n]) {
				t.Errorf("%v: %s written again differs:\n got %s\nwant %s", format, n, gotParts[n], wantParts[n])
			}
		}
	}
}

// dumpShape returns sh as text, with its paragraphs.
func dumpShape(sh *model.Shape) string {
	if sh == nil {
		return "none"
	}
	var b strings.Builder
	c := *sh
	c.Paragraphs = nil
	b.WriteString(dumpOne(c))
	for _, p := range sh.Paragraphs {
		b.WriteString("\n    " + strings.ReplaceAll(dumpOne(*p), "\t", "\\t"))
	}
	return b.String()
}

// minimalPptx returns a pptx file of one slide whose shape tree holds
// tree.
func minimalPptx(t *testing.T, tree string) []byte {
	t.Helper()

	const (
		rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		ct  = "application/vnd.openxmlformats-officedocument.presentationml."
		ns  = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
			`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`
	)
	return buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/ppt/presentation.xml" ContentType="`+ct+`presentation.main+xml"/>`+
			`<Override PartName="/ppt/slides/slide1.xml" ContentType="`+ct+`slide+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="r" Type="`+rel+`officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml", `<p:presentation `+ns+`><p:sldIdLst><p:sldId id="256" r:id="s1"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="s1" Type="`+rel+`slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml", `<p:sld `+ns+`><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`+
			tree+`</p:spTree></p:cSld></p:sld>`)
}

// TestReadGroups checks that the shapes of groups, nested or not, read
// as shapes of the slide, at their place on it, and those of alternate
// content by its fallback.
func TestReadGroups(t *testing.T) {
	t.Parallel()

	sp := func(name string, x, y, w, h int) string {
		return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="%s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`+
			`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rightArrow"><a:avLst/></a:prstGeom>`+
			`<a:solidFill><a:srgbClr val="00B050"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`, name, x, y, w, h, name)
	}
	group := func(x, y, w, h, cx, cy, cw, ch int, inner string) string {
		return fmt.Sprintf(`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="3" name="g"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`+
			`<p:grpSpPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/><a:chOff x="%d" y="%d"/><a:chExt cx="%d" cy="%d"/></a:xfrm></p:grpSpPr>%s</p:grpSp>`,
			x, y, w, h, cx, cy, cw, ch, inner)
	}
	tree := sp("alone", 100, 200, 300, 400) +
		// Twice as large as its own space, which starts at 1000, 1000.
		group(10000, 20000, 2000, 2000, 1000, 1000, 1000, 1000,
			sp("in group", 1100, 1200, 100, 100)+
				group(1500, 1500, 400, 400, 0, 0, 200, 200, sp("nested", 100, 0, 100, 50))) +
		`<mc:AlternateContent><mc:Choice Requires="p14">` + sp("choice", 0, 0, 1, 1) + `</mc:Choice><mc:Fallback>` + sp("fallback", 5, 5, 5, 5) + `</mc:Fallback></mc:AlternateContent>`
	src := minimalPptx(t, tree)
	pres, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	want := map[string]Rect{
		"alone":    {X: 100, Y: 200, Width: 300, Height: 400},
		"in group": {X: 10200, Y: 20400, Width: 200, Height: 200},
		// The nested group: at 1500, 1500 of the group, 10000 + 500*2 on
		// the slide, twice its own scale of 2.
		"nested":   {X: 11400, Y: 21000, Width: 400, Height: 200},
		"fallback": {X: 5, Y: 5, Width: 5, Height: 5},
	}
	shapes := pres.Slides()[0].Shapes()
	if len(shapes) != 3 || shapes[1].Kind() != Group || len(shapes[1].Shapes()) != 2 || shapes[1].Shapes()[1].Kind() != Group {
		t.Fatalf("%d shapes, the second %v", len(shapes), shapes[1].Kind())
	}
	if f := shapes[1].Frame(); f != (Rect{X: 10000, Y: 20000, Width: 2000, Height: 2000}) {
		t.Errorf("group frame %+v", f)
	}
	// The shapes on the slide, those of groups from the corner of their
	// group.
	got := 0
	var walk func(shapes []*Shape, x, y Length)
	walk = func(shapes []*Shape, x, y Length) {
		for _, sh := range shapes {
			f := sh.Frame()
			f.X, f.Y = f.X+x, f.Y+y
			if sh.Kind() == Group {
				walk(sh.Shapes(), f.X, f.Y)
				continue
			}
			got++
			if w, ok := want[sh.Text()]; !ok || f != w {
				t.Errorf("%q: frame %+v, want %+v", sh.Text(), f, w)
			}
			if c, ok := sh.FillColor(); !ok || c != RGB(0, 0xB0, 0x50) || sh.Kind() != RightArrow {
				t.Errorf("%q: kind %v, fill %v", sh.Text(), sh.Kind(), c)
			}
		}
	}
	walk(shapes, 0, 0)
	if got != len(want) {
		t.Errorf("%d shapes, want %d", got, len(want))
	}
}

// objectsPresentation returns a presentation of what P3 and P4 write:
// pictures held in the file or linked to, with alternative text and
// outlines; tables of merged cells, fills, borders of every style, links
// and widths of their own.
func objectsPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres := picturesPresentation(t, format)
	tables := slideTablesPresentation(t, format)
	pres.model.Slides = append(pres.model.Slides, tables.model.Slides...)
	s := pres.AddSlide()
	tb, err := s.AddTable(Rect{X: Cm(2), Y: Cm(3), Width: Cm(9), Height: Cm(6)}, 3, 3)
	check(t, err)
	check(t, tb.SetColumnWidths(Cm(2), Cm(3), Cm(4)))
	check(t, tb.MergeCells(1, 3, 3, 1))
	styles := []BorderStyle{BorderThin, BorderMedium, BorderThick, BorderDouble, BorderDotted, BorderDashed}
	for i, st := range styles {
		c, _ := tb.Cell(i/2+1, i%2+1)
		check(t, c.SetBorder(BorderAll, st, RGB(uint8(40*i), 0, 0)))
		c.AddParagraph("style " + strconv.Itoa(int(st))).Runs()[0].SetBold(i%2 == 0)
	}
	c, _ := tb.Cell(1, 3)
	c.AddParagraph("merged")
	c.AddParagraph("down")
	return pres
}

// normalizeTables returns the tables of the slides of p as a format writes,
// then reads them: their widths, no line inside merged cells and, in
// PowerPoint, one line along the bottom and along the right side of these, and
// their cells' paragraphs as normalizeSlides gives those of shapes.
func normalizeTables(p *model.Presentation, format Format) {
	q := func(v int64) int64 { return int64(math.Round(float64(v)/36)) * 36 }
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if sh.Table == nil {
				continue
			}
			if format == Odp {
				for i, w := range sh.Table.ColumnWidths {
					sh.Table.ColumnWidths[i] = q(w)
				}
			}
			for _, m := range sh.Table.Merges {
				for _, side := range []int{model.BottomLine, model.RightLine} {
					if b, alike := sh.Table.Side(m, side); !alike && format == Pptx {
						sh.Table.SetSide(m, side, b)
					}
				}
				for r := m.Top; r <= m.Bottom; r++ {
					for c := m.Left; c <= m.Right; c++ {
						for side, inside := range [4]bool{r > m.Top, c > m.Left, r < m.Bottom, c < m.Right} {
							if inside {
								sh.Table.SetSide(model.CellRange{Top: r, Left: c, Bottom: r, Right: c}, side, model.Opt[model.Border]{})
							}
						}
					}
				}
			}
			for r := range sh.Table.Cells {
				for c := range sh.Table.Cells[r] {
					cell := &sh.Table.Cells[r][c]
					tmp := &model.Presentation{Slides: []*model.Slide{{Shapes: []*model.Shape{{Kind: model.TextBoxShape, Paragraphs: cell.Paragraphs}}}}}
					normalizeSlides(tmp, format)
				}
			}
		}
	}
}

func TestReadSlidePicturesAndTables(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		written := objectsPresentation(t, format)
		var first bytes.Buffer
		check(t, written.Write(&first))
		read, err := ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		normalizeTables(written.model, format)
		want, got := normalizeSlides(written.model, format), read.model.Slides
		if len(got) != len(want) {
			t.Fatalf("%v: %d slides, want %d", format, len(got), len(want))
		}
		for i := range want {
			for j := range max(len(want[i].Shapes), len(got[i].Shapes)) {
				var w, g *model.Shape
				if j < len(want[i].Shapes) {
					w = want[i].Shapes[j]
				}
				if j < len(got[i].Shapes) {
					g = got[i].Shapes[j]
				}
				if !reflect.DeepEqual(w, g) {
					t.Errorf("%v: slide %d, shape %d read differs:\n got %s\nwant %s", format, i+1, j+1, dumpShape(g), dumpShape(w))
					if w != nil && g != nil && w.Table != nil && g.Table != nil {
						t.Logf("table got %+v\n     want %+v", *g.Table, *w.Table)
					}
				}
			}
		}

		// Written again, what is read writes the same slides.
		var again bytes.Buffer
		check(t, read.Write(&again))
		if format == Odp {
			first = again
			read, err = ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
			check(t, err)
			again = bytes.Buffer{}
			check(t, read.Write(&again))
		}
		wantParts, names := readZip(t, first.Bytes())
		gotParts, _ := readZip(t, again.Bytes())
		for _, n := range names {
			if writtenFromModel(n) && !bytes.Equal(wantParts[n], gotParts[n]) {
				t.Errorf("%v: %s written again differs", format, n)
			}
		}
	}
}

// layoutsPresentation returns a presentation of what P5 and P6 write:
// slides of the title, title and content, and blank layouts, with their
// placeholders, one filled and outlined; notes, hidden slides, backgrounds
// of a color and of a picture; fonts of the theme.
func layoutsPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres := layoutPresentation(t, format)
	title, _ := pres.Slides()[0].Placeholder(TitlePlaceholder)
	title.SetFillColor(RGB(0xFF, 0xF2, 0xCC))
	check(t, title.SetOutline(RGB(0xBF, 0x90, 0), Pt(1.5)))
	check(t, pres.Slides()[0].SetSubtitle("Sub\ntitle"))
	pres.Slides()[1].SetNotes("notes of the content")
	notes := notesPresentation(t, format)
	pres.model.Slides = append(pres.model.Slides, notes.model.Slides...)
	pres.AddSlide().AddTextBox(Rect{X: Cm(1), Y: Cm(1), Width: Cm(5), Height: Cm(2)}, "blank")
	return pres
}

// normalizeLayouts returns the slides of p as a format writes, then reads
// them: in ODF, the title of a title slide centered and of 60 points where
// it sets neither, as the writer writes it for Impress.
func normalizeLayouts(p *model.Presentation, format Format) {
	for _, s := range p.Slides {
		for _, sh := range s.Shapes {
			if format != Odp || s.Layout != model.TitleLayout || sh.Placeholder != model.TitlePlaceholder {
				continue
			}
			for _, para := range sh.Paragraphs {
				if !para.Format.Align.Set {
					para.Format.Align = model.Some(model.AlignCenter)
				}
				for i := range para.Runs {
					if !para.Runs[i].Format.Size.Set {
						para.Runs[i].Format.Size = model.Some[int64](762000)
					}
				}
			}
		}
	}
}

func TestReadSlideLayouts(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		written := layoutsPresentation(t, format)
		var first bytes.Buffer
		check(t, written.Write(&first))
		read, err := ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
		check(t, err)
		normalizeLayouts(written.model, format)
		want, got := normalizeSlides(written.model, format), read.model.Slides
		if h, b := read.ThemeFonts(); h != "Georgia" || b != "Verdana" {
			t.Errorf("%v: theme fonts %q and %q", format, h, b)
		}
		if len(got) != len(want) {
			t.Fatalf("%v: %d slides, want %d", format, len(got), len(want))
		}
		for i := range want {
			w, g := *want[i], *got[i]
			w.Shapes, g.Shapes = nil, nil
			w.Notes, g.Notes = nil, nil
			g.Original = nil // the layout of the file read, which kells made
			if !reflect.DeepEqual(w, g) {
				t.Errorf("%v: slide %d read %+v, want %+v", format, i+1, g, w)
			}
			if !reflect.DeepEqual(want[i].Notes, got[i].Notes) {
				t.Errorf("%v: notes of slide %d read %s, want %s", format, i+1, dumpShape(&model.Shape{Paragraphs: got[i].Notes}), dumpShape(&model.Shape{Paragraphs: want[i].Notes}))
			}
			for j := range max(len(want[i].Shapes), len(got[i].Shapes)) {
				var ws, gs *model.Shape
				if j < len(want[i].Shapes) {
					ws = want[i].Shapes[j]
				}
				if j < len(got[i].Shapes) {
					gs = got[i].Shapes[j]
				}
				if !reflect.DeepEqual(ws, gs) {
					t.Errorf("%v: slide %d, shape %d read differs:\n got %s\nwant %s", format, i+1, j+1, dumpShape(gs), dumpShape(ws))
				}
			}
		}

		var again bytes.Buffer
		check(t, read.Write(&again))
		if format == Odp {
			first = again
			read, err = ReadPresentation(bytes.NewReader(first.Bytes()), int64(first.Len()))
			check(t, err)
			again = bytes.Buffer{}
			check(t, read.Write(&again))
		}
		wantParts, names := readZip(t, first.Bytes())
		gotParts, _ := readZip(t, again.Bytes())
		for _, n := range names {
			if writtenFromModel(n) && !bytes.Equal(wantParts[n], gotParts[n]) {
				t.Errorf("%v: %s written again differs", format, n)
			}
		}
	}
}

// writtenFromModel reports whether the part called name of a presentation
// is written from the model, the same whether it was read or made: its
// slides and notes, its content in ODF. Those of a presentation read keep
// the masters of its file, under other relationships.
func writtenFromModel(name string) bool {
	return strings.HasPrefix(name, "ppt/slides/slide") || strings.HasPrefix(name, "ppt/notesSlides/notesSlide") ||
		strings.HasPrefix(name, "ppt/media/") || name == "content.xml" || name == "styles.xml" || strings.HasPrefix(name, "Pictures/")
}
