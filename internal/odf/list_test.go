package odf

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// tile is a picture.
func tile() *model.Picture {
	return model.PatternFill{Pattern: model.Percent25Pattern, Foreground: 0xFF0000}.Tile()
}

// The styles of lists read as they are written, in text and in shapes.
func TestListStyles(t *testing.T) {
	t.Parallel()

	pic := tile()
	red := model.Some[model.Color](0xFF0000)
	want := &model.List{Levels: [model.ListLevels]model.ListLevel{
		{Style: model.NumBullet, Text: "•", Font: "Arial", Start: 1, Indent: 457200, Hanging: 228600},
		{Style: model.NumBullet, Text: "\uF0A7", Font: "Wingdings", Color: red, Size: 80, Start: 1, Indent: 914400, Hanging: 228600},
		{Style: model.NumDecimal, Text: "%1.%2.%3)", Start: 4, Indent: 360000, Hanging: 360000},
		{Style: model.NumUpperRoman, Text: "(%4)", Start: 1, Color: red},
		{Style: model.NumBullet, Text: "•", Picture: pic, Start: 1, Size: bulletHeight, Indent: 720000, Hanging: 360000},
		{Style: model.NoLabel, Start: 1, Indent: 360000},
		{Style: model.NumLowerLetter, Text: "%7", Start: 1}, {Style: model.NumUpperLetter, Text: "- %8 -", Start: 1}, {Style: model.NumLowerRoman, Text: "%9.", Start: 1},
	}}
	for _, inText := range []bool{true, false} {
		pics := &Pictures{}
		s := xmlOf(t, func(x *xmlx.Writer) { WriteListStyle(x, "L1", want, pics, inText) })
		var got *model.List
		readIn(t, s, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
			got, err = ReadListStyle(x, nil, func(href string) *model.Picture {
				if href == pics.Name(pic) {
					return pic
				}
				return nil
			})
			return err
		})
		for i, lv := range got.Levels {
			if w := want.Levels[i]; lv != w {
				t.Errorf("in text %v, level %d reads as\n%+v, want\n%+v", inText, i+1, lv, w)
			}
		}
		// A label takes its look from the text by itself in a text alone.
		if plain := strings.Contains(s, `style:use-window-font-color="true" fo:font-size="100%"`); plain == inText {
			t.Errorf("in text %v, the labels are written\n%s", inText, s)
		}
	}
}

// What other writers of ODF leave out, or say otherwise, of the labels of lists.
func TestReadListStyle(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]model.ListLevel{
		`<text:list-level-style-number text:level="1" style:num-prefix="(" style:num-suffix=")" style:num-format="1"/>`:                                               {Style: model.NumDecimal, Text: "(%1)", Start: 1},
		`<text:list-level-style-number text:level="1" style:num-format="一, 二, 三, ..." text:start-value="7"/>`:                                                         {Style: model.NumDecimal, Text: "%1", Start: 7},
		`<text:list-level-style-number text:level="1" style:num-format="" style:num-suffix="."/>`:                                                                     {Style: model.NumBullet, Text: ".", Start: 1},
		`<text:list-level-style-number text:level="1" style:num-format=""/>`:                                                                                          {Style: model.NoLabel, Start: 1},
		`<text:list-level-style-number text:level="1" style:num-format="1" text:start-value="-4"/>`:                                                                   {Style: model.NumDecimal, Text: "%1"},
		`<text:list-level-style-number text:level="1" style:num-format="i" loext:num-list-format="%1%% %2"/>`:                                                         {Style: model.NumLowerRoman, Text: "%1% %2", Start: 1},
		`<text:list-level-style-image text:level="1"/>`:                                                                                                               {Style: model.NumBullet, Text: "•", Start: 1},
		`<text:list-level-style-other text:level="1"/>`:                                                                                                               {Style: model.NoLabel, Start: 1},
		`<text:list-level-style-bullet text:level="12" text:bullet-char="-"/>`:                                                                                        {Style: model.NoLabel},
		`<text:list-level-style-bullet text:level="1" text:bullet-char="-"><style:text-properties fo:font-size="1000%"/></text:list-level-style-bullet>`:              {Style: model.NumBullet, Text: "-", Start: 1},
		`<text:list-level-style-bullet text:level="1" text:bullet-char="-"><style:text-properties fo:font-size="12pt"/><style:other/></text:list-level-style-bullet>`: {Style: model.NumBullet, Text: "-", Start: 1},
	} {
		readIn(t, `<text:list-style>`+s+`</text:list-style>`, func(x *xmlx.Reader, _ xml.StartElement) error {
			l, err := ReadListStyle(x, nil, func(string) *model.Picture { return nil })
			if l.Levels[0] != want {
				t.Errorf("%s reads as %+v", s, l.Levels[0])
			}
			return err
		})
	}
	for level, want := range map[string]string{"1": "%3", "2": "%2.%3", "9": "%1.%2.%3"} {
		readIn(t, `<a text:display-levels="`+level+`"/>`, func(_ *xmlx.Reader, se xml.StartElement) error {
			if got := numberText(se, 3); got != want {
				t.Errorf("with %s levels, the third shows %q", level, got)
			}
			return nil
		})
	}
	if prefix, suffix, first, format := numberTemplate("no number"); prefix != "no number" || suffix != "" || first != 1 || format != "no number" {
		t.Errorf("a template without numbers is %q, %q, %d, %q", prefix, suffix, first, format)
	}
}

// The items of lists are written one inside another down their levels, the pieces of a list
// apart from each other one after the other.
func TestListWriter(t *testing.T) {
	t.Parallel()

	a, b := &model.List{}, &model.List{}
	name := func(l *model.List) string { return map[*model.List]string{a: "A", b: "B"}[l] }
	item := func(l *model.List, level int) *model.Paragraph { return &model.Paragraph{List: l, ListLevel: level} }
	write := func(w *ListWriter, ps ...*model.Paragraph) {
		for _, p := range ps {
			w.Item(p)
			w.X.Raw("<p/>")
		}
		w.Close()
	}
	restart := item(a, 0)
	restart.Restart = 5
	for _, c := range []struct {
		name string
		ps   []*model.Paragraph
		want string
	}{
		{"one level", []*model.Paragraph{item(a, 0), restart}, `<text:list text:style-name="A"><text:list-item><p/></text:list-item><text:list-item text:start-value="5"><p/></text:list-item></text:list>`},
		{"levels", []*model.Paragraph{item(a, 0), item(a, 1), item(a, 0)},
			`<text:list text:style-name="A"><text:list-item><p/><text:list><text:list-item><p/></text:list-item></text:list></text:list-item><text:list-item><p/></text:list-item></text:list>`},
		{"a deep one", []*model.Paragraph{item(a, 2)}, `<text:list text:style-name="A"><text:list-item><text:list><text:list-item><text:list><text:list-item><p/></text:list-item></text:list></text:list-item></text:list></text:list-item></text:list>`},
		{"lists and text", []*model.Paragraph{item(a, 0), item(nil, 0), item(b, 0), item(a, 0)},
			`<text:list text:style-name="A"><text:list-item><p/></text:list-item></text:list><p/><text:list text:style-name="B"><text:list-item><p/></text:list-item></text:list><text:list text:style-name="A"><text:list-item><p/></text:list-item></text:list>`},
	} {
		if got := xmlOf(t, func(x *xmlx.Writer) { write(&ListWriter{X: x, Name: name}, c.ps...) }); got != c.want {
			t.Errorf("%s: written\n%s, want\n%s", c.name, got, c.want)
		}
	}

	count := 0
	got := xmlOf(t, func(x *xmlx.Writer) {
		w := &ListWriter{X: x, Name: name, Pieces: &ListPieces{Last: map[*model.List]string{}, Count: &count}}
		write(w, item(a, 0), item(b, 0))
		write(w.Inside(), item(a, 0))
	})
	if count != 3 || !strings.HasPrefix(got, `<text:list xml:id="list1" text:style-name="A">`) || !strings.Contains(got, `<text:list xml:id="list3" text:style-name="A" text:continue-list="list1">`) {
		t.Errorf("%d pieces are written\n%s", count, got)
	}
}

// shapeText writes the paragraphs of sh, those of a page of theme th, as those of a shape
// whose paragraphs take what from gives, and reads them back.
func shapeText(t *testing.T, th *model.Theme, sh *model.Shape, from Inherited, levels Levels) (s string, ps []*model.Paragraph) {
	t.Helper()
	pics := &Pictures{}
	texts := NewShapeTexts(NewStyles(th, ""), pics)
	texts.AddShape(sh, from)
	s = xmlOf(t, func(x *xmlx.Writer) {
		texts.WriteStyles(x)
		texts.WriteListStyles(x)
		x.Start("draw:text-box")
		texts.WriteText(x, sh.Paragraphs)
		x.End()
	})
	var styles TextStyles
	pictures := map[string]*model.Picture{}
	for _, p := range sh.Paragraphs {
		if p.Label != nil && p.Label.Picture != nil {
			pictures[pics.Name(p.Label.Picture)] = p.Label.Picture
		}
	}
	got := &model.Shape{}
	readIn(t, s, func(x *xmlx.Reader, se xml.StartElement) error {
		if se.Name.Local == "text-box" {
			return styles.Paragraphs(x, &got.Paragraphs)
		}
		return styles.Read(x, se, map[string]string{"Arial": "Arial", "Verdana": "Verdana"}, func(href string) *model.Picture { return pictures[href] })
	})
	for _, p := range got.Paragraphs {
		p.Format.LineSpacing, p.Format.RightToLeft = model.Opt[model.LineSpacing]{}, model.Opt[bool]{}
	}
	SettleText(got.Paragraphs, th, 0, levels)
	return s, got.Paragraphs
}

// The bullets and the numbers of the paragraphs of a shape, which ODF gives to items of lists,
// read as they are written, with their indents.
func TestShapeTexts(t *testing.T) {
	t.Parallel()

	runs := func(text string, f model.RunFormat) []*model.Run { return []*model.Run{{Text: text, Format: f}} }
	hanging := model.ParagraphFormat{IndentLeft: model.Some[int64](457200), FirstLine: model.Some[int64](-228600)}
	red, big := model.Some[model.Color](0xFF0000), model.RunFormat{Size: model.Some[int64](40 * model.Point), Color: model.Some[model.Color](0x00FF00)}
	pic := tile()
	dot := func(change func(l *model.ListLevel)) *model.ListLevel {
		l := &model.ListLevel{Style: model.NumBullet, Text: "•"}
		change(l)
		return l
	}
	sh := &model.Shape{Kind: model.TextBoxShape, Paragraphs: []*model.Paragraph{
		{Runs: runs("plain", model.RunFormat{})},
		{Runs: runs("bullet", big), Label: dot(func(*model.ListLevel) {}), Format: hanging},
		{Runs: runs("other bullet", model.RunFormat{}), Label: dot(func(l *model.ListLevel) { l.Text, l.Font, l.Size, l.Color = "-", "Arial", 50, red }), Format: hanging},
		{Runs: runs("picture", big), Label: dot(func(l *model.ListLevel) { l.Picture, l.Size = pic, 150 }), Format: hanging},
		{Runs: runs("one", model.RunFormat{}), Label: &model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1}},
		{Runs: runs("inner", model.RunFormat{}), ListLevel: 1, Label: &model.ListLevel{Style: model.NumLowerLetter, Text: "%2)", Start: 3}},
		{Runs: runs("two", model.RunFormat{}), Label: &model.ListLevel{Style: model.NumDecimal, Text: "%1.", Start: 1}},
		{Runs: runs("level without label", model.RunFormat{}), ListLevel: 2},
		{Runs: runs("indented", model.RunFormat{}), Format: model.ParagraphFormat{IndentLeft: model.Some[int64](360000), FirstLine: model.Some[int64](180000)}},
	}}
	s, got := shapeText(t, nil, sh, PlainText, nil)
	for i, p := range got {
		if !reflect.DeepEqual(p, sh.Paragraphs[i]) {
			t.Errorf("paragraph %q reads as\n%+v, label %+v, not\n%+v, label %+v", sh.Paragraphs[i].Runs[0].Text, p, p.Label, sh.Paragraphs[i], sh.Paragraphs[i].Label)
		}
	}
	// The label is of the look of its text; the numbers of a list go on over the items of
	// the levels under them.
	if len(got) != len(sh.Paragraphs) || !strings.Contains(s, `fo:color="#00FF00" fo:font-size="100%"`) || strings.Count(s, "<text:list-style ") != 4 {
		t.Errorf("%d paragraphs are written\n%s", len(got), s)
	}
}

// A text is written with what its levels give it beyond its style and with the fonts of
// its page by their names, and stays as it is itself.
func TestShapeTextsChangeNothing(t *testing.T) {
	t.Parallel()

	own := model.DefaultTheme
	own.Fonts[model.BodyFont] = "Verdana"
	p := &model.Paragraph{Label: &model.ListLevel{Style: model.NumBullet, Text: "•"}, Runs: []*model.Run{{Text: "text", Format: model.RunFormat{Font: "+mn-lt"}}}}
	was := p.Clone()
	texts := NewShapeTexts(NewStyles(nil, ""), &Pictures{})
	texts.On(&own)
	texts.AddText([]*model.Paragraph{p}, func(int) (all, styled model.TextLevel) {
		all.Run.Bold = model.Some(true)
		return all, styled
	})
	if f := texts.written[p].Runs[0].Format; f.Font != "Verdana" || !f.Bold.Value {
		t.Errorf("the text is written as %+v", f)
	}
	if !reflect.DeepEqual(p, was) {
		t.Errorf("the text written becomes %+v, of runs of %+v", p, p.Runs[0].Format)
	}
}
