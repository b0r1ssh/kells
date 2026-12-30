package odf

import (
	"encoding/xml"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TextStyles are the styles of the paragraphs and of the text of the shapes of
// a presentation or of a workbook, by their name.
type TextStyles map[string]*textStyle

type textStyle struct {
	family string
	para   model.ParagraphFormat
	text   model.RunFormat
}

// Read adds the style that se starts, of paragraphs or of text, to s: fonts
// gives the family of each font face, by its name.
func (s TextStyles) Read(x *xmlx.Reader, se xml.StartElement, fonts map[string]string) error {
	t := &textStyle{family: attr(se, NSStyle, "family")}
	s[attr(se, NSStyle, "name")] = t
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case xml.Name{Space: NSStyle, Local: "paragraph-properties"}:
			ReadParagraphProperties(se, &t.para)
		case xml.Name{Space: NSStyle, Local: "text-properties"}:
			return ReadTextProperties(x, se, fonts, &t.text)
		}
		return nil
	})
}

// ShapeText reads the paragraphs of the shape sh that se holds: those of a
// text box or a list, or one paragraph.
func (s TextStyles) ShapeText(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	if isParagraph(se) {
		p, err := s.paragraph(x, se)
		sh.Paragraphs = append(sh.Paragraphs, p)
		return err
	}
	return s.Paragraphs(x, &sh.Paragraphs)
}

func isParagraph(se xml.StartElement) bool {
	return se.Name.Space == NSText && (se.Name.Local == "p" || se.Name.Local == "h")
}

// Paragraphs reads the paragraphs of a text box, a cell or a list into ps,
// those of its lists among them, at the level of their list, from 0.
func (s TextStyles) Paragraphs(x *xmlx.Reader, ps *[]*model.Paragraph) error {
	return s.level(x, ps, -1)
}

func (s TextStyles) level(x *xmlx.Reader, ps *[]*model.Paragraph, level int) error {
	return x.Children(func(se xml.StartElement) error {
		if isParagraph(se) {
			p, err := s.paragraph(x, se)
			if err != nil {
				return err
			}
			p.ListLevel = min(max(level, 0), model.ListLevels-1)
			*ps = append(*ps, p)
			return nil
		}
		switch se.Name {
		case xml.Name{Space: NSText, Local: "list"}:
			return s.level(x, ps, level+1)
		case xml.Name{Space: NSText, Local: "list-item"}, xml.Name{Space: NSText, Local: "list-header"}:
			return s.level(x, ps, level)
		}
		return nil
	})
}

// span is the format and the hyperlink of the text read.
type span struct {
	format model.RunFormat
	link   string
}

// paragraph reads a text:p or text:h, se: its format, then its runs, adjacent
// runs of the same format and link merged.
func (s TextStyles) paragraph(x *xmlx.Reader, se xml.StartElement) (*model.Paragraph, error) {
	p := &model.Paragraph{}
	cur := span{}
	if style := s[attr(se, NSText, "style-name")]; style != nil && style.family == "paragraph" {
		p.Format, cur.format = style.para, style.text
	}
	t := NewText()
	flush := func() {
		text := t.Take()
		if text == "" {
			return
		}
		if n := len(p.Runs); n > 0 && p.Runs[n-1].Format == cur.format && p.Runs[n-1].Link == cur.link {
			p.Runs[n-1].Text += text
			return
		}
		p.Runs = append(p.Runs, &model.Run{Text: text, Format: cur.format, Link: cur.link})
	}
	var read func(in span) error
	read = func(in span) error {
		return x.Mixed(func(se xml.StartElement) error {
			if se.Name.Space != NSText {
				return nil // drawings and annotations are not text
			}
			switch se.Name.Local {
			case "s":
				c, err := strconv.Atoi(attr(se, NSText, "c"))
				if err != nil || c < 1 {
					c = 1
				}
				t.Spaces(min(c, 1<<16))
			case "tab":
				t.Special('\t')
			case "line-break":
				t.Special('\n')
			case "span", "a":
				flush()
				inner := in
				if se.Name.Local == "a" {
					inner.link = Unhref(attr(se, NSXLink, "href"))
				} else if style := s[attr(se, NSText, "style-name")]; style != nil && style.family == "text" {
					inner.format = in.format.Overlay(style.text)
				}
				cur = inner
				err := read(inner)
				flush()
				cur = in
				return err
			case "note", "tracked-changes", "bookmark", "bookmark-start", "bookmark-end", "change", "change-start", "change-end":
				return nil
			default: // fields and the like: their text
				return read(in)
			}
			return nil
		}, t.Data)
	}
	if err := read(cur); err != nil {
		return nil, err
	}
	flush()
	return p, nil
}
