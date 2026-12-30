package docx

import (
	"cmp"
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/wordfield"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// reader reads the parts of a docx file into a document.
type reader struct {
	zr *zipx.Reader
	d  *model.Document
	// styles gives the name of each style by its w:styleId, and normal the
	// ID of the default paragraph style.
	styles map[string]string
	normal string
	// tableNames gives the name of each table style by its w:styleId, and
	// tableStyles the tables their looks.
	tableNames  map[string]string
	tableStyles model.TableIndex
	// index finds the styles of the document, those of the text of shapes.
	index model.StyleIndex
	// lists gives the list each w:num numbers, and restarts the level and
	// number its w:lvlOverride restarts at; started tells the w:num whose
	// first item was read.
	lists    map[int]*model.List
	restarts map[int][2]int
	started  map[int]bool
	// rels are the relationships of the part read, the targets in the
	// package resolved: those of hyperlinks and pictures.
	rels map[string]opc.Rel
	// headers and footers are the relationships of those of the section read,
	// by kind, "" for none; titlePage and evenPages tell whether the first
	// page and the even pages have their own.
	headers, footers     [model.HeaderKinds]string
	titlePage, evenPages bool
	// sectionAt is where the section read starts among the blocks of the
	// body, sectionBreak what it starts on, and sectionEnds tells that the
	// paragraph read ends it.
	sectionAt    int
	sectionBreak model.Break
	sectionEnds  bool
	fields       wordfield.Stack // the complex fields around the text read
	watermarked  bool            // the paragraph read holds the watermark
	autoColor    bool            // the run format read last has the automatic color
	// theme gives the colors of the theme, which text and shapes take by the
	// names colorMap gives them; hasTheme tells whether the file has one.
	theme    *dml.Theme
	colorMap dml.ColorMap
	hasTheme bool
	// breaks are the page and column breaks of the runs of the paragraph
	// read, which breaker splits it at.
	breaks  []model.RunBreak
	breaker model.Breaker
	// styleLists gives the list and level of the paragraph styles that
	// number their paragraphs, by ID; basedOn the style each style is
	// based on.
	styleLists map[string]numPr
	basedOn    map[string]string
	// keptSettings and keptStyles are the elements of settings.xml and
	// styles.xml kept as they are, which kells does not model, and
	// settingStyles the IDs of the styles the settings name, by setting.
	keptSettings, keptStyles *opc.Fragments
	settingStyles            map[string]string
	// spread gives the tables whose width depends on that of the text the
	// widths of their columns.
	spread []func(text int64)
}

// Read reads the document of the package of src, a docx file: its
// properties, its styles, its lists, and the paragraphs of its body.
func (Codec) Read(src *codec.Source) (*model.Document, error) {
	zr := src.Zip
	main, _, err := opc.MainPart(zr)
	if err != nil {
		return nil, err
	}
	rels, err := opc.ReadRels(zr, main)
	if err != nil {
		return nil, err
	}
	r := &reader{
		zr: zr, d: &model.Document{}, theme: dml.NewTheme(), colorMap: dml.DefaultColorMap,
		styles: map[string]string{}, tableNames: map[string]string{}, lists: map[int]*model.List{}, restarts: map[int][2]int{},
		started: map[int]bool{}, rels: map[string]opc.Rel{},
		styleLists: map[string]numPr{}, basedOn: map[string]string{}, settingStyles: map[string]string{},
	}
	// Properties damaged do not keep the document from being read, as
	// office suites open it.
	if m, err := opc.ReadProperties(zr); err == nil {
		r.d.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	r.setRels(main, rels)
	// The settings map the colors of the theme, which the styles name.
	for _, part := range []struct {
		rel  string
		read func(name string) error
	}{{relSettings, r.readSettings}, {opc.RelTheme, r.readTheme}, {opc.RelStyles, r.readStyles}, {relNumbering, r.readNumbering}} {
		i := slices.IndexFunc(rels, func(rel opc.Rel) bool {
			return rel.Type == part.rel && !rel.External && zr.File(opc.Resolve(main, rel.Target)) != nil
		})
		if i < 0 {
			continue
		}
		if err := part.read(opc.Resolve(main, rels[i].Target)); err != nil {
			return nil, err
		}
	}
	r.index, r.tableStyles = r.d.IndexStyles(), r.d.TableStyles.Index()
	if err := opc.ReadXMLRoot(zr, main, func(x *xmlx.Reader, root xml.StartElement) error {
		if err := xmlx.CheckRoot(root, w("document")); err != nil {
			return err
		}
		return x.Children(func(se xml.StartElement) error {
			if se.Name == w("background") {
				return r.readBackground(x, se)
			}
			if se.Name == w("body") {
				err := r.readBlocks(x, &r.d.Body)
				r.breaker.End(&r.d.Body)
				r.d.Body = dropSeparators(r.d.Body)
				return err
			}
			return nil
		})
	}); err != nil {
		return nil, err
	}
	if err := r.readHeadersFooters(); err != nil {
		return nil, err
	}
	for _, spread := range r.spread {
		spread(r.d.Page.TextWidth())
	}
	for setting, id := range r.settingStyles {
		names := r.styles
		if setting == newTableStyle {
			names = r.tableNames
		}
		if name := names[id]; name != "" && r.keptSettings.OK {
			r.keptSettings.M[setting] = []byte(name)
		}
	}
	fragments := map[string][]byte{}
	addFragments(fragments, r.keptSettings, settingsPrefix)
	addFragments(fragments, r.keptStyles, stylesPrefix)
	r.d.Original = keep(zr, main, rels, fragments, r.colorMap)
	return r.d, nil
}

// setRels sets the relationships of the part called name, which are rels.
func (r *reader) setRels(name string, rels []opc.Rel) {
	r.rels = make(map[string]opc.Rel, len(rels))
	for _, rel := range rels {
		if !rel.External && !strings.HasPrefix(rel.Target, "#") { // a place in the file stays as it is
			rel.Target = opc.Resolve(name, rel.Target)
		}
		r.rels[rel.ID] = rel
	}
}

// dropSeparators returns blocks without the empty paragraphs that Word
// wants after a table that ends them or that another table follows, which
// the writer adds back.
func dropSeparators(blocks []model.Block) []model.Block {
	out := blocks[:0]
	for i, b := range blocks {
		if p, ok := b.(*model.Paragraph); ok && i > 0 && isEmpty(p) {
			if _, after := blocks[i-1].(*model.Table); after {
				if i+1 == len(blocks) {
					continue
				}
				if _, before := blocks[i+1].(*model.Table); before {
					continue
				}
			}
		}
		out = append(out, b)
	}
	return out
}

// isEmpty reports whether p is a paragraph without text nor anything set.
func isEmpty(p *model.Paragraph) bool {
	return len(p.Runs) == 0 && p.Style == "" && p.List == nil && p.Format == (model.ParagraphFormat{})
}

// w returns the name of the element local of WordprocessingML.
func w(local string) xml.Name { return xml.Name{Space: nsW, Local: local} }

// attr returns the value of the attribute w:local of se.
func attr(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, nsW, local)
	return v
}

// number returns the attribute w:local of se as an integer, and whether it
// is one.
func number(se xml.StartElement, local string) (int64, bool) {
	v, err := strconv.ParseInt(strings.TrimSpace(attr(se, local)), 10, 64)
	return v, err == nil
}

// on returns the value of the on-off property se: on unless its w:val
// says otherwise.
func on(se xml.StartElement) bool {
	switch attr(se, "val") {
	case "0", "false", "off", "none":
		return false
	}
	return true
}

// singleLine is the spacing of single lines as w:line counts it, the others
// in proportion.
const singleLine = 240

// readStyles reads styles.xml, the part called name: the defaults of the
// document, then its paragraph, character and table styles, but the default
// character style, which sets nothing, and the default table style, which sets
// the margins of cells; styles name each other by their IDs, turned into names
// once all are read.
func (r *reader) readStyles(name string) error {
	return opc.ReadRaw(r.zr, name, func(x *xmlx.Reader, root xml.StartElement) error {
		r.keptStyles = opc.NewFragments(root, ownNamespaces)
		return r.readStyleElements(x)
	})
}

func (r *reader) readStyleElements(x *xmlx.Reader) error {
	type raw struct {
		style         *model.Style
		basedOn, next string
		defaultStyle  bool
		character     bool
	}
	var all []raw
	var tables []*tableStyle
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("latentStyles"):
			return r.keptStyles.Raw(x, "latentStyles")
		case w("docDefaults"):
			return x.Children(func(se xml.StartElement) error {
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case w("rPr"):
						f, _, err := r.readRunFormat(x)
						r.d.DefaultRun = f
						return err
					case w("pPr"):
						p, err := r.readParagraphFormat(x)
						r.d.DefaultParagraph = p.format
						return err
					}
					return nil
				})
			})
		case w("style"):
			typ := attr(se, "type")
			s := raw{style: &model.Style{Kind: model.ParagraphStyle}}
			switch attr(se, "default") {
			case "1", "true", "on":
				s.defaultStyle = true
			}
			if typ == "table" && !s.defaultStyle && len(tables) < maxTableStyles {
				ts, err := r.readTableStyle(x, se)
				tables = append(tables, ts)
				return err
			}
			if typ != "paragraph" && typ != "character" {
				return nil
			}
			if typ == "character" {
				s.style.Kind, s.character = model.CharacterStyle, true
			}
			id := attr(se, "styleId")
			err := x.Children(func(se xml.StartElement) error {
				switch se.Name {
				case w("name"):
					s.style.Name = attr(se, "val")
				case w("basedOn"):
					s.basedOn = attr(se, "val")
					r.basedOn[id] = s.basedOn
				case w("next"):
					s.next = attr(se, "val")
				case w("pPr"):
					p, err := r.readParagraphFormat(x)
					s.style.Paragraph, s.style.Outline = p.format, p.outline
					if p.numID {
						r.styleLists[id] = p.num
					}
					return err
				case w("rPr"):
					f, _, err := r.readRunFormat(x)
					s.style.Run = f
					return err
				}
				return nil
			})
			if err != nil {
				return err
			}
			if s.character && s.defaultStyle {
				return nil // Default Paragraph Font
			}
			if s.style.Name == "" {
				s.style.Name = id
			}
			s.style.Name = canonicalName(s.style.Name)
			if !s.character && s.defaultStyle {
				r.normal, s.style.Name = id, model.NormalStyle
			}
			if s.character {
				s.style.Paragraph, s.style.Outline = model.ParagraphFormat{}, 0
			}
			r.styles[id] = s.style.Name
			all = append(all, s)
		}
		return nil
	})
	for _, s := range all {
		s.style.BasedOn, s.style.Next = r.styles[s.basedOn], r.styles[s.next]
		if s.style.Next == s.style.Name {
			s.style.Next = "" // its own next, which "" says
		}
		r.d.Styles = append(r.d.Styles, s.style)
	}
	r.nameTableStyles(tables)
	return err
}

// canonicalName returns the name kells gives the style Word calls name:
// the built-in styles by their names in kells, Word writing some in lower
// case, as "heading 1".
func canonicalName(name string) string {
	for _, s := range model.BuiltinStyles() {
		if strings.EqualFold(name, s.Name) {
			return s.Name
		}
	}
	return name
}

// readNumbering reads numbering.xml, the part called name: its picture
// bullets, then a list per w:abstractNum, then the w:num that number as
// them, with the levels they restart.
func (r *reader) readNumbering(name string) error {
	rels, err := opc.ReadRels(r.zr, name)
	if err != nil {
		return err
	}
	targets := map[string]string{}
	for _, rel := range rels {
		if !rel.External {
			targets[rel.ID] = opc.Resolve(name, rel.Target)
		}
	}
	pictures := map[string]*model.Picture{}
	abstracts := map[string]*model.List{}
	return opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case w("numPicBullet"):
				id := attr(se, "numPicBulletId")
				pic, err := r.readBulletPicture(x, targets)
				if pic != nil {
					pictures[id] = pic
				}
				return err
			case w("abstractNum"):
				l := &model.List{}
				abstracts[attr(se, "abstractNumId")] = l
				r.d.Lists = append(r.d.Lists, l)
				return x.Children(func(se xml.StartElement) error {
					if se.Name != w("lvl") {
						return nil
					}
					level, ok := number(se, "ilvl")
					if !ok || level < 0 || level >= model.ListLevels {
						return nil
					}
					return r.readLevel(x, &l.Levels[level], pictures)
				})
			case w("num"):
				id, ok := number(se, "numId")
				if !ok {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case w("abstractNumId"):
						if l := abstracts[attr(se, "val")]; l != nil {
							r.lists[int(id)] = l
						}
					case w("lvlOverride"):
						level, _ := number(se, "ilvl")
						return x.Children(func(se xml.StartElement) error {
							if start, ok := number(se, "val"); ok && se.Name == w("startOverride") {
								r.restarts[int(id)] = [2]int{int(level), int(start)}
							}
							return nil
						})
					}
					return nil
				})
			}
			return nil
		})
	})
}

// numFormats are the number styles of the values of w:numFmt.
var numFormats = map[string]model.NumberStyle{
	"bullet": model.NumBullet, "decimal": model.NumDecimal, "lowerLetter": model.NumLowerLetter,
	"upperLetter": model.NumUpperLetter, "lowerRoman": model.NumLowerRoman, "upperRoman": model.NumUpperRoman,
}

// readLevel reads the w:lvl of a level of a list into lv: its first number,
// its number style, its label, the font of that label, and indents; a
// number style kells has not, or none, is read as decimal.
func (r *reader) readLevel(x *xmlx.Reader, lv *model.ListLevel, pictures map[string]*model.Picture) error {
	lv.Start, lv.Style = 1, model.NumDecimal
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("start"):
			if v, ok := number(se, "val"); ok {
				lv.Start = int(v)
			}
		case w("numFmt"):
			style, ok := numFormats[attr(se, "val")]
			if !ok {
				style = model.NumDecimal
			}
			lv.Style = style
		case w("lvlText"):
			lv.Text = attr(se, "val")
		case w("lvlPicBulletId"):
			lv.Picture = pictures[attr(se, "val")]
		case w("rPr"):
			f, _, err := r.readRunFormat(x)
			lv.Font = f.Font
			return err
		case w("pPr"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name == w("ind") {
					if v, ok := numberOf(se, "left", "start"); ok {
						lv.Indent = v * model.Twip
					}
					if v, ok := number(se, "hanging"); ok {
						lv.Hanging = v * model.Twip
					}
				}
				return nil
			})
		}
		return nil
	})
}

// numberOf returns the first of the attributes names of se that is an
// integer.
func numberOf(se xml.StartElement, names ...string) (int64, bool) {
	for _, n := range names {
		if v, ok := number(se, n); ok {
			return v, true
		}
	}
	return 0, false
}

// readBulletPicture reads the picture of a w:numPicBullet, that of its VML
// image data, of relationship among targets; nil when it is none kells
// reads.
func (r *reader) readBulletPicture(x *xmlx.Reader, targets map[string]string) (*model.Picture, error) {
	var pic *model.Picture
	err := walk(x, func(se xml.StartElement) error {
		id, ok := xmlx.Attr(se, opc.NSRelationship, "id")
		if !ok {
			id, ok = xmlx.Attr(se, opc.NSRelationship, "embed")
		}
		if !ok || pic != nil || targets[id] == "" {
			return nil
		}
		data, err := r.zr.ReadFile(targets[id])
		if err != nil {
			return err
		}
		pic, _ = model.DecodePicture(data)
		return nil
	})
	return pic, err
}

// walk calls fn on each element under the one whose start was read last,
// at any depth, in order; not under one that fn reads to its end.
func walk(x *xmlx.Reader, fn func(se xml.StartElement) error) error {
	return x.Children(func(se xml.StartElement) error {
		depth := x.Depth()
		if err := fn(se); err != nil {
			return err
		}
		if x.Depth() < depth {
			return nil
		}
		return walk(x, fn)
	})
}

// readBlocks reads the paragraphs and tables of a body, those of the
// containers that hold them, into blocks, and its sections.
func (r *reader) readBlocks(x *xmlx.Reader, blocks *[]model.Block) error {
	return x.Children(func(se xml.StartElement) error { return r.readBlock(x, se, blocks) })
}

// readBlock reads the block se, a paragraph, a table, or a container of
// them, into blocks.
func (r *reader) readBlock(x *xmlx.Reader, se xml.StartElement, blocks *[]model.Block) error {
	switch se.Name {
	case w("p"):
		r.watermarked, r.sectionEnds = false, false
		p, err := r.readParagraph(x)
		if err != nil {
			return err
		}
		if r.watermarked && isEmpty(p) {
			return nil // made to hold the watermark, which the writer adds back
		}
		r.breaker.Add(blocks, p, r.breaks)
		if r.sectionEnds {
			r.startSection(blocks)
		}
	case w("tbl"):
		start := r.breaker.Take(blocks)
		t, err := r.readTable(x)
		if err != nil {
			return err
		}
		if t == nil {
			r.breaker.Break(blocks, start)
			return nil
		}
		*blocks = append(*blocks, t)
		model.StartAt(blocks, len(*blocks)-1, start)
	case w("sdt"), w("sdtContent"), w("customXml"), w("ins"), w("moveTo"):
		return r.readBlocks(x, blocks)
	case w("sectPr"): // that of the last section, after its blocks
		err := r.readSection(x)
		r.startSection(blocks)
		return err
	}
	return nil
}

// alignments are the alignments of the values of w:jc.
var alignments = map[string]model.Align{
	"left": model.AlignLeft, "start": model.AlignLeft, "center": model.AlignCenter,
	"right": model.AlignRight, "end": model.AlignRight, "both": model.AlignJustify, "distribute": model.AlignJustify,
}

// readParagraphFormat reads a w:pPr.
func (r *reader) readParagraphFormat(x *xmlx.Reader) (paragraphFormat, error) {
	var p paragraphFormat
	f := &p.format
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("pStyle"):
			p.style = attr(se, "val")
		case w("keepNext"):
			f.KeepWithNext = model.Some(on(se))
		case w("keepLines"):
			f.KeepTogether = model.Some(on(se))
		case w("pageBreakBefore"):
			if on(se) {
				f.BreakBefore = model.Some(model.PageBreak)
			} else {
				f.BreakBefore = model.Some(model.NoBreak)
			}
		case w("sectPr"):
			r.sectionEnds = true
			return r.readSection(x)
		case w("numPr"):
			return x.Children(func(se xml.StartElement) error {
				v, _ := number(se, "val")
				switch se.Name {
				case w("ilvl"):
					p.num.level, p.numLevel = int(v), true
				case w("numId"):
					p.num.id, p.numID = int(v), true
				}
				return nil
			})
		case w("bidi"):
			f.RightToLeft = model.Some(on(se))
		case w("spacing"):
			if v, ok := number(se, "before"); ok {
				f.SpaceBefore = model.Some(v * model.Twip)
			}
			if v, ok := number(se, "after"); ok {
				f.SpaceAfter = model.Some(v * model.Twip)
			}
			if v, ok := number(se, "line"); ok {
				switch attr(se, "lineRule") {
				case "exact":
					f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: v * model.Twip})
				case "atLeast":
					f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineAtLeast, Height: v * model.Twip})
				default: // in 240ths of a line
					f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: float64(v) / singleLine})
				}
			}
		case w("ind"):
			if v, ok := numberOf(se, "left", "start"); ok {
				f.IndentLeft = model.Some(v * model.Twip)
			}
			if v, ok := numberOf(se, "right", "end"); ok {
				f.IndentRight = model.Some(v * model.Twip)
			}
			if v, ok := number(se, "hanging"); ok {
				f.FirstLine = model.Some(-v * model.Twip)
			} else if v, ok := number(se, "firstLine"); ok {
				f.FirstLine = model.Some(v * model.Twip)
			}
		case w("jc"):
			if a, ok := alignments[attr(se, "val")]; ok {
				f.Align = model.Some(a)
			}
		case w("outlineLvl"):
			if v, ok := number(se, "val"); ok && v >= 0 && v < 9 {
				p.outline = int(v) + 1
			}
		case w("rPr"): // of the mark that ends the paragraph
			mark, _, err := r.readRunFormat(x)
			p.hiddenMark = mark.Hidden
			return err
		}
		return nil
	})
	return p, err
}

// highlightColors are the colors of the values of w:highlight.
var highlightColors = func() map[string]model.Color {
	m := make(map[string]model.Color, len(highlights))
	for c, name := range highlights {
		m[name] = c
	}
	return m
}()

// underlineKinds are the underlines of the values of w:u: those kells has
// not, as the nearest.
var underlineKinds = map[string]model.Underline{
	"none": model.UnderlineNone, "single": model.UnderlineSingle, "words": model.UnderlineSingle,
	"double": model.UnderlineDouble, "thick": model.UnderlineThick,
	"dotted": model.UnderlineDotted, "dottedHeavy": model.UnderlineDotted,
	"dash": model.UnderlineDashed, "dashedHeavy": model.UnderlineDashed, "dashLong": model.UnderlineDashed,
	"dashLongHeavy": model.UnderlineDashed, "dotDash": model.UnderlineDashed, "dashDotHeavy": model.UnderlineDashed,
	"dotDotDash": model.UnderlineDotted, "dashDotDotHeavy": model.UnderlineDotted,
	"wave": model.UnderlineWavy, "wavyHeavy": model.UnderlineWavy, "wavyDouble": model.UnderlineWavy,
}

var vertAlignKinds = map[string]model.VertAlign{"baseline": model.Baseline, "superscript": model.Superscript, "subscript": model.Subscript}

// readRunFormat reads a w:rPr: the format and the ID of the character
// style.
func (r *reader) readRunFormat(x *xmlx.Reader) (model.RunFormat, string, error) {
	var f model.RunFormat
	style := ""
	r.autoColor = false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("rStyle"):
			style = attr(se, "val")
		case w("rFonts"):
			f.Font = cmp.Or(r.font(se, "asciiTheme", "ascii"), r.font(se, "hAnsiTheme", "hAnsi"))
			f.EastAsianFont, f.ComplexFont = r.font(se, "eastAsiaTheme", "eastAsia"), r.font(se, "cstheme", "cs")
		case w("b"):
			f.Bold = model.Some(on(se))
		case w("i"):
			f.Italic = model.Some(on(se))
		case w("caps"):
			f.Caps = model.Some(on(se))
		case w("smallCaps"):
			f.SmallCaps = model.Some(on(se))
		case w("strike"), w("dstrike"):
			if on(se) || !f.Strike.Set {
				f.Strike = model.Some(on(se))
			}
		case w("color"):
			if c, ok := r.color(se, "val", linkOfColor); ok {
				f.Color = model.Some(c)
			}
			r.autoColor = !f.Color.Set
		case w("spacing"):
			if v, ok := number(se, "val"); ok {
				f.LetterSpacing = model.Some(v * model.Twip)
			}
		case w("vanish"):
			f.Hidden = model.Some(on(se))
		case w("sz"):
			if v, ok := number(se, "val"); ok && v > 0 {
				f.Size = model.Some(v * model.HalfPoint)
			}
		case w("highlight"):
			if c, ok := highlightColors[attr(se, "val")]; ok {
				f.Highlight = model.Some(c)
			}
		case w("u"):
			if u, ok := underlineKinds[attr(se, "val")]; ok {
				f.Underline = model.Some(u)
			}
		case w("shd"):
			if fill := r.readShade(se).Value; fill.Filled && !f.Highlight.Set {
				f.Highlight = model.Some(fill.Color)
			}
		case w("vertAlign"):
			if v, ok := vertAlignKinds[attr(se, "val")]; ok {
				f.VertAlign = model.Some(v)
			}
		case w("lang"):
			f.Language = attr(se, "val")
		}
		return nil
	})
	return f, style, err
}

// readParagraph reads a w:p: its format, its style, its list, and its runs,
// those of hyperlinks, fields and the containers that hold runs included,
// those deleted left out. A column break that starts it is its break.
func (r *reader) readParagraph(x *xmlx.Reader) (*model.Paragraph, error) {
	p := &model.Paragraph{}
	r.fields, r.breaks = nil, r.breaks[:0]
	var read func(link string) error
	read = func(link string) error {
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case w("pPr"):
				pf, err := r.readParagraphFormat(x)
				if err != nil {
					return err
				}
				p.Format, p.Style, p.HiddenMark = pf.format, r.styleName(pf.style), pf.hiddenMark
				r.setList(p, r.listOf(pf))
			case w("r"):
				return r.readRun(x, p, link)
			case w("hyperlink"):
				target := ""
				if id, ok := xmlx.Attr(se, opc.NSRelationship, "id"); ok && r.rels[id].External {
					target = r.rels[id].Target
				}
				if a := attr(se, "anchor"); target == "" && a != "" {
					target = "#" + a
				}
				return read(target)
			case w("fldSimple"):
				code := attr(se, "instr")
				kind := wordfield.Kind(code)
				if kind == model.NoField {
					return read(cmp.Or(wordfield.Link(code), link)) // its result, as text
				}
				// The field, of the format of the run of its result.
				var result model.Paragraph
				err := x.Children(func(se xml.StartElement) error {
					if se.Name == w("r") {
						return r.readRun(x, &result, "")
					}
					return nil
				})
				run := &model.Run{Field: kind, Link: link}
				if len(result.Runs) > 0 {
					run.Format, run.Style = result.Runs[0].Format, result.Runs[0].Style
				}
				p.Runs = append(p.Runs, run)
				return err
			case w("ins"), w("moveTo"), w("smartTag"), w("customXml"), w("sdt"), w("sdtContent"), w("bdo"), w("dir"):
				return read(link)
			}
			return nil
		})
	}
	return p, read("")
}

// styleName returns the name of the paragraph style of ID id, "" for the
// default one.
func (r *reader) styleName(id string) string {
	if id == "" || id == r.normal {
		return ""
	}
	if name, ok := r.styles[id]; ok && name != model.NormalStyle {
		return name
	}
	return ""
}

// listOf returns the list and level of a paragraph of format pf: those of
// its w:numPr, or else those of its style or the styles it is based on,
// at the level its w:numPr gives when it gives one.
func (r *reader) listOf(pf paragraphFormat) numPr {
	if pf.numID {
		return pf.num
	}
	id := pf.style
	if id == "" {
		id = r.normal
	}
	for range 16 {
		if num, ok := r.styleLists[id]; ok {
			if pf.numLevel {
				num.level = pf.num.level
			}
			return num
		}
		if id = r.basedOn[id]; id == "" {
			break
		}
	}
	return numPr{}
}

// setList makes p an item of the list of num, restarting its numbering at
// the first item of a w:num that restarts it.
func (r *reader) setList(p *model.Paragraph, num numPr) {
	l := r.lists[num.id]
	if l == nil {
		return
	}
	p.List, p.ListLevel = l, min(max(num.level, 0), model.ListLevels-1)
	if rs, ok := r.restarts[num.id]; ok && !r.started[num.id] && rs[0] == p.ListLevel {
		p.Restart = rs[1]
	}
	r.started[num.id] = true
}

// readRun reads a w:r of p, of hyperlink target link: its format, then its
// text, tabs and line breaks as "\t" and "\n", and its pictures, each a run
// of its own; field codes and deleted text left out. Its page and column
// breaks go to r.breaks, for the breaker.
func (r *reader) readRun(x *xmlx.Reader, p *model.Paragraph, link string) error {
	var run model.Run
	var text strings.Builder
	// flush adds the text read so far as a run.
	flush := func() {
		if text.Len() > 0 {
			added := run
			added.Text, added.Link = text.String(), cmp.Or(r.fields.Link(), link)
			p.Runs = append(p.Runs, &added)
		}
		text.Reset()
	}
	write := func(s string) {
		if r.fields.Visible() {
			text.WriteString(s)
		}
	}
	shape := func(sh *model.Shape) {
		if sh != nil {
			flush()
			sh.LinkTo(cmp.Or(r.fields.Link(), link))
			sh.Hidden = sh.Hidden || r.index.Hides(p, &run)
			p.Runs = append(p.Runs, &model.Run{Shape: sh})
		}
	}
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("drawing"):
			sh, err := r.readDrawing(x)
			shape(sh)
			return err
		case w("pict"):
			sh, err := r.readVML(x)
			shape(sh)
			return err
		case xml.Name{Space: nsV, Local: "shape"}:
			sh, err := r.readVMLShape(x, se, nil, 0)
			shape(sh)
			return err
		case w("fldChar"):
			flush()
			r.fieldChar(se, p, run.Format, run.Style, link)
		case w("instrText"):
			code, err := x.Text()
			r.fields.AddCode(code)
			return err
		case xml.Name{Space: xmlx.NSCompatibility, Local: "AlternateContent"}:
			// Its first choice kells reads, a shape of Word, or else its
			// fallback, VML, which holds what its choice holds.
			done := false
			return x.Children(func(se xml.StartElement) error {
				switch {
				case done:
				case se.Name == xml.Name{Space: xmlx.NSCompatibility, Local: "Choice"} && understood(se):
					done = true
					return x.Children(func(se xml.StartElement) error {
						if se.Name == w("drawing") {
							sh, err := r.readDrawing(x)
							shape(sh)
							return err
						}
						return nil
					})
				case se.Name == xml.Name{Space: xmlx.NSCompatibility, Local: "Fallback"}:
					done = true
					return x.Children(func(se xml.StartElement) error {
						if se.Name == w("pict") {
							sh, err := r.readVML(x)
							shape(sh)
							return err
						}
						return nil
					})
				}
				return nil
			})
		case w("rPr"):
			f, style, err := r.readRunFormat(x)
			run.Format, run.Style = f, r.styles[style]
			return err
		case w("t"):
			t, err := x.Text()
			write(t)
			return err
		case w("tab"), w("ptab"):
			write("\t")
		case w("br"):
			switch attr(se, "type") {
			case "", "textWrapping":
				write("\n")
			case "page", "column":
				flush()
				kind := model.PageBreak
				if attr(se, "type") == "column" {
					kind = model.ColumnBreak
				}
				if !r.index.Hides(p, &run) {
					r.breaks = append(r.breaks, model.RunBreak{At: len(p.Runs), Kind: kind})
				}
			}
		case w("cr"):
			write("\n")
		case w("noBreakHyphen"):
			write("\u2011")
		case w("softHyphen"):
			write("\u00ad")
		case w("sym"):
			if v, err := strconv.ParseUint(attr(se, "char"), 16, 32); err == nil && utf8.ValidRune(rune(v)) {
				own := run.Format.Font
				font := cmp.Or(attr(se, "font"), own)
				if font != own { // a run apart
					flush()
					run.Format.Font = font
				}
				write(string(rune(v)))
				if font != own {
					flush()
					run.Format.Font = own
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	flush()
	return nil
}
