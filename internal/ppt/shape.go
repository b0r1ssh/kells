package ppt

import (
	"math"
	"slices"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The shape types (MSOSPT) kells tells apart.
const (
	sptArc               = 19
	sptLine              = 20
	sptStraightConnector = 32
	sptCurvedConnector5  = 40
	sptPictureFrame      = 75
	sptTextBox           = 202
)

// unfilledTypes are the shape types whose outline encloses nothing one
// fills, which Office leaves unfilled unless told otherwise: arcs,
// brackets and braces.
var unfilledTypes = map[uint16]bool{sptArc: true, 85: true, 86: true, 87: true, 88: true, 185: true, 186: true}

// The flags of an OfficeArtFSP read.
const (
	fspDeleted    = 0x0008
	fspOLE        = 0x0010
	fspFlipH      = 0x0040
	fspFlipV      = 0x0080
	fspConnector  = 0x0100
	fspBackground = 0x0400
)

// The types of placeholders read (PlaceholderEnum).
const (
	ptMasterTitle       = 0x01
	ptMasterBody        = 0x02
	ptMasterCenterTitle = 0x03
	ptMasterSubTitle    = 0x04
	ptMasterNotesImage  = 0x05
	ptMasterDate        = 0x07
	ptMasterSlideNumber = 0x08
	ptMasterFooter      = 0x09
	ptMasterHeader      = 0x0A
	ptNotesImage        = 0x0B
	ptTitle             = 0x0D
	ptBody              = 0x0E
	ptCenterTitle       = 0x0F
	ptSubTitle          = 0x10
	ptVerticalTitle     = 0x11
	ptVerticalBody      = 0x12
	ptObject            = 0x13
	ptVerticalObject    = 0x19
)

// roleOf returns the role of the placeholders of type pt in the model:
// none for those of footers and of objects to insert.
func roleOf(pt int) model.Placeholder {
	switch pt {
	case ptTitle, ptCenterTitle, ptVerticalTitle, ptMasterTitle, ptMasterCenterTitle:
		return model.TitlePlaceholder
	case ptSubTitle, ptMasterSubTitle:
		return model.SubtitlePlaceholder
	case ptBody, ptVerticalBody, ptObject, ptVerticalObject, ptMasterBody:
		return model.ContentPlaceholder
	}
	return model.NoPlaceholder
}

// scope is what the shapes of a slide are read with.
type scope struct {
	rd     *reader
	number int           // the number of the slide, for the fields of slide numbers
	scheme []model.Color // the color scheme, of the colors given by index
	texts  []textGroup   // the text of the placeholders of PowerPoint 97
	used   map[int]bool  // the texts of texts read, each by one placeholder
	hf     headerFooter  // the headers and footers, for their fields
	// The placeholders read: of a title, centered or not, of a subtitle,
	// of content, which give the layout of the slide.
	title, centered, subtitle, content bool
	// spids gives the shapes of the drawing read by their IDs, which the
	// rules of its connectors join them by.
	spids map[uint32]*model.Shape
}

// layout returns the layout of the slide of the placeholders read and of
// the SlideLayoutType geom, as pptx gives it: content makes the layout of
// a title and content, whatever the type of the title; a subtitle, a
// centered title or the layout of a title slide that of a title slide.
func (sc *scope) layout(geom uint32) model.Layout {
	switch {
	case sc.content:
		return model.TitleContentLayout
	case sc.subtitle || sc.centered || geom == slTitleSlide:
		return model.TitleLayout
	case sc.title:
		return model.TitleContentLayout
	}
	return model.BlankLayout
}

// The types of fills read of backgrounds, a picture tiled or stretched.
const (
	fillTexture = 2
	fillPicture = 3
)

// background gives slide s the background of the drawing dr, the fill of
// its shape of background: its picture, or its color, a gradient its
// first color and a pattern its color, as pptx reads them; none for a
// picture in a format kells does not take. It reports whether the drawing
// has one.
func (sc *scope) background(dr record, s *model.Slide) bool {
	dg, ok := dr.Child(msbin.RecDgContainer)
	if !ok {
		return false
	}
	for _, c := range dg.Children() {
		if c.Type != msbin.RecSpContainer {
			continue
		}
		bg := parseSp(c)
		if bg.flags&fspBackground == 0 {
			continue
		}
		if t := bg.props[msbin.PropFillType]; t.Value == fillTexture || t.Value == fillPicture {
			if b, ok := bg.props[msbin.PropFillBlip]; ok && b.Complex == nil {
				s.BackgroundPicture = sc.rd.picture(int(b.Value))
				return true
			}
		}
		var look model.Shape
		msbin.Paint(&look, bg.props, sc.scheme, true, false)
		if look.HasFill {
			s.BackgroundColor = model.Some(look.Fill)
		}
		return true
	}
	return false
}

// sp is a shape, an OfficeArtSpContainer, decoded.
type sp struct {
	typ   uint16 // MSOSPT
	flags uint32
	// group is the space of the shapes of a group, client the anchor of a
	// shape on the slide, in master units, and child its anchor in the
	// space of its group: left, top, right and bottom.
	group, client, child          [4]int32
	hasGroup, hasClient, hasChild bool
	props                         map[uint16]msbin.Prop
	ph                            int // the PlaceholderEnum of a placeholder, -1 for none
	ole                           bool
	textbox                       []record // the records of its OfficeArtClientTextbox
	hasTextbox                    bool
	click                         record // its InteractiveInfo of a click
	hasClick                      bool
}

// parseSp decodes the shape of the OfficeArtSpContainer c.
func parseSp(c record) *sp {
	s := &sp{ph: -1, props: msbin.ShapeProps(c)}
	hfph := -1
	for _, r := range msbin.ShapeRecords(c) {
		switch r.Type {
		case msbin.RecFSPGR:
			s.group, s.hasGroup = ltrb(r.Data, 0, 1, 2, 3), len(r.Data) >= 16
		case msbin.RecFSP:
			s.typ, s.flags = r.Instance, binx.U32(r.Data, 4)
		case msbin.RecChildAnchor:
			s.child, s.hasChild = ltrb(r.Data, 0, 1, 2, 3), len(r.Data) >= 16
		case msbin.RecClientAnchor:
			switch {
			case len(r.Data) >= 16: // a RectStruct: top, left, right, bottom
				s.client, s.hasClient = ltrb(r.Data, 1, 0, 2, 3), true
			case len(r.Data) >= 8: // a SmallRectStruct
				s.client = normalize([4]int32{int32(binx.I16(r.Data, 2)), int32(binx.I16(r.Data, 0)), int32(binx.I16(r.Data, 4)), int32(binx.I16(r.Data, 6))})
				s.hasClient = true
			}
		case msbin.RecClientData:
			for _, d := range r.Children() {
				switch d.Type {
				case rtPlaceholderAtom:
					if pt := int(binx.U8(d.Data, 4)); pt != 0 {
						s.ph = pt
					}
				case rtRoundTripHFPlaceholder:
					// PowerPoint 2007 writes the date, the footer, the
					// header and the number of a slide or of notes as text
					// boxes, marked with the placeholder of the master they
					// stand for.
					switch pt := int(binx.U8(d.Data, 0)); {
					case len(d.Data) == 0:
					case pt == ptMasterDate, pt == ptMasterSlideNumber, pt == ptMasterFooter, pt == ptMasterHeader:
						hfph = pt
					}
				case rtExObjRefAtom:
					s.ole = true
				case rtInteractiveInfo:
					if d.Instance == 0 {
						s.click, s.hasClick = d, true
					}
				}
			}
		case msbin.RecClientTextbox:
			s.textbox, s.hasTextbox = r.Children(), true
		}
	}
	if s.flags&fspOLE != 0 {
		s.ole = true
	}
	if s.ph == -1 {
		s.ph = hfph
	}
	return s
}

// ltrb returns the four int32 of b of the indexes l, t, r and bt, as the
// left, top, right and bottom of a rectangle.
func ltrb(b []byte, l, t, r, bt int) [4]int32 {
	return normalize([4]int32{binx.I32(b, 4*l), binx.I32(b, 4*t), binx.I32(b, 4*r), binx.I32(b, 4*bt)})
}

// normalize returns the rectangle a, its sides swapped where its right is
// left of its left, or its bottom above its top.
func normalize(a [4]int32) [4]int32 {
	if a[2] < a[0] {
		a[0], a[2] = a[2], a[0]
	}
	if a[3] < a[1] {
		a[1], a[3] = a[3], a[1]
	}
	return a
}

// space maps the coordinates of anchors to EMU on the slide: a·x + b.
type space struct{ ax, bx, ay, by float64 }

// slideSpace is the space of the shapes at the top of a slide, whose
// anchors are in master units.
var slideSpace = space{ax: emuPerMaster2 / 2.0, ay: emuPerMaster2 / 2.0}

func round(v float64) int64 { return int64(math.Round(v)) }

// rect returns the frame of the anchor a.
func (m space) rect(a [4]int32) model.Rect {
	x0, y0 := round(m.ax*float64(a[0])+m.bx), round(m.ay*float64(a[1])+m.by)
	x1, y1 := round(m.ax*float64(a[2])+m.bx), round(m.ay*float64(a[3])+m.by)
	return model.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

// inner returns the space of the shapes of a group of frame, whose own
// space is g.
func (m space) inner(frame model.Rect, g [4]int32) space {
	s := space{ax: m.ax, ay: m.ay}
	if w := float64(g[2]) - float64(g[0]); w > 0 {
		s.ax = float64(frame.Width) / w
	}
	if h := float64(g[3]) - float64(g[1]); h > 0 {
		s.ay = float64(frame.Height) / h
	}
	s.bx = float64(frame.X) - s.ax*float64(g[0])
	s.by = float64(frame.Y) - s.ay*float64(g[1])
	return s
}

// frame returns the frame of the shape on the slide; the shape of a group
// is placed in the space m of the group.
func (s *sp) frame(m space) (model.Rect, bool) {
	switch {
	case s.hasChild:
		return m.rect(s.child), true
	case s.hasClient:
		return slideSpace.rect(s.client), true
	}
	return model.Rect{}, false
}

// drawing returns the shapes of the drawing dr, a PPDrawing: those of its
// groups among them, in their order, its connectors joined to the shapes
// they join.
func (sc *scope) drawing(dr record) []*model.Shape {
	dg, ok := dr.Child(msbin.RecDgContainer)
	if !ok {
		return nil
	}
	g, ok := dg.Child(msbin.RecSpgrContainer)
	if !ok {
		return nil
	}
	sc.spids = map[uint32]*model.Shape{}
	shapes := sc.members(g, slideSpace, 0)
	msbin.Connect(dg, sc.spids)
	return shapes
}

// shapesOf returns the children of the group g. A shape never holds
// shapes; when one claims a length that covers the shapes after it, as
// PowerPoint sometimes writes, those shapes are put back after it.
func shapesOf(g record) []record {
	var out []record
	stack := g.Children()
	slices.Reverse(stack)
	for len(stack) > 0 {
		r := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out = append(out, r)
		if r.Type != msbin.RecSpContainer {
			continue
		}
		for _, k := range slices.Backward(r.Children()) {
			if k.Type == msbin.RecSpContainer || k.Type == msbin.RecSpgrContainer {
				stack = append(stack, k)
			}
		}
	}
	return out
}

// members returns the shapes of the group g, placed in the space m, those
// of its groups among them; its first child is the group itself.
func (sc *scope) members(g record, m space, depth int) []*model.Shape {
	var out []*model.Shape
	for i, c := range shapesOf(g) {
		switch {
		case i == 0 && c.Type == msbin.RecSpContainer:
		case c.Type == msbin.RecSpContainer:
			if sh := sc.shape(parseSp(c), m); sh != nil {
				if id, ok := msbin.ShapeID(c); ok && sc.spids != nil {
					sc.spids[id] = sh
				}
				out = append(out, sh)
			}
		case c.Type == msbin.RecSpgrContainer && depth < maxDepth:
			if sh := sc.group(c, m, depth+1); sh != nil {
				out = append(out, sh)
			}
		}
	}
	return out
}

// group returns the group g, placed in the space m: the table it stores,
// or a group of its shapes, from its top left corner, turned and flipped
// as it is; nil for a group of no shape.
func (sc *scope) group(g record, m space, depth int) *model.Shape {
	kids := shapesOf(g)
	if len(kids) == 0 || kids[0].Type != msbin.RecSpContainer {
		return nil
	}
	self := parseSp(kids[0])
	frame, ok := self.frame(m)
	if !ok && self.hasGroup {
		// A group without an anchor: its space is its place, as
		// PowerPoint takes it.
		frame, ok = m.rect(self.group), true
	}
	if !ok || self.flags&fspDeleted != 0 {
		return nil
	}
	frame = msbin.Unturned(frame, self.props)
	inner := m
	if self.hasGroup {
		inner = m.inner(frame, self.group)
	}
	if p, ok := self.props[propTableProperties]; ok && p.Complex == nil && p.Value&1 != 0 {
		if t := sc.table(self, kids[1:], frame, inner); t != nil {
			return t
		}
	}
	members := sc.members(g, inner, depth)
	if len(members) == 0 {
		return nil
	}
	grp := model.GroupAt(frame, members)
	grp.Alt = self.props[msbin.PropDescription].Text()
	sc.click(self, grp)
	model.TurnShapes(grp, msbin.Rotation(self.props), self.flags&fspFlipH != 0, self.flags&fspFlipV != 0)
	return grp
}

// shape returns the shape s, placed in the space m: a picture, a line, a
// text box, a placeholder among them, an ellipse, or a rectangle, which
// the shapes the model does not draw are, with their text. It returns nil
// for what shows nothing, deleted shapes, empty footers and placeholders
// of objects to insert, for pictures in a format kells does not take, and
// for embedded objects.
func (sc *scope) shape(s *sp, m space) *model.Shape {
	frame, ok := s.frame(m)
	if !ok || s.flags&(fspDeleted|fspBackground) != 0 || s.ole || s.ph == ptNotesImage || s.ph == ptMasterNotesImage {
		return nil
	}
	sh := &model.Shape{
		Frame: msbin.Unturned(frame, s.props), Rotation: msbin.Rotation(s.props),
		FlipH: s.flags&fspFlipH != 0, FlipV: s.flags&fspFlipV != 0,
		Alt: s.props[msbin.PropDescription].Text(),
	}
	sc.click(s, sh)
	if pib, picture := s.props[msbin.PropPib]; picture || s.typ == sptPictureFrame {
		// A picture, held in the file or linked to, with its outline.
		sh.Kind = model.PictureShape
		if pib.Complex == nil {
			sh.Picture = sc.rd.picture(int(pib.Value))
		}
		msbin.Paint(sh, s.props, sc.scheme, false, false)
		sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
		return msbin.FinishPicture(sh, s.props, "")
	}
	paras := sc.textOf(s)
	gtext := s.props[msbin.PropGText].Text()
	filled, lined := false, false
	switch {
	case s.typ == sptLine || s.flags&fspConnector != 0 || s.typ >= sptStraightConnector && s.typ <= sptCurvedConnector5:
		sh.Kind = model.LineShape
		sh.Geometry = msbin.LineGeometry(int(s.typ), s.props, sh.Frame)
		msbin.Paint(sh, s.props, sc.scheme, false, true)
		sh.HasFill, sh.Fill = false, 0
		return sh
	case s.ph != -1:
		switch role := roleOf(s.ph); {
		case role != model.NoPlaceholder:
			// A placeholder of the layout, empty or not, as pptx reads it.
			sh.Kind, sh.Placeholder = model.TextBoxShape, role
			sc.title = sc.title || role == model.TitlePlaceholder
			sc.centered = sc.centered || s.ph == ptCenterTitle || s.ph == ptMasterCenterTitle
			sc.subtitle = sc.subtitle || role == model.SubtitlePlaceholder
			sc.content = sc.content || role == model.ContentPlaceholder
			if role != model.ContentPlaceholder {
				for _, p := range paras {
					p.ListLevel = 0 // the level of content only
				}
			}
		case len(paras) == 0:
			return nil // a footer left empty, or an object to insert, shows only while editing
		default:
			sh.Kind = model.TextBoxShape // a footer: a text box of the text it shows
		}
	case s.typ == sptTextBox:
		sh.Kind = model.TextBoxShape
	case gtext != "" && len(paras) == 0:
		// WordArt: its text, whose letters take its fill and outline.
		sh.Kind = model.TextBoxShape
		for line := range strings.SplitSeq(strings.ReplaceAll(gtext, "\r\n", "\n"), "\n") {
			p := &model.Paragraph{}
			if line != "" {
				p.Runs = []model.Run{{Text: line}}
			}
			paras = append(paras, p)
		}
	default:
		sh.Kind, filled, lined = model.DrawnShape, !unfilledTypes[s.typ], true
		sh.Geometry = msbin.Geometry(int(s.typ), s.props, sh.Frame)
	}
	msbin.Paint(sh, s.props, sc.scheme, filled, lined)
	sh.HeadEnd, sh.TailEnd = model.NoArrowhead, model.NoArrowhead
	sh.Paragraphs = paras
	if sh.Placeholder == model.NoPlaceholder { // a placeholder takes that of its master
		sh.Text = msbin.TextFrame(s.props)
		model.SettleText(sh)
	}
	return sh
}

// textOf returns the paragraphs of the text of the shape s: in its text
// box, or in the list of slides for a placeholder of PowerPoint 97. A
// text of the list is that of one placeholder: another that refers to it
// has none, rather than a copy for each.
func (sc *scope) textOf(s *sp) []*model.Paragraph {
	if !s.hasTextbox {
		return nil
	}
	for _, r := range s.textbox {
		if r.Type == rtOutlineTextRefAtom {
			if i := int(binx.I32(r.Data, 0)); i >= 0 && i < len(sc.texts) && !sc.used[i] {
				sc.used[i] = true
				return sc.paragraphs(&sc.texts[i])
			}
			return nil
		}
	}
	if gs := textGroups(s.textbox); len(gs) > 0 {
		return sc.paragraphs(&gs[0])
	}
	return nil
}

// click gives sh what a click on the shape s does, a jump to a slide
// resolved once the slides are read.
func (sc *scope) click(s *sp, sh *model.Shape) {
	if !s.hasClick {
		return
	}
	a, place := sc.rd.action(s.click)
	sh.Action = a
	if place != "" {
		sc.rd.jumps[sh] = place
	}
}
