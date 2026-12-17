package kells

import (
	"bytes"
	"strings"
	"testing"
)

// TestRelativeLinks checks the links to a file next to the document: ODF
// resolves them from inside the package, so its xlink:href goes up a
// folder, which OOXML relationships do not; URLs stay as they are.
func TestRelativeLinks(t *testing.T) {
	t.Parallel()

	for _, f := range files(t) {
		targets := []string{"notes.pdf", "https://example.com/a?b=c", "#Sheet1", "/abs/file.txt", "C:/doc.txt"}
		switch f := f.(type) {
		case *Document:
			p := f.AddParagraph("")
			for _, target := range targets {
				p.AddLink("link", target)
			}
		case *Presentation:
			box := f.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "")
			for _, target := range targets {
				box.Paragraphs()[0].AddLink("link", target)
			}
		case *Workbook:
			s, _ := f.AddSheet("Links")
			for i, target := range targets {
				check(t, s.SetCellLink(cellRef(i, 0), "link", target))
			}
		}
		var b bytes.Buffer
		check(t, f.Write(&b))
		parts, _ := readZip(t, b.Bytes())
		all := ""
		for _, data := range parts {
			all += string(data)
		}
		want := map[string]string{"notes.pdf": "../notes.pdf", "https://example.com/a?b=c": "https://example.com/a?b=c",
			"#Sheet1": "#Sheet1", "/abs/file.txt": "/abs/file.txt", "C:/doc.txt": "C:/doc.txt"}
		for _, target := range targets {
			w := `xlink:href="` + xmlEscape(want[target]) + `"`
			if !isODF(f.Format()) {
				if target == "#Sheet1" {
					continue // a place in the file: OOXML keeps it apart
				}
				w = `Target="` + xmlEscape(target) + `"`
			}
			if !strings.Contains(all, w) {
				t.Errorf("%v: no %s", f.Format(), w)
			}
		}
	}
}

func xmlEscape(s string) string { return strings.ReplaceAll(s, "&", "&amp;") }
