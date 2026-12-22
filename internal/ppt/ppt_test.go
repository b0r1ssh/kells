package ppt

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"reflect"
	"testing"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
)

// The files of testdata, which LibreOffice saved: text.ppt holds a slide
// of a text box of formatted runs, a line break, a hyperlink and a
// superscript, a rectangle filled and outlined, an ellipse without
// outline, a line with an arrowhead, a turned rectangle and a group of two
// rectangles; then a slide of a title and content of three levels.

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
	return Read(c)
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
	if want := []model.ShapeKind{model.TextBoxShape, model.RectangleShape, model.EllipseShape, model.LineShape,
		model.RectangleShape, model.RectangleShape, model.RectangleShape}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}
	if got, want := texts(shapes), [][]string{
		{"Bold red plain\nafter break", "Centered italic underlined", "See the site and E=mc2"},
		{"Box"}, nil, nil, {"Turned"}, {"A"}, {"B"},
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
	// The shapes of the group, on the slide.
	if a, b := shapes[5].Frame, shapes[6].Frame; a.X != 720725 || a.Y != 3959225 || b.X != 2160588 || b.Y != 4319588 {
		t.Errorf("group %+v %+v", a, b)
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
		// An empty placeholder, a deleted shape, the background, a
		// picture and the image of a slide on notes: left out.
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
	doc := document(5760, 3240, 5,
		slideListOf(0,
			persistAtom(2, 256),
			rec(rtTextHeaderAtom, 0, le32(0)),
			rec(rtTextCharsAtom, 0, utf16le("Title")),
			persistAtom(9, 257),  // a slide the file lost after it
			persistAtom(2, 258)), // the first slide again
		slideListOf(1, persistAtom(3, 0x80000000)),
		hf)
	c := compound(t, builtFile(doc, [][]byte{slide(0x80000000, fMasterScheme, drawing(shapes...))}, [][]byte{master}))
	p, err := Read(c)
	if err != nil {
		t.Fatal(err)
	}
	if p.SlideWidth != 9144000 || p.SlideHeight != 5143500 {
		t.Errorf("slide size %d × %d", p.SlideWidth, p.SlideHeight)
	}
	if len(p.Slides) != 3 || len(p.Slides[1].Shapes) != 0 || len(p.Slides[2].Shapes) != 0 {
		t.Fatalf("slides %+v", p.Slides)
	}
	got := p.Slides[0].Shapes
	if want := [][]string{{"Title"}, {"No 5 of Kells, 1 May\ncafé"}, {"Foot"}, {"Big", "Art"}, nil, nil}; !reflect.DeepEqual(texts(got), want) {
		t.Fatalf("texts %q, want %q", texts(got), want)
	}
	para := got[1].Paragraphs[0]
	if f := para.Runs[0].Format; len(para.Runs) != 1 || !f.Bold.Value || f.Size != model.Some(int64(20*model.Point)) ||
		f.Color != model.Some(model.Color(0x0000FF)) || f.Language != "en-US" || para.Format.Align != model.Some(model.AlignCenter) {
		t.Errorf("formats of the fields %+v", para)
	}
	if l := got[4]; l.Kind != model.LineShape || !l.FlipH || l.Frame != (model.Rect{X: 158750, Y: 158750, Width: 158750, Height: 31750}) {
		t.Errorf("turned connector %+v", l)
	}
	if r := got[5]; r.Kind != model.RectangleShape || !r.HasFill || r.Fill != 0x00FF00 || r.HasLine {
		t.Errorf("shape of the scheme %+v", r)
	}
}

// TestPreviousEdit checks the edits of a file whose last edit lost its
// link to the one before: the edit before the records of the last one
// is read.
func TestPreviousEdit(t *testing.T) {
	t.Parallel()

	f := newFile()
	f.add(1, document(5760, 4320, 1, slideListOf(0, persistAtom(2, 256))))
	f.add(2, slide(0, 0, drawing(shape(sptTextBox, 0, anchor(0, 0, 100, 100),
		rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(4)), rec(rtTextCharsAtom, 0, utf16le("old")))))))
	f.edit(0, 0)
	f.add(3, []byte("padding"))
	last := f.edit(0, 7) // offset 7 holds no edit
	c := compound(t, map[string][]byte{"PowerPoint Document": f.doc, "Current User": currentUser(last)})
	p, err := Read(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(p.Slides[0].Shapes); !reflect.DeepEqual(got, [][]string{{"old"}}) {
		t.Errorf("texts %q", got)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()

	doc := document(5760, 4320, 1)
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
		{"encrypted", map[string][]byte{"Current User": encryptedUser, "PowerPoint Document": encrypted.doc}, errs.ErrUnsupported},
		{"no document", map[string][]byte{"Current User": noDocUser, "PowerPoint Document": noDoc.doc}, errs.ErrCorrupt},
	} {
		if _, err := Read(compound(t, tt.streams)); !errors.Is(err, tt.want) {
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
	for _, name := range []string{"testdata/text.ppt"} {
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
		f.Add(doc, cu)
	}
	f.Fuzz(func(t *testing.T, doc, cu []byte) {
		_, _ = read(doc, cu) // errors are expected: only panics and hangs fail
	})
}
