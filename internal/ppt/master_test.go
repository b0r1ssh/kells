package ppt

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// placeholderAt returns the ClientData of a placeholder of type pt and of size, at position
// among those of the layout of its slide.
func placeholderAt(position int32, pt, size byte) []byte {
	return rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(uint32(position)), []byte{pt, size}, le16(0)))
}

// main is the ID of the main master of the presentations built.
const main = 0x80000000

// slideOfTypes returns a slide of the layout geom, whose placeholders are of types, of the
// main master.
func slideOfTypes(geom uint32, types []byte, recs ...[]byte) []byte {
	of := make([]byte, 8)
	copy(of, types)
	atom := rec(rtSlideAtom, 0, le32(geom), of, le32(main, 0), le16(fMasterObjects|fMasterScheme|fMasterBackground, 0))
	return rec(rtSlide, 0, append([][]byte{atom}, recs...)...)
}

// describe returns the placeholders of shapes: their role, their index, their frame in master
// units and what their text is, and the count of the other shapes.
func describe(shapes []*model.Shape) string {
	roles := [...]string{"", "title", "subtitle", "content", "text", "picture", "table", "chart", "diagram", "media", "date", "footer", "number"}
	var all []string
	others := 0
	for _, sh := range shapes {
		if sh.Placeholder == model.NoPlaceholder {
			others++
			continue
		}
		unit := masterToEMU(1000) / 1000
		s := fmt.Sprintf("%s%d %d,%d,%d,%d", roles[sh.Placeholder], sh.Index, sh.Frame.X/unit, sh.Frame.Y/unit, (sh.Frame.X+sh.Frame.Width)/unit, (sh.Frame.Y+sh.Frame.Height)/unit)
		if sh.Text.Direction == model.Vertical {
			s += " down"
		}
		all = append(all, s)
	}
	if others > 0 {
		all = append(all, fmt.Sprint(others, " more"))
	}
	return strings.Join(all, "; ")
}

// heldAt returns a placeholder of type pt and of size, at position among those of the layout of
// its slide, in the frame l, t, r, b, of the text "text" of the type of its body.
func heldAt(position int32, pt, size byte, l, t, r, b int16, recs ...[]byte) []byte {
	text := rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(uint32(textType(int(pt), size)))), rec(rtTextCharsAtom, 0, utf16le("text")))
	return shape(sptTextBox, 0, append([][]byte{anchor(l, t, r, b), text, placeholderAt(position, pt, size)}, recs...)...)
}

// PowerPoint 97 to 2003 have no layouts, but types of slides: each that slides have is one of
// their master, which places the placeholders where the first of its slides does.
func TestLayoutsOfSlides(t *testing.T) {
	t.Parallel()

	halves, down := []byte{ptTitle, ptBody, ptObject}, props(0x0088, 1)
	title := heldAt(0, ptTitle, sizeFull, 0, 0, 500, 100)
	slides := [][]byte{
		slideOfTypes(1, []byte{ptTitle, ptBody}, drawing(title, heldAt(1, ptBody, sizeFull, 0, 100, 500, 400))),
		slideOfTypes(8, halves, drawing(title, heldAt(1, ptBody, sizeHalf, 0, 100, 200, 400), heldAt(2, ptObject, sizeHalf, 300, 100, 500, 400))),
		// The second half alone; then positions that tell nothing, and a title twice.
		slideOfTypes(8, halves, drawing(heldAt(2, ptObject, sizeHalf, 300, 120, 500, 400))),
		slideOfTypes(8, halves, drawing(heldAt(-1, ptTitle, sizeFull, 0, 0, 500, 100), heldAt(-1, ptTitle, sizeFull, 0, 200, 500, 300), heldAt(-1, ptBody, sizeHalf, 0, 100, 200, 400))),
		// Text that runs down.
		slideOfTypes(18, []byte{ptVerticalTitle, ptVerticalBody}, drawing(heldAt(0, ptVerticalTitle, sizeFull, 400, 0, 500, 400, down), heldAt(1, ptVerticalBody, sizeFull, 0, 0, 400, 400, down))),
		// Placeholders that its type has not.
		slideOfTypes(1, []byte{ptTitle, ptBody}, drawing(title, heldAt(1, ptTable, sizeQuarter, 0, 100, 250, 200), heldAt(2, ptClipArt, sizeQuarter, 250, 100, 500, 200), heldAt(3, ptSubTitle, sizeFull, 0, 200, 500, 300))),
	}
	entries := make([][]byte, len(slides))
	for i := range slides {
		entries[i] = persistAtom(uint32(2+i), uint32(256+i))
	}
	size := func(points uint16) []byte { return slices.Concat(le32(0, cfSize), le16(points)) }
	master := rec(rtMainMaster, 0,
		rec(rtTxMasterStyleAtom, txTitle, le16(1), size(44)), rec(rtTxMasterStyleAtom, txBody, le16(1), size(32)),
		rec(rtTxMasterStyleAtom, txHalfBody, le16(1, 0), size(28)), rec(rtTxMasterStyleAtom, txQuarterBody, le16(1, 0), size(24)),
		drawing(heldAt(0, ptMasterTitle, sizeFull, 10, 10, 490, 90), heldAt(1, ptMasterBody, sizeFull, 10, 110, 490, 390), heldAt(2, ptMasterFooter, sizeQuarter, 10, 400, 490, 420),
			heldAt(3, ptMasterBody, sizeFull, 0, 0, 1, 1)), // again
		rec(rtCString, 2, utf16le("Design")))
	doc := document(4320, 1, slideListOf(0, entries...), slideListOf(1, persistAtom(uint32(2+len(slides)), main)))
	p, _, err := readWith(compound(t, builtFile(doc, slides, [][]byte{master})), "")
	if err != nil {
		t.Fatal(err)
	}
	m := p.Masters[0]
	if got, want := describe(m.Shapes), "title0 10,10,490,90; content1 10,110,490,390; footer3 10,400,490,420"; m.Name != "Design" || got != want {
		t.Errorf("the master %q has %s, want %s", m.Name, got, want)
	}
	const footer = "; footer10 10,400,490,420"
	want := []string{
		"Title and Content: title0 10,10,490,90; content1 10,110,490,390" + footer,
		"Two Content: title0 10,10,490,90; content1 0,100,200,400; content2 300,100,500,400" + footer,
		"Custom Layout: title0 400,0,500,400 down; content1 0,0,400,400 down" + footer,
		"1_Custom Layout: title0 10,10,490,90; table1 0,100,250,200; picture2 250,100,500,200; subtitle3 0,200,500,300" + footer,
	}
	layouts := make([]string, 0, len(m.Layouts))
	for _, l := range m.Layouts {
		layouts = append(layouts, l.Name+": "+describe(l.Shapes))
	}
	if !slices.Equal(layouts, want) {
		t.Errorf("the layouts are\n%s\nwant\n%s", strings.Join(layouts, "\n"), strings.Join(want, "\n"))
	}
	// What the slides show, and the sizes of their text in points.
	for i, want := range []string{
		"Title and Content: title0 0,0,500,100; content1 0,100,500,400 [44 32]",
		"Two Content: title0 0,0,500,100; content1 0,100,200,400; content2 300,100,500,400 [44 28 28]",
		"Two Content: content2 300,120,500,400 [28]",
		"Two Content: title0 0,0,500,100; content1 0,100,200,400; 1 more [44 44 28]",
		"Custom Layout: title0 400,0,500,400; content1 0,0,400,400 [44 32]",
		"1_Custom Layout: title0 0,0,500,100; table1 0,100,250,200; picture2 250,100,500,200; subtitle3 0,200,500,300 [44 24 24 32]",
	} {
		s := p.Slides[i]
		var sizes []int64
		for _, sh := range s.Shapes {
			sizes = append(sizes, p.Levels(s, sh).At(0).Run.Overlay(sh.Paragraphs[0].Runs[0].Format).Size.Value/model.Point)
		}
		if got := s.Layout.Name + ": " + describe(s.Shapes) + fmt.Sprint(" ", sizes); got != want {
			t.Errorf("slide %d: %s, want %s", i+1, got, want)
		}
	}
}

// A master of title slides is a layout of its main master, in the colors of its own scheme; its
// slides and it take what their shapes do not set from the shapes that they name, or else from
// the placeholders of their type.
func TestTitleMasters(t *testing.T) {
	t.Parallel()

	const titles, other = main + 1, main + 2
	white := []model.Color{0xFFFFFF, 0x000000, 0x808080, 0x000000, 0xBBE0E3, 0x333399, 0x009999, 0x99CC00}
	dark := slices.Clone(white)
	dark[0], dark[1] = 0x000080, 0xFFFF00
	const fill, filled = 0x0181, 0x01BF
	id := func(n uint32, sh []byte) []byte { // the shape sh, of the ID n
		copy(sh[16:], le32(n))
		return sh
	}
	after := func(of uint32) []byte { return props(msbin.PropMaster, of) }
	of := func(typ uint16, recs ...[]byte) []byte { return shape(typ, fspHaveMaster, recs...) }
	mainMaster := func(name string, scheme []model.Color, recs ...[]byte) []byte {
		return rec(rtMainMaster, 0, append([][]byte{schemeAtom(scheme...), rec(rtCString, 2, utf16le(name))}, recs...)...)
	}
	masters := [][]byte{
		mainMaster("One", white, drawing(id(5, heldAt(0, ptMasterTitle, sizeFull, 0, 0, 500, 100, props(fill, 0x000000FF, filled, 0x00100010))),
			id(6, heldAt(1, ptMasterBody, sizeFull, 0, 100, 500, 400, props(fill, 0x0000FF00, filled, 0x00100010))))),
		rec(rtSlide, 0, rec(rtSlideAtom, 0, le32(0), make([]byte, 8), le32(main, 0), le16(0, 0)), schemeAtom(dark...),
			drawingOn(background(0x08000000), id(7, heldAt(0, ptMasterCenterTitle, sizeFull, 0, 100, 500, 200)),
				id(8, of(sptTextBox, anchor(0, 200, 500, 300), placeholderAt(1, ptMasterSubTitle, sizeFull), after(6))),
				id(9, shape(1, 0, anchor(0, 0, 10, 10), props(fill, 0x00FF0000))))),
		mainMaster("Two", dark),
	}
	slides := [][]byte{
		slideOf(0, titles, 0, fMasterObjects, rec(rtCString, 3, utf16le("Start")), drawing(
			of(sptTextBox, anchor(0, 100, 500, 200), textbox("title"), placeholderAt(0, ptCenterTitle, sizeFull)),
			of(sptTextBox, anchor(0, 200, 500, 300), textbox("subtitle"), placeholderAt(1, ptSubTitle, sizeFull), after(8)),
			of(1, anchor(0, 0, 10, 10), after(9)), of(1, anchor(0, 0, 10, 10), after(99)))),
		slideOf(16, main, 0, 0, drawing(of(sptTextBox, anchor(0, 0, 500, 100), textbox("title"), placeholderAt(0, ptTitle, sizeFull)))),
		slideOf(16, other, 0, fMasterScheme, drawing()),
		slideOf(16, 77, 0, fMasterScheme, drawing()), // of a master that the file lost
	}
	doc := document(4320, 1, slideListOf(0, persistAtom(2, 256), persistAtom(3, 257), persistAtom(4, 258), persistAtom(5, 259)),
		slideListOf(1, persistAtom(6, main), persistAtom(7, titles), persistAtom(8, other), persistAtom(6, 5)))
	p, _, err := readWith(compound(t, builtFile(doc, slides, masters)), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Masters) != 2 || p.Masters[0].Name != "One" || p.Masters[1].Name != "Two" || p.Masters[0].Theme != nil || p.Masters[1].Theme.OrDefault().At(model.Background1).RGB() != 0x000080 {
		t.Fatalf("the masters read as %+v", p.Masters)
	}
	first := p.Masters[0].Layouts[0]
	if l := first; l != p.Slides[0].Layout || l.Kind != model.TitleLayout || !l.HideMasterShapes || l.Theme == nil || l.Theme.At(model.Text1).RGB() != 0xFFFF00 || l.Background.Fill.RGB() != 0x000080 {
		t.Errorf("the master of title slides reads as %+v", l)
	}
	fills := func(page model.Page, shapes []*model.Shape) (fills []string) {
		for _, sh := range shapes {
			if f := p.Shown(page, sh); f.HasFill {
				fills = append(fills, f.Fill.Hex())
			} else {
				fills = append(fills, "none")
			}
		}
		return fills
	}
	if got := fmt.Sprintf("%s %v", describe(first.Shapes), fills(first, first.Shapes)); got != "title0 0,100,500,200; subtitle1 0,200,500,300; 1 more [none 00FF00 0000FF]" {
		t.Errorf("the master of title slides has %s", got)
	}
	// A shape of a slide which names none of its master has the white of those that set no fill.
	for i, want := range []string{
		"Start, One: Title Slide, title0 0,100,500,200; subtitle1 0,200,500,300; 2 more [none 00FF00 0000FF FFFFFF]",
		", One: Title Only, title0 0,0,500,100 [FF0000]", ", Two: Blank,  []", ", One: Blank,  []",
	} {
		s := p.Slides[i]
		if got := fmt.Sprintf("%s, %s: %s, %s %v", s.Name, s.Layout.Master.Name, s.Layout.Name, describe(s.Shapes), fills(s, s.Shapes)); got != want {
			t.Errorf("slide %d: %s, want %s", i+1, got, want)
		}
	}
}
