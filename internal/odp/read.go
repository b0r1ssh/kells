package odp

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"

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

// graphicStyle is what a graphic style sets of the look of a shape, over
// the style it inherits from.
type graphicStyle struct {
	parent                 string
	stroke, fill           model.Opt[string] // none, solid, dash, gradient...
	strokeColor, fillColor model.Opt[model.Color]
	strokeWidth            model.Opt[int64]
	markerStart, markerEnd model.Opt[string]
}

// reader reads the parts of an odp file into a presentation.
type reader struct {
	zr       *zipx.Reader
	p        *model.Presentation
	fonts    map[string]string // the family of each font face, by its name
	auto     map[string]*autoStyle
	graphics map[string]*graphicStyle // named and automatic, by name
	defaults *graphicStyle            // the default graphic style
	// layouts gives the size of the pages of each page layout, masters
	// the page layout of each master page, and master the master page of
	// the first slide.
	layouts map[string][2]int64
	masters map[string]string
	master  string
	// pageMaster is the master page of the slide read.
	pageMaster string
	// columns gives the width of each style of table columns, cells the
	// look of each style of table cells.
	columns map[string]int64
	cells   map[string]*cellLook
	// pages gives the look of each style of slides; fillImages the
	// picture of each fill image, gradients the first color of each
	// gradient; pageLayouts the classes of the placeholders of each
	// presentation page layout; masterFrames the frames of the
	// placeholders of each master page by class; fonts of styles the font
	// of each presentation style.
	pages        map[string]*pageStyle
	fillImages   map[string]string
	gradients    map[string]model.Color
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
	hidden          bool
	fill            string
	color           model.Opt[model.Color]
	image, gradient string
}

// Read reads the presentation of zr, an odp file: its properties, the size
// of its slides and its slides, in order, with their shapes.
func Read(zr *zipx.Reader) (*model.Presentation, error) {
	r := &reader{
		zr: zr, p: &model.Presentation{}, fonts: map[string]string{}, auto: map[string]*autoStyle{},
		graphics: map[string]*graphicStyle{}, layouts: map[string][2]int64{}, masters: map[string]string{},
		columns: map[string]int64{}, cells: map[string]*cellLook{},
		pages: map[string]*pageStyle{}, fillImages: map[string]string{}, gradients: map[string]model.Color{},
		pageLayouts: map[string][]string{}, masterFrames: map[string]map[string]model.Rect{}, styleFonts: map[string]string{},
		masterStyles: map[string]string{},
	}
	// Properties damaged do not keep the presentation from being read, as
	// office suites open it.
	if m, err := odf.ReadMeta(zr); err == nil {
		r.p.Meta = m
	} else if !errors.Is(err, errs.ErrCorrupt) {
		return nil, err
	}
	if zr.File("styles.xml") != nil {
		if err := r.readXML("styles.xml", r.readStylesPart); err != nil {
			return nil, err
		}
	}
	if err := r.readXML("content.xml", r.readContent); err != nil {
		return nil, err
	}
	master := r.master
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
	r.p.Original = odf.Keep(zr, formatName)
	return r.p, nil
}

// readXML reads the XML part called name with fn, inside its root.
func (r *reader) readXML(name string, fn func(x *xmlx.Reader) error) error {
	rc, err := r.zr.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := fn(x); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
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
				g := &graphicStyle{}
				r.defaults = g
				return r.readGraphicProperties(x, g, "")
			}
		case name(odf.NSDraw, "fill-image"):
			r.fillImages[attr(se, odf.NSDraw, "name")] = attr(se, odf.NSXLink, "href")
		case name(odf.NSDraw, "gradient"):
			if c, ok := odf.ParseColor(attr(se, odf.NSDraw, "start-color")); ok {
				r.gradients[attr(se, odf.NSDraw, "name")] = c
			}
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
				g := &graphicStyle{parent: attr(se, odf.NSStyle, "parent-style-name")}
				r.graphics[n] = g
				return r.readGraphicProperties(x, g, n)
			case "drawing-page":
				ps := &pageStyle{}
				r.pages[n] = ps
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name(odf.NSStyle, "drawing-page-properties") {
						return nil
					}
					ps.hidden = attr(se, odf.NSPresentation, "visibility") == "hidden"
					ps.fill = attr(se, odf.NSDraw, "fill")
					if c, ok := odf.ParseColor(attr(se, odf.NSDraw, "fill-color")); ok {
						ps.color = model.Some(c)
					}
					ps.image, ps.gradient = attr(se, odf.NSDraw, "fill-image-name"), attr(se, odf.NSDraw, "fill-gradient-name")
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
				l := &cellLook{}
				r.cells[n] = l
				return r.readCellStyle(x, l)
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

// readGraphicProperties reads the style:graphic-properties of a graphic
// or presentation style, called n, into g, and the font of its text.
func (r *reader) readGraphicProperties(x *xmlx.Reader, g *graphicStyle, n string) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSStyle, "text-properties") {
			var f model.RunFormat
			odf.ReadTextProperties(se, r.fonts, &f)
			if f.Font != "" {
				r.styleFonts[n] = f.Font
			}
			return nil
		}
		if se.Name != name(odf.NSStyle, "graphic-properties") {
			return nil
		}
		if v := attr(se, odf.NSDraw, "stroke"); v != "" {
			g.stroke = model.Some(v)
		}
		if c, ok := odf.ParseColor(attr(se, nsSVG, "stroke-color")); ok {
			g.strokeColor = model.Some(c)
		}
		if v, ok := odf.ParseLength(attr(se, nsSVG, "stroke-width")); ok {
			g.strokeWidth = model.Some(max(v, 0))
		}
		if v := attr(se, odf.NSDraw, "fill"); v != "" {
			g.fill = model.Some(v)
		}
		if c, ok := odf.ParseColor(attr(se, odf.NSDraw, "fill-color")); ok {
			g.fillColor = model.Some(c)
		}
		if v, ok := xmlx.Attr(se, odf.NSDraw, "marker-start"); ok {
			g.markerStart = model.Some(strings.TrimSpace(v))
		}
		if v, ok := xmlx.Attr(se, odf.NSDraw, "marker-end"); ok {
			g.markerEnd = model.Some(strings.TrimSpace(v))
		}
		return nil
	})
}

// look returns what the graphic style called n sets, with what the styles
// it inherits from and the default style set.
func (r *reader) look(n string) graphicStyle {
	var out graphicStyle
	merge := func(g *graphicStyle) {
		if g == nil {
			return
		}
		set := func(o *model.Opt[string], v model.Opt[string]) {
			if !o.Set {
				*o = v
			}
		}
		set(&out.stroke, g.stroke)
		set(&out.fill, g.fill)
		set(&out.markerStart, g.markerStart)
		set(&out.markerEnd, g.markerEnd)
		if !out.strokeColor.Set {
			out.strokeColor = g.strokeColor
		}
		if !out.fillColor.Set {
			out.fillColor = g.fillColor
		}
		if !out.strokeWidth.Set {
			out.strokeWidth = g.strokeWidth
		}
	}
	seen := map[string]bool{}
	for n != "" && !seen[n] {
		seen[n] = true
		g := r.graphics[n]
		if g == nil {
			break
		}
		merge(g)
		n = g.parent
	}
	merge(r.defaults)
	return out
}

// arrowhead returns the arrowhead of a marker, by the names LibreOffice
// gives them.
func arrowhead(marker string) model.Arrowhead {
	m := strings.ToLower(odf.DisplayName(marker))
	switch {
	case m == "":
		return model.NoArrowhead
	case strings.Contains(m, "concave"):
		return model.StealthArrowhead
	case strings.Contains(m, "circle"), strings.Contains(m, "oval"):
		return model.OvalArrowhead
	case strings.Contains(m, "square"), strings.Contains(m, "diamond"):
		return model.DiamondArrowhead
	case strings.HasPrefix(m, "line"):
		return model.OpenArrowhead
	}
	return model.TriangleArrowhead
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
					if r.master == "" {
						r.master = attr(se, odf.NSDraw, "master-page-name")
					}
					s := &model.Slide{}
					r.p.Slides = append(r.p.Slides, s)
					return r.readPage(x, se, s)
				})
			})
		}
		return nil
	})
}

// shapeKinds gives the kind of the shapes of each element kells models.
var shapeKinds = map[xml.Name]model.ShapeKind{
	name(odf.NSDraw, "rect"): model.RectangleShape, name(odf.NSDraw, "ellipse"): model.EllipseShape,
	name(odf.NSDraw, "circle"): model.EllipseShape, name(odf.NSDraw, "custom-shape"): model.RectangleShape,
	name(odf.NSDraw, "frame"): model.TextBoxShape, name(odf.NSDraw, "line"): model.LineShape,
	name(odf.NSDraw, "connector"): model.LineShape,
}

// readShapes reads the shapes of a page or a group into shapes, those of
// its groups among them.
func (r *reader) readShapes(x *xmlx.Reader, shapes *[]*model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name == name(odf.NSDraw, "g") {
			return r.readShapes(x, shapes)
		}
		kind, ok := shapeKinds[se.Name]
		if !ok {
			return nil
		}
		sh, err := r.readShape(x, se, kind)
		if sh != nil {
			*shapes = append(*shapes, sh)
		}
		return err
	})
}

// readShape reads the shape se of kind: its frame, or its points for a
// line, its look, its alternative text and its paragraphs. A frame is a
// text box when it holds a draw:text-box; kells reads no other frames yet.
func (r *reader) readShape(x *xmlx.Reader, se xml.StartElement, kind model.ShapeKind) (*model.Shape, error) {
	sh := &model.Shape{Kind: kind}
	if kind == model.LineShape {
		x1, y1 := length(se, nsSVG, "x1"), length(se, nsSVG, "y1")
		x2, y2 := length(se, nsSVG, "x2"), length(se, nsSVG, "y2")
		sh.Frame = model.Rect{X: min(x1, x2), Y: min(y1, y2), Width: max(x1, x2) - min(x1, x2), Height: max(y1, y2) - min(y1, y2)}
		sh.FlipH, sh.FlipV = x1 > x2, y1 > y2
	} else {
		sh.Frame = model.Rect{X: length(se, nsSVG, "x"), Y: length(se, nsSVG, "y"),
			Width: max(length(se, nsSVG, "width"), 0), Height: max(length(se, nsSVG, "height"), 0)}
	}
	style := attr(se, odf.NSDraw, "style-name")
	if style == "" {
		style = attr(se, odf.NSPresentation, "style-name")
	}
	look := r.look(style)
	class := attr(se, odf.NSPresentation, "class")
	if sh.Frame.Width == 0 && sh.Frame.Height == 0 && class != "" {
		sh.Frame = r.masterFrames[r.pageMaster][class] // a placeholder where its master has it
	}
	textBox := false
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSDraw, "image"):
			if kind == model.TextBoxShape && sh.Picture == nil && sh.PictureLink == "" {
				return r.readImage(se, sh)
			}
		case name(odf.NSTable, "table"):
			if kind == model.TextBoxShape && sh.Table == nil {
				t, err := r.readTable(x, sh.Frame.Width)
				if t != nil {
					sh.Kind, sh.Table = model.TableShape, t
				}
				return err
			}
		case name(nsSVG, "desc"):
			t, err := x.Text()
			sh.Alt = strings.TrimSpace(t)
			return err
		case name(nsSVG, "title"):
			t, err := x.Text()
			if sh.Alt == "" {
				sh.Alt = strings.TrimSpace(t)
			}
			return err
		case name(odf.NSDraw, "text-box"):
			textBox = true
			return r.readParagraphs(x, &sh.Paragraphs)
		case name(odf.NSDraw, "enhanced-geometry"):
			switch attr(se, odf.NSDraw, "type") {
			case "ellipse", "circle":
				sh.Kind = model.EllipseShape
			}
			sh.FlipH = attr(se, odf.NSDraw, "mirror-horizontal") == "true"
			sh.FlipV = attr(se, odf.NSDraw, "mirror-vertical") == "true"
		case name(odf.NSText, "p"), name(odf.NSText, "h"):
			if kind == model.LineShape || kind == model.TextBoxShape {
				return nil
			}
			p, err := r.readParagraph(x, se)
			sh.Paragraphs = append(sh.Paragraphs, p)
			return err
		case name(odf.NSText, "list"):
			if kind == model.LineShape || kind == model.TextBoxShape {
				return nil
			}
			return r.readParagraphs(x, &sh.Paragraphs)
		}
		return nil
	})
	if err != nil {
		return nil, err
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
	if len(sh.Paragraphs) == 1 && len(sh.Paragraphs[0].Runs) == 0 && sh.Paragraphs[0].Format == (model.ParagraphFormat{}) {
		sh.Paragraphs = nil // the empty paragraph of a shape without text
	}
	if look.stroke.Set && look.stroke.Value != "none" {
		sh.HasLine, sh.Line, sh.LineWidth = true, look.strokeColor.Value, look.strokeWidth.Value
	}
	if sh.Kind == model.LineShape {
		sh.HeadEnd, sh.TailEnd = arrowhead(look.markerStart.Value), arrowhead(look.markerEnd.Value)
		sh.Paragraphs = nil
	} else if look.fill.Set && look.fill.Value != "none" {
		sh.HasFill, sh.Fill = true, look.fillColor.Value
	}
	return sh, nil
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
