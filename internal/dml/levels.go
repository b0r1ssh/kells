package dml

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// lineHeight is how high a line of text is, in proportion to the size of the
// text: what the spacings of PowerPoint in percent are of.
const lineHeight = 1.2

// Spacing returns the length of a spacing before or after a paragraph, given as a part of
// a line of its text, of size: in whole hundredths of a point.
func Spacing(part float64, size int64) int64 {
	return int64(math.Round(part*lineHeight*float64(size)/model.HundredthPoint)) * model.HundredthPoint
}

// symbolCharset is the character set of the fonts of symbols.
const symbolCharset = "2"

// ReadLevels reads a list style, a:lstStyle, p:titleStyle or another, over base,
// the formats it adds to: what each level sets, its label told whole when it
// changes a part of that of base.
func (t TextReader) ReadLevels(x *xmlx.Reader, base model.TextLevels) (model.TextLevels, error) {
	ls := make(model.TextLevels, model.ListLevels)
	err := x.Children(func(se xml.StartElement) error {
		// a:lvl1pPr to a:lvl9pPr
		level, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(se.Name.Local, "lvl"), "pPr")) // 0 when it is none
		if se.Name.Space != opc.NSDrawing || level < 1 || level > len(ls) {
			return nil
		}
		l, under := &ls[level-1], base.At(level-1)
		p := paragraphReader{TextReader: t, format: &l.Paragraph, level: level - 1, under: under}
		err := p.read(x, se, func(se xml.StartElement) (err error) {
			if se.Name == an("defRPr") {
				l.Run, _, err = t.readRunFormat(x, se)
			}
			return err
		})
		if size := l.Run.Size; size.Set {
			p.under.Run.Size = size
		}
		if p.settle() {
			l.Label = model.Some(p.label)
		}
		return err
	})
	return ls.Trim(), err
}

// paragraphReader reads the properties of a paragraph, or of a level of a list
// style: into format, and its label.
type paragraphReader struct {
	TextReader
	format *model.ParagraphFormat
	level  int
	under  model.TextLevel // what they add to
	// label is that of under with what they change: its look when styled, and
	// whether it is a bullet, a number or none when marked.
	label          model.ListLevel
	styled, marked bool
	symbols        bool // whether the font of its bullet is one of symbols
	// The spacings before and after it in percent of a line, which settle gives
	// format once the size of the text is known; 0 for none.
	before, after float64
	percent       [2]bool
}

// read reads se, a:pPr or a:lvl1pPr and the others, other reading the children it
// does not.
func (p *paragraphReader) read(x *xmlx.Reader, se xml.StartElement, other func(se xml.StartElement) error) error {
	f := p.format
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
	p.label = p.under.Label.Value
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("lnSpc"), an("spcBef"), an("spcAft"):
			return p.spacing(x, se.Name.Local)
		case an("buNone"):
			p.label, p.marked = model.ListLevel{Style: model.NoLabel}, true
		case an("buChar"):
			if char := attr(se, "char"); char != "" {
				if p.symbols || model.SymbolFont(p.label.Font) {
					char = model.SymbolChar(char)
				}
				p.label.Style, p.label.Text, p.label.Picture, p.label.Start, p.marked = model.NumBullet, char, nil, 0, true
			}
		case an("buAutoNum"):
			p.label.Style, p.label.Text = AutoNumber(attr(se, "type"), p.level)
			start, _ := numberOK(se, "startAt")
			p.label.Picture, p.label.Start, p.marked = nil, int(min(max(start, 1), math.MaxInt16)), true
		case an("buBlip"):
			return x.Children(func(se xml.StartElement) error {
				id, _ := xmlx.Attr(se, opc.NSRelationship, "embed")
				if pic := p.Pictures.Picture(id); pic != nil && se.Name == an("blip") {
					p.label.Style, p.label.Text, p.label.Picture, p.label.Start, p.marked = model.NumBullet, "•", pic, 0, true
				}
				return nil
			})
		case an("buFont"):
			p.label.Font, p.styled = attr(se, "typeface"), true
			p.symbols = attr(se, "charset") == symbolCharset
		case an("buFontTx"):
			p.label.Font, p.styled = "", true
		case an("buSzPct"):
			if v, err := strconv.ParseFloat(strings.TrimSuffix(attr(se, "val"), "%"), 64); err == nil && v > 0 {
				if !strings.HasSuffix(attr(se, "val"), "%") {
					v /= HundredPercent / 100
				}
				if p.label.Size, p.styled = int(math.Round(min(max(v, 25), 400))), true; p.label.Size == 100 {
					p.label.Size = 0
				}
			}
		case an("buSzTx"):
			p.label.Size, p.styled = 0, true
		case an("buClr"):
			return x.Children(func(se xml.StartElement) error {
				if c, ok := p.Theme.Color(x, se); ok {
					p.label.Color, p.styled = model.Some(c), true
				}
				return nil
			})
		case an("buClrTx"):
			p.label.Color, p.styled = model.Opt[model.Color]{}, true
		default:
			return other(se)
		}
		return nil
	})
}

// spacing reads the spacing name: of the lines, before the paragraph or after it.
func (p *paragraphReader) spacing(x *xmlx.Reader, name string) error {
	return x.Children(func(se xml.StartElement) error {
		v, ok := numberOK(se, "val")
		if !ok {
			return nil
		}
		part := float64(v) / HundredPercent
		switch {
		case se.Name == an("spcPct") && name == "lnSpc":
			p.format.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: part})
		case se.Name == an("spcPts") && name == "lnSpc":
			p.format.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: v * model.HundredthPoint})
		case se.Name == an("spcPct") && name == "spcBef":
			p.before, p.percent[0] = part, true
		case se.Name == an("spcPct"):
			p.after, p.percent[1] = part, true
		case se.Name == an("spcPts") && name == "spcBef":
			p.format.SpaceBefore = model.Some(v * model.HundredthPoint)
		case se.Name == an("spcPts"):
			p.format.SpaceAfter = model.Some(v * model.HundredthPoint)
		}
		return nil
	})
}

// settle gives the format its spacings in percent, of the size of the text under
// it, when that is known, and reports whether the label changes: the look of one
// that does not show is none.
func (p *paragraphReader) settle() (labeled bool) {
	if size := p.under.Run.Size; size.Set {
		if p.percent[0] {
			p.format.SpaceBefore = model.Some(Spacing(p.before, size.Value))
		}
		if p.percent[1] {
			p.format.SpaceAfter = model.Some(Spacing(p.after, size.Value))
		}
	}
	under := p.under.Label
	return p.marked || p.styled && under.Set && under.Value.Style != model.NoLabel
}

// numberKinds are the styles of numbers by the start of the names that the types
// of a:buAutoNum have, and numberForms what is around the number by their end.
var (
	numberKinds = []struct {
		name  string
		style model.NumberStyle
	}{{"arabic", model.NumDecimal}, {"alphaLc", model.NumLowerLetter}, {"alphaUc", model.NumUpperLetter},
		{"romanLc", model.NumLowerRoman}, {"romanUc", model.NumUpperRoman}}
	numberForms = []struct{ name, before, after string }{{"ParenBoth", "(", ")"}, {"ParenR", "", ")"}, {"Period", "", "."}, {"Plain", "", ""}}
)

// AutoNumber returns the style of the numbers of typ, a type of a:buAutoNum, and
// the template of those of level, from 0. One kells does not know counts 1., 2., 3.
func AutoNumber(typ string, level int) (model.NumberStyle, string) {
	number := "%" + strconv.Itoa(level+1)
	for _, k := range numberKinds {
		form, ok := strings.CutPrefix(typ, k.name)
		if !ok {
			continue
		}
		for _, f := range numberForms {
			if f.name == form {
				return k.style, f.before + number + f.after
			}
		}
		return k.style, number + "."
	}
	return model.NumDecimal, number + "."
}

// autoNumberType returns the type of a:buAutoNum of the numbers of l, the nearest
// one there is: DrawingML shows the number of one level.
func autoNumberType(l model.ListLevel) string {
	name := numberKinds[0].name
	for _, k := range numberKinds {
		if k.style == l.Style {
			name = k.name
		}
	}
	for _, f := range numberForms {
		if f.name == "Plain" && l.Style != model.NumDecimal {
			continue // of the decimal numbers alone
		}
		if strings.HasPrefix(l.Text, f.before+"%") && strings.HasSuffix(l.Text, f.after) {
			return name + f.name
		}
	}
	return name + "Period"
}

// WriteLevels writes in element, a:lstStyle or p:titleStyle and the like, the
// levels that ls sets, with what master styles state besides when master; the
// pictures of their bullets those of the relationships pictures.
func WriteLevels(x *xmlx.Writer, element string, ls model.TextLevels, master bool, pictures map[*model.Picture]string) {
	x.Start(element)
	for i, l := range ls {
		if l == (model.TextLevel{}) {
			continue
		}
		x.Start("a:lvl" + strconv.Itoa(i+1) + "pPr")
		writeParagraphAttributes(x, l.Paragraph)
		run := ""
		if master {
			x.RawAttrs(` defTabSz="914400" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"`)
			run = ` kern="1200"`
		}
		writeSpacings(x, l.Paragraph)
		if l.Label.Set {
			writeLabel(x, l.Label.Value, pictures)
		}
		writeRunFormat(x, "a:defRPr", l.Run, "", run)
		x.End()
	}
	x.End()
}

// writeLabel writes the elements of the label l: its color, its size and its font,
// told to be those of the text when it is so, for it not to take those of the label
// under it, and its bullet, its number or none.
func writeLabel(x *xmlx.Writer, l model.ListLevel, pictures map[*model.Picture]string) {
	if l.Style == model.NoLabel {
		x.Raw(`<a:buNone/>`)
		return
	}
	if l.Color.Set {
		SolidFill(x, "a:buClr", l.Color.Value)
	} else {
		x.Raw(`<a:buClrTx/>`)
	}
	if l.Size > 0 {
		x.Start("a:buSzPct")
		x.AttrInt("val", int64(l.Size)*(HundredPercent/100))
		x.End()
	} else {
		x.Raw(`<a:buSzTx/>`)
	}
	if l.Font != "" {
		x.Start("a:buFont")
		x.Attr("typeface", l.Font)
		x.End()
	} else {
		x.Raw(`<a:buFontTx/>`)
	}
	switch rel := pictures[l.Picture]; {
	case l.Picture != nil && rel != "":
		x.Start("a:buBlip")
		x.Start("a:blip")
		x.Attr("r:embed", rel)
		x.End()
		x.End()
	case l.Style == model.NumBullet:
		char := l.Text
		if char == "" {
			char = "•"
		}
		x.Start("a:buChar")
		x.Attr("char", char)
		x.End()
	default:
		x.Start("a:buAutoNum")
		x.Attr("type", autoNumberType(l))
		if l.Start > 1 {
			x.AttrInt("startAt", int64(l.Start))
		}
		x.End()
	}
}
