package docx

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsW10 = "urn:schemas-microsoft-com:office:word"

	typeHeader   = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
	typeFooter   = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
	typeSettings = "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"
	relHeader    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/header"
	relFooter    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer"
	relSettings  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings"

	// watermarkType is the shape type of the text of a watermark, as Word
	// writes it: WordArt of plain text, stretched over its shape.
	watermarkType = `<v:shapetype id="_x0000_t136" coordsize="21600,21600" o:spt="136" adj="10800" path="m@7,l@8,m@5,21600l@6,21600e">` +
		`<v:formulas><v:f eqn="sum #0 0 10800"/><v:f eqn="prod #0 2 1"/><v:f eqn="sum 21600 0 @1"/><v:f eqn="sum 0 0 @2"/><v:f eqn="sum 21600 0 @3"/>` +
		`<v:f eqn="if @0 @3 0"/><v:f eqn="if @0 21600 @1"/><v:f eqn="if @0 0 @2"/><v:f eqn="if @0 @4 21600"/><v:f eqn="mid @5 @6"/><v:f eqn="mid @8 @5"/>` +
		`<v:f eqn="mid @7 @8"/><v:f eqn="mid @6 @7"/><v:f eqn="sum @6 0 @5"/></v:formulas>` +
		`<v:path textpathok="t" o:connecttype="custom" o:connectlocs="@9,0;@10,10800;@11,21600;@12,10800" o:connectangles="270,180,90,0"/>` +
		`<v:textpath on="t" fitshape="t"/><v:handles><v:h position="#0,bottomRight" xrange="6629,14971"/></v:handles>` +
		`<o:lock v:ext="edit" text="t" shapetype="t"/></v:shapetype>`
)

// headerTypes are the values of w:type of the kinds of headers.
var headerTypes = [...]string{model.AllPages: "default", model.FirstPage: "first", model.EvenPages: "even"}

// headerFooter is a header or a footer part: word/header1.xml...
type headerFooter struct {
	kind      model.HeaderKind
	footer    bool
	blocks    []model.Block
	name, id  string // its name in word/, and the ID of its relationship
	links     links
	watermark bool // it holds the watermark of the document
}

// headersFooters are the header and footer parts of a document.
type headersFooters struct {
	list        []*headerFooter
	first, even bool // the first page, the even pages have their own
}

// headersFootersOf returns the header and footer parts of d, whose
// drawings dr numbers. The watermark goes in each header, as Word puts it,
// with a header made for it where the pages have none: on every page, and
// on the first page or the even pages when they have their own.
func headersFootersOf(d *model.Document, dr *drawings) *headersFooters {
	h := &headersFooters{first: d.HasHeaders(model.FirstPage), even: d.HasHeaders(model.EvenPages)}
	for _, footer := range []bool{false, true} {
		hfs, base := d.Headers, "header"
		if footer {
			hfs, base = d.Footers, "footer"
		}
		n := 0
		for kind, hf := range hfs {
			k := model.HeaderKind(kind)
			watermark := !footer && d.Watermark != "" && (k == model.AllPages || d.HasHeaders(k))
			if hf == nil && !watermark {
				continue
			}
			var blocks []model.Block
			if hf != nil {
				blocks = hf.Body
			}
			n++
			h.list = append(h.list, &headerFooter{
				kind: k, footer: footer, blocks: blocks, watermark: watermark,
				name: base + strconv.Itoa(n) + ".xml", id: "rId" + base + strconv.Itoa(n),
				links: linksOf(blocks, dr),
			})
		}
	}
	return h
}

// rels returns the relationships of the document to the header and footer
// parts, and to the settings that give the even pages their own.
func (h *headersFooters) rels() []opc.Rel {
	rels := make([]opc.Rel, 0, len(h.list)+1)
	for _, e := range h.list {
		typ := relHeader
		if e.footer {
			typ = relFooter
		}
		rels = append(rels, opc.Rel{ID: e.id, Type: typ, Target: e.name})
	}
	return rels
}

// parts returns the header and footer parts with their relationships, and
// the settings.
func (h *headersFooters) parts(d *model.Document, ids styleIDs, num *numbering) []opc.Part {
	parts := make([]opc.Part, 0, 2*len(h.list)+1)
	for i, e := range h.list {
		typ := typeHeader
		if e.footer {
			typ = typeFooter
		}
		name := "word/" + e.name
		parts = append(parts, opc.Part{Name: name, ContentType: typ, Write: opc.XML(func(x *xmlx.Writer) { e.write(x, d, ids, num, i+1) })})
		if len(e.links.rels) > 0 {
			parts = append(parts, opc.RelsPart(name, e.links.rels))
		}
	}
	return parts
}

// settings returns the settings part and its relationship, which every
// document has: without the compatibility of its settings, Word opens it
// in compatibility mode, as a document of Word 2007.
func settings(d *model.Document, ids styleIDs, even, newTheme bool) ([]opc.Rel, []opc.Part) {
	return []opc.Rel{{ID: "rIdSettings", Type: relSettings, Target: "settings.xml"}},
		[]opc.Part{{Name: "word/settings.xml", ContentType: typeSettings, Write: opc.XML(func(x *xmlx.Writer) { writeSettings(x, d, ids, even, newTheme) })}}
}

// writeSettings writes the settings of d: the hash of the password asked
// before it is changed, as Word writes it, when it has one; whether Word shows
// the background of the pages; whether the even pages have their own headers
// and footers, even; the map of the colors of the theme when the writer gives
// it a new one, newTheme; and between them, in the order of the schema, the
// settings kept of those read, but for the styles removed since, or the
// compatibility of a new document when it keeps none.
func writeSettings(x *xmlx.Writer, d *model.Document, ids styleIDs, even, newTheme bool) {
	h, kept := model.OfficeHash(d.ModifyPassword), fragmentsOf(d)
	_, own := kept[settingsPrefix+opc.NamespacesKey]
	x.Start("w:settings")
	x.Attr("xmlns:w", nsW)
	x.RawAttrs(string(kept[settingsPrefix+opc.NamespacesKey]))
	for _, name := range settingsOrder {
		switch {
		case name == "writeProtection" && h != nil:
			writeWriteProtection(x, h)
		case name == "displayBackgroundShape":
			if d.Background.HasFill {
				x.Start("w:displayBackgroundShape")
				x.End()
			}
		case name == "evenAndOddHeaders" && even:
			x.Start("w:evenAndOddHeaders")
			x.End()
		case name == newTextStyle || name == newTableStyle:
			styles := ids.text
			if name == newTableStyle {
				styles = ids.tables
			}
			if id := styles[strings.ToLower(string(kept[settingsPrefix+name]))]; id != "" {
				val(x, "w:"+name, id)
			}
		case name == "compat" && !own:
			writeCompat(x)
		case name == colorMapping && newTheme:
			x.Raw(newColorMapping)
		default:
			x.Raw(string(kept[settingsPrefix+name]))
		}
	}
	x.Raw(string(kept[settingsPrefix+othersKey]))
	x.End()
}

// newCompat is the compatibility of a new document, as Word 365 writes it
// ([MS-DOCX] 2.6.1): the layout of Word 2013 and later, mode 15, with the
// options of a document Word creates.
var newCompat = [...]struct{ name, val string }{
	{"compatibilityMode", "15"},
	{"overrideTableStyleFontSizeAndJustification", "1"},
	{"enableOpenTypeFeatures", "1"},
	{"doNotFlipMirrorIndents", "1"},
	{"differentiateMultirowTableHeaders", "1"},
	{"useWord2013TrackBottomHyphenation", "0"},
}

// writeCompat writes the compatibility of a new document.
func writeCompat(x *xmlx.Writer) {
	x.Start("w:compat")
	for _, s := range newCompat {
		x.Start("w:compatSetting")
		x.Attr("w:name", s.name)
		x.Attr("w:uri", "http://schemas.microsoft.com/office/word")
		x.Attr("w:val", s.val)
		x.End()
	}
	x.End()
}

// writeWriteProtection writes h, the hash of the password asked before the
// document is changed, as Word writes it.
func writeWriteProtection(x *xmlx.Writer, h *model.PasswordHash) {
	sid, provider := opc.CryptSid(h.Algorithm)
	x.Start("w:writeProtection")
	x.Attr("w:cryptProviderType", provider)
	x.Attr("w:cryptAlgorithmClass", "hash")
	x.Attr("w:cryptAlgorithmType", "typeAny")
	x.Attr("w:cryptAlgorithmSid", sid)
	x.AttrInt("w:cryptSpinCount", int64(h.Count))
	x.Attr("w:hash", base64.StdEncoding.EncodeToString(h.Hash))
	x.Attr("w:salt", base64.StdEncoding.EncodeToString(h.Salt))
	x.End()
}

// write writes the header or footer: its blocks, the watermark, numbered n,
// in its first paragraph, and a paragraph when it has none, which Word
// wants.
func (e *headerFooter) write(x *xmlx.Writer, d *model.Document, ids styleIDs, num *numbering, n int) {
	if e.footer {
		x.Start("w:ftr")
	} else {
		x.Start("w:hdr")
	}
	writeNamespaces(x, e.links)
	if e.watermark {
		x.Attr("xmlns:v", nsV)
		x.Attr("xmlns:o", nsO)
		x.Attr("xmlns:w10", nsW10)
	}
	// The watermark goes in the first paragraph, be it in a table, so as
	// not to make the header higher.
	var lead func()
	if e.watermark {
		lead = func() { writeWatermark(x, d, n) }
	}
	writeBlocks(x, e.blocks, ids.tables, func(p *model.Paragraph) {
		writeParagraph(x, p, e.links, ids, numPr{id: num.items[p], level: p.ListLevel}, lead)
		lead = nil
	})
	if lead != nil || len(e.blocks) == 0 {
		x.Start("w:p")
		if lead != nil {
			lead()
		}
		x.End()
	}
	x.End()
}

// writeWatermark writes the watermark of d, the n-th shape of its kind, as
// Word does: WordArt behind the text, turned 45 degrees up, in the middle
// of the text area, in silver at half opacity.
func writeWatermark(x *xmlx.Writer, d *model.Document, n int) {
	w, h := d.WatermarkSize()
	pt := func(emu int64) string { return model.FormatPoints(emu) + "pt" }
	x.Raw(`<w:r><w:rPr><w:noProof/></w:rPr><w:pict>` + watermarkType)
	x.Start("v:shape")
	x.Attr("id", "PowerPlusWaterMarkObject"+strconv.Itoa(n))
	x.Attr("o:spid", "_x0000_s"+strconv.Itoa(2048+n))
	x.Attr("type", "#_x0000_t136")
	x.Attr("style", "position:absolute;margin-left:0;margin-top:0;width:"+pt(w)+";height:"+pt(h)+
		";rotation:315;z-index:-251657216;mso-position-horizontal:center;mso-position-horizontal-relative:margin;"+
		"mso-position-vertical:center;mso-position-vertical-relative:margin")
	x.Attr("o:allowincell", "f")
	x.Attr("fillcolor", "silver")
	x.Attr("stroked", "f")
	x.Raw(`<v:fill opacity=".5"/>`)
	x.Start("v:textpath")
	x.Attr("style", `font-family:"Calibri";font-size:1pt`)
	x.Attr("string", d.Watermark)
	x.End()
	x.Raw(`<w10:wrap anchorx="margin" anchory="margin"/>`)
	x.End()
	x.Raw(`</w:pict></w:r>`)
}

// writeSection writes w:sectPr, the page setup of d: its headers and
// footers, the size and margins of its pages, its columns, and whether
// its first page has its own headers.
func writeSection(x *xmlx.Writer, d *model.Document, hfs *headersFooters) {
	p := d.Page.Resolved()
	m := p.Margins.Value
	x.Start("w:sectPr")
	for _, e := range hfs.list {
		if e.footer {
			x.Start("w:footerReference")
		} else {
			x.Start("w:headerReference")
		}
		x.Attr("w:type", headerTypes[e.kind])
		x.Attr("r:id", e.id)
		x.End()
	}
	x.Start("w:pgSz")
	x.Attr("w:w", twips(p.Width))
	x.Attr("w:h", twips(p.Height))
	if p.Width > p.Height {
		x.Attr("w:orient", "landscape")
	}
	x.End()
	x.Start("w:pgMar")
	x.Attr("w:top", twips(m.Top))
	x.Attr("w:right", twips(m.Right))
	x.Attr("w:bottom", twips(m.Bottom))
	x.Attr("w:left", twips(m.Left))
	x.Attr("w:header", twips(p.HeaderDistance.Value))
	x.Attr("w:footer", twips(p.FooterDistance.Value))
	x.Attr("w:gutter", "0")
	x.End()
	x.Start("w:cols")
	x.Attr("w:space", twips(p.ColumnGap.Value))
	if p.Columns > 1 {
		x.Attr("w:num", strconv.Itoa(p.Columns))
	}
	x.End()
	if hfs.first {
		x.Raw(`<w:titlePg/>`)
	}
	x.End()
}
