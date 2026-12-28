package dml

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TextReader reads the text of DrawingML: its colors and fonts from Theme,
// and the targets of its hyperlinks by their relationships with Link.
type TextReader struct {
	Theme *Theme
	Link  func(id string) string
}

// numberOK returns the attribute local of se as an integer, and whether it
// is one.
func numberOK(se xml.StartElement, local string) (int64, bool) {
	v, err := strconv.ParseInt(attr(se, local), 10, 64)
	return v, err == nil
}

// ListStyle is what a list style, a:lstStyle or the default text style of a
// presentation, gives the paragraphs of each level that set none: their
// alignment and the color of their text.
type ListStyle [model.ListLevels]listLevel

type listLevel struct {
	align model.Opt[model.Align]
	color model.Opt[model.Color]
}

// or returns l with what other gives where l gives nothing.
func (l listLevel) or(other listLevel) listLevel {
	if !l.align.Set {
		l.align = other.align
	}
	if !l.color.Set {
		l.color = other.color
	}
	return l
}

// ReadListStyle reads a list style into ls.
func (t TextReader) ReadListStyle(x *xmlx.Reader, ls *ListStyle) error {
	return x.Children(func(se xml.StartElement) error {
		// a:lvl1pPr to a:lvl9pPr
		level, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(se.Name.Local, "lvl"), "pPr")) // 0 when it is none
		if se.Name.Space != opc.NSDrawing || level < 1 || level > len(ls) {
			return nil
		}
		l := &ls[level-1]
		if a, ok := alignKinds[attr(se, "algn")]; ok {
			l.align = model.Some(a)
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name != an("defRPr") {
				return nil
			}
			f, _, err := t.readRunFormat(x, se)
			l.color = f.Color
			return err
		})
	})
}

// ReadTextBody reads a text body, p:txBody, xdr:txBody or another, into sh:
// its paragraphs, none for one empty paragraph, shrunk as the a:normAutofit
// of its body properties shrinks them to fit their shape, the sizes their
// runs set scaled down by its font scale, their line spacing narrowed by
// its reduction; and its body properties. Its list style and the 3D look of
// its text go to look.
func (t TextReader) ReadTextBody(x *xmlx.Reader, sh *model.Shape, look *Look) error {
	scale, reduction := int64(HundredPercent), int64(0)
	look.list = &ListStyle{}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("bodyPr"):
			var err error
			scale, reduction, err = t.Theme.ReadBodyProperties(x, se, &sh.Text, &look.Text3D)
			return err
		case an("lstStyle"):
			return t.ReadListStyle(x, look.list)
		case an("p"):
			para, err := t.ReadParagraph(x)
			sh.Paragraphs = append(sh.Paragraphs, para)
			return err
		}
		return nil
	})
	if len(sh.Paragraphs) == 1 && IsEmpty(sh.Paragraphs[0]) {
		sh.Paragraphs = nil // the paragraph a text body needs
	}
	if scale == HundredPercent && reduction == 0 {
		return err
	}
	for _, p := range sh.Paragraphs {
		for i := range p.Runs {
			if s := &p.Runs[i].Format.Size; s.Set {
				s.Value = s.Value * scale / HundredPercent / model.HundredthPoint * model.HundredthPoint // whole hundredths of a point
			}
		}
		if reduction > 0 {
			ls := &p.Format.LineSpacing
			switch {
			case !ls.Set:
				*ls = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: 1 - float64(reduction)/HundredPercent})
			case ls.Value.Rule == model.LineMultiple:
				ls.Value.Multiple = max(ls.Value.Multiple-float64(reduction)/HundredPercent, 0.1)
			}
		}
	}
	return err
}

// IsEmpty reports whether p is a paragraph without text nor formatting.
func IsEmpty(p *model.Paragraph) bool {
	return len(p.Runs) == 0 && p.Format == (model.ParagraphFormat{}) && p.ListLevel == 0
}

// ReadParagraph reads a:p: its format and level, then its runs, line
// breaks and fields, adjacent runs of the same format and link merged.
func (t TextReader) ReadParagraph(x *xmlx.Reader) (*model.Paragraph, error) {
	para := &model.Paragraph{}
	add := func(text string, f model.RunFormat, link string) {
		if text == "" {
			return
		}
		if n := len(para.Runs); n > 0 && para.Runs[n-1].Format == f && para.Runs[n-1].Link == link {
			para.Runs[n-1].Text += text
			return
		}
		para.Runs = append(para.Runs, model.Run{Text: text, Format: f, Link: link})
	}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("pPr"):
			return readParagraphFormat(x, se, para)
		case an("r"), an("fld"), an("br"):
			var f model.RunFormat
			var link, text string
			if se.Name == an("br") {
				text = "\n"
			}
			err := x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case an("rPr"):
					var err error
					f, link, err = t.readRunFormat(x, se)
					return err
				case an("t"):
					t, err := x.Text()
					text += t
					return err
				}
				return nil
			})
			add(text, f, link)
			return err
		}
		return nil
	})
	return para, err
}

var alignKinds = map[string]model.Align{"l": model.AlignLeft, "ctr": model.AlignCenter, "r": model.AlignRight, "just": model.AlignJustify, "dist": model.AlignJustify}

// readParagraphFormat reads a:pPr, se, into para.
func readParagraphFormat(x *xmlx.Reader, se xml.StartElement, para *model.Paragraph) error {
	f := &para.Format
	if v, ok := numberOK(se, "lvl"); ok && v > 0 && v < 9 {
		para.ListLevel = int(v)
	}
	if v, ok := numberOK(se, "marL"); ok {
		f.IndentLeft = model.Some(v)
	}
	if v, ok := numberOK(se, "marR"); ok {
		f.IndentRight = model.Some(v)
	}
	if v, ok := numberOK(se, "indent"); ok {
		f.FirstLine = model.Some(v)
	}
	if v, ok := alignKinds[attr(se, "algn")]; ok {
		f.Align = model.Some(v)
	}
	if v := attr(se, "rtl"); v != "" {
		f.RightToLeft = model.Some(on(v))
	}
	return x.Children(func(se xml.StartElement) error {
		var spacing func(pct, pts int64, isPct bool)
		switch se.Name {
		case an("lnSpc"):
			spacing = func(pct, pts int64, isPct bool) {
				if isPct {
					f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: float64(pct) / HundredPercent})
				} else {
					f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: pts * model.HundredthPoint})
				}
			}
		case an("spcBef"), an("spcAft"):
			o := &f.SpaceBefore
			if se.Name == an("spcAft") {
				o = &f.SpaceAfter
			}
			spacing = func(_, pts int64, isPct bool) {
				if !isPct { // a percentage of the size of the text, which kells does not know here
					*o = model.Some(pts * model.HundredthPoint)
				}
			}
		default:
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			v, ok := numberOK(se, "val")
			if !ok {
				return nil
			}
			switch se.Name {
			case an("spcPct"):
				spacing(v, 0, true)
			case an("spcPts"):
				spacing(0, v, false)
			}
			return nil
		})
	})
}

var underlineKinds = map[string]model.Underline{
	"none": model.UnderlineNone, "sng": model.UnderlineSingle, "dbl": model.UnderlineDouble,
	"heavy": model.UnderlineThick, "dotted": model.UnderlineDotted, "dottedHeavy": model.UnderlineDotted,
	"dash": model.UnderlineDashed, "dashHeavy": model.UnderlineDashed, "dashLong": model.UnderlineDashed,
	"dashLongHeavy": model.UnderlineDashed, "dotDash": model.UnderlineDashed, "dotDashHeavy": model.UnderlineDashed,
	"dotDotDash": model.UnderlineDashed, "dotDotDashHeavy": model.UnderlineDashed,
	"wavy": model.UnderlineWavy, "wavyHeavy": model.UnderlineWavy, "wavyDbl": model.UnderlineWavy,
}

// readRunFormat reads a:rPr, se: the format of the run and the target of
// its hyperlink.
func (t TextReader) readRunFormat(x *xmlx.Reader, se xml.StartElement) (model.RunFormat, string, error) {
	var f model.RunFormat
	f.Language = attr(se, "lang")
	if v, ok := numberOK(se, "sz"); ok && v > 0 {
		f.Size = model.Some(v * model.HundredthPoint)
	}
	if v := attr(se, "b"); v != "" {
		f.Bold = model.Some(on(v))
	}
	if v := attr(se, "i"); v != "" {
		f.Italic = model.Some(on(v))
	}
	if v, ok := underlineKinds[attr(se, "u")]; ok {
		f.Underline = model.Some(v)
	}
	switch attr(se, "strike") {
	case "sngStrike", "dblStrike":
		f.Strike = model.Some(true)
	case "noStrike":
		f.Strike = model.Some(false)
	}
	if v, ok := numberOK(se, "spc"); ok {
		f.LetterSpacing = model.Some(v * model.HundredthPoint)
	}
	switch attr(se, "cap") {
	case "all":
		f.Caps = model.Some(true)
	case "small":
		f.SmallCaps = model.Some(true)
	case "none":
		f.Caps, f.SmallCaps = model.Some(false), model.Some(false)
	}
	if v, ok := numberOK(se, "baseline"); ok {
		switch {
		case v > 0:
			f.VertAlign = model.Some(model.Superscript)
		case v < 0:
			f.VertAlign = model.Some(model.Subscript)
		default:
			f.VertAlign = model.Some(model.Baseline)
		}
	}
	link := ""
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("solidFill"):
			if known, fills, c := t.Theme.Fill(x, se); known && fills {
				f.Color = model.Some(c)
			}
		case an("highlight"):
			return x.Children(func(se xml.StartElement) error {
				if c, ok := t.Theme.Color(x, se); ok {
					f.Highlight = model.Some(c)
				}
				return nil
			})
		case an("latin"):
			f.Font = t.Theme.Font(attr(se, "typeface"))
		case an("ea"):
			f.EastAsianFont = t.Theme.Font(attr(se, "typeface"))
		case an("cs"):
			f.ComplexFont = t.Theme.Font(attr(se, "typeface"))
		case an("hlinkClick"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && t.Link != nil {
				link = t.Link(strings.TrimSpace(id))
			}
		}
		return nil
	})
	return f, link, err
}
