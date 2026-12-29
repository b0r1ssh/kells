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
// the targets of its hyperlinks by their relationships with Link, and the pictures
// of its bullets with Pictures.
type TextReader struct {
	Theme    *Theme
	Link     func(id string) string
	Pictures Pictures
	// Levels are the formats that its paragraphs take where neither they nor the
	// list style of their body set any.
	Levels model.TextLevels
}

// numberOK returns the attribute local of se as an integer, and whether it
// is one.
func numberOK(se xml.StartElement, local string) (int64, bool) {
	v, err := strconv.ParseInt(attr(se, local), 10, 64)
	return v, err == nil
}

// ReadTextBody reads a text body, p:txBody, xdr:txBody or another, into sh:
// its paragraphs, none for one empty paragraph, shrunk as the a:normAutofit
// of its body properties shrinks them to fit their shape, the sizes their
// runs set scaled down by its font scale, their line spacing narrowed by
// its reduction; and its body properties. Its list style and the 3D look of
// its text go to look.
func (t TextReader) ReadTextBody(x *xmlx.Reader, sh *model.Shape, look *Look) error {
	scale, reduction := int64(HundredPercent), int64(0)
	look.text = true
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("bodyPr"):
			var err error
			scale, reduction, err = t.Theme.ReadBodyProperties(x, se, sh, &look.Text3D)
			return err
		case an("lstStyle"):
			var err error
			look.Levels, err = t.ReadLevels(x, t.Levels)
			t.Levels = t.Levels.Overlay(look.Levels)
			return err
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
			s := &p.Runs[i].Format.Size
			if !s.Set {
				*s = t.Levels.At(p.ListLevel).Run.Size
			}
			s.Value = s.Value * scale / HundredPercent / model.HundredthPoint * model.HundredthPoint // whole hundredths of a point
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
	return len(p.Runs) == 0 && p.Format == (model.ParagraphFormat{}) && p.ListLevel == 0 && p.Label == nil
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
		para.Runs = append(para.Runs, &model.Run{Text: text, Format: f, Link: link})
	}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("pPr"):
			if v, ok := numberOK(se, "lvl"); ok && v > 0 && v < model.ListLevels {
				para.ListLevel = int(v)
			}
			p := paragraphReader{TextReader: t, format: &para.Format, level: para.ListLevel, under: t.Levels.At(para.ListLevel)}
			err := p.read(x, se, func(xml.StartElement) error { return nil })
			if p.settle() {
				para.Label = &p.label
			}
			return err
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
		f.Caps, f.SmallCaps = model.Some(true), model.Some(false)
	case "small":
		f.Caps, f.SmallCaps = model.Some(false), model.Some(true)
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
			f.Font = attr(se, "typeface")
		case an("ea"):
			f.EastAsianFont = attr(se, "typeface")
		case an("cs"):
			f.ComplexFont = attr(se, "typeface")
		case an("hlinkClick"):
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && t.Link != nil {
				link = t.Link(strings.TrimSpace(id))
			}
		}
		return nil
	})
	return f, link, err
}
