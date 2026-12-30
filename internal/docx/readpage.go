package docx

import (
	"cmp"
	"encoding/xml"
	"fmt"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// headerKinds are the kinds of headers of the values of w:type.
var headerKinds = map[string]model.HeaderKind{"default": model.AllPages, "first": model.FirstPage, "even": model.EvenPages}

// sectionBreaks are what a section starts on of the values of w:type: a new
// page unless it says otherwise.
var sectionBreaks = map[string]model.Break{"continuous": model.NoBreak, "nextColumn": model.ColumnBreak}

// readSection reads a w:sectPr into the page of the document: the size,
// margins and columns of the pages, the headers and footers it names, those
// it does not being those of the section before, and whether the first page
// has its own. The last section read wins: kells keeps one page setup, and
// what each section starts on.
func (r *reader) readSection(x *xmlx.Reader) error {
	p := model.PageSetup{}
	titlePage := false
	r.sectionBreak = model.PageBreak
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("headerReference"), w("footerReference"):
			kind, ok := headerKinds[attr(se, "type")]
			if !ok {
				kind = model.AllPages
			}
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && se.Name == w("headerReference") {
				r.headers[kind] = id
			} else if ok {
				r.footers[kind] = id
			}
		case w("pgSz"):
			wd, _ := number(se, "w")
			h, _ := number(se, "h")
			if wd > 0 && h > 0 {
				p.Width, p.Height = wd*model.Twip, h*model.Twip
			}
		case w("pgMar"):
			var m model.Margins
			for _, s := range []struct {
				v    *int64
				name string
			}{{&m.Top, "top"}, {&m.Right, "right"}, {&m.Bottom, "bottom"}, {&m.Left, "left"}} {
				v, _ := number(se, s.name)
				*s.v = max(v, 0) * model.Twip // a negative top or bottom keeps the text from moving: none
			}
			p.Margins = model.Some(m)
			if v, ok := number(se, "header"); ok {
				p.HeaderDistance = model.Some(max(v, 0) * model.Twip)
			}
			if v, ok := number(se, "footer"); ok {
				p.FooterDistance = model.Some(max(v, 0) * model.Twip)
			}
		case w("cols"):
			p.Columns = 1
			if v, ok := number(se, "num"); ok && v > 1 {
				p.Columns = int(min(v, 45))
			}
			if v, ok := number(se, "space"); ok {
				p.ColumnGap = model.Some(max(v, 0) * model.Twip)
			}
		case w("titlePg"):
			titlePage = on(se)
		case w("type"):
			if b, ok := sectionBreaks[attr(se, "val")]; ok {
				r.sectionBreak = b
			}
		}
		return nil
	})
	r.d.Page, r.titlePage = p, titlePage
	return err
}

// startSection makes the section read, which ends the blocks read, start on
// what it does, the first one where the text does, and the next one after
// blocks.
func (r *reader) startSection(blocks *[]model.Block) {
	if r.sectionAt > 0 && r.sectionBreak != model.NoBreak {
		model.StartAt(blocks, r.sectionAt, r.sectionBreak)
	}
	r.sectionAt = len(*blocks)
}

// readSettings reads settings.xml, the part called name: the hash of the
// password asked before the document is changed, and whether the even
// pages have their own headers and footers.
func (r *reader) readSettings(name string) error {
	return opc.ReadRaw(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) error {
		r.keptSettings = opc.NewFragments(root, ownNamespaces)
		err := x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case w("writeProtection"):
				r.d.ModifyPassword = nil
				if h := writeProtection(se); h != nil {
					r.d.ModifyPassword = []model.PasswordHash{*h}
				}
			case w("evenAndOddHeaders"):
				r.evenPages = on(se)
			case w(newTextStyle), w(newTableStyle):
				r.settingStyles[se.Name.Local] = attr(se, "val")
			case w(colorMapping):
				r.colorMap = readColorMapping(se)
				return r.keptSettings.Raw(x, colorMapping)
			default:
				if key := settingKey(se.Name); key != "" {
					return r.keptSettings.Raw(x, key)
				}
			}
			return nil
		})
		// The writer writes no relationship of the settings: the template
		// attached and the sources of a mail merge go.
		r.keptSettings.Settle(nil, nil)
		return err
	})
}

// writeProtection returns the hash of the password that the
// writeProtection element se gives, the way of Word or that of ISO/IEC
// 29500 Strict; nil for none.
func writeProtection(se xml.StartElement) *model.PasswordHash {
	get := func(local string) string { s, _ := xmlx.Attr(se, nsW, local); return s }
	if alg := get("algorithmName"); alg != "" {
		return opc.PasswordHash(alg, get("hashValue"), get("saltValue"), get("spinCount"))
	}
	return opc.PasswordHash(opc.HashOfSid(get("cryptAlgorithmSid")), get("hash"), get("salt"), get("cryptSpinCount"))
}

// readHeadersFooters reads the headers and footers of the last section, with
// the relationships of their parts: of the first page only when it has its
// own, of the even pages only when they have their own, as Word shows them,
// empty when the file has none for them.
func (r *reader) readHeadersFooters() error {
	mainRels := r.rels
	defer func() { r.rels = mainRels }()
	own := [model.HeaderKinds]bool{model.AllPages: true, model.FirstPage: r.titlePage, model.EvenPages: r.evenPages}
	for _, part := range []struct {
		root string
		ids  [model.HeaderKinds]string
		to   *[model.HeaderKinds]*model.HeaderFooter
	}{{"hdr", r.headers, &r.d.Headers}, {"ftr", r.footers, &r.d.Footers}} {
		for kind, id := range part.ids {
			if !own[kind] || id == "" {
				continue
			}
			rel := mainRels[id]
			if rel.External || r.zr.File(rel.Target) == nil {
				return fmt.Errorf("%w: a header or footer is missing", errs.ErrCorrupt)
			}
			rels, err := opc.ReadRels(r.zr, rel.Target)
			if err != nil {
				return err
			}
			r.setRels(rel.Target, rels)
			hf := &model.HeaderFooter{}
			if err := opc.ReadXMLRoot(r.zr, rel.Target, func(x *xmlx.Reader, root xml.StartElement) error {
				if err := xmlx.CheckRoot(root, w(part.root)); err != nil {
					return err
				}
				return r.readBlocks(x, &hf.Body)
			}); err != nil {
				return err
			}
			r.breaker.End(&hf.Body)
			hf.Body = trimHeaderFooter(dropSeparators(hf.Body))
			part.to[kind] = hf
		}
	}
	for kind, ok := range own {
		if ok {
			r.d.OwnHeaders(model.HeaderKind(kind))
		}
	}
	return nil
}

// trimHeaderFooter returns the blocks of a header or footer without the
// empty paragraph Word wants in one that holds nothing.
func trimHeaderFooter(blocks []model.Block) []model.Block {
	if len(blocks) == 1 {
		if p, ok := blocks[0].(*model.Paragraph); ok && isEmpty(p) {
			return nil
		}
	}
	return blocks
}

// fieldChar reads a w:fldChar of the run format f into p: a field of kells
// stands for the result of the outermost one, added at its separator, or at
// its end when it has no result.
func (r *reader) fieldChar(se xml.StartElement, p *model.Paragraph, f model.RunFormat, style, link string) {
	kind := model.NoField
	switch attr(se, "fldCharType") {
	case "begin":
		r.fields.Begin()
	case "separate":
		kind = r.fields.Separate()
	case "end":
		kind = r.fields.End()
	}
	if kind != model.NoField {
		p.Runs = append(p.Runs, &model.Run{Field: kind, Format: f, Style: style, Link: cmp.Or(r.fields.Link(), link)})
	}
}

// watermarkOf returns the text of the WordArt of a w:pict, that of a
// watermark, and whether it is one.
func watermarkOf(se xml.StartElement) (string, bool) {
	if se.Name != (xml.Name{Space: nsV, Local: "textpath"}) {
		return "", false
	}
	text, ok := xmlx.Attr(se, "", "string")
	return text, ok && text != ""
}
