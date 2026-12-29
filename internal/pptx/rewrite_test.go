package pptx

import (
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// The shapes of a master as PowerPoint writes them: a bar with what kells does not read,
// ink that it leaves out, two shapes in an element for newer programs, a group, and what
// ends the list.
const (
	barXML = `<p:sp><p:nvSpPr><p:cNvPr id="7" name="Bar"><a:extLst><a:ext uri="{1}"><a16:creationId xmlns:a16="urn:a16" id="{2}"/></a:ext></a:extLst></p:cNvPr><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="457200"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr></p:sp>`
	inkXML    = `<p:contentPart xmlns:p14="urn:p14" p14:bwMode="auto" r:id="rId77"/>`
	eitherXML = `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:p99="urn:p99" Requires="p99"><p:new/></mc:Choice><mc:Fallback>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="20" name="Old 1"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="914400"/><a:ext cx="914400" cy="457200"/></a:xfrm><a:prstGeom prst="ellipse"/></p:spPr></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="21" name="Old 2"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="914400" y="914400"/><a:ext cx="914400" cy="457200"/></a:xfrm><a:prstGeom prst="diamond"/></p:spPr></p:sp>` +
		`</mc:Fallback></mc:AlternateContent>`
	groupXML = `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="30" name="Logo"/><p:cNvGrpSpPr/><p:nvPr userDrawn="1"/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="1000" y="2000"/><a:ext cx="4000" cy="2000"/><a:chOff x="0" y="0"/><a:chExt cx="2000" cy="1000"/></a:xfrm></p:grpSpPr>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="31" name="Dot"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="2000" cy="1000"/></a:xfrm><a:prstGeom prst="ellipse"/></p:spPr></p:sp></p:grpSp>`
	endXML = `<p:extLst><p:ext uri="{3}"/></p:extLst>`
)

// drawnDeck returns the parts of a presentation of one slide whose master has the shapes
// above, after its placeholders.
func drawnDeck(t *testing.T) map[string]string {
	t.Helper()

	p := &model.Presentation{}
	p.Slides = []*model.Slide{p.Layout(model.TitleLayout).NewSlide()}
	parts := partsOf(t, p)
	change(t, parts, masterName, "</p:spTree>", barXML+inkXML+eitherXML+groupXML+endXML+"</p:spTree>",
		"</p:sldMaster>", `<p:extLst><p:ext uri="{4}"/></p:extLst></p:sldMaster>`)
	change(t, parts, titleLayoutName, `<p:sldLayout `, `<p:sldLayout userDrawn="1" `, `<p:cNvPr id="2" name="Title 1"/>`, `<p:cNvPr id="2" name="Titre 1"/>`)
	return parts
}

// What changes of a master is the only part of its file that does.
func TestRewriteShapes(t *testing.T) {
	t.Parallel()

	const own = barXML + inkXML + eitherXML + groupXML + endXML
	red := model.Filling{HasFill: true, Fill: 0xFF0000}
	for _, c := range []struct {
		name string
		edit func(m *model.Master)
		// want are the shapes after the placeholders, "" for the same.
		want string
	}{
		{"nothing", func(*model.Master) {}, ""},
		{"a fill", func(m *model.Master) { m.Shapes[2].Filling = red },
			strings.Replace(own, `<a:schemeClr val="accent1"/>`, `<a:srgbClr val="FF0000"/>`, 1)},
		{"a shape removed", func(m *model.Master) { m.Shapes = slices.Delete(m.Shapes, 2, 3) }, inkXML + eitherXML + groupXML + endXML},
		{"the group removed", func(m *model.Master) { m.Shapes = m.Shapes[:5] }, barXML + inkXML + eitherXML + endXML},
		{"the bar in front", func(m *model.Master) { m.Shapes = append(slices.Delete(slices.Clone(m.Shapes), 2, 3), m.Shapes[2]) },
			eitherXML + groupXML + barXML + inkXML + endXML},
		{"one of the two shapes removed", func(m *model.Master) { m.Shapes = slices.Delete(m.Shapes, 3, 4) },
			barXML + inkXML + `<p:sp><p:nvSpPr><p:cNvPr id="21" name="Diamond 20"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>` + "…" + groupXML + endXML},
		{"one of the two shapes changed", func(m *model.Master) { m.Shapes[4].Filling = red },
			barXML + inkXML + `<p:sp><p:nvSpPr><p:cNvPr id="20" name=` + "…" + `<p:sp><p:nvSpPr><p:cNvPr id="21" name=` + "…" + `<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>` + "…" + groupXML + endXML},
		{"a shape of the group", func(m *model.Master) { m.Shapes[5].Shapes[0].Filling = red },
			barXML + inkXML + eitherXML + `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="30" name="Group 29"/>` + "…" + `<p:cNvPr id="31" name="Oval 30"/>` + "…" + `<a:srgbClr val="FF0000"/>` + "…" + `</p:grpSp>` + endXML},
		{"the group moved", func(m *model.Master) { m.Shapes[5].Frame.X += 500 },
			strings.Replace(own, `<a:off x="1000" y="2000"/>`, `<a:off x="1500" y="2000"/>`, 1)},
		{"the group resized", func(m *model.Master) { m.Shapes[5].Frame.Width *= 2 },
			barXML + inkXML + eitherXML + `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="30" name="Group 29"/>` + "…" + `<a:ext cx="8000" cy="2000"/>` + "…" + `</p:grpSp>` + endXML},
		{"a new shape", func(m *model.Master) {
			m.Shapes = append(m.Shapes, &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: 5, Height: 5}, Filling: red})
		}, barXML + inkXML + eitherXML + groupXML + `<p:sp><p:nvSpPr><p:cNvPr id="32" name="Rectangle 31"/>` + "…" + `</p:sp>` + endXML},
	} {
		parts := drawnDeck(t)
		p := presentationOf(t, parts)
		m := p.Masters[0]
		if len(m.Shapes) != 6 {
			t.Fatalf("the master has %d shapes", len(m.Shapes))
		}
		c.edit(m)
		got := partsOf(t, p)
		if c.want == "" {
			if got[masterName] != parts[masterName] {
				t.Errorf("%s: the master is written\n%s", c.name, got[masterName])
			}
			continue
		}
		before, _, _ := strings.Cut(parts[masterName], barXML)
		_, after, _ := strings.Cut(parts[masterName], endXML)
		tree, ok := strings.CutPrefix(got[masterName], before)
		tree, ended := strings.CutSuffix(tree, after)
		if !ok || !ended {
			t.Errorf("%s: the rest of the master changes:\n%s", c.name, got[masterName])
			continue
		}
		// The texts between … are there in order, the first and the last at the ends.
		rest, pieces := tree, strings.Split(c.want, "…")
		for i, piece := range pieces {
			at := strings.Index(rest, piece)
			if at < 0 || i == 0 && at != 0 || i == len(pieces)-1 && len(pieces) == 1 && rest != piece {
				t.Errorf("%s: the shapes are written\n%s\nwant\n%s", c.name, tree, c.want)
				break
			}
			rest = rest[at+len(piece):]
			if i == len(pieces)-1 && rest != "" {
				t.Errorf("%s: after the shapes comes\n%s", c.name, rest)
			}
		}
		if again := presentationOf(t, got).Masters[0]; len(again.Shapes) != len(m.Shapes) {
			t.Errorf("%s: %d shapes are read again of %d", c.name, len(again.Shapes), len(m.Shapes))
		}
	}
}

// The look and the text of a placeholder, the background, the name and the styles of a page
// change one by one too.
func TestRewritePlaceholders(t *testing.T) {
	t.Parallel()

	const notes = `<p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg>`
	for _, c := range []struct {
		name, part string
		edit       func(m *model.Master, l *model.Layout)
		old, now   string
	}{
		{"the place of a title", titleLayoutName, func(_ *model.Master, l *model.Layout) { l.Shapes[0].Frame.X = 5 }, `<a:off x="1524000" y="1122363"/>`, `<a:off x="5" y="1122363"/>`},
		{"the fill of a title", titleLayoutName, func(_ *model.Master, l *model.Layout) {
			l.Shapes[0].Filling = model.Filling{HasFill: true, Fill: 0xFF0000}
		},
			`<a:ext cx="9144000" cy="2387600"/></a:xfrm>`, `<a:ext cx="9144000" cy="2387600"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>`},
		{"the size of a title", titleLayoutName, func(_ *model.Master, l *model.Layout) {
			l.Shapes[0].Levels[0].Run.Size = model.Some[int64](50 * model.Point)
		}, `<a:defRPr sz="6000"/>`, `<a:defRPr sz="5000"/>`},
		{"the name of a layout", titleLayoutName, func(_ *model.Master, l *model.Layout) { l.Name = "First" }, `<p:cSld name="Title Slide">`, `<p:cSld name="First">`},
		{"the shapes hidden", titleLayoutName, func(_ *model.Master, l *model.Layout) { l.HideMasterShapes = true }, ` type="title" preserve="1">`, ` type="title" preserve="1" showMasterSp="0">`},
		{"another kind", contentLayoutName, func(m *model.Master, _ *model.Layout) { m.Layouts[1].Kind = model.OtherLayout }, ` type="obj" preserve="1">`, ` preserve="1">`},
		{"the background of the master", masterName, func(m *model.Master, _ *model.Layout) { m.Background = model.Filling{HasFill: true, Fill: 0x00FF00} },
			notes, `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="00FF00"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`},
		{"the titles of the master", masterName, func(m *model.Master, _ *model.Layout) { m.Titles[0].Run.Size = model.Some[int64](40 * model.Point) }, `sz="4400"`, `sz="4000"`},
	} {
		parts := drawnDeck(t)
		p := presentationOf(t, parts)
		m := p.Masters[0]
		c.edit(m, m.Layouts[0])
		got := partsOf(t, p)
		if n := strings.Count(parts[c.part], c.old); n != 1 {
			t.Fatalf("%s: %d times %s in\n%s", c.name, n, c.old, parts[c.part])
		}
		for name := range got {
			want := parts[name]
			if name == c.part {
				want = strings.Replace(want, c.old, c.now, 1)
			}
			if got[name] != want && (name == c.part || strings.HasPrefix(name, "ppt/slideMasters/") || strings.HasPrefix(name, "ppt/slideLayouts/")) {
				t.Errorf("%s: %s is written\n%s\nwant\n%s", c.name, name, got[name], want)
			}
		}
	}
}

// A part whose names of elements kells cannot write among is written whole.
func TestRewriteOtherPrefixes(t *testing.T) {
	t.Parallel()

	parts := drawnDeck(t)
	other := strings.NewReplacer("<a:", "<d:", "</a:", "</d:", "xmlns:a=", `xmlns:a="urn:other" xmlns:d=`)
	parts[titleLayoutName] = other.Replace(parts[titleLayoutName])
	p := presentationOf(t, parts)
	if got := partsOf(t, p); got[titleLayoutName] != parts[titleLayoutName] {
		t.Errorf("a layout of other prefixes that does not change is written\n%s", got[titleLayoutName])
	}
	l := p.Masters[0].Layouts[0]
	l.Shapes[0].Frame.X = 5
	got := partsOf(t, p)
	holds(t, got, titleLayoutName, `<p:cSld name="Title Slide">`, `<a:off x="5" y="1122363"/>`, `</p:sldLayout>`)
	if again := presentationOf(t, got).Masters[0].Layouts[0]; again.Shapes[0].Frame != l.Shapes[0].Frame || len(again.Shapes) != 2 || again.Kind != model.TitleLayout {
		t.Errorf("the layout written whole is read as %+v", again)
	}
}
