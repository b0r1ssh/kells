package odt

import (
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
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
	// outline is the heading style of each outline level, and headings the
	// list that numbers the headings, those of its levels that have a label,
	// nil until one is read.
	outline  map[int]string
	headings *model.List
	// index finds the styles of the document, those of the text of shapes.
	index model.StyleIndex
	// The automatic styles of tables, rows, columns, cells and frames.
	tables      map[string]tableStyle
	rowFills    map[string]model.Opt[model.Color]
	columns     map[string]columnStyle
	cells       map[string]*cellStyle
	copied      int                // the paragraphs and runs of the cells repeated
	graphics    *odf.GraphicStyles // of the drawings: named, automatic and default
	pageLayouts map[string]*pageLayout
	// masters are the master pages by their names, startMasters those that the
	// styles of paragraphs and tables start a page of, by the names of the
	// styles, and master the last one that the text starts.
	masters      map[string]*masterPage
	startMasters map[string]string
	master       string
	inHeader     bool // the text read is that of a header or a footer
	watermarked  bool // the paragraph read holds the watermark
	hides        bool // a style of the file hides its text
	// spread gives the tables whose width depends on that of the text the
	// widths of their columns.
	spread []func(text int64)
}

// tableStyle is what the style of a table sets: its table:align, its width, a
// length or a share of that of the text, at most all of it as LibreOffice
// draws it, the fill behind its rows, which are behind their cells, and what
// it starts on.
type tableStyle struct {
	align string
	width int64
	share float64
	fill  model.Opt[model.Color]
	start model.Break
}

// columnStyle is what the style of a column sets: its width, in EMU, and its
// share of that of its table, among those of the others.
type columnStyle struct{ width, share float64 }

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
		columns: map[string]columnStyle{}, cells: map[string]*cellStyle{}, graphics: odf.NewGraphicStyles(zr),
		pageLayouts: map[string]*pageLayout{}, masters: map[string]*masterPage{}, startMasters: map[string]string{}, master: "Standard",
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
	r.setPage()
	for _, spread := range r.spread {
		spread(r.d.Page.TextWidth())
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
			r.addStartMaster(se)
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
		case name(odf.NSText, "list-style"), name(odf.NSText, "outline-style"):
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
			// Which slides and sheets do not follow.
			switch attr(se, odf.NSText, "display") {
			case "none":
				text.Hidden, r.hides = model.Some(true), true
			case "true":
				text.Hidden = model.Some(false)
			}
			return odf.ReadTextProperties(x, se, r.fonts, text)
		}
		return nil
	})
}

// readContent reads content.xml: its fonts, its automatic styles, then its
// body.
func (r *reader) readContent(x *xmlx.Reader) error {
	found := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.fonts)
		case name(odf.NSOffice, "automatic-styles"):
			return r.readAutoStyles(x)
		case name(odf.NSOffice, "body"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSOffice, "text") {
					found = true
					err := r.readBlocks(x, &r.d.Body, item{})
					r.d.Body = dropSeparators(r.d.Body)
					return err
				}
				return nil
			})
		}
		return nil
	})
	if err == nil && !found {
		return fmt.Errorf("%w: the text is missing", errs.ErrCorrupt)
	}
	return err
}

// readAutoStyles reads the automatic styles of paragraphs and text, of
// tables, rows, columns, cells and frames, and the list styles, of
// content.xml.
func (r *reader) readAutoStyles(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "style"):
			n := attr(se, odf.NSStyle, "name")
			r.addStartMaster(se)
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
// alignment, width and fill; of a row, its fill; of a column, its width; of a
// cell, its fill and borders.
func (r *reader) readObjectStyle(x *xmlx.Reader, n string) error {
	return x.Children(func(se xml.StartElement) error {
		var fill model.Opt[model.Color]
		if c, ok := odf.ParseColor(attr(se, odf.NSFO, "background-color")); ok {
			fill = model.Some(c)
		}
		switch se.Name {
		case name(odf.NSStyle, "table-properties"):
			width, _ := odf.ParseLength(attr(se, odf.NSStyle, "width"))
			r.tables[n] = tableStyle{
				align: attr(se, odf.NSTable, "align"), width: width, share: min(share(attr(se, odf.NSStyle, "rel-width"), "%")/100, 1),
				fill: fill, start: odf.ReadBreak(se).Value,
			}
		case name(odf.NSStyle, "table-row-properties"):
			r.rowFills[n] = fill
		case name(odf.NSStyle, "table-column-properties"):
			w, _ := odf.ParseLength(attr(se, odf.NSStyle, "column-width"))
			r.columns[n] = columnStyle{width: float64(w), share: share(attr(se, odf.NSStyle, "rel-column-width"), "*")}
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
		case "list-level-style-number", "outline-level-style":
			if se.Name.Local == "outline-level-style" && attr(se, odf.NSStyle, "num-format") == "" {
				return nil // headings without a number
			}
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

// item is where the paragraphs read are in a list: the first is an item of list
// at level, from 0, that restarts the numbering at restart when it is not 0;
// labeled tells that the item has its label.
type item struct {
	list           *model.List
	level, restart int
	labeled        bool
}

// add makes p the item of in, or the text of one after its label, in no list,
// as Word has it, at the indent of the others.
func (in *item) add(p *model.Paragraph) {
	// Lists nested deeper than the levels of the model stay at its last one,
	// as Word keeps them.
	level := min(in.level, model.ListLevels-1)
	if !in.labeled {
		p.List, p.ListLevel, p.Restart = in.list, level, in.restart
		in.labeled = true
		return
	}
	if !p.Format.IndentLeft.Set {
		p.Format.IndentLeft = model.Some(in.list.Levels[level].Indent)
	}
	if !p.Format.FirstLine.Set {
		p.Format.FirstLine = model.Some(int64(0))
	}
}

// readBlocks reads the paragraphs and tables of a body or of the item in of a
// list into blocks, those of sections and indexes included, and the drawings
// between them.
func (r *reader) readBlocks(x *xmlx.Reader, blocks *[]model.Block, in item) error {
	first := len(*blocks)
	var drawn []anchored
	err := x.Children(func(se xml.StartElement) error {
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
			if in.list != nil {
				in.add(p)
			} else if se.Name.Local == "h" {
				r.numberHeading(p, se)
			}
			*blocks = append(*blocks, p)
			r.startPage(blocks, attr(se, odf.NSText, "style-name"))
		case name(odf.NSText, "list"):
			err := r.readList(x, se, blocks, in)
			in.labeled = true
			return err
		case name(odf.NSTable, "table"):
			t, err := r.readTable(x, se)
			if t != nil {
				style := attr(se, odf.NSTable, "style-name")
				*blocks = append(*blocks, t)
				if blocks == &r.d.Body {
					model.StartAt(blocks, len(*blocks)-1, r.tables[style].start)
				}
				r.startPage(blocks, style)
			}
			return err
		case name(odf.NSText, "list-item"), name(odf.NSText, "list-header"):
			it := item{list: in.list, level: in.level, labeled: se.Name.Local == "list-header"}
			if v, err := strconv.Atoi(attr(se, odf.NSText, "start-value")); err == nil && v > 0 {
				it.restart = v
			}
			return r.readBlocks(x, blocks, it)
		case name(odf.NSText, "section"), name(odf.NSText, "index-body"), name(odf.NSText, "table-of-content"),
			name(odf.NSText, "alphabetical-index"), name(odf.NSText, "illustration-index"), name(odf.NSText, "bibliography"):
			from := len(*blocks)
			err := r.readBlocks(x, blocks, in)
			// Hidden, always or as its condition says.
			if d := attr(se, odf.NSText, "display"); d == "none" || d == "condition" && attr(se, odf.NSText, "is-hidden") == "true" {
				for _, p := range model.FlatParagraphs((*blocks)[from:]) {
					p.SetHidden(true)
				}
			}
			return err
		default:
			sh, err := r.readFloating(x, se, 0)
			if sh != nil {
				page, _ := strconv.Atoi(attr(se, odf.NSText, "anchor-page-number"))
				drawn = append(drawn, anchored{sh, page})
			}
			return err
		}
		return nil
	})
	if len(drawn) > 0 {
		anchor(blocks, first, drawn)
	}
	return err
}

// numberHeading makes p, the heading of the text:h se, an item of the list that
// numbers the headings, when its level has a number.
func (r *reader) numberHeading(p *model.Paragraph, se xml.StartElement) {
	l := r.listStyles["Outline"]
	level, _ := strconv.Atoi(attr(se, odf.NSText, "outline-level"))
	level = min(max(level, 1), model.ListLevels) - 1
	if l == nil || l.Levels[level].Text == "" || attr(se, odf.NSText, "is-list-header") == "true" {
		return
	}
	if r.headings == nil {
		r.headings = l
		r.d.Lists = append(r.d.Lists, l)
	}
	p.List, p.ListLevel = l, level
	if attr(se, odf.NSText, "restart-numbering") == "true" {
		p.Restart = max(l.Levels[level].Start, 1)
	}
	if v, err := strconv.Atoi(attr(se, odf.NSText, "start-value")); err == nil && v > 0 {
		p.Restart = v
	}
}

// anchored is a drawing out of the paragraphs, anchored to a page of the
// document, 0 or 1 for the first, or to the text box that holds it.
type anchored struct {
	sh   *model.Shape
	page int
}

// anchor puts drawn in the paragraphs of blocks from first on, as Word anchors
// every drawing to a paragraph: in the first one of their page, as far as the
// breaks of the text tell the pages, not in a table; in one added for them when
// there is none.
func anchor(blocks *[]model.Block, first int, drawn []anchored) {
	var pages []*model.Paragraph
	starts := true // a page, on which no paragraph is yet
	for _, b := range (*blocks)[first:] {
		switch b := b.(type) {
		case *model.Paragraph:
			if starts || b.Format.BreakBefore.Value == model.PageBreak {
				pages, starts = append(pages, b), false
			}
		case *model.Table:
			starts = starts || b.StartsPage()
		}
	}
	if len(pages) == 0 {
		pages = []*model.Paragraph{{}}
		*blocks = append(*blocks, pages[0])
	}
	for _, d := range slices.Backward(drawn) {
		p := pages[min(max(d.page, 1), len(pages))-1]
		p.Runs = slices.Insert(p.Runs, 0, &model.Run{Shape: d.sh})
	}
}

// readList reads a text:list, se: its items are items of the list it
// continues, or of a new list of its list style; a list inside the item in is
// a level deeper.
func (r *reader) readList(x *xmlx.Reader, se xml.StartElement, blocks *[]model.Block, in item) error {
	if in.list != nil {
		return r.readBlocks(x, blocks, item{list: in.list, level: in.level + 1})
	}
	var list *model.List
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
	return r.readBlocks(x, blocks, item{list: list})
}

// span is what the text read sets: its format and character style, over
// those of the paragraph, and the target of its hyperlink.
type span struct {
	format model.RunFormat
	style  string
	link   string
}

// inside returns what the text of an element of the text style called name, in
// one of s, sets. A run has one named style: what an outer one sets, and the
// inner one does not, is the format of the text itself.
func (r *reader) inside(s span, name string) span {
	var own model.RunFormat
	if a := r.auto[name]; a != nil && a.family == "text" {
		name, own = a.parent, a.text
	}
	if style := odf.DisplayName(name); style != "" && style != s.style {
		_, outer := r.index.Formats(model.CharacterStyle, s.style)
		_, inner := r.index.Formats(model.CharacterStyle, style)
		s.format, s.style = outer.Overlay(s.format).Under(inner), style
	}
	s.format = s.format.Overlay(own)
	return s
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
	hidden := false // by a field of it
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
					sh.LinkTo(s.link)
					if r.hides && r.index.Hides(p, &model.Run{Format: s.format, Style: s.style}) {
						hide(sh)
					}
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
				inner := r.inside(s, attr(se, odf.NSText, "style-name"))
				cur = inner
				err := read(inner)
				flush()
				cur = s
				return err
			case "a":
				flush()
				inner := r.inside(s, attr(se, odf.NSText, "style-name"))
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
			case "hidden-paragraph":
				hidden = hidden || attr(se, odf.NSText, "is-hidden") == "true"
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
	if hidden || r.hides && r.hidden(p, &model.Run{Format: base.format}) {
		p.SetHidden(true)
	} else if mark := r.auto[attr(se, odf.NSLoext, "marker-style-name")]; mark != nil {
		p.HiddenMark = mark.text.Hidden
	}
	return p, nil
}

// hidden reports whether the text of p is all hidden, that of the format of
// empty when it has none: LibreOffice then shows nothing of p, as Word when the
// mark that ends it is hidden too.
func (r *reader) hidden(p *model.Paragraph, empty *model.Run) bool {
	text := false
	for _, run := range p.Runs {
		if run.Shape == nil {
			if !r.index.Hides(p, run) {
				return false
			}
			text = true
		}
	}
	return text || r.index.Hides(p, empty)
}
