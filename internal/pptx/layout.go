package pptx

import (
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	titleLayoutName   = "ppt/slideLayouts/slideLayout2.xml"
	contentLayoutName = "ppt/slideLayouts/slideLayout3.xml"

	// bodyLevel is a level of the content of slides, after its margin, as
	// PowerPoint writes it: Arial bullets, the body font of the theme.
	bodyLevel = ` indent="-228600" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:lnSpc><a:spcPct val="90000"/></a:lnSpc>`
	bullet    = `<a:buFont typeface="Arial" panose="020B0604020202020204"/><a:buChar char="&#8226;"/>`
	bodyFont  = `<a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr>`
	// otherLevel is a level of the other text, as PowerPoint writes it.
	otherLevel = ` algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1800" kern="1200">` + bodyFont

	// txStyles are the text styles of the master, those of PowerPoint: the
	// titles in the heading font of the theme, 44 points; the content in
	// its body font with bullets, 28 points at its first level down to 18;
	// the other text in the body font, 18 points.
	txStyles = `<p:txStyles><p:titleStyle><a:lvl1pPr algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:lnSpc><a:spcPct val="90000"/></a:lnSpc>` +
		`<a:spcBef><a:spcPct val="0"/></a:spcBef><a:buNone/><a:defRPr sz="4400" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill>` +
		`<a:latin typeface="+mj-lt"/><a:ea typeface="+mj-ea"/><a:cs typeface="+mj-cs"/></a:defRPr></a:lvl1pPr></p:titleStyle><p:bodyStyle>` +
		`<a:lvl1pPr marL="228600"` + bodyLevel + `<a:spcBef><a:spcPts val="1000"/></a:spcBef>` + bullet + `<a:defRPr sz="2800" kern="1200">` + bodyFont + `</a:lvl1pPr>` +
		`<a:lvl2pPr marL="685800"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="2400" kern="1200">` + bodyFont + `</a:lvl2pPr>` +
		`<a:lvl3pPr marL="1143000"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="2000" kern="1200">` + bodyFont + `</a:lvl3pPr>` +
		`<a:lvl4pPr marL="1600200"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl4pPr>` +
		`<a:lvl5pPr marL="2057400"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl5pPr>` +
		`<a:lvl6pPr marL="2514600"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl6pPr>` +
		`<a:lvl7pPr marL="2971800"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl7pPr>` +
		`<a:lvl8pPr marL="3429000"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl8pPr>` +
		`<a:lvl9pPr marL="3886200"` + bodyLevel + `<a:spcBef><a:spcPts val="500"/></a:spcBef>` + bullet + `<a:defRPr sz="1800" kern="1200">` + bodyFont + `</a:lvl9pPr>` +
		`</p:bodyStyle><p:otherStyle><a:defPPr><a:defRPr lang="en-US"/></a:defPPr>` +
		`<a:lvl1pPr marL="0"` + otherLevel + `</a:lvl1pPr><a:lvl2pPr marL="457200"` + otherLevel + `</a:lvl2pPr><a:lvl3pPr marL="914400"` + otherLevel + `</a:lvl3pPr>` +
		`<a:lvl4pPr marL="1371600"` + otherLevel + `</a:lvl4pPr><a:lvl5pPr marL="1828800"` + otherLevel + `</a:lvl5pPr><a:lvl6pPr marL="2286000"` + otherLevel + `</a:lvl6pPr>` +
		`<a:lvl7pPr marL="2743200"` + otherLevel + `</a:lvl7pPr><a:lvl8pPr marL="3200400"` + otherLevel + `</a:lvl8pPr><a:lvl9pPr marL="3657600"` + otherLevel + `</a:lvl9pPr>` +
		`</p:otherStyle></p:txStyles>`

	// placeholderBody is the text body of a placeholder of the master: its
	// insets, its text fitting it.
	placeholderBody = `<a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0"`
)

// layoutNames are the parts of the layouts.
var layoutNames = [...]string{model.BlankLayout: layoutName, model.TitleLayout: titleLayoutName, model.TitleContentLayout: contentLayoutName}

// writeFrame writes a:xfrm of r.
func writeFrame(x *xmlx.Writer, r model.Rect) {
	x.Start("a:xfrm")
	x.Start("a:off")
	x.AttrInt("x", r.X)
	x.AttrInt("y", r.Y)
	x.End()
	x.Start("a:ext")
	x.AttrInt("cx", r.Width)
	x.AttrInt("cy", r.Height)
	x.End()
	x.End()
}

// writeMaster writes the slide master: its white background, the
// placeholders of the title and of the content, its three layouts, then
// its text styles.
func writeMaster(x *xmlx.Writer, p *model.Presentation) {
	x.Raw(`<p:sldMaster` + namespaces + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr>`)
	writeFrame(x, p.PlaceholderFrame(model.TitleContentLayout, model.TitlePlaceholder))
	x.Raw(`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody>` + placeholderBody + ` anchor="ctr"><a:normAutofit/></a:bodyPr><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Text Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr>`)
	writeFrame(x, p.PlaceholderFrame(model.TitleContentLayout, model.ContentPlaceholder))
	x.Raw(`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody>` + placeholderBody + `><a:normAutofit/></a:bodyPr><a:lstStyle/><a:p><a:pPr lvl="0"/><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
		`</p:spTree></p:cSld>` +
		`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
		`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/><p:sldLayoutId id="2147483651" r:id="rId3"/></p:sldLayoutIdLst>` +
		txStyles + `</p:sldMaster>`)
}

// writeTitleLayout writes the title layout: a title centered above the
// middle of the slide, 60 points, and a subtitle centered below it, 24
// points without bullet, as PowerPoint lays them out.
func writeTitleLayout(x *xmlx.Writer, p *model.Presentation) {
	x.Raw(`<p:sldLayout` + namespaces + ` type="title" preserve="1"><p:cSld name="Title Slide"><p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr><p:spPr>`)
	writeFrame(x, p.PlaceholderFrame(model.TitleLayout, model.TitlePlaceholder))
	x.Raw(`</p:spPr><p:txBody><a:bodyPr anchor="b"/><a:lstStyle><a:lvl1pPr algn="ctr"><a:defRPr sz="6000"/></a:lvl1pPr></a:lstStyle><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Subtitle 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="subTitle" idx="1"/></p:nvPr></p:nvSpPr><p:spPr>`)
	writeFrame(x, p.PlaceholderFrame(model.TitleLayout, model.SubtitlePlaceholder))
	x.Raw(`</p:spPr><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr marL="0" indent="0" algn="ctr"><a:buNone/><a:defRPr sz="2400"/></a:lvl1pPr></a:lstStyle>` +
		`<a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
}

// contentLayoutXML is the title and content layout: the title and the
// content of the master, where it puts them.
const contentLayoutXML = xmlx.Declaration + `<p:sldLayout` + namespaces + ` type="obj" preserve="1"><p:cSld name="Title and Content"><p:spTree>` +
	`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
	`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/>` +
	`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
	`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Content Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph idx="1"/></p:nvPr></p:nvSpPr><p:spPr/>` +
	`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:pPr lvl="0"/><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>` +
	`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`

// theme returns the theme of p: that of kells with the fonts of p.
func theme(p *model.Presentation) string {
	heading, body := p.ThemeFonts()
	return strings.Replace(strings.Replace(themeXML,
		`<a:majorFont><a:latin typeface="Calibri Light"/>`, `<a:majorFont><a:latin typeface="`+escapeAttr(heading)+`"/>`, 1),
		`<a:minorFont><a:latin typeface="Calibri"/>`, `<a:minorFont><a:latin typeface="`+escapeAttr(body)+`"/>`, 1)
}

// escapeAttr escapes s for an attribute value between double quotes.
func escapeAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// placeholderNames are the names PowerPoint gives placeholders, before
// their number.
var placeholderNames = [...]string{model.TitlePlaceholder: "Title", model.SubtitlePlaceholder: "Subtitle", model.ContentPlaceholder: "Content Placeholder"}

// writePlaceholder writes the placeholder sh of a slide of layout l, of
// shape ID id: its role, which gives it the formatting of the master, its
// frame, its fill and outline when it sets them, and its text.
func writePlaceholder(x *xmlx.Writer, sh *model.Shape, l model.Layout, id int, links map[string]string) {
	x.Start("p:sp")
	x.Start("p:nvSpPr")
	writeNonVisual(x, id, placeholderNames[sh.Placeholder]+" "+strconv.Itoa(id-1), sh.Alt)
	x.Raw(`<p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>`)
	x.Start("p:nvPr")
	x.Start("p:ph")
	switch sh.Placeholder {
	case model.TitlePlaceholder:
		if l == model.TitleLayout {
			x.Attr("type", "ctrTitle")
		} else {
			x.Attr("type", "title")
		}
	case model.SubtitlePlaceholder:
		x.Attr("type", "subTitle")
		x.Attr("idx", "1")
	default:
		x.Attr("idx", "1")
	}
	x.End()
	x.End()
	x.End()
	x.Start("p:spPr")
	writeFrame(x, sh.Frame)
	if sh.HasFill {
		solidFill(x, "a:solidFill", sh.Fill)
	}
	if sh.HasLine {
		x.Start("a:ln")
		x.AttrInt("w", sh.LineWidth)
		solidFill(x, "a:solidFill", sh.Line)
		x.End()
	}
	x.End()
	x.Raw(`<p:txBody><a:bodyPr/><a:lstStyle/>`)
	for _, p := range sh.Paragraphs {
		writeParagraph(x, p, links)
	}
	if len(sh.Paragraphs) == 0 {
		x.Raw(`<a:p><a:endParaRPr lang="en-US"/></a:p>`)
	}
	x.Raw(`</p:txBody>`)
	x.End()
}
