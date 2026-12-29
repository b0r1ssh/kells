package odp

import (
	"cmp"
	"encoding/xml"
	"errors"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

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
	text     odf.TextStyles
	graphics *odf.GraphicStyles
	// papers gives the size of the pages of each page layout, and pageStyles the look
	// of each style of pages.
	papers     map[string][2]int64
	pageStyles map[string]*pageStyle
	// pageLayouts are the presentation page layouts, in their order, and layoutNamed the
	// same by their names; pages and pageOf the master pages.
	pageLayouts []*pageLayout
	layoutNamed map[string]*pageLayout
	pages       []*pageMaster
	pageOf      map[string]*pageMaster
	masters     map[string]*pageMaster // those of masters, by the names people know them by
	// on is the master page read, or that of the slide read, behind the background that
	// the page shows, and held its placeholders.
	on     *pageMaster
	slide  bool // whether it is a slide
	behind model.Filling
	held   []*placeholder
	paper  string // the page layout of the first slide
	// even counts the shapes whose lines have the height that evenLines says, and uneven
	// those of text that do not say so.
	even, uneven int
	// columns gives the width of each style of table columns, cells what
	// each style of table cells sets, templates the table templates, and
	// tables the table styles they stand for; cellLooks the looks worked out.
	columns   map[string]int64
	cells     map[string]*cellStyle
	templates map[string]*templateStyles
	tables    model.TableIndex
	cellLooks map[[2]string]model.CellLook
	// shapeText is the style that gives the cells of tables the color of
	// their text.
	shapeText odf.GraphicStyle
}

// pageStyle is what the style of a page sets: whether the slide show skips it, whether it
// hides the shapes, or the background, of its master page, and its own background.
type pageStyle struct {
	hidden, bare, blank bool
	fill                odf.GraphicStyle
}

// Read reads the presentation of the package of src, an odp file: its
// properties, the size of its slides and its slides, in order, with their
// shapes.
func (Codec) Read(src *codec.Source) (*model.Presentation, error) {
	zr := src.Zip
	r := &reader{
		zr: zr, p: &model.Presentation{}, fonts: map[string]string{}, graphics: odf.NewGraphicStyles(zr),
		papers: map[string][2]int64{}, pageStyles: map[string]*pageStyle{}, layoutNamed: map[string]*pageLayout{},
		pageOf: map[string]*pageMaster{}, masters: map[string]*pageMaster{},
		columns: map[string]int64{}, cells: map[string]*cellStyle{}, cellLooks: map[[2]string]model.CellLook{}, templates: map[string]*templateStyles{},
		jumps: map[*model.Shape]string{}, pageNames: map[string]*model.Slide{},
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
	if len(r.pages) == 0 {
		theme := model.DefaultTheme
		r.begin(&pageMaster{theme: &theme, made: map[string]*model.Layout{}}, nil)
	}
	r.arrange()
	if err := odf.ReadXML(zr, "content.xml", r.readContent); err != nil {
		return nil, err
	}
	for sh, page := range r.jumps {
		if s := r.pageNames[page]; s != nil {
			sh.Action = model.Action{Kind: model.SlideAction, Slide: s}
		}
	}
	paper := r.pages[0].paper
	if len(r.p.Slides) > 0 {
		paper = r.paper
	}
	if w, h := r.papers[paper][0], r.papers[paper][1]; w > 0 && h > 0 && (!near(w, model.DefaultSlideWidth) || !near(h, model.DefaultSlideHeight)) {
		r.p.SlideWidth, r.p.SlideHeight = w, h
	}
	odf.SettleLinks(r.p)
	r.p.Original = odf.Keep(zr, formatName)
	// The height of the lines goes as in most shapes, unless the file says it for all.
	if r.even <= r.uneven && (r.graphics.Default == nil || !r.graphics.Default.EvenLines) {
		if r.p.Original == nil {
			r.p.Original = &model.Original{Format: formatName}
		}
		r.p.Original.Fragments = map[string][]byte{evenLines: []byte("false")}
	}
	r.p.ModifyPassword = odf.ReadModifyPassword(zr)
	return r.p, nil
}

// startTables gives the table styles of the presentation, whose theme is read, their
// formats, and makes them ready to read tables.
func (r *reader) startTables() {
	r.shapeText = r.graphics.Look(shapeStyle)
	text := model.SlideTableText(r.p.Theme)
	text.Run.Font = r.p.Theme.Font(text.Run.Font)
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
				return r.readMasterPage(x, se)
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
				r.graphics.Default = &odf.GraphicStyle{}
				return r.graphics.Read(x, r.fonts, r.graphics.Default)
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
			return r.readPageLayout(x, se)
		case name(odf.NSText, "list-style"):
			return r.text.Read(x, se, r.fonts, r.graphics.Picture)
		case name(odf.NSStyle, "style"):
			n := attr(se, odf.NSStyle, "name")
			switch attr(se, odf.NSStyle, "family") {
			case "graphic", "presentation":
				g := &odf.GraphicStyle{Parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.graphics.Add(n, g)
				return r.graphics.Read(x, r.fonts, g)
			case "drawing-page":
				ps := &pageStyle{}
				r.pageStyles[n] = ps
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name(odf.NSStyle, "drawing-page-properties") {
						return nil
					}
					ps.hidden = attr(se, odf.NSPresentation, "visibility") == "hidden"
					ps.bare = attr(se, odf.NSPresentation, "background-objects-visible") == "false"
					ps.blank = attr(se, odf.NSPresentation, "background-visible") == "false"
					return ps.fill.ReadProperties(x, se, nil)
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
				return r.text.Read(x, se, r.fonts, r.graphics.Picture)
			}
		case name(odf.NSStyle, "page-layout"):
			n := attr(se, odf.NSStyle, "name")
			return x.Children(func(se xml.StartElement) error {
				if se.Name == name(odf.NSStyle, "page-layout-properties") {
					r.papers[n] = [2]int64{length(se, odf.NSFO, "page-width"), length(se, odf.NSFO, "page-height")}
				}
				return nil
			})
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
					return r.readPage(x, se)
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
	sh, err := r.readShape(x, se, kind, depth)
	if sh != nil {
		*shapes = append(*shapes, sh)
	}
	return err
}

// readShape reads the shape se of kind, at depth among groups: its frame, or its points
// for a line, its look, its alternative text and its paragraphs. A frame is a text box
// when it holds a draw:text-box; kells reads no other frames yet, but for those of the
// placeholders of pages, which hold nothing when they are empty. What these set beside
// those that they take after is known when the page is read.
func (r *reader) readShape(x *xmlx.Reader, se xml.StartElement, kind model.ShapeKind, depth int) (*model.Shape, error) {
	ph := &placeholder{style: cmp.Or(attr(se, odf.NSDraw, "style-name"), attr(se, odf.NSPresentation, "style-name")),
		textStyle: attr(se, odf.NSDraw, "text-style-name"), class: attr(se, odf.NSPresentation, "class"),
		moved: attr(se, odf.NSPresentation, "user-transformed") == "true"}
	empty := attr(se, odf.NSPresentation, "placeholder") == "true"
	sh, textBox, err := odf.ReadShape(x, se, kind,
		func(sh *model.Shape, se xml.StartElement) error { return r.text.ShapeText(x, sh, se) },
		func(sh *model.Shape, se xml.StartElement) error {
			if se.Name == name(odf.NSOffice, "event-listeners") {
				return r.readEvents(x, sh)
			}
			return r.readShapeObject(x, sh, se)
		})
	if err != nil {
		return nil, err
	}
	ph.Shape = sh
	r.conns.Read(se, sh)
	if r.text.EvenLines(ph.textStyle) {
		r.even++
	} else if hasText(sh.Paragraphs) {
		r.uneven++
	}
	if frame := kind == model.TextBoxShape; frame && depth == 0 {
		sh.Placeholder = roleOf(ph.class)
		if known := sh.Placeholder != model.NoPlaceholder || ph.class == "" || ph.class == "text"; !known && sh.Kind == model.TextBoxShape {
			return nil, nil // the notes, or a page
		}
		if r.slide && sh.Placeholder.Footer() {
			if !hasText(sh.Paragraphs) {
				return nil, nil // a placeholder that its master page fills
			}
			sh.Placeholder = model.NoPlaceholder
		}
	}
	if kind == model.TextBoxShape && !textBox && sh.Kind == model.TextBoxShape && (!empty || sh.Placeholder == model.NoPlaceholder) {
		return nil, nil // an object or a picture kells does not take
	}
	if sh.Kind != model.TextBoxShape && sh.Kind != model.DrawnShape {
		sh.Paragraphs = nil
	}
	r.graphics.Look(ph.style).Apply(sh)
	sh.EachColor(r.settle)
	if sh.Placeholder != model.NoPlaceholder {
		r.held = append(r.held, ph)
		return sh, nil
	}
	model.SettleText(sh)
	odf.SettleShapeText(sh, r.on.theme, r.behind, model.SlideTableText(r.on.theme).Run, func(level int) odf.TextLook { return r.words(ph, level) })
	return sh, nil
}

// hasText reports whether ps have any text.
func hasText(ps []*model.Paragraph) bool {
	return slices.ContainsFunc(ps, func(p *model.Paragraph) bool {
		return slices.ContainsFunc(p.Runs, func(r *model.Run) bool { return r.Text != "" })
	})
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
