package odt

import (
	"encoding/xml"
	"errors"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// nsXML is the namespace of xml:id, as encoding/xml names it.
const nsXML = "http://www.w3.org/XML/1998/namespace"

// autoStyle is an automatic style of paragraphs or text: what it sets over
// the named style it inherits from.
type autoStyle struct {
	family, parent string
	para           model.ParagraphFormat
	text           model.RunFormat
}

// reader reads the parts of an odt file into a document.
type reader struct {
	zr    *zipx.Reader
	d     *model.Document
	theme model.Theme
	fonts map[string]string // the family of each font face, by its name
	auto  map[string]*autoStyle
	// listStyles gives the levels of each list style; lists the list of
	// each piece of list by its xml:id, and last the last list of each
	// list style, which a piece that continues the numbering continues.
	listStyles map[string]*model.List
	lists      map[string]*model.List
	last       map[string]*model.List
	// outline is the heading style of each outline level.
	outline map[int]string
	// index finds the styles of the document, those of the text of shapes.
	index model.StyleIndex
	// The automatic styles of tables, rows, columns, cells and frames.
	tables      map[string]tableStyle
	rowFills    map[string]model.Opt[model.Color]
	columns     map[string]int64 // the width of each column style, 0 for a relative one
	cells       map[string]*cellStyle
	graphics    *odf.GraphicStyles // of the drawings: named, automatic and default
	pageLayouts map[string]*pageLayout
	inHeader    bool // the text read is that of a header or a footer
	watermarked bool // the paragraph read holds the watermark
}

// tableStyle is what the style of a table sets: its table:align, and the
// fill behind its rows, which are behind their cells.
type tableStyle struct {
	align string
	fill  model.Opt[model.Color]
}

// cellStyle is what the style of a cell sets: its fill and borders, top,
// left, bottom and right.
type cellStyle struct {
	fill    model.Opt[model.Color]
	borders [4]model.Border
}

// Read reads the document of the package of src, an odt file: its
// properties, its styles, its lists, and the paragraphs of its body.
func (Codec) Read(src *codec.Source) (*model.Document, error) {
	zr := src.Zip
	r := &reader{
		zr: zr, d: &model.Document{}, theme: model.DefaultTheme, fonts: map[string]string{}, auto: map[string]*autoStyle{},
		listStyles: map[string]*model.List{}, lists: map[string]*model.List{}, last: map[string]*model.List{},
		outline: map[int]string{}, tables: map[string]tableStyle{}, rowFills: map[string]model.Opt[model.Color]{},
		columns: map[string]int64{}, cells: map[string]*cellStyle{}, graphics: odf.NewGraphicStyles(zr),
		pageLayouts: map[string]*pageLayout{},
	}
	// Properties damaged do not keep the document from being read, as
	// office suites open it.
	if m, err := odf.ReadMeta(zr); err == nil {
		r.d.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	if zr.File("styles.xml") != nil {
		if err := odf.ReadXML(zr, "styles.xml", r.readStylesPart); err != nil {
			return nil, err
		}
	}
	if err := odf.ReadXML(zr, "content.xml", r.readContent); err != nil {
		return nil, err
	}
	r.d.LinkFonts(&r.theme)
	r.d.SetTheme(r.theme)
	odf.SettleLinks(r.d)
	r.d.Original = odf.Keep(zr, formatName)
	r.d.ModifyPassword = odf.ReadModifyPassword(zr)
	return r.d, nil
}

func name(space, local string) xml.Name { return xml.Name{Space: space, Local: local} }

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return v
}

// readStylesPart reads styles.xml: its fonts, the defaults of the
// document, its named styles and its list styles.
func (r *reader) readStylesPart(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.fonts)
		case name(odf.NSOffice, "styles"):
			return r.readNamedStyles(x)
		case name(odf.NSOffice, "automatic-styles"):
			return r.readAutoStyles(x)
		case name(odf.NSOffice, "master-styles"):
			return r.readMasterStyles(x)
		}
		return nil
	})
}

// readNamedStyles reads office:styles: the default style of paragraphs,
// the paragraph and text styles, by their names, and the list styles.
func (r *reader) readNamedStyles(x *xmlx.Reader) error {
	type raw struct {
		style        *model.Style
		parent, next string
	}
	var all []raw
	names := map[string]string{}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSLoext, "theme"):
			return odf.ReadTheme(x, &r.theme)
		case name(odf.NSStyle, "default-style"):
			switch attr(se, odf.NSStyle, "family") {
			case "paragraph":
				return r.readProperties(x, &r.d.DefaultParagraph, &r.d.DefaultRun)
			case "graphic":
				r.graphics.Default = &odf.GraphicStyle{}
				return odf.ReadGraphicStyle(x, r.fonts, r.graphics.Default)
			}
			return nil
		case name(odf.NSDraw, "stroke-dash"):
			r.graphics.AddDash(se)
			return nil
		case name(odf.NSDraw, "gradient"):
			r.graphics.AddGradient(x, se)
			return nil
		case name(odf.NSDraw, "opacity"):
			r.graphics.AddOpacity(x, se)
			return nil
		case name(odf.NSDraw, "fill-image"):
			r.graphics.AddFillImage(se)
			return nil
		case name(odf.NSStyle, "style"):
			kind := model.ParagraphStyle
			switch attr(se, odf.NSStyle, "family") {
			case "paragraph":
			case "text":
				kind = model.CharacterStyle
			case "graphic":
				g := &odf.GraphicStyle{Parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.graphics.Add(attr(se, odf.NSStyle, "name"), g)
				return odf.ReadGraphicStyle(x, r.fonts, g)
			default:
				return nil
			}
			n := attr(se, odf.NSStyle, "name")
			s := raw{style: &model.Style{Kind: kind}, parent: attr(se, odf.NSStyle, "parent-style-name"), next: attr(se, odf.NSStyle, "next-style-name")}
			s.style.Name = attr(se, odf.NSStyle, "display-name")
			if s.style.Name == "" || n == "Standard" {
				s.style.Name = odf.DisplayName(n)
			}
			if lv, err := strconv.Atoi(attr(se, odf.NSStyle, "default-outline-level")); err == nil && lv >= 1 && lv <= 9 {
				s.style.Outline = lv
			}
			names[n] = s.style.Name
			all = append(all, s)
			if err := r.readProperties(x, &s.style.Paragraph, &s.style.Run); err != nil {
				return err
			}
			if kind == model.CharacterStyle {
				s.style.Paragraph = model.ParagraphFormat{}
			}
		case name(odf.NSText, "list-style"):
			return r.readListStyle(x, se)
		}
		return nil
	})
	for _, s := range all {
		s.style.BasedOn, s.style.Next = names[s.parent], names[s.next]
		if s.style.Next == s.style.Name {
			s.style.Next = ""
		}
		if s.style.Outline > 0 {
			if _, ok := r.outline[s.style.Outline]; !ok {
				r.outline[s.style.Outline] = s.style.Name
			}
		}
		r.d.Styles = append(r.d.Styles, s.style)
	}
	r.index = r.d.IndexStyles()
	return err
}

// readProperties reads the paragraph and text properties of a style.
func (r *reader) readProperties(x *xmlx.Reader, para *model.ParagraphFormat, text *model.RunFormat) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "paragraph-properties"):
			odf.ReadParagraphProperties(se, para)
		case name(odf.NSStyle, "text-properties"):
			return odf.ReadTextProperties(x, se, r.fonts, text)
		}
		return nil
	})
}

// readContent reads content.xml: its fonts, its automatic styles, then its
// body.
func (r *reader) readContent(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.fonts)
		case name(odf.NSOffice, "automatic-styles"):
			return r.readAutoStyles(x)
		case name(odf.NSOffice, "body"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSOffice, "text") {
					err := r.readBlocks(x, &r.d.Body, nil, 0, 0)
					r.d.Body = dropSeparators(r.d.Body)
					return err
				}
				return nil
			})
		}
		return nil
	})
}

// readAutoStyles reads the automatic styles of paragraphs and text, of
// tables, rows, columns, cells and frames, and the list styles, of
// content.xml.
func (r *reader) readAutoStyles(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "style"):
			n := attr(se, odf.NSStyle, "name")
			switch family := attr(se, odf.NSStyle, "family"); family {
			case "paragraph", "text":
				a := &autoStyle{family: family, parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.auto[n] = a
				return r.readProperties(x, &a.para, &a.text)
			case "graphic":
				g := &odf.GraphicStyle{Parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.graphics.Add(n, g)
				return odf.ReadGraphicStyle(x, r.fonts, g)
			case "table", "table-row", "table-column", "table-cell":
				return r.readObjectStyle(x, n)
			}
			return nil
		case name(odf.NSText, "list-style"):
			return r.readListStyle(x, se)
		case name(odf.NSStyle, "page-layout"):
			return r.readPageLayout(x, se)
		}
		return nil
	})
}

// readObjectStyle reads the automatic style called n: of a table, its
// alignment and fill; of a row, its fill; of a column, its width; of a
// cell, its fill and borders.
func (r *reader) readObjectStyle(x *xmlx.Reader, n string) error {
	return x.Children(func(se xml.StartElement) error {
		var fill model.Opt[model.Color]
		if c, ok := odf.ParseColor(attr(se, odf.NSFO, "background-color")); ok {
			fill = model.Some(c)
		}
		switch se.Name {
		case name(odf.NSStyle, "table-properties"):
			r.tables[n] = tableStyle{align: attr(se, odf.NSTable, "align"), fill: fill}
		case name(odf.NSStyle, "table-row-properties"):
			r.rowFills[n] = fill
		case name(odf.NSStyle, "table-column-properties"):
			w, _ := odf.ParseLength(attr(se, odf.NSStyle, "column-width"))
			r.columns[n] = w
		case name(odf.NSStyle, "table-cell-properties"):
			c := &cellStyle{fill: fill}
			all, _ := odf.ParseBorder(attr(se, odf.NSFO, "border"))
			for i, side := range []string{"top", "left", "bottom", "right"} {
				c.borders[i] = all
				if b, ok := odf.ParseBorder(attr(se, odf.NSFO, "border-"+side)); ok {
					c.borders[i] = b
				}
			}
			r.cells[n] = c
			return odf.ReadCellLinks(x, &c.fill, [4]*model.Border{&c.borders[0], &c.borders[1], &c.borders[2], &c.borders[3]})
		}
		return nil
	})
}

// numberFormats are the number styles of the values of style:num-format.
var numberFormats = map[string]model.NumberStyle{
	"1": model.NumDecimal, "a": model.NumLowerLetter, "A": model.NumUpperLetter, "i": model.NumLowerRoman, "I": model.NumUpperRoman,
}

// readListStyle reads a text:list-style, se, into the levels of a list.
func (r *reader) readListStyle(x *xmlx.Reader, se xml.StartElement) error {
	l := &model.List{}
	r.listStyles[attr(se, odf.NSStyle, "name")] = l
	return x.Children(func(se xml.StartElement) error {
		level, _ := strconv.Atoi(attr(se, odf.NSText, "level")) // 0 when it is none
		if level < 1 || level > model.ListLevels {
			return nil
		}
		lv := &l.Levels[level-1]
		lv.Start = 1
		switch se.Name.Local {
		case "list-level-style-bullet":
			lv.Style, lv.Text = model.NumBullet, attr(se, odf.NSText, "bullet-char")
		case "list-level-style-image":
			lv.Style, lv.Text = model.NumBullet, "•" // the bullet of kells, which ODF does not keep
			if data, err := r.zr.ReadFile(odf.Unhref(attr(se, odf.NSXLink, "href"))); err == nil {
				lv.Picture, _ = model.DecodePicture(data)
			}
		case "list-level-style-number":
			style, ok := numberFormats[attr(se, odf.NSStyle, "num-format")]
			if !ok {
				style = model.NumDecimal
			}
			lv.Style = style
			if v, err := strconv.Atoi(attr(se, odf.NSText, "start-value")); err == nil {
				lv.Start = v
			}
			lv.Text = numberText(se, level)
		default:
			return nil
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name == name(odf.NSStyle, "text-properties") {
				var f model.RunFormat
				err := odf.ReadTextProperties(x, se, r.fonts, &f)
				lv.Font = f.Font
				return err
			}
			if se.Name != name(odf.NSStyle, "list-level-properties") {
				return nil
			}
			spaceBefore, _ := odf.ParseLength(attr(se, odf.NSText, "space-before"))
			labelWidth, _ := odf.ParseLength(attr(se, odf.NSText, "min-label-width"))
			lv.Indent, lv.Hanging = spaceBefore+labelWidth, labelWidth
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSStyle, "list-level-label-alignment") {
					margin, _ := odf.ParseLength(attr(se, odf.NSFO, "margin-left"))
					indent, _ := odf.ParseLength(attr(se, odf.NSFO, "text-indent"))
					lv.Indent, lv.Hanging = margin, -indent
				}
				return nil
			})
		})
	})
}

// numberText returns the template of the number of a level of a list, as
// "%1.%2.": that LibreOffice writes, or one made of its prefix, the
// numbers of the levels it displays and its suffix.
func numberText(se xml.StartElement, level int) string {
	if f := attr(se, "urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0", "num-list-format"); f != "" {
		var b strings.Builder
		for i := 0; i < len(f); i++ {
			b.WriteByte(f[i])
			if f[i] == '%' && i+2 < len(f) && f[i+1] >= '1' && f[i+1] <= '9' && f[i+2] == '%' {
				b.WriteByte(f[i+1])
				i += 2
			}
		}
		return b.String()
	}
	shown := 1
	if v, err := strconv.Atoi(attr(se, odf.NSText, "display-levels")); err == nil && v > 1 {
		shown = min(v, level)
	}
	var b strings.Builder
	b.WriteString(attr(se, odf.NSStyle, "num-prefix"))
	for l := level - shown + 1; l <= level; l++ {
		if l > level-shown+1 {
			b.WriteByte('.')
		}
		b.WriteString("%" + strconv.Itoa(l))
	}
	b.WriteString(attr(se, odf.NSStyle, "num-suffix"))
	return b.String()
}

// readBlocks reads the paragraphs and tables of a body or a list item into
// blocks, those of sections and indexes included: as items of list at
// level, from 0, when list is not nil, the first restarting the numbering
// at restart when it is not 0.
func (r *reader) readBlocks(x *xmlx.Reader, blocks *[]model.Block, list *model.List, level, restart int) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSText, "p"), name(odf.NSText, "h"):
			r.watermarked = false
			p, err := r.readParagraph(x, se)
			if err != nil {
				return err
			}
			if r.watermarked && isEmpty(p) {
				return nil // made to hold the watermark, which the writer adds back
			}
			if list != nil {
				// Lists nested deeper than the levels of the model stay at
				// its last one, as Word keeps them.
				p.List, p.ListLevel, p.Restart = list, min(level, model.ListLevels-1), restart
				restart = 0
			}
			*blocks = append(*blocks, p)
		case name(odf.NSText, "list"):
			return r.readList(x, se, blocks, list, level)
		case name(odf.NSTable, "table"):
			t, err := r.readTable(x, se)
			if t != nil {
				*blocks = append(*blocks, t)
			}
			return err
		case name(odf.NSText, "list-item"), name(odf.NSText, "list-header"):
			start := 0
			if v, err := strconv.Atoi(attr(se, odf.NSText, "start-value")); err == nil && v > 0 {
				start = v
			}
			return r.readBlocks(x, blocks, list, level, start)
		case name(odf.NSText, "section"), name(odf.NSText, "index-body"), name(odf.NSText, "table-of-content"),
			name(odf.NSText, "alphabetical-index"), name(odf.NSText, "illustration-index"), name(odf.NSText, "bibliography"):
			return r.readBlocks(x, blocks, list, level, restart)
		}
		return nil
	})
}

// readList reads a text:list, se: its items are items of the list it
// continues, or of a new list of its list style; a list inside an item of
// list is a level deeper.
func (r *reader) readList(x *xmlx.Reader, se xml.StartElement, blocks *[]model.Block, list *model.List, level int) error {
	if list != nil {
		return r.readBlocks(x, blocks, list, level+1, 0)
	}
	style := attr(se, odf.NSText, "style-name")
	if prev := r.lists[attr(se, odf.NSText, "continue-list")]; prev != nil {
		list = prev
	} else if attr(se, odf.NSText, "continue-numbering") == "true" {
		list = r.last[style]
	}
	if list == nil {
		list = &model.List{}
		if l := r.listStyles[style]; l != nil {
			*list = *l
		}
		r.d.Lists = append(r.d.Lists, list)
	}
	r.last[style] = list
	if id := attr(se, nsXML, "id"); id != "" {
		r.lists[id] = list
	}
	return r.readBlocks(x, blocks, list, 0, 0)
}

// span is what the text read sets: its format and character style, over
// those of the paragraph, and the target of its hyperlink.
type span struct {
	format model.RunFormat
	style  string
	link   string
}

// readParagraph reads a text:p or a text:h, se: its style, its format, and
// its runs; a heading without style takes that of its outline level.
func (r *reader) readParagraph(x *xmlx.Reader, se xml.StartElement) (*model.Paragraph, error) {
	p := &model.Paragraph{}
	base := span{}
	styleName := attr(se, odf.NSText, "style-name")
	if a, ok := r.auto[styleName]; ok && a.family == "paragraph" {
		p.Style, p.Format, base.format = odf.DisplayName(a.parent), a.para, a.text
		if a.parent == "" {
			p.Style = ""
		}
	} else if styleName != "" {
		p.Style = odf.DisplayName(styleName)
	}
	if p.Style == model.NormalStyle {
		p.Style = ""
	}
	if lv, err := strconv.Atoi(attr(se, odf.NSText, "outline-level")); err == nil && p.Style == "" && se.Name.Local == "h" {
		p.Style = r.outline[lv]
	}
	t := odf.NewText()
	cur := base
	flush := func() {
		text := t.Take()
		if text == "" {
			return
		}
		if n := len(p.Runs); n > 0 {
			last := p.Runs[n-1]
			if last.Shape == nil && last.Field == model.NoField && last.Format == cur.format && last.Style == cur.style && last.Link == cur.link {
				last.Text += text
				return
			}
		}
		p.Runs = append(p.Runs, &model.Run{Text: text, Format: cur.format, Style: cur.style, Link: cur.link})
	}
	var read func(s span) error
	read = func(s span) error {
		return x.Mixed(func(se xml.StartElement) error {
			if se.Name == name(odf.NSDraw, "custom-shape") && r.inHeader && strings.HasPrefix(attr(se, odf.NSDraw, "name"), "PowerPlusWaterMarkObject") {
				return r.readWatermark(x, se) // the watermark, as Word and LibreOffice name it; the other shapes are drawings
			}
			if _, ok := odf.ShapeKinds[se.Name]; ok || se.Name == name(odf.NSDraw, "g") || se.Name == name(odf.NSDraw, "a") {
				sh, err := r.readFloating(x, se, 0)
				if sh != nil {
					flush()
					p.Runs = append(p.Runs, &model.Run{Shape: sh})
				}
				return err
			}
			if se.Name.Space != odf.NSText {
				return nil // other drawings come in later steps; annotations are not text
			}
			switch se.Name.Local {
			case "s":
				c, err := strconv.Atoi(attr(se, odf.NSText, "c"))
				if err != nil || c < 1 {
					c = 1
				}
				t.Spaces(min(c, 1<<16))
			case "tab":
				t.Special('\t')
			case "line-break":
				t.Special('\n')
			case "span":
				flush()
				inner := s
				if a, ok := r.auto[attr(se, odf.NSText, "style-name")]; ok && a.family == "text" {
					inner.format = s.format.Overlay(a.text)
					if a.parent != "" {
						inner.style = odf.DisplayName(a.parent)
					}
				} else if n := attr(se, odf.NSText, "style-name"); n != "" {
					inner.style = odf.DisplayName(n)
				}
				cur = inner
				err := read(inner)
				flush()
				cur = s
				return err
			case "a":
				flush()
				inner := s
				inner.link = odf.Unhref(attr(se, odf.NSXLink, "href"))
				cur = inner
				err := read(inner)
				flush()
				cur = s
				return err
			case "page-number", "page-count":
				flush()
				f := model.PageNumber
				if se.Name.Local == "page-count" {
					f = model.PageCount
				}
				p.Runs = append(p.Runs, &model.Run{Field: f, Format: s.format, Style: s.style})
				t.Field()
				return nil
			case "note", "tracked-changes", "soft-page-break", "bookmark", "bookmark-start", "bookmark-end",
				"reference-mark", "reference-mark-start", "reference-mark-end", "change", "change-start", "change-end",
				"alphabetical-index-mark", "toc-mark", "user-index-mark":
				return nil
			default: // fields and the like: their text
				return read(s)
			}
			return nil
		}, t.Data)
	}
	if err := read(cur); err != nil {
		return nil, err
	}
	flush()
	return p, nil
}
