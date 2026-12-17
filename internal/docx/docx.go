// Package docx writes the documents of Word: docx.
package docx

import (
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsW = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

	documentName = "word/document.xml"

	relHyperlink = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	// ContentType is the content type of the main part of a docx file.
	ContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

// Write writes d to w as a docx file. dir is the folder of the file
// written, from which relative links to pictures become file URLs, or
// empty when unknown: see [opc.LinkTarget].
func Write(w io.Writer, d *model.Document, dir string) error {
	props, rels := opc.Properties(&d.Meta)
	links := linkIDs(d)
	links.drawings = drawingsOf(d, dir)
	ids := styleIDs(d)
	num := numberingOf(d)
	numParts := num.parts()
	docRels := append([]opc.Rel{{ID: "rIdStyles", Type: relStyles, Target: "styles.xml"}}, links.rels...)
	docRels = append(docRels, links.drawings.docRels...)
	if len(numParts) > 0 {
		docRels = append(docRels, opc.Rel{ID: "rIdNumbering", Type: relNumbering, Target: "numbering.xml"})
	}
	parts := make([]opc.Part, 0, 4+len(numParts)+len(props))
	parts = append(parts,
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: documentName}}, rels...)),
		opc.Part{Name: documentName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writeDocument(x, d, links, ids, num) })},
		opc.RelsPart(documentName, docRels),
		opc.Part{Name: stylesName, ContentType: typeStyles, Write: opc.XML(func(x *xmlx.Writer) { writeStyles(x, d, ids) })},
	)
	parts = append(parts, numParts...)
	parts = append(parts, links.drawings.parts...)
	return opc.Write(w, append(parts, props...))
}

// links gives the hyperlinks of a document their relationships, one per
// target.
type links struct {
	ids      map[string]string
	rels     []opc.Rel
	drawings *drawings
}

func linkIDs(d *model.Document) links {
	l := links{ids: map[string]string{}}
	d.Paragraphs(func(p *model.Paragraph) {
		for _, r := range p.Runs {
			if r.Link == "" || l.ids[r.Link] != "" {
				continue
			}
			id := "rId" + strconv.Itoa(len(l.rels)+1)
			l.ids[r.Link] = id
			l.rels = append(l.rels, opc.Rel{ID: id, Type: relHyperlink, Target: r.Link, External: true})
		}
	})
	return l
}

func writeDocument(x *xmlx.Writer, d *model.Document, l links, ids map[string]string, num *numbering) {
	x.Start("w:document")
	x.Attr("xmlns:w", nsW)
	x.Attr("xmlns:r", opc.NSRelationship)
	if len(l.drawings.ids) > 0 {
		x.Attr("xmlns:wp", nsWP)
		x.Attr("xmlns:a", nsA)
		x.Attr("xmlns:pic", nsPic)
	}
	x.Start("w:body")
	para := func(p *model.Paragraph) { writeParagraph(x, p, l, ids, numPr{id: num.items[p], level: p.ListLevel}) }
	for i, b := range d.Body {
		switch b := b.(type) {
		case *model.Paragraph:
			para(b)
		case *model.Table:
			writeTable(x, b, para)
			// Word joins tables that follow each other, and ends a body
			// with a paragraph: an empty one keeps them apart.
			if i+1 == len(d.Body) {
				x.Raw(`<w:p/>`)
			} else if _, ok := d.Body[i+1].(*model.Table); ok {
				x.Raw(`<w:p/>`)
			}
		}
	}
	x.End()
	x.End()
}

// writeParagraph writes p, the runs that follow each other to the same
// target in one w:hyperlink.
func writeParagraph(x *xmlx.Writer, p *model.Paragraph, l links, ids map[string]string, num numPr) {
	x.Start("w:p")
	writeParagraphFormat(x, ids[strings.ToLower(p.Style)], p.Format, 0, num)
	link := ""
	for _, r := range p.Runs {
		if r.Shape != nil {
			if link != "" {
				x.End()
				link = ""
			}
			l.drawings.writeDrawing(x, r.Shape)
			continue
		}
		if r.Text == "" {
			continue
		}
		if r.Link != link {
			if link != "" {
				x.End()
			}
			if r.Link != "" {
				x.Start("w:hyperlink")
				x.Attr("r:id", l.ids[r.Link])
			}
			link = r.Link
		}
		x.Start("w:r")
		writeRunFormat(x, ids[strings.ToLower(r.Style)], r.Format)
		writeText(x, r.Text)
		x.End()
	}
	if link != "" {
		x.End()
	}
	x.End()
}

// writeText writes the text of a run: w:t for its pieces of text, w:tab
// for its tabs and w:br for its line breaks.
func writeText(x *xmlx.Writer, text string) {
	start := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c != '\t' && c != '\n' {
			continue
		}
		writeT(x, text[start:i])
		if c == '\t' {
			x.Start("w:tab")
		} else {
			x.Start("w:br")
		}
		x.End()
		start = i + 1
	}
	writeT(x, text[start:])
}

// writeT writes a piece of text without tabs nor line breaks. Word drops
// the spaces at the ends of a w:t unless told to keep them.
func writeT(x *xmlx.Writer, s string) {
	if s == "" {
		return
	}
	x.Start("w:t")
	if s[0] == ' ' || s[len(s)-1] == ' ' || strings.Contains(s, "  ") {
		x.Attr("xml:space", "preserve")
	}
	x.Text(s)
	x.End()
}
