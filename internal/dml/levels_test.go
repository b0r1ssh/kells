package dml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// inside calls fn with a reader in the element s, whose prefixes are those of OOXML, and its
// start tag.
func inside(t *testing.T, s string, fn func(x *xmlx.Reader, se xml.StartElement) error) {
	t.Helper()
	x := xmlx.NewReader(strings.NewReader(`<root xmlns:a="` + opc.NSDrawing + `" xmlns:r="` + opc.NSRelationship + `">` + s + `</root>`))
	if _, err := x.Root(); err != nil {
		t.Fatal(err)
	}
	if err := x.Children(func(se xml.StartElement) error { return fn(x, se) }); err != nil {
		t.Fatal(err)
	}
}

// outOf returns what write writes.
func outOf(t *testing.T, write func(x *xmlx.Writer)) string {
	t.Helper()
	var b strings.Builder
	x := xmlx.NewWriter(&b)
	write(x)
	if err := x.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// picturesOf returns the pictures of a part of the relationship rId1 to one, and that one.
func picturesOf(t *testing.T) (Pictures, *model.Picture) {
	t.Helper()
	var data, b bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(&b)
	w, err := z.Create("ppt/media/image1.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	pics := Pictures{Zip: zr, Rels: map[string]opc.Rel{"rId1": {ID: "rId1", Target: "ppt/media/image1.png"}}, Seen: map[string]*model.Picture{}}
	return pics, pics.Picture("rId1")
}

// A level says what its elements say, its label whole: what it changes of the label of the
// level it adds to, with the rest of that one.
func TestReadLevels(t *testing.T) {
	t.Parallel()

	pics, pic := picturesOf(t)
	tr := TextReader{Theme: NewTheme(), Pictures: pics}
	dash := model.ListLevel{Style: model.NumBullet, Text: "-", Font: "Arial"}
	base := model.TextLevels{{Label: model.Some(dash), Run: model.RunFormat{Size: model.Some[int64](20 * model.Point)}}}
	label := func(change func(l *model.ListLevel)) model.TextLevel {
		l := dash
		change(&l)
		return model.TextLevel{Label: model.Some(l)}
	}
	for _, c := range []struct {
		name, level string
		want        model.TextLevel
	}{
		{"nothing", ``, model.TextLevel{}},
		{"a bullet", `<a:buChar char="•"/>`, label(func(l *model.ListLevel) { l.Text = "•" })},
		{"a font", `<a:buFont typeface="Calibri"/>`, label(func(l *model.ListLevel) { l.Font = "Calibri" })},
		{"the font of the text", `<a:buFontTx/>`, label(func(l *model.ListLevel) { l.Font = "" })},
		{"a symbol", `<a:buFont typeface="Wingdings" charset="2"/><a:buChar char="§"/>`, label(func(l *model.ListLevel) { l.Font, l.Text = "Wingdings", "\uF0A7" })},
		{"a symbol by its character set", `<a:buFont typeface="Marks" charset="2"/><a:buChar char="l"/>`, label(func(l *model.ListLevel) { l.Font, l.Text = "Marks", "\uF06C" })},
		{"a size", `<a:buSzPct val="70000"/>`, label(func(l *model.ListLevel) { l.Size = 70 })},
		{"a size of Strict files", `<a:buSzPct val="150%"/>`, label(func(l *model.ListLevel) { l.Size = 150 })},
		{"a size too large", `<a:buSzPct val="900000"/>`, label(func(l *model.ListLevel) { l.Size = 400 })},
		{"the size of the text", `<a:buSzPct val="100000"/>`, model.TextLevel{Label: model.Some(dash)}},
		{"no size", `<a:buSzPct val="x"/>`, model.TextLevel{}},
		{"the size told to be that of the text", `<a:buSzTx/>`, model.TextLevel{Label: model.Some(dash)}},
		{"a color", `<a:buClr><a:srgbClr val="FF0000"/></a:buClr>`, label(func(l *model.ListLevel) { l.Color = model.Some[model.Color](0xFF0000) })},
		{"the color of the text", `<a:buClrTx/>`, model.TextLevel{Label: model.Some(dash)}},
		{"a number", `<a:buAutoNum type="romanUcParenR" startAt="4"/>`, label(func(l *model.ListLevel) { l.Style, l.Text, l.Start = model.NumUpperRoman, "%1)", 4 })},
		{"a picture", `<a:buBlip><a:blip r:embed="rId1"/></a:buBlip>`, label(func(l *model.ListLevel) { l.Text, l.Picture = "•", pic })},
		{"no picture", `<a:buBlip><a:blip r:embed="rId9"/></a:buBlip>`, model.TextLevel{}},
		{"no bullet", `<a:buNone/>`, model.TextLevel{Label: model.Some(model.ListLevel{Style: model.NoLabel})}},
		{"a bullet without a character", `<a:buChar char=""/>`, model.TextLevel{}},
		{"a spacing without a length", `<a:spcBef><a:spcPts val="x"/></a:spcBef>`, model.TextLevel{}},
		{"spacings", `<a:lnSpc><a:spcPct val="90000"/></a:lnSpc><a:spcBef><a:spcPct val="20000"/></a:spcBef><a:spcAft><a:spcPts val="600"/></a:spcAft>`,
			model.TextLevel{Paragraph: model.ParagraphFormat{LineSpacing: model.Some(model.LineSpacing{Multiple: 0.9}),
				SpaceBefore: model.Some[int64](480 * model.HundredthPoint), SpaceAfter: model.Some[int64](6 * model.Point)}}},
		{"spacings of its own size", `<a:lnSpc><a:spcPts val="1200"/></a:lnSpc><a:spcBef><a:spcPts val="300"/></a:spcBef><a:spcAft><a:spcPct val="50000"/></a:spcAft><a:defRPr sz="1000" b="1"/>`,
			model.TextLevel{Paragraph: model.ParagraphFormat{LineSpacing: model.Some(model.LineSpacing{Rule: model.LineExact, Height: 12 * model.Point}),
				SpaceBefore: model.Some[int64](3 * model.Point), SpaceAfter: model.Some[int64](6 * model.Point)},
				Run: model.RunFormat{Size: model.Some[int64](10 * model.Point), Bold: model.Some(true)}}},
	} {
		var got model.TextLevels
		inside(t, `<a:lstStyle><a:defPPr algn="r"/><a:lvl1pPr>`+c.level+`</a:lvl1pPr><a:lvl12pPr algn="r"/></a:lstStyle>`, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
			got, err = tr.ReadLevels(x, base)
			return err
		})
		if got.At(0) != c.want || len(got) > 1 {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}

	// The attributes, and a look without a label under it, which shows none.
	var got model.TextLevels
	inside(t, `<a:lstStyle><a:lvl2pPr marL="100" marR="50" indent="-20" algn="just" rtl="1"><a:buFont typeface="Arial"/><a:buSzPct val="50000"/></a:lvl2pPr></a:lstStyle>`,
		func(x *xmlx.Reader, _ xml.StartElement) (err error) {
			got, err = TextReader{Theme: NewTheme()}.ReadLevels(x, nil)
			return err
		})
	want := model.TextLevels{{}, {Paragraph: model.ParagraphFormat{Align: model.Some(model.AlignJustify), IndentLeft: model.Some[int64](100), IndentRight: model.Some[int64](50),
		FirstLine: model.Some[int64](-20), RightToLeft: model.Some(true)}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the levels are %+v", got)
	}
}

// The levels written are read back, a picture by its relationship, with what masters state
// besides.
func TestWriteLevels(t *testing.T) {
	t.Parallel()

	pics, pic := picturesOf(t)
	ls := model.TextLevels{
		{Paragraph: model.ParagraphFormat{Align: model.Some(model.AlignRight), IndentLeft: model.Some[int64](5)}, Run: model.RunFormat{Bold: model.Some(true), Font: "+mn-lt"},
			Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "•", Font: "Arial", Size: 80, Color: model.Some[model.Color](0xFF0000)})},
		{},
		{Label: model.Some(model.ListLevel{Style: model.NumLowerLetter, Text: "(%3)", Start: 3})},
		{Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "•", Picture: pic})},
		{Label: model.Some(model.ListLevel{Style: model.NoLabel})},
		{Label: model.Some(model.ListLevel{Style: model.NumBullet, Text: "\uF0A7", Font: "Wingdings"})},
	}
	rels := map[*model.Picture]string{pic: "rId1"}
	written := outOf(t, func(x *xmlx.Writer) { WriteLevels(x, "a:lstStyle", ls, false, rels) })
	var got model.TextLevels
	inside(t, written, func(x *xmlx.Reader, _ xml.StartElement) (err error) {
		got, err = TextReader{Theme: NewTheme(), Pictures: pics}.ReadLevels(x, nil)
		return err
	})
	if !reflect.DeepEqual(got, ls) {
		t.Errorf("read back, the levels are\n%+v\nnot\n%+v\n%s", got, ls, written)
	}
	if strings.Contains(written, "lvl2pPr") || strings.Contains(written, "defTabSz") || !strings.Contains(written, `<a:buClrTx/><a:buSzTx/><a:buFontTx/><a:buAutoNum type="alphaLcParenBoth" startAt="3"/>`) {
		t.Errorf("the levels are written\n%s", written)
	}
	master := outOf(t, func(x *xmlx.Writer) { WriteLevels(x, "p:bodyStyle", ls[:1], true, nil) })
	if !strings.HasPrefix(master, `<p:bodyStyle><a:lvl1pPr marL="5" algn="r" defTabSz="914400" eaLnBrk="1" latinLnBrk="0" hangingPunct="1">`) || !strings.Contains(master, `<a:defRPr kern="1200" b="1">`) {
		t.Errorf("the levels of a master are written\n%s", master)
	}

	// A picture without a relationship, and a bullet without a character, show a dot.
	for _, l := range []model.ListLevel{{Style: model.NumBullet, Text: "•", Picture: &model.Picture{}}, {Style: model.NumBullet}} {
		if s := outOf(t, func(x *xmlx.Writer) { writeLabel(x, l, rels) }); !strings.HasSuffix(s, `<a:buChar char="•"/>`) {
			t.Errorf("the label %+v is written %s", l, s)
		}
	}
}

// The numbers of DrawingML and those of the model, there and back.
func TestAutoNumber(t *testing.T) {
	t.Parallel()

	for typ, want := range map[string]model.ListLevel{
		"arabicPeriod": {Style: model.NumDecimal, Text: "%1."}, "arabicPlain": {Style: model.NumDecimal, Text: "%1"}, "alphaLcParenBoth": {Style: model.NumLowerLetter, Text: "(%1)"},
		"alphaUcParenR": {Style: model.NumUpperLetter, Text: "%1)"}, "romanLcPeriod": {Style: model.NumLowerRoman, Text: "%1."}, "romanUcParenBoth": {Style: model.NumUpperRoman, Text: "(%1)"},
	} {
		if style, text := AutoNumber(typ, 0); style != want.Style || text != want.Text {
			t.Errorf("%s counts %d %q", typ, style, text)
		}
		if got := autoNumberType(want); got != typ {
			t.Errorf("%+v is written %s, not %s", want, got, typ)
		}
	}
	for _, typ := range []string{"ea1JpnChsDbPeriod", "arabicDbPlain", ""} { // those kells does not know count 1., 2., 3.
		if style, text := AutoNumber(typ, 2); style != model.NumDecimal || text != "%3." {
			t.Errorf("%s counts %d %q", typ, style, text)
		}
	}
	for l, want := range map[model.ListLevel]string{
		{Style: model.NumDecimal, Text: "%1.%2."}: "arabicPeriod", {Style: model.NumLowerLetter, Text: "%1"}: "alphaLcPeriod", {Style: model.NumDecimal, Text: "- %1 -"}: "arabicPeriod",
	} {
		if got := autoNumberType(l); got != want {
			t.Errorf("%+v is written %s, not %s", l, got, want)
		}
	}
}
