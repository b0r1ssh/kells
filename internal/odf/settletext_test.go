package odf

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The format that the styles of a shape give a level of its text is told whole, the label of
// their list for its items alone.
func TestLevelOfStyles(t *testing.T) {
	t.Parallel()

	th, l := &model.DefaultTheme, &model.List{}
	l.Levels[1] = model.ListLevel{Style: model.NumBullet, Text: "–", Font: "Arial", Indent: 900000, Hanging: 300000, Start: 1}
	look := TextLook{Paragraph: model.ParagraphFormat{IndentLeft: model.Some[int64](100), FirstLine: model.Some[int64](50)},
		Run: model.RunFormat{Font: "Arial", Bold: model.Some(true)}, Auto: true, List: l}
	got := look.Level(1, th, 0, true)
	want := model.TextLevel{Paragraph: model.ParagraphFormat{IndentLeft: model.Some[int64](900100), FirstLine: model.Some[int64](-299950)},
		Run: model.RunFormat{Font: "Arial", Bold: model.Some(true), Color: model.Some(th.At(model.Text1))}, Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "–"})}.Whole()
	if got != want {
		t.Errorf("the level is\n%+v, want\n%+v", got, want)
	}
	got = look.Level(1, th, 0xFFFFFF, false)
	want.Paragraph.IndentLeft, want.Paragraph.FirstLine, want.Label = look.Paragraph.IndentLeft, look.Paragraph.FirstLine, model.Some(model.ListLevel{Style: model.NoLabel})
	want.Run.Color = model.Some[model.Color](0xFFFFFF)
	if got != want {
		t.Errorf("out of a list, the level is\n%+v, want\n%+v", got, want)
	}

	// Beyond another, the indents that LibreOffice rounds are the same.
	indented := func(left, first int64) model.TextLevel {
		return model.TextLevel{Paragraph: model.ParagraphFormat{IndentLeft: model.Some(left), FirstLine: model.Some(first)}}.Whole()
	}
	if got := Beyond(indented(457500, -228000), indented(457200, -228600)); got != (model.TextLevel{}) {
		t.Errorf("beyond indents alike is %+v", got)
	}
	if got := Beyond(indented(460000, 0), indented(457200, -228600)); got.Paragraph != (model.ParagraphFormat{IndentLeft: model.Some[int64](460000), FirstLine: model.Some[int64](0)}) {
		t.Errorf("beyond other indents is %+v", got)
	}
}

// Text that takes the formats of the styles of its shape is given what they set and the model
// does not, and the labels of its lists: that of its shape for those of no style.
func TestSettleText(t *testing.T) {
	t.Parallel()

	th := &model.DefaultTheme
	bullet := model.ListLevel{Style: model.NumBullet, Text: "•", Indent: 457200, Hanging: 228600, Start: 1}
	number := model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1}
	style, own := &model.List{}, &model.List{}
	style.Levels[0], own.Levels[0] = bullet, number
	for i := 1; i < model.ListLevels; i++ {
		style.Levels[i].Style, own.Levels[i].Style = model.NoLabel, model.NoLabel
	}
	levels := func(int) (TextLook, model.TextLevel) {
		return TextLook{Run: model.RunFormat{Bold: model.Some(true), Size: model.Some[int64](20 * model.Point)}, Paragraph: model.ParagraphFormat{Align: model.Some(model.AlignRight)}, List: style},
			model.TextLevel{Run: model.RunFormat{Size: model.Some[int64](20 * model.Point)}, Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "•"}),
				Paragraph: model.ParagraphFormat{IndentLeft: model.Some[int64](457200), FirstLine: model.Some[int64](-228600)}}
	}
	run := func(f model.RunFormat) []*model.Run { return []*model.Run{{Text: "x", Format: f}} }
	header := &model.ListLevel{Style: model.NoLabel}
	ps := []*model.Paragraph{
		{List: unstyled, Runs: run(model.RunFormat{})},
		{List: own, Runs: run(model.RunFormat{Bold: model.Some(false)}), Restart: 4},
		{List: own, Runs: run(model.RunFormat{})},
		{List: own, Runs: run(model.RunFormat{}), Label: header},
		{Runs: run(model.RunFormat{})},
	}
	SettleText(ps, th, 0, levels)
	bold := run(model.RunFormat{Bold: model.Some(true)})
	right := model.ParagraphFormat{Align: model.Some(model.AlignRight)}
	flat := right
	flat.IndentLeft, flat.FirstLine = model.Some[int64](0), model.Some[int64](0)
	count := func(start int) *model.ListLevel {
		return &model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: start}
	}
	want := []*model.Paragraph{
		{Runs: bold, Format: right},
		{Runs: run(model.RunFormat{Bold: model.Some(false)}), Format: flat, Label: count(4)},
		{Runs: bold, Format: flat, Label: count(4)},
		{Runs: bold, Format: flat, Label: &model.ListLevel{Style: model.NoLabel}},
		{Runs: bold, Format: flat, Label: &model.ListLevel{Style: model.NoLabel}},
	}
	for i, p := range ps {
		if !reflect.DeepEqual(p, want[i]) {
			t.Errorf("paragraph %d is settled as\n%+v, label %+v, want\n%+v, label %+v", i, p, p.Label, want[i], want[i].Label)
		}
	}
}

// The text of a shape says what its styles give it, but for what every such text shows.
func TestSettleShapeText(t *testing.T) {
	t.Parallel()

	th := &model.DefaultTheme
	white, black := model.Some[model.Color](0xFFFFFF), model.Some(th.At(model.Text1))
	for _, c := range []struct {
		name  string
		kind  model.ShapeKind
		fill  model.Filling
		align model.Align
		color model.Opt[model.Color]
		want  model.Paragraph
	}{
		{"a text box", model.TextBoxShape, model.Filling{}, model.AlignLeft, black, model.Paragraph{}},
		{"a shape in white", model.DrawnShape, model.Filling{HasFill: true, Fill: 0x203040}, model.AlignCenter, model.Opt[model.Color]{}, model.Paragraph{}},
		{"a shape in black", model.DrawnShape, model.Filling{HasFill: true, Fill: 0xFFFF00}, model.AlignLeft, model.Opt[model.Color]{},
			model.Paragraph{Format: model.ParagraphFormat{Align: model.Some(model.AlignLeft)}, Runs: []*model.Run{{Format: model.RunFormat{Color: model.Some[model.Color](0)}}}}},
		{"a text box in white", model.TextBoxShape, model.Filling{}, model.AlignLeft, white, model.Paragraph{Runs: []*model.Run{{Format: model.RunFormat{Color: white}}}}},
	} {
		sh := &model.Shape{Kind: c.kind, Filling: c.fill, Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "x"}}}}}
		SettleShapeText(sh, th, model.Filling{}, model.RunFormat{Font: "Calibri"}, func(int) TextLook {
			return TextLook{Paragraph: model.ParagraphFormat{Align: model.Some(c.align)}, Run: model.RunFormat{Font: "Calibri", Color: c.color}, Auto: !c.color.Set}
		})
		want := c.want
		if want.Runs == nil {
			want.Runs = []*model.Run{{}}
		}
		want.Runs[0].Text = "x"
		if got := sh.Paragraphs[0]; !reflect.DeepEqual(got, &want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, &want)
		}
	}
}

// The size of a picture bullet is its height beside that of the text.
func TestLabelSize(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		height int
		size   int64
		want   int
	}{{100, 100, 0}, {150, 100, 150}, {1, 100, 25}, {9000, 100, 400}, {5, 0, 400}} {
		if got := labelSize(c.height, c.size); got != c.want {
			t.Errorf("a picture of %d beside a text of %d is of %d%%", c.height, c.size, got)
		}
	}
}

// Text says what the levels it takes after give it and the style of its shape does not; that
// of a page of another theme names its fonts.
func TestInheritedText(t *testing.T) {
	t.Parallel()

	own := model.DefaultTheme.WithFonts("Georgia", "Verdana")
	all := model.TextLevel{Run: model.RunFormat{Bold: model.Some(true), Italic: model.Some(true)}, Paragraph: model.ParagraphFormat{Align: model.Some(model.AlignCenter), FirstLine: model.Some[int64](-100)},
		Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "•"})}
	styled := all
	styled.Run.Bold, styled.Paragraph.Align = model.Opt[bool]{}, model.Opt[model.Align]{}
	texts := NewShapeTexts(NewStyles(nil, ""), &Pictures{})
	texts.On(&own)
	ps := []*model.Paragraph{{Runs: []*model.Run{{Text: "x", Format: model.RunFormat{Font: "+mj-lt", EastAsianFont: "+mn-lt", ComplexFont: "Arial"}}}}}
	texts.AddText(ps, func(int) (model.TextLevel, model.TextLevel) { return all, styled })
	texts.AddText(nil, nil)
	field := []*model.Paragraph{{Format: model.ParagraphFormat{Align: model.Some(model.AlignRight)}, Runs: []*model.Run{{Text: "1", Format: model.RunFormat{Bold: model.Some(true)}}}}}
	texts.On(nil)
	texts.AddText(field, PlainText)
	s := xmlOf(t, texts.WriteStyles)
	for _, want := range []string{`fo:text-align="center"`, `fo:text-indent="0cm"`, `fo:font-weight="bold"`, `style:font-name="Georgia"`, `style:font-name-asian="Verdana"`, `style:font-name-complex="Arial"`} {
		if !strings.Contains(s, want) {
			t.Errorf("the styles have no %s:\n%s", want, s)
		}
	}
	if strings.Contains(s, "italic") {
		t.Errorf("the text says what its style does:\n%s", s)
	}
	s = xmlOf(t, func(x *xmlx.Writer) { texts.WriteField(x, field[0], "text:page-number") })
	if !strings.HasPrefix(s, `<text:p text:style-name="`) || !strings.Contains(s, `<text:span text:style-name="`) || !strings.HasSuffix(s, `><text:page-number/></text:span></text:p>`) {
		t.Errorf("the field is written %s", s)
	}
}

// A shape takes the formats of the styles of paragraphs and of its content, which has one for
// each level, over that of its style.
func TestWords(t *testing.T) {
	t.Parallel()

	gs, styles := NewGraphicStyles(nil), TextStyles{}
	gs.Default = &GraphicStyle{Words: TextLook{Run: model.RunFormat{Font: "Arial", Bold: model.Some(true)}, Auto: true}}
	graphic := func(name, parent, properties string) {
		g := &GraphicStyle{Parent: parent}
		gs.Add(name, g)
		readIn(t, `<style:style>`+properties+`</style:style>`, func(x *xmlx.Reader, _ xml.StartElement) error { return gs.Read(x, nil, g) })
	}
	graphic("Page-outline1", "", `<style:graphic-properties><text:list-style><text:list-level-style-bullet text:level="2" text:bullet-char="-"/></text:list-style></style:graphic-properties>`+
		`<style:paragraph-properties style:font-independent-line-spacing="true"/><style:text-properties fo:font-size="28pt" fo:color="#4472C4"/>`)
	graphic("Page-outline2", "Page-outline1", `<style:text-properties fo:font-size="24pt"/>`)
	graphic("body", "Page-outline1", `<style:text-properties fo:font-style="italic"/>`)
	graphic("loop", "loop", `<style:text-properties fo:font-size="9pt"/>`)
	readIn(t, `<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:text-align="end" style:font-independent-line-spacing="true"/></style:style>`+
		`<style:style style:name="T1" style:family="text"><style:text-properties fo:font-size="1pt"/></style:style>`,
		func(x *xmlx.Reader, se xml.StartElement) error { return styles.Read(x, se, nil, nil) })

	size := func(l TextLook) int64 { return l.Run.Size.Value / model.Point }
	first, second := styles.Words(gs, "body", "P1", 0, nil), styles.Words(gs, "body", "T1", 1, nil)
	if size(first) != 28 || first.Run.Italic != model.Some(true) || first.Run.Bold != model.Some(true) || first.Paragraph.Align != model.Some(model.AlignRight) || first.Auto ||
		first.Run.Color != model.Some[model.Color](0x4472C4) || first.List == nil || first.List.Levels[1].Text != "-" {
		t.Errorf("the first level is of %+v", first)
	}
	if size(second) != 24 || second.Paragraph.Align.Set || second.List != first.List {
		t.Errorf("the second level is of %+v", second)
	}
	if third := styles.Words(gs, "body", "", 2, nil); size(third) != 28 {
		t.Errorf("the third level, which has no style, is of %+v", third)
	}
	if loop := gs.Words("loop", 0); size(loop) != 9 || !loop.Auto || loop.Run.Font != "Arial" {
		t.Errorf("a style that inherits from itself is of %+v", loop)
	}
	if !styles.EvenLines("P1") || styles.EvenLines("T1") || styles.EvenLines("") || !gs.styles["Page-outline1"].EvenLines || gs.styles["body"].EvenLines {
		t.Error("the lines are not told even, or are where nothing says so")
	}
}
