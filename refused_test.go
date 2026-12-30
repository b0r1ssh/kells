package kells

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// TestSettingsOfShapes gives each kind of shape the settings that not all of
// them take: one that does not take a setting says so, and stays as it was.
func TestSettingsOfShapes(t *testing.T) {
	t.Parallel()

	frame := Rect{X: Cm(1), Y: Cm(1), Width: Cm(4), Height: Cm(2)}
	red := RGB(0xC0, 0, 0)
	settings := []struct {
		name  string
		set   func(sh *Shape) error
		takes string // the kinds of shapes that take it
	}{
		{"fill color", func(sh *Shape) error { return sh.SetFillColor(red) }, "text box, rectangle, picture"},
		{"outline", func(sh *Shape) error { return sh.SetOutline(red, Pt(3)) }, "text box, rectangle, picture, line, elbow connector"},
		{"arrowheads", func(sh *Shape) error { return sh.SetArrowheads(ArrowOval, ArrowTriangle) }, "line, elbow connector"},
		{"endpoints", func(sh *Shape) error { return sh.SetEndpoints(Point{X: Cm(9), Y: Cm(9)}, Point{}) }, "text box, rectangle, picture, line, elbow connector"},
		{"rotation", func(sh *Shape) error { return sh.SetRotation(30) }, "text box, rectangle, picture, line, elbow connector, group"},
		{"mirroring", func(sh *Shape) error { return sh.SetFlipped(true, false) }, "text box, rectangle, picture, line, elbow connector, group"},
		{"paragraph", func(sh *Shape) error { _, err := sh.AddParagraph("more"); return err }, "text box, rectangle"},
	}
	for _, setting := range settings {
		pres, _ := NewPresentation(Pptx)
		s := pres.AddSlide()
		s.AddTextBox(frame, "box")
		s.AddShape(Rectangle, frame)
		_, err := s.AddPicture(frame, testPNG(t, 4, 4))
		check(t, err)
		s.AddLine(Point{}, Point{X: Cm(3), Y: Cm(1)})
		s.AddShape(ElbowConnector, frame)
		_, err = s.GroupShapes(s.AddShape(Rectangle, frame), s.AddShape(Ellipse, frame))
		check(t, err)
		_, err = s.AddTable(frame, 2, 2)
		check(t, err)

		takes := strings.Split(setting.takes, ", ")
		for _, sh := range s.Shapes() {
			kind := sh.Kind().String()
			was := fmt.Sprintf("%+v", *sh.model)
			err := setting.set(sh)
			is := fmt.Sprintf("%+v", *sh.model)
			if slices.Contains(takes, kind) {
				if err != nil || is == was && sh.Kind() != Group { // whose shapes change
					t.Errorf("%s of a %s: %v, the shape is %s", setting.name, kind, err, is)
				}
				continue
			}
			if err == nil || !strings.Contains(err.Error(), "for a "+kind) || is != was {
				t.Errorf("%s of a %s: %v, the shape is %s and was %s", setting.name, kind, err, is, was)
			}
		}
	}
}

// TestFieldsOutOfDocuments adds the number of the page to the text of slides,
// of their notes and of sheets, which have none: it says so and adds nothing.
func TestFieldsOutOfDocuments(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	s := pres.AddSlide()
	frame := Rect{Width: Cm(4), Height: Cm(2)}
	tb, err := s.AddTable(frame, 1, 1)
	check(t, err)
	cell, err := tb.Cell(1, 1)
	check(t, err)
	book, _ := NewWorkbook(Xlsx)
	sheet, err := book.AddSheet("Sheet")
	check(t, err)
	onSheet, err := sheet.AddTextBox("A1:C4", "text")
	check(t, err)
	doc, _ := NewDocument(Docx)
	inDocument, err := doc.AddParagraph("").AddTextBox(frame, "text")
	check(t, err)

	for _, test := range []struct {
		where string
		p     *Paragraph
		takes bool
	}{
		{"slide", s.AddTextBox(frame, "text").Paragraphs()[0], false},
		{"note", s.AddNotesParagraph("text"), false},
		{"table of a slide", cell.AddParagraph("text"), false},
		{"sheet", onSheet.Paragraphs()[0], false},
		{"document", doc.AddParagraph("text"), true},
		{"text box of a document", inDocument.Paragraphs()[0], true},
	} {
		for name, add := range map[string]func() (*Run, error){"page number": test.p.AddPageNumber, "page count": test.p.AddPageCount} {
			before := len(test.p.Runs())
			r, err := add()
			if took := err == nil; took != test.takes || took != (r != nil) || took != (len(test.p.Runs()) == before+1) {
				t.Errorf("%s in a %s: %v, %v, %d runs after %d", name, test.where, r, err, len(test.p.Runs()), before)
			}
		}
	}
}
