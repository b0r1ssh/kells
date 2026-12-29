package odp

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

// autoStyle is an automatic style of paragraphs or text.
type autoStyle struct {
	family string
	para   model.ParagraphFormat
	text   model.RunFormat
}

// reader reads the parts of an odp file into a presentation.
type reader struct {
	// jumps are the shapes a click on which goes to a page, by its name,
	// which pageNames gives once all are read.
	jumps     map[*model.Shape]string
	pageNames map[string]*model.Slide
	// conns joins the connectors of the page read to their shapes.
	conns odf.Connections

	zr       *zipx.Reader
	p        *model.Presentation
	fonts    map[string]string // the family of each font face, by its name
	auto     map[string]*autoStyle
	graphics *odf.GraphicStyles
	// layouts gives the size of the pages of each page layout, and masters
	// the page layout of each master page.
	layouts map[string][2]int64
	masters map[string]string
	// slide is the slide read, and pageMaster its master page.
	slide      *model.Slide
	pageMaster string
	// columns gives the width of each style of table columns, cells what
	// each style of table cells sets, templates the table templates, and
	// tables the table styles they stand for; cellLooks the looks worked out.
	columns   map[string]int64
	cells     map[string]*cellStyle
	templates map[string]*templateStyles
	tables    model.TableIndex
	cellLooks map[[2]string]model.CellLook
	// pages gives the look of each style of slides; pageLayouts the
	// classes of the placeholders of each presentation page layout;
	// masterFrames the frames of the placeholders of each master page by
	// class; fonts of styles the font of each presentation style.
	pages        map[string]*pageStyle
	pageLayouts  map[string][]string
	masterFrames map[string]map[string]model.Rect
	styleFonts   map[string]string
	// masterStyles gives the style of each master page, which holds its
	// background.
	masterStyles map[string]string
}

// pageStyle is what the style of a slide sets: whether the slide show
// skips it, and its background.
type pageStyle struct {
	hidden bool
	fill   odf.GraphicStyle // that of its background
}

// Read reads the presentation of the package of src, an odp file: its
// properties, the size of its slides and its slides, in order, with their
// shapes.
func (Codec) Read(src *codec.Source) (*model.Presentation, error) {
	zr := src.Zip
	r := &reader{
		zr: zr, p: &model.Presentation{}, fonts: map[string]string{}, auto: map[string]*autoStyle{},
		graphics: odf.NewGraphicStyles(zr), layouts: map[string][2]int64{}, masters: map[string]string{},
		columns: map[string]int64{}, cells: map[string]*cellStyle{}, cellLooks: map[[2]string]model.CellLook{},
		templates:   map[string]*templateStyles{},
		pages:       map[string]*pageStyle{},
		pageLayouts: map[string][]string{}, masterFrames: map[string]map[string]model.Rect{}, styleFonts: map[string]string{},
		masterStyles: map[string]string{}, jumps: map[*model.Shape]string{}, pageNames: map[string]*model.Slide{},
	}
	// Properties damaged do not keep the presentation from being read, as
	// office suites open it.
	if m, err := odf.ReadMeta(zr); err == nil {
		r.p.Meta = m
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
	for sh, page := range r.jumps {
		if s := r.pageNames[page]; s != nil {
			sh.Action = model.Action{Kind: model.SlideAction, Slide: s}
		}
	}
	if len(r.p.Slides) == 0 {
		r.readMaster("")
	}
	r.p.Original = odf.Keep(zr, formatName)
	r.p.ModifyPassword = odf.ReadModifyPassword(zr)
	return r.p, nil
}

// readMaster gives the presentation what it has of the master page called
// master, that of its first slide, or else of the first one by name: the size
// of its slides, the fonts of its theme and, over these, its table styles.
func (r *reader) readMaster(master string) {
	if master == "" {
		for name := range r.masters {
			if master == "" || name < master {
				master = name
			}
		}
	}
	if size, ok := r.layouts[r.masters[master]]; ok && size[0] > 0 && size[1] > 0 &&
		(size[0] != model.DefaultSlideWidth || size[1] != model.DefaultSlideHeight) {
		r.p.SlideWidth, r.p.SlideHeight = size[0], size[1]
	}
	// The fonts of the theme, of the titles and of the content of the
	// master, as the writer writes them.
	if f := r.styleFonts[master+"-title"]; f != model.DefaultHeadingFont {
		r.p.HeadingFont = f
	}
	if f := r.styleFonts[master+"-outline1"]; f != model.DefaultBodyFont {
		r.p.BodyFont = f
	}
	text := r.p.TableText()
	for _, s := range r.p.TableStyles {
		r.tableStyle(s, text)
	}
	r.tables = r.p.TableStyles.SlideIndex()
}

func name(space, local string) xml.Name { return xml.Name{Space: space, Local: local} }

func attr(se xml.StartElement, space, local string) string {
	v, _ := xmlx.Attr(se, space, local)
	return strings.TrimSpace(v)
}

func length(se xml.StartElement, space, local string) int64 {
	v, _ := odf.ParseLength(attr(se, space, local))
	return v
}

// readStylesPart reads styles.xml: its fonts, the default and named
// graphic styles, the page layouts and the master pages.
func (r *reader) readStylesPart(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.fonts)
		case name(odf.NSOffice, "styles"), name(odf.NSOffice, "automatic-styles"):
			return r.readStyles(x)
		case name(odf.NSOffice, "master-styles"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name(odf.NSStyle, "master-page") {
					return nil
				}
				n := attr(se, odf.NSStyle, "name")
				r.masters[n] = attr(se, odf.NSStyle, "page-layout-name")
				r.masterStyles[n] = attr(se, odf.NSDraw, "style-name")
				frames := map[string]model.Rect{}
				r.masterFrames[n] = frames
				return x.Children(func(se xml.StartElement) error {
					if class := attr(se, odf.NSPresentation, "class"); se.Name == name(odf.NSDraw, "frame") && class != "" {
						frames[class] = model.Rect{X: length(se, nsSVG, "x"), Y: length(se, nsSVG, "y"),
							Width: max(length(se, nsSVG, "width"), 0), Height: max(length(se, nsSVG, "height"), 0)}
					}
					return nil
				})
			})
		}
		return nil
	})
}

// readStyles reads the styles of office:styles or office:automatic-styles:
// graphic styles, styles of paragraphs and text, and page layouts.
func (r *reader) readStyles(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSStyle, "default-style"):
			if attr(se, odf.NSStyle, "family") == "graphic" {
				g := &odf.GraphicStyle{}
				r.graphics.Default = g
				return r.readGraphicProperties(x, g, "")
			}
		case name(odf.NSDraw, "fill-image"):
			r.graphics.AddFillImage(se)
		case name(odf.NSDraw, "stroke-dash"):
			r.graphics.AddDash(se)
		case name(odf.NSDraw, "gradient"):
			r.graphics.AddGradient(x, se)
		case name(odf.NSDraw, "opacity"):
			r.graphics.AddOpacity(x, se)
		case name(odf.NSTable, "table-template"):
			return r.readTemplate(x, se)
		case name(odf.NSStyle, "presentation-page-layout"):
			n := attr(se, odf.NSStyle, "name")
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSPresentation, "placeholder") {
					r.pageLayouts[n] = append(r.pageLayouts[n], attr(se, odf.NSPresentation, "object"))
				}
				return nil
			})
		case name(odf.NSStyle, "style"):
			n := attr(se, odf.NSStyle, "name")
			switch attr(se, odf.NSStyle, "family") {
			case "graphic", "presentation":
				g := &odf.GraphicStyle{Parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.graphics.Add(n, g)
				return r.readGraphicProperties(x, g, n)
			case "drawing-page":
				ps := &pageStyle{}
				r.pages[n] = ps
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name(odf.NSStyle, "drawing-page-properties") {
						return nil
					}
					ps.hidden = attr(se, odf.NSPresentation, "visibility") == "hidden"
					ps.fill.ReadProperties(se)
					return nil
				})
			case "table-column":
				return x.Children(func(se xml.StartElement) error {
					if se.Name == name(odf.NSStyle, "table-column-properties") {
						r.columns[n] = max(length(se, odf.NSStyle, "column-width"), 0)
					}
					return nil
				})
			case "table-cell":
				s := &cellStyle{parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.cells[n] = s
				return r.readCellStyle(x, s)
			case "paragraph", "text":
				a := &autoStyle{family: attr(se, odf.NSStyle, "family")}
				r.auto[n] = a
				return x.Children(func(se xml.StartElement) error {
					switch se.Name {
					case name(odf.NSStyle, "paragraph-properties"):
						odf.ReadParagraphProperties(se, &a.para)
					case name(odf.NSStyle, "text-properties"):
						odf.ReadTextProperties(se, r.fonts, &a.text)
					}
					return nil
				})
			}
		case name(odf.NSStyle, "page-layout"):
			n := attr(se, odf.NSStyle, "name")
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSStyle, "page-layout-properties") {
					r.layouts[n] = [2]int64{length(se, odf.NSFO, "page-width"), length(se, odf.NSFO, "page-height")}
				}
				return nil
			})
		}
		return nil
	})
}

// readGraphicProperties reads the properties of a graphic or presentation
// style, called n, into g, and the font of its text.
func (r *reader) readGraphicProperties(x *xmlx.Reader, g *odf.GraphicStyle, n string) error {
	return x.Children(func(se xml.StartElement) error {
		g.Read(se)
		if se.Name == name(odf.NSStyle, "text-properties") {
			var f model.RunFormat
			odf.ReadTextProperties(se, r.fonts, &f)
			if f.Font != "" {
				r.styleFonts[n] = f.Font
			}
		}
		return nil
	})
}

// readContent reads content.xml: its fonts, its automatic styles, then its
// slides.
func (r *reader) readContent(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSOffice, "font-face-decls"):
			return odf.ReadFontFaces(x, r.fonts)
		case name(odf.NSOffice, "automatic-styles"):
			return r.readStyles(x)
		case name(odf.NSOffice, "body"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != name(odf.NSOffice, "presentation") {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name(odf.NSDraw, "page") {
						return nil
					}
					if len(r.p.Slides) == 0 {
						r.readMaster(attr(se, odf.NSDraw, "master-page-name"))
					}
					s := &model.Slide{}
					r.p.Slides = append(r.p.Slides, s)
					if page := attr(se, odf.NSDraw, "name"); page != "" {
						r.pageNames[page] = s
					}
					return r.readPage(x, se, s)
				})
			})
		}
		return nil
	})
}

// readG reads a draw:g, at depth among groups, into a group of its shapes,
// from its top left corner, with its alternative text and what a click on
// it does, which it adds to shapes; nothing for a group of no shape.
func (r *reader) readG(x *xmlx.Reader, shapes *[]*model.Shape, depth int) error {
	if depth >= model.MaxGroupDepth {
		return nil
	}
	var members []*model.Shape
	var self model.Shape // what the group has of its own
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSSVG, "desc"):
			t, err := x.Text()
			self.Alt = strings.TrimSpace(t)
			return err
		case name(odf.NSOffice, "event-listeners"):
			return r.readEvents(x, &self)
		}
		return r.readElement(x, se, &members, depth+1)
	})
	if len(members) > 0 {
		g := model.GroupOf(members)
		g.Alt, g.Action = self.Alt, self.Action
		if page, ok := r.jumps[&self]; ok {
			r.jumps[g] = page
		}
		*shapes = append(*shapes, g)
	}
	delete(r.jumps, &self)
	return err
}

// readElement reads se, an element of a page or a group, at depth among
// groups, into shapes: a shape, a group, or shapes in a draw:a, which a
// click on opens its link.
func (r *reader) readElement(x *xmlx.Reader, se xml.StartElement, shapes *[]*model.Shape, depth int) error {
	switch se.Name {
	case name(odf.NSDraw, "g"):
		return r.readG(x, shapes, depth)
	case name(odf.NSDraw, "a"):
		var linked []*model.Shape
		href := odf.Unhref(strings.TrimSpace(attr(se, odf.NSXLink, "href")))
		err := x.Children(func(se xml.StartElement) error { return r.readElement(x, se, &linked, depth) })
		for _, sh := range linked {
			if sh.Action.Kind == model.NoAction && href != "" {
				sh.Action = model.Action{Kind: model.LinkAction, Target: href}
			}
		}
		*shapes = append(*shapes, linked...)
		return err
	}
	kind, ok := odf.ShapeKinds[se.Name]
	if !ok {
		return nil
	}
	sh, err := r.readShape(x, se, kind)
	if sh != nil {
		*shapes = append(*shapes, sh)
	}
	return err
}

// readShape reads the shape se of kind: its frame, or its points for a
// line, its look, its alternative text and its paragraphs. A frame is a
// text box when it holds a draw:text-box; kells reads no other frames yet.
func (r *reader) readShape(x *xmlx.Reader, se xml.StartElement, kind model.ShapeKind) (*model.Shape, error) {
	style := attr(se, odf.NSDraw, "style-name")
	if style == "" {
		style = attr(se, odf.NSPresentation, "style-name")
	}
	look := r.graphics.Look(style)
	class := attr(se, odf.NSPresentation, "class")
	sh, textBox, err := odf.ReadShape(x, se, kind,
		func(sh *model.Shape, se xml.StartElement) error { return r.readShapeText(x, sh, se) },
		func(sh *model.Shape, se xml.StartElement) error {
			if se.Name == name(odf.NSOffice, "event-listeners") {
				return r.readEvents(x, sh)
			}
			return r.readShapeObject(x, sh, se)
		})
	if err != nil {
		return nil, err
	}
	r.conns.Read(se, sh)
	if sh.Frame.Width == 0 && sh.Frame.Height == 0 && class != "" {
		sh.Frame = r.masterFrames[r.pageMaster][class] // a placeholder where its master has it
	}
	if kind == model.TextBoxShape && !textBox && sh.Kind == model.TextBoxShape {
		return nil, nil // an object or a picture kells does not take
	}
	if sh.Kind == model.TextBoxShape && kind == model.TextBoxShape {
		switch class {
		case "", "text":
		case "title":
			sh.Placeholder = model.TitlePlaceholder
		case "subtitle":
			sh.Placeholder = model.SubtitlePlaceholder
		case "outline":
			sh.Placeholder = model.ContentPlaceholder
		case "header", "footer", "date-time", "page-number":
			if len(sh.Paragraphs) == 0 {
				return nil, nil // a placeholder its master fills
			}
		default:
			return nil, nil // the notes, or an object to insert
		}
	}
	if sh.Placeholder != model.ContentPlaceholder {
		for _, p := range sh.Paragraphs {
			p.ListLevel = 0 // the level of content only
		}
	}
	if sh.Kind == model.PictureShape || sh.Kind == model.TableShape {
		sh.Paragraphs = nil
	}
	look.Apply(sh)
	model.SettleText(sh)
	align, color := look.Text(sh, r.slide.Background)
	for _, p := range sh.Paragraphs {
		model.SettleParagraph(sh, p, align, color)
	}
	if sh.Placeholder != model.NoPlaceholder {
		sh.Text = model.TextFrame{} // a placeholder takes that of its master, which its presentation style holds
	}
	if sh.Kind == model.LineShape {
		sh.Paragraphs = nil
	}
	return sh, nil
}

// readShapeText reads the paragraphs of the shape sh that se holds: those
// of a text box or a list, or one paragraph.
func (r *reader) readShapeText(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	if se.Name == name(odf.NSText, "p") || se.Name == name(odf.NSText, "h") {
		p, err := r.readParagraph(x, se)
		sh.Paragraphs = append(sh.Paragraphs, p)
		return err
	}
	return r.readParagraphs(x, &sh.Paragraphs)
}

// readShapeObject reads what the frame sh holds besides text: a picture or
// a table, which makes it one.
func (r *reader) readShapeObject(x *xmlx.Reader, sh *model.Shape, se xml.StartElement) error {
	if sh.Kind != model.TextBoxShape {
		return nil
	}
	switch se.Name {
	case name(odf.NSDraw, "image"):
		if sh.Picture == nil && sh.PictureLink == "" {
			return r.readImage(se, sh)
		}
	case name(odf.NSTable, "table"):
		if sh.Table == nil {
			t, err := r.readTable(x, se, sh.Frame.Width)
			if t != nil {
				sh.Kind, sh.Table = model.TableShape, t
			}
			return err
		}
	}
	return nil
}

// readParagraphs reads the paragraphs of a text box or a list into ps,
// those of its lists among them, at the level of their list, from 0.
func (r *reader) readParagraphs(x *xmlx.Reader, ps *[]*model.Paragraph) error {
	return r.readLevel(x, ps, -1)
}

func (r *reader) readLevel(x *xmlx.Reader, ps *[]*model.Paragraph, level int) error {
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSText, "p"), name(odf.NSText, "h"):
			p, err := r.readParagraph(x, se)
			if err != nil {
				return err
			}
			p.ListLevel = min(max(level, 0), model.ListLevels-1)
			*ps = append(*ps, p)
			return nil
		case name(odf.NSText, "list"):
			return r.readLevel(x, ps, level+1)
		case name(odf.NSText, "list-item"), name(odf.NSText, "list-header"):
			return r.readLevel(x, ps, level)
		}
		return nil
	})
}

// span is the format and the hyperlink of the text read.
type span struct {
	format model.RunFormat
	link   string
}

// readParagraph reads a text:p or text:h, se: its format, then its runs,
// adjacent runs of the same format and link merged.
func (r *reader) readParagraph(x *xmlx.Reader, se xml.StartElement) (*model.Paragraph, error) {
	p := &model.Paragraph{}
	base := span{}
	if a, ok := r.auto[attr(se, odf.NSText, "style-name")]; ok && a.family == "paragraph" {
		p.Format, base.format = a.para, a.text
	}
	t := odf.NewText()
	cur := base
	flush := func() {
		text := t.Take()
		if text == "" {
			return
		}
		if n := len(p.Runs); n > 0 && p.Runs[n-1].Format == cur.format && p.Runs[n-1].Link == cur.link {
			p.Runs[n-1].Text += text
			return
		}
		p.Runs = append(p.Runs, model.Run{Text: text, Format: cur.format, Link: cur.link})
	}
	var read func(s span) error
	read = func(s span) error {
		return x.Mixed(func(se xml.StartElement) error {
			if se.Name.Space != odf.NSText {
				return nil // drawings and annotations are not text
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
			case "span", "a":
				flush()
				inner := s
				if se.Name.Local == "a" {
					inner.link = odf.Unhref(attr(se, odf.NSXLink, "href"))
				} else if a, ok := r.auto[attr(se, odf.NSText, "style-name")]; ok && a.family == "text" {
					inner.format = s.format.Overlay(a.text)
				}
				cur = inner
				err := read(inner)
				flush()
				cur = s
				return err
			case "note", "tracked-changes", "bookmark", "bookmark-start", "bookmark-end", "change", "change-start", "change-end":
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
