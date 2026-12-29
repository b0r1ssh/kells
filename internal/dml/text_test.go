package dml

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The paragraphs of a text body have the level, the label and the spacings that they set over
// those of its list style, and the size of its levels where its fit scales it.
func TestTextBody(t *testing.T) {
	t.Parallel()

	const body = `<a:txBody><a:bodyPr><a:normAutofit fontScale="50000" lnSpcReduction="10000"/></a:bodyPr>` +
		`<a:lstStyle><a:lvl1pPr><a:buChar char="-"/><a:defRPr sz="2000"/></a:lvl1pPr><a:lvl2pPr><a:defRPr sz="1500"/></a:lvl2pPr></a:lstStyle>` +
		`<a:p><a:r><a:rPr/><a:t>one</a:t></a:r></a:p>` +
		`<a:p><a:pPr lvl="1"><a:buAutoNum type="arabicPeriod"/></a:pPr><a:r><a:t>two</a:t></a:r><a:r><a:rPr sz="3000" cap="small"/><a:t>three</a:t></a:r></a:p>` +
		`<a:p><a:pPr lvl="12"><a:lnSpc><a:spcPct val="90000"/></a:lnSpc><a:buFont typeface="Arial"/></a:pPr><a:r><a:rPr cap="all"/><a:t>four</a:t></a:r><a:r><a:rPr cap="none"/><a:t>five</a:t></a:r></a:p></a:txBody>`
	sh, look := &model.Shape{Placeholder: model.ContentPlaceholder}, &Look{}
	inside(t, body, func(x *xmlx.Reader, _ xml.StartElement) error {
		return TextReader{Theme: NewTheme(), Levels: model.TextLevels{{Run: model.RunFormat{Bold: model.Some(true)}}}}.ReadTextBody(x, sh, look)
	})
	size := func(points int64, f model.RunFormat) model.RunFormat {
		f.Size = model.Some(points * model.HundredthPoint * 50)
		return f
	}
	spacing := func(multiple float64) model.ParagraphFormat {
		return model.ParagraphFormat{LineSpacing: model.Some(model.LineSpacing{Multiple: multiple})}
	}
	caps := func(all, small bool) model.RunFormat {
		return model.RunFormat{Caps: model.Some(all), SmallCaps: model.Some(small)}
	}
	want := []*model.Paragraph{
		{Format: spacing(0.9), Runs: []*model.Run{{Text: "one", Format: size(20, model.RunFormat{})}}},
		{Format: spacing(0.9), ListLevel: 1, Label: &model.ListLevel{Style: model.NumDecimal, Text: "%2.", Start: 1},
			Runs: []*model.Run{{Text: "two", Format: size(15, model.RunFormat{})}, {Text: "three", Format: size(30, caps(false, true))}}},
		{Format: spacing(0.8), Label: &model.ListLevel{Style: model.NumBullet, Text: "-", Font: "Arial"},
			Runs: []*model.Run{{Text: "four", Format: size(20, caps(true, false))}, {Text: "five", Format: size(20, caps(false, false))}}},
	}
	for i, p := range sh.Paragraphs {
		if p.Format.LineSpacing.Value.Multiple = float64(int(p.Format.LineSpacing.Value.Multiple*100+0.5)) / 100; !reflect.DeepEqual(p, want[i]) {
			t.Errorf("paragraph %d is %+v, its label %+v", i, p, p.Label)
		}
	}
	if len(sh.Paragraphs) != 3 || sh.Text.AutoFit != model.ShrinkText || len(look.Levels) != 2 || look.Levels[0].Run.Bold.Set {
		t.Errorf("the shape has %d paragraphs, fitted %d, of levels %+v", len(sh.Paragraphs), sh.Text.AutoFit, look.Levels)
	}

	// Written, the level and the label of a paragraph are read back.
	pics, pic := picturesOf(t)
	for _, p := range []*model.Paragraph{
		want[1], {ListLevel: 2}, {Label: &model.ListLevel{Style: model.NumBullet, Text: "•", Picture: pic}}, {Label: &model.ListLevel{Style: model.NoLabel}, Format: model.ParagraphFormat{Align: model.Some(model.AlignCenter)}},
	} {
		if p = p.Clone(); p.Label != nil && p.Label.Start == 1 {
			p.Label.Start = 0 // where numbers start by themselves
		}
		s := outOf(t, func(x *xmlx.Writer) {
			WriteParagraph(x, p, TextLinks{Bullets: map[*model.Picture]string{pic: "rId1"}})
		})
		var got *model.Paragraph
		inside(t, s, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
			got, err = TextReader{Theme: NewTheme(), Pictures: pics}.ReadParagraph(x)
			return err
		})
		if got.Label != nil && got.Label.Start == 1 {
			got.Label.Start = 0
		}
		if !reflect.DeepEqual(got, p) {
			t.Errorf("%s is read back %+v, its label %+v", s, got, got.Label)
		}
	}
	if IsEmpty(&model.Paragraph{Label: &model.ListLevel{}}) || !IsEmpty(&model.Paragraph{}) {
		t.Error("a paragraph with a label is empty, or one without is not")
	}
}

// A placeholder sets what it has of its own of the frame of its text, and clears what it says
// it does without; the other shapes say it all.
func TestPlaceholderBody(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		written string
		sh      model.Shape
	}{
		{`<a:bodyPr/>`, model.Shape{}},
		{`<a:bodyPr vert="vert" wrap="none" lIns="1" tIns="2" rIns="3" bIns="4" anchor="b"><a:normAutofit/></a:bodyPr>`,
			model.Shape{Text: model.TextFrame{Direction: model.Vertical, NoWrap: true, Insets: model.Some(model.Insets{Left: 1, Top: 2, Right: 3, Bottom: 4}), Anchor: model.Some(model.VAlignBottom), AutoFit: model.ShrinkText}}},
		{`<a:bodyPr vert="vert270" anchor="ctr"><a:spAutoFit/></a:bodyPr>`,
			model.Shape{Text: model.TextFrame{Direction: model.Vertical270, Anchor: model.Some(model.VAlignMiddle), AutoFit: model.GrowShape}}},
		{`<a:bodyPr vert="horz" wrap="square" anchor="t"><a:noAutofit/></a:bodyPr>`,
			model.Shape{Text: model.TextFrame{Anchor: model.Some(model.VAlignTop)}, Clears: model.ClearsDirection | model.ClearsNoWrap | model.ClearsAutoFit}},
	} {
		c.sh.Placeholder = model.TitlePlaceholder
		if got := outOf(t, func(x *xmlx.Writer) { WriteBodyProperties(x, "a:bodyPr", &c.sh) }); got != c.written {
			t.Errorf("written %s, not %s", got, c.written)
		}
		got := model.Shape{Placeholder: model.TitlePlaceholder}
		inside(t, c.written, func(x *xmlx.Reader, se xml.StartElement) error {
			_, _, err := NewTheme().ReadBodyProperties(x, se, &got, new(model.ThreeD))
			return err
		})
		if !reflect.DeepEqual(got, c.sh) {
			t.Errorf("%s is read %+v, clearing %b", c.written, got.Text, got.Clears)
		}
	}
	var plain model.Shape
	inside(t, `<a:bodyPr vert="horz" wrap="square"><a:noAutofit/></a:bodyPr>`, func(x *xmlx.Reader, se xml.StartElement) error {
		_, _, err := NewTheme().ReadBodyProperties(x, se, &plain, new(model.ThreeD))
		return err
	})
	if plain.Clears != 0 {
		t.Errorf("a shape that is no placeholder clears %b", plain.Clears)
	}
}

// Capitals and small capitals are one attribute.
func TestWriteCaps(t *testing.T) {
	t.Parallel()

	yes, no, unset := model.Some(true), model.Some(false), model.Opt[bool]{}
	for f, want := range map[model.RunFormat]string{
		{Caps: yes, SmallCaps: no}: `cap="all"`, {Caps: no, SmallCaps: yes}: `cap="small"`, {Caps: yes, SmallCaps: yes}: `cap="all"`, {Caps: no, SmallCaps: no}: `cap="none"`,
		{Caps: unset, SmallCaps: yes}: `cap="small"`, {Caps: no, SmallCaps: unset}: `cap="none"`,
	} {
		if got := outOf(t, func(x *xmlx.Writer) { WriteRunFormat(x, "a:rPr", f, "") }); !strings.Contains(got, want) {
			t.Errorf("%+v is written %s", f, got)
		}
	}
}
