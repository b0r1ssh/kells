package odf

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// readIn calls read on each of the elements of s, of the namespaces of ODF.
func readIn(t *testing.T, s string, read func(x *xmlx.Reader, se xml.StartElement) error) {
	t.Helper()
	x := xmlx.NewReader(strings.NewReader(`<r xmlns:loext="` + NSLoext + `" xmlns:style="` + NSStyle + `" xmlns:draw="` + NSDraw + `" xmlns:svg="` + NSSVG + `" xmlns:fo="` + NSFO + `" xmlns:text="` + NSText +
		`" xmlns:xlink="` + NSXLink + `" xmlns:office="` + NSOffice + `" xmlns:presentation="` + NSPresentation + `">` + s + `</r>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := x.Children(func(se xml.StartElement) error { return read(x, se) }); err != nil {
		t.Fatal(err)
	}
}

// TestTextPosition checks the text raised above the line or lowered below it: by the
// first part of the position, the second being its size.
func TestTextPosition(t *testing.T) {
	t.Parallel()

	for position, want := range map[string]model.Opt[model.VertAlign]{
		"super 58%": model.Some(model.Superscript), "33% 58%": model.Some(model.Superscript),
		"sub": model.Some(model.Subscript), " -33% 58%": model.Some(model.Subscript),
		"0% 100%": model.Some(model.Baseline),
		"":        {}, " ": {},
	} {
		var f model.RunFormat
		readIn(t, `<style:text-properties style:text-position="`+position+`"/>`, func(x *xmlx.Reader, se xml.StartElement) error {
			return ReadTextProperties(x, se, nil, &f)
		})
		if f.VertAlign != want {
			t.Errorf("position %q reads as %v, want %v", position, f.VertAlign, want)
		}
	}
}

// The text of a shape reads in the formats of the styles it names, adjacent
// runs of the same format and link as one.
func TestTextStyles(t *testing.T) {
	t.Parallel()

	styles := TextStyles{}
	readIn(t, `<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:text-align="center"/><style:text-properties fo:font-style="italic"/><style:other/></style:style>`+
		`<style:style style:name="T1" style:family="text"><style:text-properties style:font-name="F" fo:font-weight="bold"/></style:style>`+
		`<text:list-style style:name="L1"><text:list-level-style-number text:level="1" style:num-format="1"/></text:list-style>`,
		func(x *xmlx.Reader, se xml.StartElement) error {
			return styles.Read(x, se, map[string]string{"F": "Georgia"}, nil)
		})

	italic := model.RunFormat{Italic: model.Some(true)}
	bold := model.RunFormat{Italic: model.Some(true), Bold: model.Some(true), Font: "Georgia"}
	centered := model.ParagraphFormat{Align: model.Some(model.AlignCenter)}
	for _, test := range []struct {
		xml  string
		want []*model.Paragraph
	}{
		{`<text:p text:style-name="P1">a <text:s text:c="2"/>b<text:tab/><text:line-break/><text:span text:style-name="T1">c</text:span><text:span text:style-name="T1">d</text:span></text:p>`,
			[]*model.Paragraph{{Format: centered, Runs: []*model.Run{{Text: "a   b\t\n", Format: italic}, {Text: "cd", Format: bold}}}}},
		{`<text:h>a<text:a xlink:href="https://example.com">b<text:span text:style-name="none">c</text:span></text:a><text:note>n</text:note><text:page-number>1</text:page-number><office:annotation>o</office:annotation></text:h>`,
			[]*model.Paragraph{{Runs: []*model.Run{{Text: "a"}, {Text: "bc", Link: "https://example.com"}, {Text: "1"}}}}},
		// Styles of another family than the text that names them give nothing.
		{`<text:p text:style-name="T1"><text:span text:style-name="P1">a</text:span></text:p>`, []*model.Paragraph{{Runs: []*model.Run{{Text: "a"}}}}},
		{`<text:p/>`, []*model.Paragraph{{}}},
		// A field that the page gives its text has the format it shows in.
		{`<text:p text:style-name="P1"><text:span text:style-name="T1"><presentation:footer/></text:span></text:p>`, []*model.Paragraph{{Format: centered, Runs: []*model.Run{{Format: bold}}}}},
		// The items of a list are numbered on from where they say.
		{`<text:list text:style-name="L1"><text:list-item text:start-value="3"><text:p>a</text:p></text:list-item><text:list-item><text:p>b</text:p></text:list-item><text:list-item text:start-value="x"/></text:list>`,
			[]*model.Paragraph{{Runs: []*model.Run{{Text: "a"}}, Label: &model.ListLevel{Style: model.NumDecimal, Text: "%1", Start: 3}}, {Runs: []*model.Run{{Text: "b"}}, Label: &model.ListLevel{Style: model.NumDecimal, Text: "%1", Start: 3}}}},
		{`<text:box><text:p>a</text:p><text:list><text:list-header><text:p>b</text:p></text:list-header><text:list-item><text:h>c</text:h><text:list><text:list-item><text:p>d</text:p></text:list-item></text:list></text:list-item></text:list><text:other/></text:box>`,
			[]*model.Paragraph{{Runs: []*model.Run{{Text: "a"}}}, {Runs: []*model.Run{{Text: "b"}}}, {Runs: []*model.Run{{Text: "c"}}}, {Runs: []*model.Run{{Text: "d"}}, ListLevel: 1}}},
	} {
		x := xmlx.NewReader(strings.NewReader(`<r xmlns:text="` + NSText + `" xmlns:xlink="` + NSXLink + `" xmlns:office="` + NSOffice + `" xmlns:presentation="` + NSPresentation + `">` + test.xml + `</r>`))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		var sh model.Shape
		if err := x.Children(func(se xml.StartElement) error { return styles.ShapeText(x, &sh, se) }); err != nil {
			t.Fatal(err)
		}
		SettleText(sh.Paragraphs, nil, 0, nil)
		if !reflect.DeepEqual(sh.Paragraphs, test.want) {
			t.Errorf("%s reads as", test.xml)
			for _, p := range sh.Paragraphs {
				t.Errorf("%+v", *p)
			}
		}
	}

	// A text cut short is an error, in a paragraph or between them.
	for _, cut := range []string{`<text:p><text:span>a`, `<text:box><text:p>a`, `<text:box><text:list>`} {
		x := xmlx.NewReader(strings.NewReader(`<r xmlns:text="` + NSText + `">` + cut))
		if _, err := x.Root(); err != nil {
			t.Fatal(err)
		}
		if err := x.Children(func(se xml.StartElement) error { return styles.ShapeText(x, &model.Shape{}, se) }); err == nil {
			t.Errorf("%s reads without an error", cut)
		}
	}
}
