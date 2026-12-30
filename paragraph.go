package kells

import (
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Paragraph is a paragraph of text, of a document or of a text box: it
// has the setters and getters of paragraph formatting (SetAlignment,
// Alignment...). The formatting a paragraph does not set comes from its
// style, then the defaults of the document.
type Paragraph struct {
	paragraphFormatting
	themed
	model *model.Paragraph
	doc   *model.Document // nil for a paragraph of a text box
	shape *Shape          // the shape whose text it is of, nil for none
}

// wrapParagraph returns paragraph p of the text of doc.
func wrapParagraph(p *model.Paragraph, doc *model.Document) *Paragraph {
	return themed{file: &doc.File}.paragraph(p, doc)
}

// paragraph returns paragraph p of what is there: of the text of doc, or, for
// nil, of a text box.
func (t themed) paragraph(p *model.Paragraph, doc *model.Document) *Paragraph {
	return &Paragraph{
		paragraphFormatting: paragraphFormatting{format: func() *model.ParagraphFormat { return &p.Format }},
		themed:              t, model: p, doc: doc,
	}
}

// paragraph returns p, a paragraph of the text of the shape.
func (sh *Shape) paragraph(p *model.Paragraph) *Paragraph {
	w := sh.themed.paragraph(p, nil)
	w.shape = sh
	return w
}

// inDocument reports whether the paragraph is of the text of a document, that
// of its drawings included.
func (p *Paragraph) inDocument() bool { return p.doc != nil || p.shape != nil && p.shape.doc != nil }

// SetHidden hides the paragraph, with the text and the drawings it has, so
// that office suites show nothing of it, not even an empty line; or shows them.
// It fails for the paragraphs of slides and sheets, which their files do not
// hide.
func (p *Paragraph) SetHidden(hidden bool) error {
	if !p.inDocument() {
		return fmt.Errorf("kells: a hidden paragraph out of a document")
	}
	p.model.SetHidden(hidden)
	return nil
}

// Hidden reports whether the paragraph is hidden, as SetHidden hides it: with
// all its text and its drawings.
func (p *Paragraph) Hidden() bool { return p.model.Hidden() }

// Text returns the text of the paragraph, with its tabs ("\t") and line
// breaks ("\n").
func (p *Paragraph) Text() string { return p.model.Text() }

// AddText adds a run of text at the end of the paragraph, and returns it
// to be formatted. In text, "\t" is a tab, and "\n", "\r\n" or "\r" a
// line break.
func (p *Paragraph) AddText(text string) *Run {
	r := &model.Run{Text: normalizeNewlines(text)}
	p.model.Runs = append(p.model.Runs, r)
	return p.wrapRun(r)
}

// AddPageNumber adds the number of the page at the end of the paragraph,
// which office suites fill in, mostly in a header or a footer; and returns
// it, as a run, to be formatted. It fails for the paragraphs of slides and
// sheets, which have none.
func (p *Paragraph) AddPageNumber() (*Run, error) { return p.addField(model.PageNumber) }

// AddPageCount adds the number of pages of the document at the end of the
// paragraph, which office suites fill in; and returns it, as a run, to be
// formatted. It fails for the paragraphs of slides and sheets.
func (p *Paragraph) AddPageCount() (*Run, error) { return p.addField(model.PageCount) }

func (p *Paragraph) addField(f model.Field) (*Run, error) {
	if !p.inDocument() {
		return nil, fmt.Errorf("kells: a %v out of a document", Field(f))
	}
	r := &model.Run{Field: f}
	p.model.Runs = append(p.model.Runs, r)
	return p.wrapRun(r), nil
}

// AddLink adds a run of text at the end of the paragraph that is a
// hyperlink to target, a URL or a path relative to the file. It is shown
// as office suites show links, underlined and in the color of the theme for
// them, blue at first, which the setters of the run change. An empty target
// adds text without a hyperlink.
func (p *Paragraph) AddLink(text, target string) *Run {
	r := p.AddText(text)
	if target != "" {
		r.SetLink(target)
		f := r.format()
		f.Color, f.Underline = model.Some(p.theme().At(model.HyperlinkColor)), model.Some(model.UnderlineSingle)
	}
	return r
}

// Runs returns the runs of the paragraph, in order.
func (p *Paragraph) Runs() []*Run {
	runs := make([]*Run, len(p.model.Runs))
	for i, r := range p.model.Runs {
		runs[i] = p.wrapRun(r)
	}
	return runs
}

// newParagraph returns a paragraph of text, in which "\t" is a tab and
// "\n", "\r\n" or "\r" a line break.
func newParagraph(text string) *model.Paragraph {
	text = normalizeNewlines(text)
	if text == "" {
		return &model.Paragraph{}
	}
	return &model.Paragraph{Runs: []*model.Run{{Text: text}}}
}

// normalizeNewlines turns the line breaks of text into "\n".
func normalizeNewlines(text string) string {
	if !strings.Contains(text, "\r") {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// SetStyle gives the paragraph the paragraph style called name, whatever
// the case, such as "Heading 1" or "Quote", or, when name is "", the
// default one, Normal. It fails when the document has no such style, and
// for a paragraph of a text box, which has no styles.
func (p *Paragraph) SetStyle(name StyleName) error {
	if name == "" {
		p.model.Style = ""
		return nil
	}
	if p.doc == nil {
		return fmt.Errorf("kells: a paragraph of a text box has no styles")
	}
	s := p.doc.Style(string(name), model.ParagraphStyle)
	if s == nil {
		return fmt.Errorf("kells: no paragraph style %q", name)
	}
	p.model.Style = s.Name
	return nil
}

// Style returns the name of the paragraph style of the paragraph, "" for
// the default one, Normal.
func (p *Paragraph) Style() StyleName { return StyleName(p.model.Style) }

// HeadingLevel returns the level of the paragraph as a heading, 1 to 9,
// that of its style; 0 when it is no heading.
func (p *Paragraph) HeadingLevel() int {
	if p.doc == nil || p.model.Style == "" {
		return 0
	}
	return p.doc.OutlineLevel(p.model.Style)
}
