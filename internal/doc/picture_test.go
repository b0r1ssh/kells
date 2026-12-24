package doc

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestReadShapes reads the drawings of testdata/shapes.doc, where
// LibreOffice writes the text of a shape in a text box of its own on it.
func TestReadShapes(t *testing.T) {
	t.Parallel()

	d := readTestdata(t, "shapes.doc")
	var shapes []*model.Shape
	model.Drawings(d.Body, func(sh *model.Shape) { shapes = append(shapes, sh) })
	kinds := map[model.ShapeKind]int{}
	var texts []string
	for _, sh := range shapes {
		kinds[sh.Kind]++
		if len(sh.Paragraphs) > 0 {
			var lines []string
			for _, p := range sh.Paragraphs {
				lines = append(lines, p.Text())
			}
			texts = append(texts, strings.Join(lines, "|"))
		}
	}
	if kinds[model.RectangleShape] < 3 || kinds[model.TextBoxShape] < 3 || kinds[model.LineShape] != 1 {
		t.Errorf("kinds %v", kinds)
	}
	if got := strings.Join(texts, " / "); !strings.Contains(got, "Rectangle") || !strings.Contains(got, "Zone de texte|sur deux lignes") || !strings.Contains(got, "Page") {
		t.Errorf("texts %s", got)
	}
	var line, page *model.Shape
	for _, sh := range shapes {
		switch {
		case sh.Kind == model.LineShape:
			line = sh
		case sh.Kind == model.RectangleShape && sh.Anchor == model.AnchorPage:
			page = sh
		}
	}
	if line == nil || line.TailEnd != model.TriangleArrowhead || line.HeadEnd != model.NoArrowhead || !line.HasLine || line.Line != 0x4472C4 {
		t.Errorf("line %+v", line)
	}
	if page == nil || !page.HasFill || page.Fill != 0xC0504D || page.Wrap != model.WrapInFront {
		t.Errorf("rectangle of the page %+v", page)
	}
	for _, sh := range shapes {
		if sh.Kind == model.RectangleShape && sh.Anchor == model.AnchorParagraph && sh.Frame.X > 300000 && sh.Frame.X < 420000 &&
			(!sh.HasFill || sh.Fill != 0x4472C4 || !sh.HasLine || sh.Line != 0x2F528F) {
			t.Errorf("rectangle %+v", sh)
		}
	}
}
