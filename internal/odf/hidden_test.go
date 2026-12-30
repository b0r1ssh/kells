package odf

import (
	"encoding/xml"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// TestIsHidden checks the attributes that hide a shape: that of OpenOffice,
// over that of ODF 1.4, on screen at least.
func TestIsHidden(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		openOffice, odf string
		want            bool
	}{
		{"", "", false}, {"none", "", true}, {"printer", "", true}, {"screen", "", false}, {"always", "", false},
		{"", "none", true}, {"", "printer", true}, {"", "always", false}, {"always", "none", false},
	} {
		var se xml.StartElement
		for _, a := range []struct{ space, value string }{{NSDrawOOo, tt.openOffice}, {NSDraw, tt.odf}} {
			if a.value != "" {
				se.Attr = append(se.Attr, xml.Attr{Name: xml.Name{Space: a.space, Local: "display"}, Value: a.value})
			}
		}
		if got := IsHidden(se); got != tt.want {
			t.Errorf("displayed %q, %q: hidden %v", tt.openOffice, tt.odf, got)
		}
	}
}

// TestHiddenStyles checks the styles of hidden text, of the marks of paragraphs
// and of what hides drawings: the same, each once.
func TestHiddenStyles(t *testing.T) {
	t.Parallel()

	on := model.Some(true)
	p := &model.Paragraph{HiddenMark: on, Runs: []*model.Run{{Text: "text", Format: model.RunFormat{Hidden: on}}, {Text: "shown", Format: model.RunFormat{Hidden: model.Some(false)}}}}
	s := NewStyles(nil, "Standard")
	if s.Hidden() != "" || s.Mark(p) != "" {
		t.Error("styles of hidden text before any is added")
	}
	s.Add(p)
	s.AddHidden()
	if s.Mark(p) != "T1" || s.Hidden() != "T1" || s.Mark(&model.Paragraph{}) != "" {
		t.Errorf("the mark of the style %q, hidden text of %q, another mark of %q", s.Mark(p), s.Hidden(), s.Mark(&model.Paragraph{}))
	}
	const want = `<style:style style:name="T1" style:family="text"><style:text-properties text:display="none"/></style:style>` +
		`<style:style style:name="T2" style:family="text"><style:text-properties text:display="true"/></style:style>`
	if got := xmlOf(t, func(x *xmlx.Writer) { s.WriteStyles(x) }); got != want {
		t.Errorf("the styles are\n%s\nwant\n%s", got, want)
	}
}

// TestHiddenTextBoxes checks the element of a text box: in a text document a
// frame, which nothing hides, is a custom shape once hidden.
func TestHiddenTextBoxes(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		hidden bool
		unit   float64
		want   string
	}{
		{false, TextUnit, `<draw:frame draw:style-name="gr1"`}, {true, TextUnit, `<draw:custom-shape draw:style-name="gr1" xmlns:drawooo="` + NSDrawOOo + `" drawooo:display="none"`},
		{false, DrawUnit, `<draw:frame draw:style-name="gr1"`}, {true, DrawUnit, `<draw:frame draw:style-name="gr1" xmlns:drawooo="` + NSDrawOOo + `" drawooo:display="none"`},
	} {
		sh := &model.Shape{Kind: model.TextBoxShape, Hidden: tt.hidden}
		got := xmlOf(t, func(x *xmlx.Writer) { WriteShape(x, sh, "gr1", func() {}, nil, true, tt.unit, nil, func() {}) })
		if len(got) < len(tt.want) || got[:len(tt.want)] != tt.want {
			t.Errorf("hidden %v, in units of %v:\n%s\nwant\n%s", tt.hidden, tt.unit, got, tt.want)
		}
	}
}
