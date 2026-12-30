// Package docx writes and reads the documents of Word: docx.
package docx

import (
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsW = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

	documentName = "word/document.xml"

	// ContentType is the content type of the main part of a docx file.
	ContentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
)

// Codec reads and writes docx files: see [codec.Codec].
type Codec struct{}

// Write writes d to w as a docx file. opts.Dir is the folder of the file
// written, from which relative links to pictures become file URLs, or
// empty when unknown: see [opc.LinkTarget].
func (Codec) Write(w io.Writer, d *model.Document, opts codec.Options) error {
	dir := opts.Dir
	props, rels := opc.Properties(&d.Meta)
	num := numberingOf(d)
	dr := newDrawings(dir, d, num)
	body := linksOf(d.Body, dr)
	hfs := headersFootersOf(d, dr)
	ids := idsOf(d)
	numParts := num.parts()
	docRels := append([]opc.Rel{{ID: "rIdStyles", Type: opc.RelStyles, Target: "styles.xml"}}, body.rels...)
	if len(numParts) > 0 {
		docRels = append(docRels, opc.Rel{ID: "rIdNumbering", Type: relNumbering, Target: "numbering.xml"})
	}
	docRels = append(docRels, hfs.rels()...)
	if pic := backgroundPicture(&d.Background); pic != nil {
		docRels = append(docRels, opc.Rel{ID: backgroundRel, Type: opc.RelImage, Target: dr.media(pic)})
	}
	original, themed := dml.WithTheme(d.Original.Of(formatName), d.Theme)
	setRels, setParts := settings(d, ids, hfs.even, !themed)
	docRels = append(docRels, setRels...)
	if !themed {
		docRels = append(docRels, opc.Rel{ID: "rIdTheme", Type: opc.RelTheme, Target: "theme/theme1.xml"})
		setParts = append(setParts, opc.Part{Name: themeName, ContentType: opc.TypeTheme, Write: opc.Static(dml.ThemeXML(d.Theme, dml.DefaultColorMap))})
	}
	parts := make([]opc.Part, 0, 4+len(numParts)+len(props))
	parts = append(parts,
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: documentName}}, rels...)),
		opc.Part{Name: documentName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writeDocument(x, d, body, ids, num, hfs) })},
		opc.Part{}, // the relationships of the document, below, to the parts kept too
		opc.Part{Name: stylesName, ContentType: typeStyles, Write: opc.XML(func(x *xmlx.Writer) { writeStyles(x, d, ids) })},
	)
	parts = append(parts, numParts...)
	parts = append(parts, hfs.parts(d, ids, num)...)
	parts = append(parts, setParts...)
	parts = append(parts, dr.parts...)
	parts = append(parts, props...)
	kept, keptRels, _ := opc.Kept(original, formatName, documentName, parts)
	parts[2] = opc.RelsPart(documentName, append(docRels, keptRels...))
	return opc.Write(w, append(parts, kept...))
}

// links gives the hyperlinks of a part of text, the body, a header or a
// footer, their relationships, one per target, and holds those of its
// pictures.
type links struct {
	ids      map[string]string
	rels     []opc.Rel
	drawings *drawings
	drawn    bool // the part has drawings
	inShape  bool // the text is that of a shape
}

// linksOf returns the links of blocks, the text of one part, whose
// drawings dr numbers.
func linksOf(blocks []model.Block, dr *drawings) links {
	l := links{ids: map[string]string{}, drawings: dr}
	model.BlockParagraphs(blocks, func(p *model.Paragraph) {
		for _, r := range p.Runs {
			if r.Link == "" || l.ids[r.Link] != "" {
				continue
			}
			id := "rId" + strconv.Itoa(len(l.rels)+1)
			l.ids[r.Link] = id
			l.rels = append(l.rels, opc.Rel{ID: id, Type: opc.RelHyperlink, Target: r.Link, External: true})
		}
	})
	n := len(dr.ids)
	l.rels = append(l.rels, dr.add(blocks)...)
	l.drawn = len(dr.ids) > n
	return l
}

// writeNamespaces declares the namespaces of a part of text, of the
// drawings when l has some.
func writeNamespaces(x *xmlx.Writer, l links) {
	x.Attr("xmlns:w", nsW)
	x.Attr("xmlns:r", opc.NSRelationship)
	if l.drawn {
		x.Attr("xmlns:wp", nsWP)
		x.Attr("xmlns:a", opc.NSDrawing)
		x.Attr("xmlns:pic", nsPic)
		x.Attr("xmlns:wps", nsWPS)
		x.Attr("xmlns:wpg", nsWPG)
	}
}

func writeDocument(x *xmlx.Writer, d *model.Document, l links, ids styleIDs, num *numbering, hfs *headersFooters) {
	x.Start("w:document")
	writeNamespaces(x, l)
	if vmlBackground(&d.Background) {
		x.Attr("xmlns:v", nsV)
		x.Attr("xmlns:o", nsO)
	}
	writeBackground(x, &d.Background)
	x.Start("w:body")
	writeBlocks(x, d.Body, ids.tables, func(p *model.Paragraph) {
		writeParagraph(x, p, l, ids, num.of(p), nil)
	})
	writeSection(x, d, hfs)
	x.End()
	x.End()
}

// writeBlocks writes blocks, the text of a part, its tables of the styles of
// IDs styles, and each paragraph, those of the cells of its tables included,
// with para.
func writeBlocks(x *xmlx.Writer, blocks []model.Block, styles map[string]string, para func(p *model.Paragraph)) {
	for i, b := range blocks {
		switch b := b.(type) {
		case *model.Paragraph:
			para(b)
		case *model.Table:
			writeTable(x, b, styles[strings.ToLower(b.Style)], para)
			// Word joins tables that follow each other, and ends a body,
			// a header or a footer with a paragraph: an empty one keeps
			// them apart.
			if i+1 == len(blocks) {
				x.Raw(`<w:p/>`)
			} else if _, ok := blocks[i+1].(*model.Table); ok {
				x.Raw(`<w:p/>`)
			}
		}
	}
}

// fieldCodes are the codes of the fields of Word.
var fieldCodes = [...]string{model.PageNumber: " PAGE ", model.PageCount: " NUMPAGES "}

// writeParagraph writes p, the runs that follow each other to the same
// target in one w:hyperlink, its fields as simple fields showing 1 until
// Word fills them in. lead, when not nil, writes runs before the others;
// a column break before p goes there too.
func writeParagraph(x *xmlx.Writer, p *model.Paragraph, l links, ids styleIDs, num numPr, lead func()) {
	x.Start("w:p")
	writeParagraphFormat(x, paragraphFormat{format: p.Format, style: ids.text[strings.ToLower(p.Style)], num: num, hiddenMark: p.HiddenMark})
	if lead != nil {
		lead()
	}
	if b := p.Format.BreakBefore; b.Set && b.Value == model.ColumnBreak {
		x.Raw(`<w:r><w:br w:type="column"/></w:r>`)
	}
	link := ""
	for _, r := range p.Runs {
		if r.Shape != nil || r.Field != model.NoField {
			if link != "" {
				x.End()
				link = ""
			}
			if r.Shape != nil {
				held := l
				held.inShape = true
				l.drawings.writeDrawing(x, r.Shape, l.inShape, func(q *model.Paragraph, num numPr) { writeParagraph(x, q, held, ids, num, nil) })
				continue
			}
			x.Start("w:fldSimple")
			x.Attr("w:instr", fieldCodes[r.Field])
			x.Start("w:r")
			writeRunFormat(x, ids.text[strings.ToLower(r.Style)], r.Format)
			writeT(x, "1")
			x.End()
			x.End()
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
		writeRunFormat(x, ids.text[strings.ToLower(r.Style)], r.Format)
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
	for i := range len(text) {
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
