package doc

import (
	"slices"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The structures of the table stream that place drawings.
const (
	fcPlcSpaMom      = 40 // the anchors of the floating shapes of the main text
	fcPlcSpaHdr      = 41 // those of the headers and footers
	fcDggInfo        = 50 // the OfficeArt content: pictures and drawings
	fcPlcftxbxTxt    = 56 // the text boxes of the main text
	fcPlcfHdrtxbxTxt = 58 // those of the headers and footers
)

// textBox is the text of a text box: its characters, and the identifier
// of its shape.
type textBox struct {
	start, end int
	shape      uint32
}

// anchor is the FSPA of a floating shape, and the drawing of its shape: 0
// for the main text, 1 for the headers and footers.
type anchor struct {
	fspa    []byte
	drawing int
}

// The mapping modes of a PICF that keep an OfficeArt shape, the second
// after the name of the picture, the last of those of a WMF picture, which
// older Word keeps instead ([MS-DOC] 2.9.158), and that of a picture linked
// to, which LibreOffice writes with its name alone.
const (
	mmShape       = 0x64
	mmShapeFile   = 0x66
	mmAnisotropic = 8
	mmLinked      = 0x5E
)

// maxArtDepth bounds the nesting of groups of shapes read.
const maxArtDepth = 16

// readArt reads the OfficeArt content of the document: the pictures of the
// drawing group, then its drawings, each after a byte, 0 for the main
// text, 1 for the headers; and the anchors of the floating shapes, by
// their characters, those of the headers after the main text and the
// footnotes.
func (rd *reader) readArt() {
	b := rd.fib.get(rd.tbl, fcDggInfo)
	dgg, off, ok := msbin.ReadRecord(b, 0)
	if !ok {
		return
	}
	if bs, ok := dgg.Child(msbin.RecBStoreContainer); ok && dgg.Type == msbin.RecDggContainer {
		rd.bstore = bs.Children()
	}
	for off < len(b) {
		label := b[off]
		dg, next, ok := msbin.ReadRecord(b, off+1)
		if !ok {
			break
		}
		off = next
		if dg.Type == msbin.RecDgContainer && label <= 1 {
			rd.dgs[label] = dg
			if root, ok := dg.Child(msbin.RecSpgrContainer); ok {
				rd.shapes[label] = map[uint32]msbin.Record{}
				rd.indexShapes(root, rd.shapes[label], 0)
			}
			if label == 0 {
				rd.readBackground(dg)
			}
		}
	}
	rd.anchors = map[int]anchor{}
	for drawing, at := range [2]struct{ fc, base int }{{fcPlcSpaMom, 0}, {fcPlcSpaHdr, rd.fib.ccpText + rd.fib.ccpFtn}} {
		anchors := newPLC(rd.fib.get(rd.tbl, at.fc), 26)
		for i := range anchors.n {
			rd.anchors[at.base+anchors.cp(i)] = anchor{fspa: anchors.data(i), drawing: drawing}
		}
	}
	f := rd.fib
	boxes := f.ccpText + f.ccpFtn + f.ccpHdd + f.ccpMcr + f.ccpAtn + f.ccpEdn
	for drawing, at := range [2]struct{ fc, base int }{{fcPlcftxbxTxt, boxes}, {fcPlcfHdrtxbxTxt, boxes + f.ccpTxbx}} {
		// An FTXBXS for each text box, its lid the shape that shows it
		// but in a chain of boxes, then one that names none.
		texts := newPLC(rd.fib.get(rd.tbl, at.fc), 22)
		for i := range texts.n {
			d := texts.data(i)
			rd.boxes[drawing] = append(rd.boxes[drawing], textBox{
				start: at.base + texts.cp(i), end: at.base + texts.cp(i+1), shape: binx.U32(d, 14),
			})
		}
	}
}

// readBackground gives the document the background of the pages, the fill
// of the shape of background of the drawing of the main text, dg, but a
// plain white one.
func (rd *reader) readBackground(dg msbin.Record) {
	sp, ok := dg.Child(msbin.RecSpContainer)
	if !ok {
		return
	}
	if _, flags, ok := msbin.ShapeType(sp); !ok || flags&msbin.FSPBackground == 0 {
		return
	}
	var look model.Shape
	msbin.Paint(&look, msbin.ShapeProps(sp), nil, rd.storePicture, true, false)
	if look.HasFill && !look.Plain(0xFFFFFF) {
		rd.d.Background = look.Filling
	}
}

// indexShapes indexes the shapes of the group grp into shapes by their
// ids: each shape, and each group, an SpgrContainer, by the id of its
// first shape, which is the group itself.
func (rd *reader) indexShapes(grp msbin.Record, shapes map[uint32]msbin.Record, depth int) {
	if depth > maxArtDepth {
		return
	}
	for i, c := range grp.Children() {
		switch c.Type {
		case msbin.RecSpContainer:
			if id, ok := msbin.ShapeID(c); ok && i > 0 {
				shapes[id] = c
			}
		case msbin.RecSpgrContainer:
			if kids := c.Children(); len(kids) > 0 && kids[0].Type == msbin.RecSpContainer {
				if id, ok := msbin.ShapeID(kids[0]); ok {
					shapes[id] = c
				}
			}
			rd.indexShapes(c, shapes, depth+1)
		}
	}
}

// storePicture returns the picture i, from 1, of the drawing group, nil
// for none.
func (rd *reader) storePicture(i int) *model.Picture {
	if i < 1 || i > len(rd.bstore) {
		return nil
	}
	return msbin.Picture(rd.bstore[i-1], rd.doc)
}

// inlinePicture returns the picture in the line of the text of a 0x01
// character of state x: the PICF at its place of the Data stream, its size
// scaled and cropped, then the OfficeArt shape after it, whose picture
// follows it or is that of the drawing group it names, or else the WMF
// picture of older Word. It returns nil for a picture kells does not
// take, or the data of a form field or of an OLE object.
func (rd *reader) inlinePicture(x *charState, link string) *model.Shape {
	if x.picLoc < 0 || x.ole2 || x.data || x.picLoc >= len(rd.data) {
		return nil
	}
	pic := binx.Bytes(rd.data, x.picLoc, int(min(binx.U32(rd.data, x.picLoc), 1<<31-1)))
	cbHeader := int(binx.U16(pic, 4))
	mm := binx.U16(pic, 6)
	if cbHeader < 68 || len(pic) < cbHeader || (mm < 1 || mm > mmAnisotropic) && mm != mmShape && mm != mmShapeFile && mm != mmLinked {
		return nil
	}
	scale := func(goal, m, crop1, crop2 int) int64 {
		if m == 0 {
			m = 1000 // in thousandths
		}
		return int64(max((goal-crop1-crop2)*m/1000, 0)) * model.Twip
	}
	sh := &model.Shape{Kind: model.PictureShape}
	sh.Frame.Width = scale(int(binx.I16(pic, 28)), int(binx.U16(pic, 32)), int(binx.I16(pic, 36)), int(binx.I16(pic, 40)))
	sh.Frame.Height = scale(int(binx.I16(pic, 30)), int(binx.U16(pic, 34)), int(binx.I16(pic, 38)), int(binx.I16(pic, 42)))
	if mm <= mmAnisotropic { // a WMF picture without header, of the size Word gives it
		sh.Picture, _ = model.DecodePicture(msbin.PlaceableTwips(pic[cbHeader:], int64(binx.I16(pic, 28)), int64(binx.I16(pic, 30))))
		return msbin.FinishPicture(sh, nil, link)
	}
	if mm == mmLinked {
		return msbin.FinishPicture(sh, nil, link)
	}
	off := cbHeader
	if mm == mmShapeFile { // the name of the picture first
		off += 1 + int(binx.U8(pic, off))
	}
	sp, next, ok := msbin.ReadRecord(pic, off)
	if !ok || sp.Type != msbin.RecSpContainer {
		return nil
	}
	// The pictures that follow the shape, which its pib numbers as those
	// of the drawing group: one, as Word writes it.
	var store []msbin.Record
	for o := next; ; {
		r, n, ok := msbin.ReadRecord(pic, o)
		if !ok {
			break
		}
		if r.Type == msbin.RecFBSE {
			store = append(store, r)
		}
		o = n
	}
	props := msbin.ShapeProps(sp)
	pib := int(props[msbin.PropPib].Value)
	switch {
	case len(store) == 1:
		sh.Picture = msbin.Picture(store[0], rd.doc)
	case pib >= 1 && pib <= len(store):
		sh.Picture = msbin.Picture(store[pib-1], rd.doc)
	case len(store) == 0:
		sh.Picture = rd.storePicture(pib)
	}
	return msbin.FinishPicture(sh, props, link)
}

// floating returns the floating drawing of the 0x08 character at cp: the
// shape its FSPA anchors, at its offsets, from the page or its paragraph,
// with its wrap: a picture, a text box, a rectangle, an ellipse or a line;
// or the text of the WordArt it anchors, which is the watermark of the
// document, as Word writes watermarks.
func (rd *reader) floating(cp int) (*model.Shape, string) {
	a, ok := rd.anchors[cp]
	f := a.fspa
	if !ok || len(f) < 26 {
		return nil, ""
	}
	sp, ok := rd.shapes[a.drawing][binx.U32(f, 0)]
	if !ok {
		return nil, ""
	}
	grp := sp
	if sp.Type == msbin.RecSpgrContainer {
		sp = sp.Children()[0] // the group itself
	}
	props := msbin.ShapeProps(sp)
	if text := props[msbin.PropGText].Text(); text != "" {
		return nil, text
	}
	left, top, right, bottom := int64(binx.I32(f, 4)), int64(binx.I32(f, 8)), int64(binx.I32(f, 12)), int64(binx.I32(f, 16))
	sh := &model.Shape{
		Kind:  model.PictureShape,
		Frame: model.Rect{X: left * model.Twip, Y: top * model.Twip, Width: max(right-left, 0) * model.Twip, Height: max(bottom-top, 0) * model.Twip},
		Wrap:  model.WrapSquare,
	}
	sh.Frame, sh.Rotation = msbin.Unturned(sh.Frame, props), msbin.Rotation(props)
	sh.Action = msbin.Click(props, ansi)
	// The flags of the FSPA: what it is placed from, horizontally at its
	// bit 1 and vertically at its bit 3, 1 for the page; its wrap from its
	// bit 5; the text above it at its bit 14, which the booleans of the
	// shape say too.
	flags := binx.U16(f, 20)
	sh.Across.From, sh.Down.From = placeFroms[flags>>1&3], placeFroms[flags>>3&3]
	// Word 2000 and later place it by properties of the shape, which win.
	for _, p := range []struct {
		rel, align uint16
		to         *model.Placement
	}{{msbin.PropPosRelH, msbin.PropPosH, &sh.Across}, {msbin.PropPosRelV, msbin.PropPosV, &sh.Down}} {
		if v, ok := props[p.rel]; ok && int(v.Value) < len(placeFroms) {
			p.to.From = placeFroms[v.Value]
		}
		if v, ok := props[p.align]; ok && int(v.Value) < len(placeAligns) {
			p.to.Align = placeAligns[v.Value]
		}
	}
	behind, set := props[msbin.PropGroupShape].Bool(msbin.BehindDocument)
	switch wr := flags >> 5 & 0xF; {
	case behind && set || flags&0x4000 != 0 && !set:
		sh.Wrap = model.WrapBehind
	case wr == 1:
		sh.Wrap = model.WrapTopBottom
	case wr == 3:
		sh.Wrap = model.WrapInFront
	case wr == 4:
		sh.Wrap = model.WrapTight
	case wr == 5:
		sh.Wrap = model.WrapThrough
	}
	if grp.Type == msbin.RecSpgrContainer {
		g := msbin.Group(grp, sh.Frame, func(sp msbin.Record, self bool) *model.Shape {
			if self {
				return nil
			}
			return rd.member(sp, a.drawing)
		})
		if g == nil {
			return nil, ""
		}
		g.Wrap, g.Across, g.Down, g.Action = sh.Wrap, sh.Across, sh.Down, sh.Action
		return g, ""
	}
	if pib, ok := props[msbin.PropPib]; ok {
		sh.Picture = rd.storePicture(int(pib.Value))
		return msbin.FinishPicture(sh, props, ""), ""
	}
	return rd.drawn(sh, sp, props, a.drawing), ""
}

// member returns the shape of the SpContainer sp of a group in drawing 0
// or 1, unplaced: a picture, or a shape drawn as drawn draws it.
func (rd *reader) member(sp msbin.Record, drawing int) *model.Shape {
	props := msbin.ShapeProps(sp)
	sh := &model.Shape{Kind: model.PictureShape, Action: msbin.Click(props, ansi)}
	if pib, ok := props[msbin.PropPib]; ok {
		sh.Picture = rd.storePicture(int(pib.Value))
		return msbin.FinishPicture(sh, props, "")
	}
	return rd.drawn(sh, sp, props, drawing)
}

// drawn gives sh, of the shape of the SpContainer sp of props in drawing 0
// or 1, what draws it: its kind, a line, a text box or a shape of the
// preset geometry of its type, a rectangle for a type of none; its flips,
// its fill, its outline and its arrowheads; and the paragraphs of its text
// box. It returns nil for a shape of no type and no vertex, such as a
// group.
func (rd *reader) drawn(sh *model.Shape, sp msbin.Record, props map[uint16]msbin.Prop, drawing int) *model.Shape {
	typ, flags, ok := msbin.ShapeType(sp)
	if !ok || !msbin.Drawn(int(typ), props) {
		return nil
	}
	sh.FlipH, sh.FlipV = flags&msbin.FSPFlipH != 0, flags&msbin.FSPFlipV != 0
	sh.Alt = props[msbin.PropDescription].Text()
	if id, ok := msbin.ShapeID(sp); ok && drawing >= 0 && drawing <= 1 {
		if rd.spids[drawing] == nil {
			rd.spids[drawing] = map[uint32]*model.Shape{}
		}
		rd.spids[drawing][id] = sh
	}
	switch {
	case typ == msbin.SptLine || flags&msbin.FSPConnector != 0 || typ == msbin.SptStraightConnector:
		sh.Kind = model.LineShape
		sh.Geometry = msbin.LineGeometry(int(typ), props, sh.Frame)
		msbin.Paint(sh, props, nil, nil, false, true)
		sh.HasFill, sh.Fill = false, 0
		return sh
	case typ == msbin.SptTextBox:
		sh.Kind = model.TextBoxShape
	default:
		sh.Kind = model.DrawnShape
		msbin.SetGeometry(sh, sp)
	}
	msbin.Paint(sh, props, nil, rd.storePicture, true, true)
	sh.Paragraphs = rd.boxText(sp, props, drawing)
	sh.Text = msbin.TextFrame(props)
	model.SettleText(sh)
	rd.d.SettleParagraphs(sh, rd.index, model.AlignLeft, model.AutoColor(sh.Filling, rd.d.Background))
	return sh
}

// boxText returns the paragraphs of the text box of the shape sp of props
// in drawing 0 or 1: those of the cells of its tables included, nil for a
// shape without text.
func (rd *reader) boxText(sp msbin.Record, props map[uint16]msbin.Prop, drawing int) []*model.Paragraph {
	id, _ := msbin.ShapeID(sp)
	boxes := rd.boxes[drawing]
	i := slices.IndexFunc(boxes, func(b textBox) bool { return b.shape == id })
	if t, ok := props[msbin.PropLTxid]; i < 0 && ok {
		i = int(t.Value>>16) - 1 // its box by its index, in a chain of boxes
	}
	if i < 0 || i >= len(boxes) {
		return nil
	}
	s := &story{rd: rd}
	ps := model.FlatParagraphs(s.blocks(boxes[i].start, boxes[i].end))
	// The mark that ends the box ends an empty paragraph after its text.
	if n := len(ps); n > 0 && len(ps[n-1].Runs) == 0 {
		ps = ps[:n-1]
	}
	return ps
}

// ansi turns the path of a file moniker of a hyperlink, in the code page of
// Windows Word writes it in, into text.
func ansi(b []byte) string { return msbin.Decode(b, 1252) }

// placeFroms are what a floating drawing is placed from, by the bx and by
// of its FSPA, and its PropPosRelH and PropPosRelV: the margin, the page,
// the text, its column across and its paragraph down, then the character
// across and the line down.
var placeFroms = [...]model.PlaceFrom{model.FromMargin, model.FromPage, model.FromText, model.FromCharacter}

// placeAligns are how a floating drawing is placed, by its PropPosH and
// PropPosV.
var placeAligns = [...]model.PlaceAlign{model.PlaceOffset, model.PlaceStart, model.PlaceCenter, model.PlaceEnd,
	model.PlaceInside, model.PlaceOutside}
