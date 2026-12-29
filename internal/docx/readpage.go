package docx

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// headerRef is a header or footer that a section names.
type headerRef struct {
	kind   model.HeaderKind
	footer bool
	id     string
}

// headerKinds are the kinds of headers of the values of w:type.
var headerKinds = map[string]model.HeaderKind{"default": model.AllPages, "first": model.FirstPage, "even": model.EvenPages}

// readSection reads a w:sectPr into the page of the document: the size,
// margins and columns of the pages, the headers and footers it names, and
// whether the first page has its own. The last section read wins: kells
// keeps one page setup.
func (r *reader) readSection(x *xmlx.Reader) error {
	p := model.PageSetup{}
	var refs []headerRef
	titlePage := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("headerReference"), w("footerReference"):
			kind, ok := headerKinds[attr(se, "type")]
			if !ok {
				kind = model.AllPages
			}
			if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok {
				refs = append(refs, headerRef{kind: kind, footer: se.Name == w("footerReference"), id: id})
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
		}
		return nil
	})
	r.d.Page, r.refs, r.titlePage = p, refs, titlePage
	return err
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

// readHeadersFooters reads the headers and footers the section named,
// with the relationships of their parts: of the first page only when it
// has its own, of the even pages only when they have their own, as Word
// shows them.
func (r *reader) readHeadersFooters() error {
	mainRels := r.rels
	defer func() { r.rels = mainRels }()
	for _, ref := range r.refs {
		if ref.kind == model.FirstPage && !r.titlePage || ref.kind == model.EvenPages && !r.evenPages {
			continue
		}
		rel, root := mainRels[ref.id], "hdr"
		if ref.footer {
			root = "ftr"
		}
		if rel.External || r.zr.File(rel.Target) == nil {
			return fmt.Errorf("%w: a header or footer is missing", errs.ErrCorrupt)
		}
		rels, err := opc.ReadRels(r.zr, rel.Target)
		if err != nil {
			return err
		}
		r.setRels(rel.Target, rels)
		hf := &model.HeaderFooter{}
		if err := opc.ReadXMLRoot(r.zr, rel.Target, func(x *xmlx.Reader, se xml.StartElement) error {
			if err := xmlx.CheckRoot(se, w(root)); err != nil {
				return err
			}
			return r.readBlocks(x, &hf.Body)
		}); err != nil {
			return err
		}
		r.breaker.End(&hf.Body)
		hf.Body = trimHeaderFooter(dropSeparators(hf.Body))
		if ref.footer {
			r.d.Footers[ref.kind] = hf
		} else {
			r.d.Headers[ref.kind] = hf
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

// fieldKind returns the field of the code of a Word field, as " PAGE \*
// MERGEFORMAT ", and NoField for the others, whose results are read as
// text.
func fieldKind(code string) model.Field {
	f := strings.Fields(code)
	if len(f) == 0 {
		return model.NoField
	}
	switch strings.ToUpper(f[0]) {
	case "PAGE":
		return model.PageNumber
	case "NUMPAGES":
		return model.PageCount
	}
	return model.NoField
}

// field is the state of the complex field read in a paragraph: how deep
// fields nest, the code of the outermost read so far, and whether its
// result is skipped, the field standing for it.
type field struct {
	depth  int
	code   strings.Builder
	result bool
	kind   model.Field
	done   bool // the field run is added
}

// fieldChar reads a w:fldChar of the run format f into p: a field of kells
// stands for the result of the outermost one, added at its separator, or at
// its end when it has no result.
func (r *reader) fieldChar(se xml.StartElement, p *model.Paragraph, f model.RunFormat, style string) {
	fd := &r.field
	switch attr(se, "fldCharType") {
	case "begin":
		fd.depth++
		if fd.depth == 1 {
			fd.code.Reset()
			fd.result, fd.kind, fd.done = false, model.NoField, false
		}
	case "separate":
		if fd.depth == 1 {
			fd.result, fd.kind = true, fieldKind(fd.code.String())
			if fd.kind != model.NoField {
				p.Runs = append(p.Runs, model.Run{Field: fd.kind, Format: f, Style: style})
				fd.done = true
			}
		}
	case "end":
		if fd.depth == 1 {
			if k := fieldKind(fd.code.String()); k != model.NoField && !fd.done {
				p.Runs = append(p.Runs, model.Run{Field: k, Format: f, Style: style})
			}
			fd.result, fd.kind = false, model.NoField
		}
		fd.depth = max(fd.depth-1, 0)
	}
}

// skipping reports whether the text read is the result of a field of
// kells, which stands for it.
func (r *reader) skipping() bool {
	return r.field.depth > 0 && r.field.result && r.field.kind != model.NoField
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
