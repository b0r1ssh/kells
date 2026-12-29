package pptx

import (
	"slices"
	"strconv"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	bodyFont = `<a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr>`
	// otherLevel is a level of the text of the shapes that are no placeholder, as
	// PowerPoint writes it: the body font of the theme, 18 points; and otherLevels
	// are all of them.
	otherLevel  = ` algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1800" kern="1200">` + bodyFont
	otherLevels = `<a:defPPr><a:defRPr lang="en-US"/></a:defPPr>` +
		`<a:lvl1pPr marL="0"` + otherLevel + `</a:lvl1pPr><a:lvl2pPr marL="457200"` + otherLevel + `</a:lvl2pPr><a:lvl3pPr marL="914400"` + otherLevel + `</a:lvl3pPr>` +
		`<a:lvl4pPr marL="1371600"` + otherLevel + `</a:lvl4pPr><a:lvl5pPr marL="1828800"` + otherLevel + `</a:lvl5pPr><a:lvl6pPr marL="2286000"` + otherLevel + `</a:lvl6pPr>` +
		`<a:lvl7pPr marL="2743200"` + otherLevel + `</a:lvl7pPr><a:lvl8pPr marL="3200400"` + otherLevel + `</a:lvl8pPr><a:lvl9pPr marL="3657600"` + otherLevel + `</a:lvl9pPr>`

	// defaultTextStyle is the style of the text of shapes and of tables that
	// sets none, for the presentation to have it too: Impress takes it there.
	defaultTextStyle = `<p:defaultTextStyle>` + otherLevels + `</p:defaultTextStyle>`
	otherStyle       = `<p:otherStyle>` + otherLevels + `</p:otherStyle>`
)

// layoutTypes are the types of the layouts of each kind, none for the others.
var layoutTypes = [...]string{model.BlankLayout: "blank", model.TitleLayout: "title", model.TitleContentLayout: "obj",
	model.TitleOnlyLayout: "titleOnly", model.SectionHeaderLayout: "secHead", model.TwoContentLayout: "twoObj", model.OtherLayout: ""}

// placeholderTypes are the types of the placeholders by their role, and
// placeholderNames the names PowerPoint gives them, before their number.
var (
	placeholderTypes = [...]string{model.TitlePlaceholder: "title", model.SubtitlePlaceholder: "subTitle", model.ContentPlaceholder: "", model.TextPlaceholder: "body",
		model.PicturePlaceholder: "pic", model.TablePlaceholder: "tbl", model.ChartPlaceholder: "chart", model.DiagramPlaceholder: "dgm", model.MediaPlaceholder: "media",
		model.DatePlaceholder: "dt", model.FooterPlaceholder: "ftr", model.NumberPlaceholder: "sldNum"}
	placeholderNames = [...]string{model.TitlePlaceholder: "Title", model.SubtitlePlaceholder: "Subtitle", model.ContentPlaceholder: "Content Placeholder",
		model.TextPlaceholder: "Text Placeholder", model.PicturePlaceholder: "Picture Placeholder", model.TablePlaceholder: "Table Placeholder",
		model.ChartPlaceholder: "Chart Placeholder", model.DiagramPlaceholder: "SmartArt Placeholder", model.MediaPlaceholder: "Media Placeholder",
		model.DatePlaceholder: "Date Placeholder", model.FooterPlaceholder: "Footer Placeholder", model.NumberPlaceholder: "Slide Number Placeholder"}
)

// startSheet starts the element of a slide, of a layout or of a master.
func startSheet(x *xmlx.Writer, element string) {
	x.Start(element)
	x.Attr("xmlns:a", opc.NSDrawing)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Attr("xmlns:p", nsP)
}

// writeContent writes p:cSld: the name of a page, its background, then its shapes, in
// the tree that holds them, whose own ID is 1.
func writeContent(x *xmlx.Writer, name string, pl *pageLinks) {
	shapes, background := pl.page.Drawn()
	x.Start("p:cSld")
	if name != "" {
		x.Attr("name", name)
	}
	if _, master := pl.page.(*model.Master); master && !background.HasFill {
		x.Raw(`<p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg>`) // that of the theme
	}
	writeBackground(x, background, pl.background)
	x.Raw(`<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`)
	writeShapes(x, *shapes, pl, 0)
	x.Raw(`</p:spTree>`)
	x.End()
}

// sheetRest is what a slide, a layout or a master has besides what its page tells.
type sheetRest struct {
	// colors is the map of the colors of a master, and what takes its place in
	// another page, nil for none.
	colors  dml.ColorMap
	layouts []layoutID // of a master
	first   bool       // for the first master of the presentation
}

// same reports whether r is s.
func (r sheetRest) same(s sheetRest) bool {
	return (r.colors == nil) == (s.colors == nil) && r.colors.Key() == s.colors.Key() && slices.Equal(r.layouts, s.layouts) && r.first == s.first
}

// writeSheet writes the slide, the layout or the master of pl, with rest.
func writeSheet(x *xmlx.Writer, pl *pageLinks, rest sheetRest) {
	switch page := pl.page.(type) {
	case *model.Master:
		writeMaster(x, page, pl, rest)
	case *model.Layout:
		writeLayout(x, page, pl, rest.colors)
	case *model.Slide:
		writeSlide(x, page, pl, rest.colors)
	}
}

// writeMaster writes the slide master m: its shapes, the map of its colors, its
// layouts, then its text styles. PowerPoint keeps one that is not the first of the
// presentation without slides too.
func writeMaster(x *xmlx.Writer, m *model.Master, pl *pageLinks, rest sheetRest) {
	startSheet(x, "p:sldMaster")
	if !rest.first {
		x.Attr("preserve", "1")
	}
	writeContent(x, "", pl)
	rest.colors.Write(x, "p:clrMap")
	x.Start("p:sldLayoutIdLst")
	for _, l := range rest.layouts {
		x.Start("p:sldLayoutId")
		x.AttrInt("id", l.id)
		x.Attr("r:id", l.rel)
		x.End()
	}
	x.End()
	x.Start("p:txStyles")
	dml.WriteLevels(x, "p:titleStyle", m.Titles, true, pl.text.Bullets)
	dml.WriteLevels(x, "p:bodyStyle", m.Content, true, pl.text.Bullets)
	x.Raw(otherStyle)
	x.End()
	x.End()
}

// writeLayout writes the layout l, of the color map colors in place of that of its
// master, nil for the same.
func writeLayout(x *xmlx.Writer, l *model.Layout, pl *pageLinks, colors dml.ColorMap) {
	startSheet(x, "p:sldLayout")
	if l.HideMasterShapes {
		x.Attr("showMasterSp", "0")
	}
	if typ := layoutTypes[l.Kind]; typ != "" {
		x.Attr("type", typ)
	}
	x.Attr("preserve", "1")
	writeContent(x, l.Name, pl)
	writeColorMap(x, colors)
	x.End()
}

// writeColorMap writes p:clrMapOvr: colors in place of the color map of the master, or
// that one for nil.
func writeColorMap(x *xmlx.Writer, colors dml.ColorMap) {
	x.Start("p:clrMapOvr")
	if colors == nil {
		x.Raw(`<a:masterClrMapping/>`)
	} else {
		colors.Write(x, "a:overrideClrMapping")
	}
	x.End()
}

// writeRole writes p:nvPr: the role of sh, when it is a placeholder of the page of pl,
// and its index.
func writeRole(x *xmlx.Writer, sh *model.Shape, pl *pageLinks) {
	x.Start("p:nvPr")
	defer x.End()
	if sh.Placeholder == model.NoPlaceholder {
		return
	}
	typ := placeholderTypes[sh.Placeholder]
	centered, onLayout := pl.centered, false
	switch page := pl.page.(type) {
	case *model.Layout:
		centered, onLayout = page.Kind == model.TitleLayout, true
	case *model.Master:
		if sh.Placeholder == model.ContentPlaceholder {
			typ = "body"
		}
	}
	if sh.Placeholder == model.TitlePlaceholder && centered {
		typ = "ctrTitle"
	}
	x.Start("p:ph")
	if typ != "" {
		x.Attr("type", typ)
	}
	if sh.Index > 0 {
		x.AttrInt("idx", int64(sh.Index))
	}
	if onLayout && len(sh.Paragraphs) > 0 && !sh.Placeholder.Footer() {
		x.Attr("hasCustomPrompt", "1") // the text slides show in place of that of PowerPoint
	}
	x.End()
}

// writePlaceholder writes the placeholder sh, of shape ID id: its role, which gives it
// the formatting of the placeholder it takes after; its place, unless it is that of
// that one; what it sets of its look and of the formats of its text; and its text.
func writePlaceholder(x *xmlx.Writer, sh *model.Shape, id int, pl *pageLinks) {
	name := placeholderNames[sh.Placeholder]
	_, master := pl.page.(*model.Master)
	if master {
		switch sh.Placeholder {
		case model.TitlePlaceholder:
			name = "Title Placeholder"
		case model.ContentPlaceholder:
			name = placeholderNames[model.TextPlaceholder]
		}
	}
	x.Start("p:sp")
	x.Start("p:nvSpPr")
	writeNonVisual(x, id, name+" "+strconv.Itoa(id-1), sh, pl)
	x.Raw(`<p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>`)
	writeRole(x, sh, pl)
	x.End()
	x.Start("p:spPr")
	if pl.placed[sh] {
		dml.WriteFrame(x, sh)
	}
	if master || sh.Geometry.Preset != "" || sh.Geometry.Path != nil {
		drawn := *sh
		drawn.Kind = model.DrawnShape
		dml.WriteGeometry(x, &drawn)
	}
	if sh.HasFill || sh.Clears&model.ClearsFill != 0 {
		dml.WriteFill(x, &sh.Filling, pl.fills[sh])
	}
	if sh.HasLine || sh.Clears&model.ClearsLine != 0 {
		dml.WriteOutline(x, sh)
	}
	if sh.Effects == (model.Effects{}) && sh.Clears&model.ClearsEffects != 0 {
		x.Raw(`<a:effectLst/>`)
	}
	dml.WriteEffects(x, &sh.Effects)
	x.End()
	x.Start("p:txBody")
	dml.WriteBodyProperties(x, "a:bodyPr", sh)
	dml.WriteLevels(x, "a:lstStyle", sh.Levels, false, pl.text.Bullets)
	ps := sh.Paragraphs
	if _, slide := pl.page.(*model.Slide); !slide && len(ps) == 0 {
		ps = promptsOf(sh.Placeholder)
	}
	for _, p := range ps {
		dml.WriteParagraph(x, p, pl.text)
	}
	if len(ps) == 0 {
		x.Raw(`<a:p><a:endParaRPr lang="en-US"/></a:p>`)
	}
	x.End()
	x.End()
}

// promptsOf returns the text that PowerPoint writes in the placeholders of role of its
// masters and of its layouts, to show the format of each level where people change it:
// none for those of an object or of the footer.
func promptsOf(role model.Placeholder) []*model.Paragraph {
	levels := 0
	switch role {
	case model.TitlePlaceholder, model.SubtitlePlaceholder, model.TextPlaceholder:
		levels = 1
	case model.ContentPlaceholder:
		levels = 5
	}
	ps := make([]*model.Paragraph, levels)
	for i := range ps {
		ps[i] = &model.Paragraph{ListLevel: i, Runs: []*model.Run{{Text: role.Prompt(i), Format: model.RunFormat{Language: "en-US"}}}}
	}
	return ps
}

// writeBackground writes the background f of a page, when it has its own: its fill, its
// picture that of the relationship rel.
func writeBackground(x *xmlx.Writer, f *model.Filling, rel string) {
	if !f.HasFill || f.FillPicture != nil && rel == "" {
		return
	}
	x.Start("p:bg")
	x.Start("p:bgPr")
	dml.WriteFill(x, f, rel)
	x.Raw(`<a:effectLst/>`)
	x.End()
	x.End()
}
