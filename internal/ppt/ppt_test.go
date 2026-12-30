package ppt

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// readWith reads the file of c with password, as kells reads it: its
// model, and whether it needs password.
func readWith(c *cfb.Reader, password string) (*model.Presentation, bool, error) {
	src := &codec.Source{CFB: c, Password: password}
	m, err := Codec{}.Read(src)
	return m, src.Protected, err
}

// The files of testdata, which LibreOffice saved: text.ppt holds a slide
// of a text box of formatted runs, a line break, a hyperlink and a
// superscript, a rectangle filled and outlined, an ellipse without
// outline, a line with an arrowhead, a turned rectangle and a group of two
// rectangles; then a slide of a title and content of three levels.
// tables.ppt holds a table and two pictures; notes.ppt notes, a hidden
// slide, backgrounds and layouts. password.ppt and readonly.ppt are files
// encryptedFile builds, encrypted with "kells" and with the default
// password of PowerPoint.

func readFile(t *testing.T, path string) *model.Presentation {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func readBytes(b []byte) (*model.Presentation, error) {
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	p, _, err := readWith(c, "")
	return p, err
}

// texts returns the text of each paragraph of the shapes.
func texts(shapes []*model.Shape) [][]string {
	out := make([][]string, 0, len(shapes))
	for _, sh := range shapes {
		var ps []string
		for _, p := range sh.Paragraphs {
			ps = append(ps, p.Text())
		}
		out = append(out, ps)
	}
	return out
}

func TestRead(t *testing.T) {
	t.Parallel()

	p := readFile(t, "testdata/text.ppt")
	if p.Meta.Title != "Slides of kells" || p.Meta.Author != "kells" {
		t.Errorf("properties: %+v", p.Meta)
	}
	if p.SlideWidth != 10080625 || p.SlideHeight != 5670550 { // 28 by 15.75 cm
		t.Errorf("slide size %d × %d", p.SlideWidth, p.SlideHeight)
	}
	if len(p.Slides) != 2 {
		t.Fatalf("%d slides", len(p.Slides))
	}
	shapes := p.Slides[0].Shapes
	kinds := make([]model.ShapeKind, 0, len(shapes))
	for _, sh := range shapes {
		kinds = append(kinds, sh.Kind)
	}
	if want := []model.ShapeKind{model.TextBoxShape, model.DrawnShape, model.DrawnShape, model.LineShape,
		model.DrawnShape, model.GroupShape}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
	if p := shapes[2].Geometry.Preset; p != "ellipse" {
		t.Errorf("the ellipse is a %q", p)
	}
	if got, want := append(texts(shapes), texts(shapes[5].Shapes)...), [][]string{
		{"Bold red plain\nafter break", "Centered italic underlined", "See the site and E=mc2"},
		{"Box"}, nil, nil, {"Turned"}, nil, {"A"}, {"B"},
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("texts %q,\nwant %q", got, want)
	}

	tb := shapes[0]
	if tb.HasFill || tb.HasLine || tb.Frame != (model.Rect{X: 720725, Y: 360363, Width: 7199313, Height: 1439862}) {
		t.Errorf("text box %+v", tb)
	}
	runs := tb.Paragraphs[0].Runs
	if f := runs[0].Format; runs[0].Text != "Bold red" || !f.Bold.Value || f.Color != model.Some(model.Color(0xFF0000)) ||
		f.Size != model.Some(int64(24*model.Point)) || f.Font != "Arial" || f.Language != "fr-FR" {
		t.Errorf("first run %+v", runs[0])
	}
	if f := runs[1].Format; f.Bold.Value || f.Size != model.Some(int64(18*model.Point)) {
		t.Errorf("plain run %+v", runs[1])
	}
	p2 := tb.Paragraphs[1]
	if f := p2.Runs[0].Format; p2.Format.Align != model.Some(model.AlignCenter) || !f.Italic.Value || f.Underline != model.Some(model.UnderlineSingle) {
		t.Errorf("centered paragraph %+v %+v", p2.Format, f)
	}
	r3 := tb.Paragraphs[2].Runs
	if len(r3) != 4 || r3[1].Link != "https://example.com/kells" || r3[1].Text != "the site" || r3[0].Link != "" ||
		r3[3].Format.VertAlign != model.Some(model.Superscript) {
		t.Errorf("runs of the link %+v", r3)
	}

	if r := shapes[1]; !r.HasFill || r.Fill != 0x3366FF || !r.HasLine || r.Line != 0x003300 || r.LineWidth != 25560 {
		t.Errorf("rectangle %+v", r)
	}
	if e := shapes[2]; !e.HasFill || e.Fill != 0xFFFF00 || e.HasLine {
		t.Errorf("ellipse %+v", e)
	}
	if l := shapes[3]; l.HasFill || !l.HasLine || l.Line != 0xFF0000 || l.HeadEnd != model.NoArrowhead || l.TailEnd != model.TriangleArrowhead {
		t.Errorf("line %+v", l)
	}
	// Turned by a quarter turn: its own frame, which its anchor is turned.
	if r := shapes[4].Frame; r.Width != 1439863 || r.Height != 720725 {
		t.Errorf("turned rectangle %+v", r)
	}
	// The shapes of the group, on the slide from the corner of the group.
	g := shapes[5]
	if a, b := g.Shapes[0].Frame, g.Shapes[1].Frame; g.Frame.X+a.X != 720725 || g.Frame.Y+a.Y != 3959225 || g.Frame.X+b.X != 2160588 || g.Frame.Y+b.Y != 4319588 {
		t.Errorf("group %+v: %+v %+v", g.Frame, a, b)
	}

	content := p.Slides[1].Shapes
	if got := texts(content); !reflect.DeepEqual(got, [][]string{{"Second slide"}, {"First level", "Second level", "Third level", "First again"}}) {
		t.Errorf("second slide %q", got)
	}
	levels := make([]int, 0, len(content[1].Paragraphs))
	for _, para := range content[1].Paragraphs {
		levels = append(levels, para.ListLevel)
	}
	if !reflect.DeepEqual(levels, []int{0, 1, 2, 0}) {
		t.Errorf("levels %v", levels)
	}
	if content[0].Placeholder != model.TitlePlaceholder || content[1].Placeholder != model.ContentPlaceholder ||
		p.Slides[1].Layout != model.TitleContentLayout || p.Slides[0].Layout != model.BlankLayout {
		t.Errorf("placeholders %v %v, layouts %v %v", content[0].Placeholder, content[1].Placeholder, p.Slides[0].Layout, p.Slides[1].Layout)
	}
	if f := content[1].Paragraphs[1].Format; f.IndentLeft != model.Some(int64(863600)) || f.FirstLine != model.Some(int64(-323850)) {
		t.Errorf("indents of the second level %+v", f)
	}
}

// builtFile returns the streams of a .ppt file of the document and slides
// the records give: the slides from persist id 2, the masters after them.
func builtFile(doc []byte, slides, masters [][]byte) map[string][]byte {
	f := newFile()
	f.add(1, doc)
	for i, s := range slides {
		f.add(uint32(2+i), s)
	}
	for i, m := range masters {
		f.add(uint32(2+len(slides)+i), m)
	}
	cu := currentUser(f.edit(0, 0))
	return map[string][]byte{"PowerPoint Document": f.doc, "Current User": cu}
}

// TestReadBuilt checks what LibreOffice does not write: text of 8 bits,
// fields, the text of placeholders in the list of slides, footers of
// PowerPoint 2007, WordArt, colors of the scheme of the master, and what
// shows nothing.
func TestReadBuilt(t *testing.T) {
	t.Parallel()

	// The text box of fields, and shapes left out or kept; the slide has
	// the outline text "Title".
	fields := [][]byte{
		rec(rtTextHeaderAtom, 0, le32(4)),
		rec(rtTextBytesAtom, 0, []byte("No * of *, *\x0Bcaf\xe9")),
		// Bold, red of the scheme, of 20 points; the paragraph centered.
		styles(18, 0, append(le32(pfAlign), le16(1)...), append(le32(cfBold|cfSize|cfColor), append(le16(cfBold, 20), 0, 0, 0, 6)...)),
		rec(rtSlideNumberMetaCharAtom, 0, le32(3)),
		rec(rtFooterMetaCharAtom, 0, le32(8)),
		rec(rtGenericDateMetaCharAtom, 0, le32(11)),
		rec(rtTextSpecialInfoAtom, 0, le32(18, 2), le16(0x0409)),
	}
	shapes := [][]byte{
		shape(sptTextBox, 0, anchor(0, 0, 576, 144), rec(0xF00D, 0, rec(rtOutlineTextRefAtom, 0, le32(0))),
			rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(0), []byte{0x0D, 0}, le16(0)))),
		shape(sptTextBox, 0, anchor(0, 144, 576, 288), rec(0xF00D, 0, fields...)),
		// The outline text again: left empty, it is left out.
		shape(sptTextBox, 0, anchor(0, 0, 576, 144), rec(0xF00D, 0, rec(rtOutlineTextRefAtom, 0, le32(0))),
			rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(0), []byte{0x0D, 0}, le16(0)))),
		// An empty placeholder of the body; then left out, a deleted
		// shape, the background, pictures and the image of a slide on
		// notes.
		shape(sptTextBox, 0, anchor(0, 0, 10, 10), rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(0), []byte{0x0E, 0}, le16(0)))),
		shape(1, fspDeleted, anchor(0, 0, 10, 10)),
		shape(1, fspBackground, anchor(0, 0, 10, 10)),
		shape(sptPictureFrame, 0, anchor(0, 0, 10, 10)),
		shape(1, 0, anchor(0, 0, 10, 10), props(0x0104, 1)),
		shape(1, 0, anchor(0, 0, 10, 10), rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(0), []byte{ptNotesImage, 0}, le16(0)))),
		// The footer PowerPoint 2007 writes as a text box.
		shape(sptTextBox, 0, anchor(0, 288, 576, 300), rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(4)), rec(rtTextCharsAtom, 0, utf16le("Foot"))),
			rec(0xF011, 0, rec(rtRoundTripHFPlaceholder, 0, []byte{ptMasterFooter}))),
		// WordArt; a connector turned by a quarter turn; a shape filled
		// with the fills color of the scheme, its outline left out.
		shape(136, 0, anchor(0, 300, 100, 400), rec(0xF00B, 1, le16(0x80C0), le32(14), utf16le("Big\nArt"))),
		shape(sptStraightConnector, fspConnector, anchor(100, 100, 200, 120), props(0x0004, 90<<16)),
		shape(5, 0, anchor(200, 200, 300, 300), props(0x0181, 0x08000004, 0x01FF, 0x00080000)),
	}
	hf := rec(rtHeadersFooters, 3, rec(rtHeadersFootersAtom, 0, le16(0, hfUserDate|1<<5)),
		rec(rtCString, 0, utf16le("1 May")), rec(rtCString, 2, utf16le("Kells")))
	master := rec(rtMainMaster, 0, rec(rtColorSchemeAtom, 1, le32(0xFFFFFF, 0x000000, 0x808080, 0x000000, 0x00FF00, 0, 0xFF0000, 0)))
	doc := document(3240, 5,
		slideListOf(0,
			persistAtom(2, 256),
			rec(rtTextHeaderAtom, 0, le32(0)),
			rec(rtTextCharsAtom, 0, utf16le("Title"))),
		slideListOf(1, persistAtom(3, 0x80000000)),
		hf)
	c := compound(t, builtFile(doc, [][]byte{slide(0x80000000, fMasterScheme, drawing(shapes...))}, [][]byte{master}))
	p, _, err := readWith(c, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.SlideWidth != 9144000 || p.SlideHeight != 5143500 {
		t.Errorf("slide size %d × %d", p.SlideWidth, p.SlideHeight)
	}
	if len(p.Slides) != 1 {
		t.Fatalf("slides %+v", p.Slides)
	}
	got := p.Slides[0].Shapes
	if want := [][]string{{"Title"}, {"No 5 of Kells, 1 May\ncafé"}, nil, nil, {"Foot"}, {"Big", "Art"}, nil, nil}; !reflect.DeepEqual(texts(got), want) {
		t.Fatalf("texts %q, want %q", texts(got), want)
	}
	// The title, its text read once, the body left empty, and the footer
	// of PowerPoint 2007, which is no placeholder of the model.
	roles := make([]model.Placeholder, 0, len(got))
	for _, sh := range got {
		roles = append(roles, sh.Placeholder)
	}
	if want := []model.Placeholder{model.TitlePlaceholder, 0, model.TitlePlaceholder, model.ContentPlaceholder, 0, 0, 0, 0}; !reflect.DeepEqual(roles, want) {
		t.Errorf("placeholders %v, want %v", roles, want)
	}
	if p.Slides[0].Layout != model.TitleContentLayout {
		t.Errorf("layout %v", p.Slides[0].Layout)
	}
	para := got[1].Paragraphs[0]
	if f := para.Runs[0].Format; len(para.Runs) != 1 || !f.Bold.Value || f.Size != model.Some(int64(20*model.Point)) ||
		f.Color != model.Some(model.Color(0x0000FF).Linked(model.ColorLink{To: model.HyperlinkColor})) || f.Language != "en-US" || para.Format.Align != model.Some(model.AlignCenter) {
		t.Errorf("formats of the fields %+v", para)
	}
	// Turned a quarter turn, its anchor the box of the line turned.
	if l := got[6]; l.Kind != model.LineShape || l.FlipH || l.Rotation != 90*60000 || l.Frame != (model.Rect{X: 222250, Y: 95250, Width: 31750, Height: 158750}) {
		t.Errorf("turned connector %+v", l)
	}
	if r := got[7]; r.Kind != model.DrawnShape || !r.HasFill || r.Fill != model.Color(0x00FF00).Linked(model.ColorLink{To: model.Accent1}) || r.HasLine {
		t.Errorf("shape of the scheme %+v", r)
	}
}

// TestReadTables checks testdata/tables.ppt, which LibreOffice saved: a
// table of 3 by 3 cells, two merged ranges, a cell filled and the bottom
// borders of its first row, then a PNG picture and a JPEG picture.
func TestReadTables(t *testing.T) {
	t.Parallel()

	shapes := readFile(t, "testdata/tables.ppt").Slides[0].Shapes
	if len(shapes) != 3 {
		t.Fatalf("%d shapes", len(shapes))
	}
	tb := shapes[0]
	if tb.Kind != model.TableShape || tb.Table == nil || tb.Frame != (model.Rect{X: 720725, Y: 360363, Width: 5400675, Height: 1624012}) {
		t.Fatalf("table %+v", tb)
	}
	tbl := tb.Table
	got := make([][]string, 0, len(tbl.Cells))
	for _, row := range tbl.Cells {
		var r []string
		for _, c := range row {
			text := ""
			for _, p := range c.Paragraphs {
				text += p.Text()
			}
			r = append(r, text)
		}
		got = append(got, r)
	}
	if want := [][]string{{"Merged", "", "C1"}, {"A2", "B2", "Tall"}, {"A3", "B3", ""}}; !reflect.DeepEqual(got, want) {
		t.Errorf("cells %q, want %q", got, want)
	}
	if want := []model.CellRange{{Top: 0, Left: 0, Bottom: 0, Right: 1}, {Top: 1, Left: 2, Bottom: 2, Right: 2}}; !reflect.DeepEqual(tbl.Merges, want) {
		t.Errorf("merges %+v", tbl.Merges)
	}
	if !reflect.DeepEqual(tbl.ColumnWidths, []int64{2520103, 1440286, 1440286}) {
		t.Errorf("widths %v", tbl.ColumnWidths)
	}
	if f := tbl.Cells[1][1].Fill; f != model.Some(model.CellFill{Filled: true, Color: 0xFFCC00}) {
		t.Errorf("fill of B2 %+v", f)
	}
	red := model.Some(model.Border{Style: model.BorderMedium, Color: 0xFF0000})
	if c := tbl.Cells[0][2]; c.Bottom != red || c.Top.Set || tbl.Cells[1][2].Top != red {
		t.Errorf("borders of C1 %+v, of C2 %+v", c, tbl.Cells[1][2])
	}
	for i, want := range []struct {
		typ  model.PictureType
		w, h int
	}{{model.PNG, 4, 3}, {model.JPEG, 5, 2}} {
		sh := shapes[1+i]
		if sh.Kind != model.PictureShape || sh.Picture == nil || sh.Picture.Type != want.typ ||
			sh.Picture.PixelWidth != want.w || sh.Picture.PixelHeight != want.h || sh.Frame.Width != 1439863 {
			t.Errorf("picture %d %+v %+v", i, sh, sh.Picture)
		}
	}
}

// pngOf returns a PNG picture of w by h pixels.
func pngOf(t testing.TB, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestReadPictures checks the pictures of a drawing group, held in it or
// in the Pictures stream, linked pictures, and those left out.
func TestReadPictures(t *testing.T) {
	t.Parallel()

	delayed := pngBlip(pngOf(t, 3, 2))
	dgg := rec(rtDrawingGroup, 0, rec(0xF000, 0, rec(0xF001, 2, fbse(pngBlip(pngOf(t, 2, 1)), 0), fbse(nil, 0))))
	shapes := [][]byte{
		shape(sptPictureFrame, 0, anchor(0, 0, 100, 100), props(0x0104, 1)),
		shape(sptPictureFrame, 0, anchor(0, 0, 100, 100), props(0x0104, 2, 0x01FF, 0x00080008, 0x01C0, 0x000000FF)),
		// The same picture again, shared.
		shape(1, 0, anchor(0, 0, 100, 100), props(0x0104, 1)),
		// Linked, and a picture the drawing group has not.
		shape(sptPictureFrame, 0, anchor(0, 0, 100, 100), rec(0xF00B, 2, le16(0x0106), le32(linkedPicture), le16(0x8105), le32(18), utf16le("logo.png\x00"))),
		shape(sptPictureFrame, 0, anchor(0, 0, 100, 100), props(0x0104, 3)),
	}
	streams := builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256)), dgg), [][]byte{slide(0, 0, drawing(shapes...))}, nil)
	streams["Pictures"] = delayed
	p, _, err := readWith(compound(t, streams), "")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Slides[0].Shapes
	if len(got) != 4 {
		t.Fatalf("%d shapes", len(got))
	}
	if a, b := got[0].Picture, got[1].Picture; a == nil || a.PixelWidth != 2 || b == nil || b.PixelWidth != 3 || got[2].Picture != a {
		t.Errorf("pictures %+v %+v %+v", a, b, got[2].Picture)
	}
	if o := got[1]; !o.HasLine || o.Line != 0xFF0000 || o.HasFill {
		t.Errorf("outline of the picture %+v", o)
	}
	if l := got[3]; l.Picture != nil || l.PictureLink != "logo.png" {
		t.Errorf("linked picture %+v", l)
	}
}

// linkedPicture are the flags of a picture linked to a file it does not keep.
const linkedPicture = 0x0C

// TestReadTableBuilt checks a table rebuilt from its group: a merged
// range, a cell off the table placed in the free cell of its column,
// borders of each style, and a group that makes no table.
func TestReadTableBuilt(t *testing.T) {
	t.Parallel()

	line := func(l, tp, r, b int32, more ...uint32) []byte {
		return shape(sptLine, 0, childAnchor(l, tp, r, b), props(append([]uint32{0x01C0, 0}, more...)...))
	}
	cell := func(l, tp, r, b int32, text string, more ...uint32) []byte {
		return shape(1, 0, childAnchor(l, tp, r, b), textbox(text), props(append([]uint32{0x01BF, 0x00100000}, more...)...))
	}
	table := group([4]int32{0, 0, 300, 200}, append(props(propTableProperties, 1), anchor(0, 0, 300, 200)...),
		cell(0, 0, 100, 100, "A1"),
		cell(100, 0, 300, 100, "BC1", 0x01BF, 0x00100010, 0x0181, 0x000000FF),
		cell(0, 100, 100, 200, "A2"),
		cell(100, 100, 200, 200, "B2"),
		cell(200, 500, 300, 600, "C2"), // off the table
		line(0, 100, 300, 100, propLineDashing, 2, 0x01CB, 25400, 0x01C0, 0x000000FF),
		line(100, 0, 100, 200, propLineDashing, 1),
		line(200, 100, 200, 200, propLineStyle, 1),
		line(0, 0, 300, 0, 0x01FF, 0x00080000), // not drawn
	)
	noCells := group([4]int32{0, 0, 10, 10}, append(props(propTableProperties, 1), anchor(400, 0, 410, 10)...),
		line(0, 0, 10, 10))
	streams := builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256))),
		[][]byte{slide(0, 0, drawing(table, noCells))}, nil)
	p, _, err := readWith(compound(t, streams), "")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Slides[0].Shapes
	if len(got) != 2 || got[0].Kind != model.TableShape || got[1].Kind != model.GroupShape || len(got[1].Shapes) != 1 || got[1].Shapes[0].Kind != model.LineShape {
		t.Fatalf("shapes %+v", got)
	}
	tbl := got[0].Table
	if len(tbl.Cells) != 2 || tbl.Columns() != 3 || tbl.ColumnWidths != nil {
		t.Fatalf("table of %d by %d, widths %v", len(tbl.Cells), tbl.Columns(), tbl.ColumnWidths)
	}
	text := func(r, c int) string {
		s := ""
		for _, p := range tbl.Cells[r][c].Paragraphs {
			s += p.Text()
		}
		return s
	}
	if text(0, 0) != "A1" || text(0, 1) != "BC1" || text(1, 2) != "C2" || tbl.Cells[0][1].Fill != model.Some(model.CellFill{Filled: true, Color: 0xFF0000}) ||
		tbl.Cells[0][0].Fill.Set {
		t.Errorf("cells %+v", tbl.Cells)
	}
	if !reflect.DeepEqual(tbl.Merges, []model.CellRange{{Top: 0, Left: 1, Bottom: 0, Right: 2}}) {
		t.Errorf("merges %+v", tbl.Merges)
	}
	dotted := model.Some(model.Border{Style: model.BorderDotted, Color: 0xFF0000})
	dashed := model.Some(model.Border{Style: model.BorderDashed})
	double := model.Some(model.Border{Style: model.BorderDouble})
	c := tbl.Cells
	if c[0][0].Bottom != dotted || c[1][2].Top != dotted || c[0][0].Top.Set ||
		c[0][0].Right != dashed || c[1][1].Left != dashed || c[1][1].Right != double || c[1][2].Left != double || c[0][1].Right.Set {
		t.Errorf("borders %+v", c)
	}
}

// packed returns a package of one part.
func packed(t *testing.T, name, content string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestReadTableStyles checks the styles of tables, which PowerPoint keeps in
// packages of its own beside the shapes it draws them with: a cell sets what
// is drawn otherwise than its style does, all of it without that style.
func TestReadTableStyles(t *testing.T) {
	t.Parallel()

	const (
		main   = 0x80000000
		ns     = ` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
		house  = "{0A1B2C3D-0000-4000-8000-000000000001}"
		none   = `<a:ln><a:noFill/></a:ln>`
		theme  = `<a:theme` + ns + `><a:themeElements><a:clrScheme name="T"><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:accent2><a:srgbClr val="FF0000"/></a:accent2></a:clrScheme></a:themeElements></a:theme>`
		colors = `<a:clrMap` + ns + ` bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent2" accent2="accent1" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`
		styles = `<a:tblStyleLst` + ns + ` def=""><a:tblStyle styleId="` + house + `" styleName="House"><a:wholeTbl><a:tcStyle><a:tcBdr>` +
			`<a:left>` + none + `</a:left><a:right>` + none + `</a:right><a:top>` + none + `</a:top><a:bottom>` + none + `</a:bottom><a:insideV>` + none + `</a:insideV></a:tcBdr>` +
			`<a:fill><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>` +
			`<a:firstRow><a:tcTxStyle b="on"/><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:fill></a:tcStyle></a:firstRow></a:tblStyle></a:tblStyleLst>`
		table = `<x><a:graphic` + ns + `><a:tbl><a:tblPr firstRow="1"><a:tableStyleId>` + house + `</a:tableStyleId></a:tblPr></a:tbl></a:graphic></x>`
	)
	cell := func(l, tp int32, fill uint32) []byte {
		return shape(1, 0, childAnchor(l, tp, l+100, tp+100), textbox("x"), props(0x01BF, 0x00100010, 0x0181, fill))
	}
	line := func(l, tp, r, b int32) []byte { return shape(sptLine, 0, childAnchor(l, tp, r, b), props(0x01C0, 0)) }
	filled := func(c model.Color) model.Opt[model.CellFill] { return model.FillOf(model.Some(c)) }
	red, blue, unset, black := filled(0xFF0000), filled(0x0000FF), model.Opt[model.CellFill]{}, model.Border{Style: model.BorderThin}
	drawn := [4]model.Opt[model.CellFill]{red, red, filled(0x00FF00), blue}
	for _, tt := range []struct {
		name                         string
		theme, styles, table, colors []byte
		style                        string
		fills                        [4]model.Opt[model.CellFill] // row by row
		line                         bool                         // whether the cells set the one between the rows
		bold                         model.Opt[bool]              // what the header sets, whose text is not bold
	}{
		{"all of them", packed(t, themePart, theme), packed(t, tableStylesPart, styles), packed(t, tablePart, table), []byte(colors),
			"House", [4]model.Opt[model.CellFill]{unset, unset, unset, blue}, false, model.Some(false)},
		{"no color map, which gives the header another color", packed(t, themePart, theme), packed(t, tableStylesPart, styles), packed(t, tablePart, table), nil,
			"House", [4]model.Opt[model.CellFill]{red, red, unset, blue}, false, model.Some(false)},
		{"no theme", nil, packed(t, tableStylesPart, styles), packed(t, tablePart, table), nil,
			"", drawn, true, model.Opt[bool]{}},
		{"no definition", packed(t, themePart, theme), []byte("not a package"), packed(t, tablePart, table), []byte(colors),
			"", drawn, true, model.Opt[bool]{}},
		{"no table", packed(t, themePart, theme), packed(t, tableStylesPart, styles), packed(t, "drs/other.xml", table), []byte(colors),
			"", drawn, true, model.Opt[bool]{}},
		{"a damaged table", packed(t, themePart, theme), packed(t, tableStylesPart, styles), packed(t, tablePart, "<x><a:graphic>"), []byte(colors),
			"", drawn, true, model.Opt[bool]{}},
	} {
		master := [][]byte{drawing()}
		if tt.theme != nil {
			master = append(master, rec(rtRoundTripTheme, 0, tt.theme))
		}
		if tt.colors != nil {
			master = append(master, rec(rtRoundTripColorMap, 0, tt.colors))
		}
		pkg := rec(0xF122, 1, le16(propPackage|0x8000), le32(uint32(len(tt.table))), tt.table)
		grid := group([4]int32{0, 0, 200, 200}, slices.Concat(props(propTableProperties, 1), pkg, anchor(0, 0, 200, 200)),
			cell(0, 0, 0x0000FF), cell(100, 0, 0x0000FF), cell(0, 100, 0x00FF00), cell(100, 100, 0xFF0000), line(0, 100, 200, 100))
		p, _, err := readWith(compound(t, builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256)), slideListOf(1, persistAtom(3, main)), rec(rtRoundTripTableStyles, 0, tt.styles)),
			[][]byte{slide(main, 0, drawing(grid))}, [][]byte{rec(rtMainMaster, 0, master...)})), "")
		if err != nil {
			t.Fatal(err)
		}
		tbl := p.Slides[0].Shapes[0].Table
		if tbl.Style != tt.style || tbl.Look != (model.TableLook{HeaderRow: tt.style != ""}) || len(tbl.Cells) != 2 || tbl.Columns() != 2 {
			t.Errorf("%s: a table of style %q, look %+v, %d by %d", tt.name, tbl.Style, tbl.Look, len(tbl.Cells), tbl.Columns())
			continue
		}
		for i, want := range tt.fills {
			c := tbl.Cells[i/2][i%2]
			if c.Fill != want {
				t.Errorf("%s: cell %d sets the fill %+v, want %+v", tt.name, i, c.Fill, want)
			}
			shared := c.Bottom
			if i >= 2 {
				shared = c.Top
			}
			if (shared == model.Some(black)) != tt.line || shared.Set != tt.line || c.Left.Set || c.Right.Set {
				t.Errorf("%s: cell %d sets the lines %+v, %+v, %+v, %+v", tt.name, i, c.Top, c.Bottom, c.Left, c.Right)
			}
			if bold := c.Paragraphs[0].Runs[0].Format.Bold; i < 2 && bold != tt.bold || i >= 2 && bold.Set {
				t.Errorf("%s: the text of cell %d is bold: %+v", tt.name, i, bold)
			}
		}
		if n := len(p.TableStyles); n != 1 && tt.style != "" || n == 1 && p.TableStyles[0].Name != "House" {
			t.Errorf("%s: %d styles", tt.name, n)
		}
	}
}

// TestReadNotes checks testdata/notes.ppt, which LibreOffice saved: a
// title slide with notes, a slide of a title alone, hidden, on red, and a
// blank slide on a picture.
func TestReadNotes(t *testing.T) {
	t.Parallel()

	p := readFile(t, "testdata/notes.ppt")
	if heading, body := p.Theme.Font("+mj-lt"), p.Theme.Font("+mn-lt"); heading != "Arial" || body != "Arial" || len(p.Slides) != 3 {
		t.Fatalf("fonts %q %q, %d slides", heading, body, len(p.Slides))
	}
	title, hidden, blank := p.Slides[0], p.Slides[1], p.Slides[2]
	notes := make([]string, 0, len(title.Notes))
	for _, n := range title.Notes {
		notes = append(notes, n.Text())
	}
	if title.Layout != model.TitleLayout || len(title.Shapes) != 2 || title.Shapes[0].Placeholder != model.TitlePlaceholder ||
		title.Shapes[1].Placeholder != model.SubtitlePlaceholder || !reflect.DeepEqual(notes, []string{"Say hello", "Then go on"}) {
		t.Errorf("title slide %+v, notes %q", title, notes)
	}
	if hidden.Layout != model.TitleContentLayout || !hidden.Hidden || hidden.Background != (model.Filling{HasFill: true, Fill: 0xCC0000}) || title.Hidden {
		t.Errorf("hidden slide %+v", hidden)
	}
	if bg := blank.Background.FilledPicture(); blank.Layout != model.BlankLayout || bg == nil || bg.PixelWidth != 4 {
		t.Errorf("blank slide %+v", blank)
	}
}

// TestReadMasters checks what the masters give the slides, which
// LibreOffice does not write: the fonts of the theme of a master of title
// slides, from its main master; backgrounds of masters, white or not,
// that slides show; notes found by the id of their slide, the placeholder
// of their body alone.
func TestReadMasters(t *testing.T) {
	t.Parallel()

	const main, titles = 0x80000000, 0x80000001
	style := func(inst uint16, font uint16) []byte {
		return rec(rtTxMasterStyleAtom, inst, le16(1), le32(0), le32(cfTypeface), le16(font))
	}
	info := rec(rtSlideShowSlideInfoAtom, 0, le32(0, 0), []byte{0, 0}, le16(fHidden), make([]byte, 4))
	notes := func(slideID uint32, shapes ...[]byte) []byte {
		return rec(rtNotes, 0, rec(rtNotesAtom, 0, le32(slideID, 0)), drawing(shapes...))
	}
	doc := document(4320, 1,
		rec(rtEnvironment, 0, rec(rtFontCollection, 0, fontAtom("Calibri"), fontAtom("Georgia"))),
		slideListOf(0, persistAtom(2, 256), persistAtom(3, 257), persistAtom(4, 258)),
		slideListOf(1, persistAtom(7, main), persistAtom(8, titles)),
		slideListOf(2, persistAtom(5, 0x100), persistAtom(6, 0x101), persistAtom(5, 0x102)))
	slides := [][]byte{
		// Hidden, of a title layout without placeholders, on the white
		// of its master of titles, which it does not show; its notes by
		// their id.
		slideOf(slTitleSlide, titles, 0x100, 0, info),
		// The red of its master in place of its own blue; a centered
		// title; its notes by the id of the slide.
		slideOf(16, main, 0, fMasterBackground, drawingOn(background(0x00FF0000),
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), textbox("Big"), placeholder(ptCenterTitle)))),
		// Its own blue; the notes it names, read already.
		slideOf(16, main, 0x102, 0, drawingOn(background(0x00FF0000))),
		notes(256,
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(2)), rec(rtTextCharsAtom, 0, utf16le("One")),
				styles(4, 1, le32(0), le32(0))), placeholder(ptNotesBody)),
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), textbox("Two")),
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), textbox("Date"), placeholder(ptMasterDate))),
		notes(257, shape(sptTextBox, 0, anchor(0, 0, 100, 100), textbox("Three"), placeholder(ptMasterNotesBody))),
	}
	masters := [][]byte{
		rec(rtMainMaster, 0, style(0, 1), style(1, 0), drawingOn(background(0x000000FF))),
		slideOf(slTitleSlide, main, 0, 0, drawingOn(background(0x00FFFFFF))),
	}
	p, _, err := readWith(compound(t, builtFile(doc, slides, masters)), "")
	if err != nil {
		t.Fatal(err)
	}
	if heading, body := p.Theme.Font("+mj-lt"), p.Theme.Font("+mn-lt"); heading != "Georgia" || body != "Calibri" {
		t.Errorf("fonts %q %q", heading, body)
	}
	notesOf := func(s *model.Slide) []string {
		out := make([]string, 0, len(s.Notes))
		for _, n := range s.Notes {
			if n.ListLevel != 0 {
				t.Errorf("notes of level %d", n.ListLevel)
			}
			out = append(out, n.Text())
		}
		return out
	}
	s := p.Slides
	if !s[0].Hidden || s[0].Layout != model.TitleLayout || s[0].Background.HasFill || !reflect.DeepEqual(notesOf(s[0]), []string{"One"}) {
		t.Errorf("first slide %+v, notes %q", s[0], notesOf(s[0]))
	}
	if s[1].Hidden || s[1].Layout != model.TitleLayout || s[1].Background != (model.Filling{HasFill: true, Fill: 0xFF0000}) ||
		!reflect.DeepEqual(notesOf(s[1]), []string{"Three"}) {
		t.Errorf("second slide %+v, notes %q", s[1], notesOf(s[1]))
	}
	if s[2].Layout != model.BlankLayout || s[2].Background != (model.Filling{HasFill: true, Fill: 0x0000FF}) || s[2].Notes != nil {
		t.Errorf("third slide %+v", s[2])
	}
}

// summaryOf returns the stream of summary information of the file of
// testdata name.
func summaryOf(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := stream(c.Root, "\x05SummaryInformation")
	if err != nil || s == nil {
		t.Fatal("no summary information", err)
	}
	return s
}

// encryptedFile returns the streams of a .ppt file of a slide of a text
// box and a picture, held in the Pictures stream, encrypted with password,
// its properties encrypted unless plainProps: those of notes.ppt, those of
// text.ppt left plain in their stream.
func encryptedFile(t testing.TB, password string, plainProps bool) map[string][]byte {
	t.Helper()
	pic := pngBlip(pngOf(t, 2, 1))
	held := fbse(pngBlip(pngOf(t, 1, 1)), 0) // an FBSE of the stream, which no shape shows
	dgg := rec(rtDrawingGroup, 0, rec(0xF000, 0, rec(0xF001, 1, fbse(nil, uint32(len(held))))))
	header := cryptoAPI(password, plainProps)
	key, err := offcrypto.NewBinaryKey(header, password)
	if err != nil {
		t.Fatal(err)
	}
	f := newFile()
	f.add(1, document(4320, 1, slideListOf(0, persistAtom(2, 256)), dgg))
	f.add(2, slide(0, 0, drawing(
		shape(sptTextBox, 0, anchor(0, 0, 100, 100), textbox("Secret")),
		shape(sptPictureFrame, 0, anchor(0, 0, 100, 100), props(0x0104, 1)))))
	f.add(3, rec(rtCryptSession10Container, 0, header))
	f.encryptObjects(t, key, 3)
	cu := currentUser(f.edit(3, 0))
	return map[string][]byte{
		"PowerPoint Document":    f.doc,
		"Current User":           cu,
		"Pictures":               encryptPictures(t, append(held, pic...), key),
		"\x05SummaryInformation": summaryOf(t, "testdata/text.ppt"),
		"EncryptedSummary":       encryptSummary(t, key, summaryOf(t, "testdata/notes.ppt")),
	}
}

// TestReadPassword checks files encrypted with RC4 CryptoAPI, which
// LibreOffice does not write: with a password, or with the default one of
// PowerPoint, which opens without one.
func TestReadPassword(t *testing.T) {
	t.Parallel()

	c := compound(t, encryptedFile(t, "kells", false))
	p, protected, err := readWith(c, "kells")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Slides[0].Shapes
	if !protected || len(got) != 2 || got[0].Paragraphs[0].Text() != "Secret" || got[1].Picture == nil || got[1].Picture.PixelWidth != 2 {
		t.Fatalf("protected %v, shapes %+v", protected, got)
	}
	if p.Meta.Title != "Notes of kells" {
		t.Errorf("title %q, want that of the EncryptedSummary stream", p.Meta.Title)
	}
	for _, pw := range []string{"", "other"} {
		if _, _, err := readWith(c, pw); !errors.Is(err, errs.ErrPassword) {
			t.Errorf("read with %q: %v, want ErrPassword", pw, err)
		}
	}
	if enc, err := IsEncrypted(c); !enc || err != nil {
		t.Errorf("IsEncrypted: %v, %v", enc, err)
	}
	if m := Meta(c, "kells"); m.Title != "Notes of kells" {
		t.Errorf("Meta with the password: %q", m.Title)
	}
	if m := Meta(c, "other"); m.Title != "Slides of kells" {
		t.Errorf("Meta with another password: %q, want the plain one", m.Title)
	}

	// The default password, with which PowerPoint protects a file from
	// changes: it opens with no password, or with any.
	plain := compound(t, encryptedFile(t, defaultPassword, true))
	for _, pw := range []string{"", "any"} {
		p, protected, err := readWith(plain, pw)
		if err != nil || protected || p.Meta.Title != "Slides of kells" {
			t.Errorf("default password, read with %q: %v, %v, %q", pw, protected, err, p.Meta.Title)
		}
	}
	if m := Meta(plain, ""); m.Title != "Slides of kells" {
		t.Errorf("Meta of the default password: %q", m.Title)
	}

	// A file not encrypted, and one IsEncrypted cannot read.
	text, err := os.ReadFile("testdata/text.ppt")
	if err != nil {
		t.Fatal(err)
	}
	tc, err := cfb.Open(bytes.NewReader(text), int64(len(text)))
	if err != nil {
		t.Fatal(err)
	}
	if enc, err := IsEncrypted(tc); enc || err != nil {
		t.Errorf("IsEncrypted of a plain file: %v, %v", enc, err)
	}
	if m := Meta(tc, "kells"); m.Title != "Slides of kells" {
		t.Errorf("Meta of a plain file: %q", m.Title)
	}
	broken := compound(t, map[string][]byte{"PowerPoint Document": {1}, "Current User": {2}})
	if _, err := IsEncrypted(broken); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("IsEncrypted of a damaged file: %v", err)
	}
	if m := Meta(broken, ""); m.Title != "" {
		t.Errorf("Meta of a damaged file: %q", m.Title)
	}
}

// TestDecryptPictures checks a Pictures stream damaged: what follows a
// record that is no picture is left as it is.
func TestDecryptPictures(t *testing.T) {
	t.Parallel()

	key, err := offcrypto.NewBinaryKey(cryptoAPI("kells", false), "kells")
	if err != nil {
		t.Fatal(err)
	}
	other := rec(0x1234, 0, []byte("rest"))
	stream := bytes.Clone(other)
	cipherOf(t, key, 0).XORKeyStream(stream[:8], stream[:8])
	if err := decryptPictures(stream, key); err != nil || !bytes.Equal(stream, other) {
		t.Errorf("% x, %v, want % x", stream, err, other)
	}
	// An FBSE cut before its blip, then one whose blip is cut: no panic.
	for _, cut := range []int{30, 50} {
		b := encryptPictures(t, fbse(pngBlip(pngOf(t, 1, 1)), 0), key)
		if err := decryptPictures(b[:cut], key); err != nil {
			t.Errorf("cut at %d: %v", cut, err)
		}
	}
}

// TestPreviousEdit checks the edits of a file whose last edit lost its
// link to the one before: the edit before the records of the last one
// is read.
func TestPreviousEdit(t *testing.T) {
	t.Parallel()

	f := newFile()
	f.add(1, document(4320, 1, slideListOf(0, persistAtom(2, 256))))
	f.add(2, slide(0, 0, drawing(shape(sptTextBox, 0, anchor(0, 0, 100, 100),
		rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(4)), rec(rtTextCharsAtom, 0, utf16le("old")))))))
	f.edit(0, 0)
	f.add(3, []byte("padding"))
	last := f.edit(0, 7) // offset 7 holds no edit
	c := compound(t, map[string][]byte{"PowerPoint Document": f.doc, "Current User": currentUser(last)})
	p, _, err := readWith(c, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(p.Slides[0].Shapes); !reflect.DeepEqual(got, [][]string{{"old"}}) {
		t.Errorf("texts %q", got)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	doc := document(4320, 1)
	good := builtFile(doc, nil, nil)
	with := func(name string, b []byte) map[string][]byte {
		m := maps.Clone(good)
		if b == nil {
			delete(m, name)
		} else {
			m[name] = b
		}
		return m
	}
	encrypted := newFile()
	encrypted.add(1, doc)
	encrypted.add(2, rec(rtCryptSession10Container, 0, []byte("header")))
	encryptedUser := currentUser(encrypted.edit(2, 0))
	noDoc := newFile()
	noDoc.add(1, rec(rtSlide, 0))
	noDocUser := currentUser(noDoc.edit(0, 0))
	for _, tt := range []struct {
		name    string
		streams map[string][]byte
		want    error
	}{
		{"no current user", with("Current User", nil), errs.ErrCorrupt},
		{"PowerPoint 95", map[string][]byte{"PP40": []byte("old"), "Current User": currentUser(0)}, errs.ErrUnsupported},
		{"current user of PowerPoint 95", with("Current User", append(le32(4), "Name"...)), errs.ErrUnsupported},
		{"damaged current user", with("Current User", []byte{1, 2}), errs.ErrCorrupt},
		{"unknown token", with("Current User", rec(rtCurrentUserAtom, 0, le32(0x14, 0x12345678, 0))), errs.ErrCorrupt},
		{"no edit", with("Current User", currentUser(3)), errs.ErrCorrupt},
		{"no persist directory", map[string][]byte{"PowerPoint Document": rec(rtUserEditAtom, 0, le32(0, 0, 0, 0, 1, 1, 1, 0)), "Current User": currentUser(0)}, errs.ErrCorrupt},
		{"encrypted in another way", map[string][]byte{"Current User": encryptedUser, "PowerPoint Document": encrypted.doc}, errs.ErrUnsupported},
		{"no document", map[string][]byte{"Current User": noDocUser, "PowerPoint Document": noDoc.doc}, errs.ErrCorrupt},
		{"a slide lost", builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256), persistAtom(9, 257))), [][]byte{slide(0, 0)}, nil), errs.ErrCorrupt},
		{"a slide listed twice", builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256), persistAtom(2, 257))), [][]byte{slide(0, 0)}, nil), errs.ErrCorrupt},
	} {
		if _, _, err := readWith(compound(t, tt.streams), ""); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, err, tt.want)
		}
	}
}

// TestParseStyles checks the runs of a StyleTextPropAtom read over the
// characters of the text, with or without the mark that ends it.
func TestParseStyles(t *testing.T) {
	t.Parallel()

	for _, n := range []uint32{5, 6} {
		b := styles(n, 1, append(le32(pfAlign), le16(2)...), append(le32(cfItalic), le16(cfItalic)...))
		pfs, cfs := parseStyles(b[8:], 5)
		if len(pfs) != 1 || len(cfs) != 1 || pfs[0].align != 2 || pfs[0].level != 1 || cfs[0].style != cfItalic {
			t.Errorf("runs of %d characters: %+v %+v", n, pfs, cfs)
		}
	}
	// Damaged: what it holds.
	if pfs, cfs := parseStyles([]byte{1, 0, 0, 0, 0, 0, 0xFF, 0xFF}, 3); len(pfs) != 0 || len(cfs) != 0 {
		t.Errorf("damaged runs: %+v %+v", pfs, cfs)
	}
}

// FuzzRead fuzzes the reader with the PowerPoint Document and Current
// User streams of the files of testdata: reading them may fail, never
// panic nor hang.
func FuzzRead(f *testing.F) {
	encrypted := encryptedFile(f, "kells", false)
	f.Add(encrypted["PowerPoint Document"], encrypted["Current User"], encrypted["Pictures"])
	for _, name := range []string{"testdata/text.ppt", "testdata/tables.ppt", "testdata/notes.ppt"} {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		c, err := cfb.Open(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			f.Fatal(err)
		}
		doc, _ := stream(c.Root, "PowerPoint Document")
		cu, _ := stream(c.Root, "Current User")
		pics, _ := stream(c.Root, "Pictures")
		f.Add(doc, cu, pics)
	}
	f.Fuzz(func(t *testing.T, doc, cu, pics []byte) {
		_, _, _, _ = read(doc, cu, pics, "kells") // errors are expected: only panics and hangs fail
	})
}

// TestReadHiddenShapes checks the shapes, the groups and the tables a boolean
// hides.
func TestReadHiddenShapes(t *testing.T) {
	t.Parallel()

	hidden := []uint32{msbin.PropGroupShape, 0x00020002}
	const pibName = "a\x00.\x00p\x00n\x00g\x00\x00\x00"
	link := rec(0xF00B, 3, le16(msbin.PropPibName|0x8000), le32(uint32(len(pibName))), le16(msbin.PropPibFlags), le32(msbin.PibLinkToFile), le16(msbin.PropGroupShape), le32(hidden[1]), []byte(pibName))
	member := func(pairs ...uint32) []byte {
		return shape(1, 0, childAnchor(0, 0, 10, 10), textbox("x"), props(pairs...))
	}
	streams := builtFile(document(4320, 1, slideListOf(0, persistAtom(2, 256))), [][]byte{slide(0, 0, drawing(
		shape(1, 0, anchor(0, 0, 10, 10), props(hidden...)),
		shape(sptPictureFrame, 0, anchor(0, 0, 10, 10), link),
		shape(sptLine, 0, anchor(0, 0, 10, 10), props(hidden...)),
		group([4]int32{0, 0, 10, 10}, append(props(hidden...), anchor(0, 0, 10, 10)...), member()),
		group([4]int32{0, 0, 10, 10}, append(props(append([]uint32{propTableProperties, 1}, hidden...)...), anchor(0, 0, 10, 10)...), member()),
		group([4]int32{0, 0, 10, 10}, anchor(0, 0, 10, 10), member(hidden...)),
		shape(1, 0, anchor(0, 0, 10, 10), props(msbin.PropGroupShape, 0x00020000)),
	))}, nil)
	p, _, err := readWith(compound(t, streams), "")
	if err != nil {
		t.Fatal(err)
	}
	type look struct {
		kind   model.ShapeKind
		hidden bool
	}
	var got []look
	for sh := range model.AllShapes(p.Slides[0].Shapes) {
		got = append(got, look{sh.Kind, sh.Hidden})
	}
	want := []look{{model.DrawnShape, true}, {model.PictureShape, true}, {model.LineShape, true}, {model.GroupShape, true}, {model.DrawnShape, false},
		{model.TableShape, true}, {model.GroupShape, false}, {model.DrawnShape, true}, {model.DrawnShape, false}}
	if !slices.Equal(got, want) {
		t.Errorf("read as\n%v\nwant\n%v", got, want)
	}
}
