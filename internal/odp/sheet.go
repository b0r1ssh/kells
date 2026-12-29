package odp

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// sheet is a page whose shapes a part holds: a slide, or a master page.
type sheet struct {
	*part
	deck   *deck
	on     *masterPage
	page   model.Page
	shapes []*model.Shape
	look   string // its style, "" for none
	ids    map[*model.Shape]string
	// prompts are the texts of the placeholders of a master page, which has any: nil for
	// a slide.
	prompts map[*model.Shape][]*model.Paragraph
}

// classes are the presentation:class of the placeholders. Impress takes one of text for
// a title.
var classes = [...]string{
	model.TitlePlaceholder: "title", model.SubtitlePlaceholder: "subtitle", model.ContentPlaceholder: "outline",
	model.TextPlaceholder: "outline", model.PicturePlaceholder: "graphic", model.TablePlaceholder: "table",
	model.ChartPlaceholder: "chart", model.DiagramPlaceholder: "object", model.MediaPlaceholder: "object",
	model.DatePlaceholder: "date-time", model.FooterPlaceholder: "footer", model.NumberPlaceholder: "page-number",
}

// holdsText reports whether sh is written as a placeholder of text, and not as one of a
// picture, of a table or of another object, empty or not.
func holdsText(sh *model.Shape) bool {
	if sh.Placeholder == model.NoPlaceholder || sh.Kind != model.TextBoxShape {
		return false
	}
	switch classes[sh.Placeholder] {
	case "graphic", "table", "chart", "object":
		return len(sh.Paragraphs) > 0
	}
	return true
}

// add names the styles of the shapes of s, and adds it to its part; the shapes that
// connectors join are named after name.
func (s *sheet) add(name string) {
	s.sheets = append(s.sheets, s)
	s.ids = odf.ConnectionIDs(s.shapes, name+"c")
	s.graphics.On(s.on.theme, s.on.text)
	s.text.On(s.on.theme)
	for sh := range model.AllShapes(s.shapes) {
		switch {
		case sh.Kind == model.GroupShape:
			continue
		case holdsText(sh):
			class := classOf(sh.Placeholder)
			s.looks.add(s.placeholderLook(sh, class))
			s.graphics.AddPaint(s.deck.Shown(s.page, sh))
			ps := sh.Paragraphs
			if s.prompts != nil {
				ps = s.promptsOf(sh, class)
				s.prompts[sh] = ps
			}
			s.text.AddText(ps, s.inherited(sh, class))
			continue
		}
		if sh.Picture != nil {
			s.deck.pictures.Name(sh.Picture)
		}
		s.graphics.Add(s.deck.Shown(s.page, sh))
		s.text.AddShape(sh, odf.PlainText)
		if sh.Table != nil {
			for _, row := range s.tables.add(sh, s.on.theme).Cells {
				for i := range row {
					s.text.AddText(row[i].Paragraphs, odf.PlainText)
				}
			}
		}
	}
}

// placeholderLook returns the look of sh, a placeholder of class.
func (s *sheet) placeholderLook(sh *model.Shape, class int) placeholderLook {
	return placeholderLook{s.on.style + classStyles[class], s.on.looks[class], s.deck.lookOf(s.page, sh)}
}

// inherited returns what the text of sh, a placeholder of class, takes where it sets
// nothing.
func (s *sheet) inherited(sh *model.Shape, class int) odf.Inherited {
	levels, plain := s.deck.Levels(s.page, sh), s.on.plain()
	return func(level int) (all, styled model.TextLevel) {
		all, styled = plain.Overlay(levels.At(level)), s.on.styled(class, level)
		all.Run, styled.Run = s.on.named(all.Run), s.on.named(styled.Run)
		return all, styled
	}
}

// promptsOf returns the text of sh, a placeholder of class of a master page: one
// paragraph for each level, down to the last of a format that the styles of the page do
// not give, for them to have it; none when there is none, for Impress to show its own.
func (s *sheet) promptsOf(sh *model.Shape, class int) []*model.Paragraph {
	levels, given := s.deck.Levels(s.page, sh), s.on.levels[class]
	last := 0
	switch class {
	case objectClass:
		last = 1 // the one that slides show, a field
	case subtitleClass: // whose other levels have those of the content
		if content := s.on.levels[outlineClass]; len(content) > 1 {
			given = append(given[:1:1], content[1:]...)
		}
		fallthrough
	case outlineClass:
		for i := range model.ListLevels {
			if levels.At(i) != given.At(i) {
				last = i + 1
			}
		}
	default:
		if levels.At(0) != given.At(0) {
			last = 1
		}
	}
	ps := make([]*model.Paragraph, last)
	for i := range ps {
		ps[i] = &model.Paragraph{ListLevel: i, Runs: []*model.Run{{Text: sh.Placeholder.Prompt(i)}}}
	}
	return ps
}

// write writes the shapes of s, which add named the styles of.
func (s *sheet) write(x *xmlx.Writer) {
	s.graphics.On(s.on.theme, s.on.text)
	s.writeShapes(x, s.shapes, 0, 0, 0)
}

// writeShapes writes shapes, moved by dx across and dy down to their place on the page,
// those of a group, depth among groups, in a draw:g, with its alternative text and what a
// click on it does, from its top left corner.
func (s *sheet) writeShapes(x *xmlx.Writer, shapes []*model.Shape, dx, dy int64, depth int) {
	for _, sh := range shapes {
		if sh.Kind == model.GroupShape {
			if depth < model.MaxGroupDepth {
				x.Start("draw:g")
				odf.WriteDesc(x, sh)
				writeEvents(x, sh.Action, s.deck.names)
				s.writeShapes(x, sh.Shapes, dx+sh.Frame.X, dy+sh.Frame.Y, depth+1)
				x.End()
			}
			continue
		}
		if dx != 0 || dy != 0 {
			moved := *sh
			moved.Frame.X += dx
			moved.Frame.Y += dy
			if id, ok := s.ids[sh]; ok {
				s.ids[&moved] = id // the shape moved keeps the ID of the shape
			}
			sh = &moved
		}
		switch {
		case holdsText(sh):
			s.writePlaceholder(x, sh)
		case sh.Kind == model.TableShape:
			if sh.Table != nil {
				s.writeTable(x, sh)
			}
		case sh.Kind == model.PictureShape || sh.Placeholder != model.NoPlaceholder:
			s.writePicture(x, sh)
		default:
			odf.WriteShape(x, sh, s.graphics.Name(sh), func() { s.writeLayer(x) }, func() { writeEvents(x, sh.Action, s.deck.names) },
				true, odf.DrawUnit, s.ids, func() { s.text.WriteText(x, sh.Paragraphs) })
		}
	}
}

// writeLayer writes the layer of a shape of a master page: that of those which slides
// may hide.
func (s *sheet) writeLayer(x *xmlx.Writer) {
	if s.prompts != nil {
		x.Attr("draw:layer", "backgroundobjects")
	}
}

// writeFrame writes the attributes of the draw:frame of sh, turned by rotation: its layer,
// its ID, its place, and its role when it is a placeholder; Impress puts those of slides
// where the master page has them, their text across, but for one said to be of the user.
func (s *sheet) writeFrame(x *xmlx.Writer, sh *model.Shape, rotation int32, vertical bool) {
	s.writeLayer(x)
	odf.WriteID(x, sh, s.ids)
	odf.WritePosition(x, sh.Frame, rotation)
	x.Attr("svg:width", odf.Length(sh.Frame.Width))
	x.Attr("svg:height", odf.Length(sh.Frame.Height))
	if sh.Placeholder == model.NoPlaceholder {
		return
	}
	class := classes[sh.Placeholder]
	switch {
	case sh.Kind == model.PictureShape:
		class = "graphic"
	case sh.Kind == model.TableShape:
		class = "table"
	case holdsText(sh) && classOf(sh.Placeholder) == outlineClass:
		class = "outline"
	}
	x.Attr("presentation:class", class)
	if sh.Kind == model.TextBoxShape && len(sh.Paragraphs) == 0 && !sh.Placeholder.Footer() {
		x.Attr("presentation:placeholder", "true")
	}
	if s.prompts == nil && (vertical || sh.Place() != s.on.places[classOf(sh.Placeholder)]) {
		x.Attr("presentation:user-transformed", "true")
	}
}

// writePicture writes sh, a picture, as a draw:frame that holds a draw:image, with its
// alternative text; or one that holds nothing for the empty placeholder of one, or of
// another object.
func (s *sheet) writePicture(x *xmlx.Writer, sh *model.Shape) {
	href := ""
	if sh.Kind == model.PictureShape {
		if href = s.deck.pictures.Href(sh); href == "" {
			return
		}
	}
	x.Start("draw:frame")
	x.Attr("draw:style-name", s.graphics.Name(s.deck.Shown(s.page, sh)))
	s.writeFrame(x, sh, odf.PictureRotation(sh), false)
	if href != "" {
		x.Start("draw:image")
		x.Attr("xlink:href", href)
		x.Attr("xlink:type", "simple")
		x.Attr("xlink:show", "embed")
		x.Attr("xlink:actuate", "onLoad")
		x.End()
	}
	writeEvents(x, sh.Action, s.deck.names)
	odf.WriteDesc(x, sh) // a frame has its events and its description after its content
	x.End()
}

// writePlaceholder writes sh, a placeholder of text: a frame of its class, of its
// presentation style, which holds its paragraphs, those of a master page the prompts for
// them or the fields of the footer.
func (s *sheet) writePlaceholder(x *xmlx.Writer, sh *model.Shape) {
	class := classOf(sh.Placeholder)
	l := s.placeholderLook(sh, class)
	x.Start("draw:frame")
	x.Attr("presentation:style-name", s.looks.name(l))
	s.writeFrame(x, sh, sh.Rotation, l.vertical())
	x.Start("draw:text-box")
	switch ps := s.prompts[sh]; {
	case s.prompts == nil:
		s.text.WriteText(x, sh.Paragraphs)
	case class == objectClass:
		s.text.WriteField(x, ps[0], footerFields[sh.Placeholder])
	default:
		s.text.WriteText(x, ps)
	}
	x.End()
	writeEvents(x, sh.Action, s.deck.names)
	odf.WriteDesc(x, sh)
	x.End()
}

// footerFields are the elements that stand for what slides show in the placeholders of
// the footer of their master page.
var footerFields = map[model.Placeholder]string{
	model.DatePlaceholder: "presentation:date-time", model.FooterPlaceholder: "presentation:footer", model.NumberPlaceholder: "text:page-number",
}

// look is what the style of a placeholder sets of it, but the formats of its text.
type look struct {
	paint   odf.Paint
	effects model.Effects
	text    model.TextFrame // whole
}

// plainLook is that of a placeholder that sets nothing.
var plainLook = lookOf(&model.Shape{})

// lookOf returns the look of sh, a placeholder of page, as it shows.
func (d *deck) lookOf(page model.Page, sh *model.Shape) look { return lookOf(d.Shown(page, sh)) }

func lookOf(sh *model.Shape) look {
	f := sh.Text
	insets, anchor := model.TextLayout(&model.Shape{Kind: model.TextBoxShape, Text: f})
	f.Insets, f.Anchor, f.Warp = model.Some(insets), model.Some(anchor), model.TextWarp{}
	return look{paint: odf.PaintOf(sh), effects: odf.EffectsOf(sh), text: f}
}

// write writes l in the style:graphic-properties of a style that inherits from that of
// the look given, its fill one that graphics keeps.
func (l look) write(x *xmlx.Writer, graphics *odf.Graphics, given look) {
	graphics.WritePaint(x, l.paint)
	odf.WriteEffects(x, l.effects)
	odf.WriteUnset(x, l.paint, given.paint, l.effects, given.effects)
	f := l.text
	if l.vertical() {
		// Impress has the lines of vertical placeholders one after the other from the
		// right, and the insets where they are on the page.
		x.Attr("draw:textarea-horizontal-align", [...]string{model.VAlignTop: "right", model.VAlignMiddle: "center", model.VAlignBottom: "left"}[f.Anchor.Value])
		in := f.Insets.Value
		f.Insets.Value = model.Insets{Left: in.Bottom, Top: in.Left, Right: in.Top, Bottom: in.Right}
		f.Anchor.Value, f.Direction = model.VAlignTop, model.Horizontal
	}
	if f.AutoFit != model.ShrinkText {
		x.Attr("style:shrink-to-fit", "false") // where the style that it inherits from may shrink it
	}
	odf.WriteTextFrame(x, model.TextBoxShape, f)
	graphics.WriteLinks(x, l.paint)
}

// vertical reports whether the text runs down, which the properties of its paragraphs
// say, with verticalMode, in the styles of placeholders.
func (l look) vertical() bool { return l.text.Direction == model.Vertical }

var verticalMode = []string{"style:writing-mode", "tb-rl"}

// placeholderLook is the look of a placeholder whose class has the style called style in
// its master page, that of the look given.
type placeholderLook struct {
	style string
	given look
	look
}

// placeholderStyles names the automatic presentation styles of the placeholders that do
// not look as the style of their class says, prefix and pr1, pr2..., one for each look;
// and of vertical ones, which Impress turns by no other style.
type placeholderStyles struct {
	prefix string
	names  map[placeholderLook]string
	order  []placeholderLook
}

// add names the style of a placeholder of look l.
func (ps *placeholderStyles) add(l placeholderLook) {
	if (l.look != l.given || l.given.vertical()) && ps.names[l] == "" {
		ps.order = append(ps.order, l)
		ps.names[l] = ps.prefix + "pr" + strconv.Itoa(len(ps.order))
	}
}

// name returns the name of the style that add gave a placeholder of look l.
func (ps *placeholderStyles) name(l placeholderLook) string {
	if name := ps.names[l]; name != "" {
		return name
	}
	return l.style
}

// write writes the styles, their fills those that graphics keeps.
func (ps *placeholderStyles) write(x *xmlx.Writer, graphics *odf.Graphics) {
	for _, l := range ps.order {
		x.Start("style:style")
		x.Attr("style:name", ps.names[l])
		x.Attr("style:family", "presentation")
		x.Attr("style:parent-style-name", l.style)
		x.Start("style:graphic-properties")
		l.write(x, graphics, l.given)
		x.End()
		if l.vertical() {
			odf.StartParagraphProperties(x, model.ParagraphFormat{}, verticalMode...)
			x.End()
		} else if l.given.vertical() {
			odf.WriteParagraphProperties(x, model.ParagraphFormat{RightToLeft: model.Some(false)})
		}
		x.End()
	}
}
