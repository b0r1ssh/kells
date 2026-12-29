package odf

import (
	"cmp"
	"encoding/xml"
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TextStyles are the styles of the paragraphs, of the text and of the lists of the
// shapes of a presentation or of a workbook, by their names.
type TextStyles struct {
	styles map[string]*textStyle
	lists  map[string]*model.List
}

// EvenLines reports whether the style called name, that of the text of a shape as a whole,
// has the size of the text alone give the height of its lines, whatever its font, as
// LibreOffice does for the text of PowerPoint.
func (s *TextStyles) EvenLines(name string) bool {
	t := s.styles[name]
	return t != nil && t.even
}

// evenLines reports whether the properties of paragraphs se say so.
func evenLines(se xml.StartElement) bool {
	return attr(se, NSStyle, "font-independent-line-spacing") == "true"
}

type textStyle struct {
	family string
	para   model.ParagraphFormat
	text   model.RunFormat
	even   bool // see EvenLines
}

// Read adds the style that se starts, of paragraphs, of text or of lists, to s: fonts
// gives the family of each font face, by its name, and picture that of a bullet.
func (s *TextStyles) Read(x *xmlx.Reader, se xml.StartElement, fonts map[string]string, picture func(href string) *model.Picture) error {
	name := attr(se, NSStyle, "name")
	if se.Name == (xml.Name{Space: NSText, Local: "list-style"}) {
		l, err := ReadListStyle(x, fonts, picture)
		if s.lists == nil {
			s.lists = map[string]*model.List{}
		}
		s.lists[name] = l
		return err
	}
	t := &textStyle{family: attr(se, NSStyle, "family")}
	if s.styles == nil {
		s.styles = map[string]*textStyle{}
	}
	s.styles[name] = t
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case xml.Name{Space: NSStyle, Local: "paragraph-properties"}:
			ReadParagraphProperties(se, &t.para)
			t.even = evenLines(se)
		case xml.Name{Space: NSStyle, Local: "text-properties"}:
			return ReadTextProperties(x, se, fonts, &t.text)
		}
		return nil
	})
}

// Words returns what the styles of a shape of a page of theme th give the paragraphs of
// level, from 0, of its text: that of gs called style and, over it, the one of paragraphs
// called whole, that of its text as a whole.
func (s *TextStyles) Words(gs *GraphicStyles, style, whole string, level int, th *model.Theme) TextLook {
	look := gs.Words(style, level)
	if t := s.styles[whole]; t != nil && t.family == "paragraph" {
		top := TextLook{Paragraph: t.para, Run: t.text}
		top.inherit(look)
		look = top
	}
	look.Run.EachColor(func(c *model.Color) { SettleLink(th, c) })
	return look
}

// ShapeText reads the paragraphs of the shape sh that se holds: those of a text box or a
// list, or one paragraph.
func (s *TextStyles) ShapeText(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	switch {
	case isParagraph(se):
		p, err := s.paragraph(x, se)
		sh.Paragraphs = append(sh.Paragraphs, p)
		return err
	case se.Name == listName:
		return s.items(x, &sh.Paragraphs, 0, s.listOf(se, nil), false)
	}
	return s.Paragraphs(x, &sh.Paragraphs)
}

var listName = xml.Name{Space: NSText, Local: "list"}

func isParagraph(se xml.StartElement) bool {
	return se.Name.Space == NSText && (se.Name.Local == "p" || se.Name.Local == "h")
}

// Paragraphs reads the paragraphs of a text box, a cell or a list into ps, those of its
// lists among them, at the level of their list, from 0, for SettleText to give them what
// it does.
func (s *TextStyles) Paragraphs(x *xmlx.Reader, ps *[]*model.Paragraph) error {
	return s.items(x, ps, -1, nil, false)
}

// unstyled stands for the list of the items of one of no style, whose labels are those of
// the style of their shape.
var unstyled = &model.List{}

// listOf returns the list of the text:list se: that of its style, or else that of the one
// it is in, in.
func (s *TextStyles) listOf(se xml.StartElement, in *model.List) *model.List {
	if l := s.lists[attr(se, NSText, "style-name")]; l != nil {
		return l
	}
	return cmp.Or(in, unstyled)
}

// items reads the paragraphs and the lists at level of list, nil for none, into ps: those
// of a header have no label.
func (s *TextStyles) items(x *xmlx.Reader, ps *[]*model.Paragraph, level int, list *model.List, header bool) error {
	return x.Children(func(se xml.StartElement) error {
		if isParagraph(se) {
			p, err := s.paragraph(x, se)
			if err != nil {
				return err
			}
			p.ListLevel, p.List = min(max(level, 0), model.ListLevels-1), list
			if header {
				p.Label = &model.ListLevel{Style: model.NoLabel}
			}
			*ps = append(*ps, p)
			return nil
		}
		switch se.Name {
		case listName:
			return s.items(x, ps, level+1, s.listOf(se, list), false)
		case xml.Name{Space: NSText, Local: "list-item"}:
			first := len(*ps)
			err := s.items(x, ps, level, list, false)
			if v, bad := strconv.Atoi(attr(se, NSText, "start-value")); bad == nil && len(*ps) > first {
				(*ps)[first].Restart = min(max(v, 0), math.MaxInt16)
			}
			return err
		case xml.Name{Space: NSText, Local: "list-header"}:
			return s.items(x, ps, level, list, true)
		}
		return nil
	})
}

// span is the format and the hyperlink of the text read.
type span struct {
	format model.RunFormat
	link   string
}

// paragraph reads a text:p or text:h, se: its format, then its runs, adjacent runs of the
// same format and link merged; one of fields without text has a run without text, of
// their format.
func (s *TextStyles) paragraph(x *xmlx.Reader, se xml.StartElement) (*model.Paragraph, error) {
	p := &model.Paragraph{}
	cur := span{}
	if style := s.styles[attr(se, NSText, "style-name")]; style != nil && style.family == "paragraph" {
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
	var field *model.RunFormat
	var read func(in span) error
	read = func(in span) error {
		return x.Mixed(func(se xml.StartElement) error {
			switch se.Name.Space {
			case NSText:
			case NSPresentation: // a header, a footer or a date, which the page gives
				field = &in.format
				return nil
			default:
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
				} else if style := s.styles[attr(se, NSText, "style-name")]; style != nil && style.family == "text" {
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
				field = &in.format
				return read(in)
			}
			return nil
		}, t.Data)
	}
	if err := read(cur); err != nil {
		return nil, err
	}
	flush()
	if len(p.Runs) == 0 && field != nil {
		p.Runs = []*model.Run{{Format: *field}}
	}
	return p, nil
}
