package doc

import (
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// The structures of the table stream that place drawings.
const (
	fcPlcSpaMom = 40 // the anchors of the floating shapes of the main text
	fcPlcSpaHdr = 41 // those of the headers and footers
	fcDggInfo   = 50 // the OfficeArt content: pictures and drawings
)

// anchor is the FSPA of a floating shape, and the drawing of its shape: 0
// for the main text, 1 for the headers and footers.
type anchor struct {
	fspa    []byte
	drawing int
}

// The mapping modes of a PICF that keep an OfficeArt shape, the second
// after the name of the picture ([MS-DOC] 2.9.158).
const (
	mmShape     = 0x64
	mmShapeFile = 0x66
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
			if root, ok := dg.Child(msbin.RecSpgrContainer); ok {
				rd.shapes[label] = map[uint32]msbin.Record{}
				rd.indexShapes(root, rd.shapes[label], 0)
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
}

// indexShapes indexes the shapes of the group grp into shapes by their
// ids, not the groups, nor the first shape of a group, which is the group
// itself.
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
// follows it or is that of the drawing group it names. It returns nil for
// a picture kells does not take, a metafile of older Word, or the data of
// a form field or of an OLE object.
func (rd *reader) inlinePicture(x *charState, link string) *model.Shape {
	if x.picLoc < 0 || x.ole2 || x.data || x.picLoc >= len(rd.data) {
		return nil
	}
	pic := slice(rd.data, x.picLoc, int(min(u32(rd.data, x.picLoc), 1<<31-1)))
	cbHeader := int(u16(pic, 4))
	mm := u16(pic, 6)
	if cbHeader < 68 || len(pic) < cbHeader || mm != mmShape && mm != mmShapeFile {
		return nil
	}
	scale := func(goal, m, crop1, crop2 int) int64 {
		if m == 0 {
			m = 1000 // in thousandths
		}
		return int64(max((goal-crop1-crop2)*m/1000, 0)) * model.Twip
	}
	sh := &model.Shape{Kind: model.PictureShape}
	sh.Frame.Width = scale(int(i16(pic, 28)), int(u16(pic, 32)), int(i16(pic, 36)), int(i16(pic, 40)))
	sh.Frame.Height = scale(int(i16(pic, 30)), int(u16(pic, 34)), int(i16(pic, 38)), int(i16(pic, 42)))
	off := cbHeader
	if mm == mmShapeFile { // the name of the picture first
		off += 1 + int(u8(pic, off))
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
	return finishPicture(sh, props, link)
}

// finishPicture gives the picture shape sh its alternative text and its
// link, of its properties props or of the INCLUDEPICTURE field around it;
// nil for one with neither a picture nor a link.
func finishPicture(sh *model.Shape, props map[uint16]msbin.Prop, link string) *model.Shape {
	sh.Alt = props[msbin.PropDescription].Text()
	flags := props[msbin.PropPibFlags].Value
	if link == "" && flags&msbin.PibLinkToFile != 0 {
		link = props[msbin.PropPibName].Text()
	}
	if link != "" && (sh.Picture == nil || flags&msbin.PibDoNotSave != 0) {
		sh.Picture, sh.PictureLink = nil, link
	}
	if sh.Picture == nil && sh.PictureLink == "" {
		return nil
	}
	return sh
}

// floating returns the floating picture of the 0x08 character at cp: the
// shape its FSPA anchors, at its offsets, with its wrap; or the text of
// the WordArt it anchors, which is the watermark of the document, as Word
// writes watermarks. It returns neither for another shape, which comes in
// a later step.
func (rd *reader) floating(cp int) (*model.Shape, string) {
	a, ok := rd.anchors[cp]
	f := a.fspa
	if !ok || len(f) < 26 {
		return nil, ""
	}
	sp, ok := rd.shapes[a.drawing][u32(f, 0)]
	if !ok {
		return nil, ""
	}
	props := msbin.ShapeProps(sp)
	if text := props[msbin.PropGText].Text(); text != "" {
		return nil, text
	}
	pib, ok := props[msbin.PropPib]
	if !ok {
		return nil, ""
	}
	left, top, right, bottom := int64(i32(f, 4)), int64(i32(f, 8)), int64(i32(f, 12)), int64(i32(f, 16))
	sh := &model.Shape{
		Kind:    model.PictureShape,
		Frame:   model.Rect{X: left * model.Twip, Y: top * model.Twip, Width: max(right-left, 0) * model.Twip, Height: max(bottom-top, 0) * model.Twip},
		Picture: rd.storePicture(int(pib.Value)),
		Wrap:    model.WrapSquare,
	}
	// The flags of the FSPA: its wrap from its bit 5, the text above it
	// at its bit 14, which the booleans of the shape say too.
	flags := u16(f, 20)
	behind, set := props[msbin.PropGroupShape].Bool(msbin.BehindDocument)
	switch {
	case behind && set || flags&0x4000 != 0 && !set:
		sh.Wrap = model.WrapBehind
	case flags>>5&0xF == 1:
		sh.Wrap = model.WrapTopBottom
	case flags>>5&0xF == 3:
		sh.Wrap = model.WrapInFront
	}
	return finishPicture(sh, props, ""), ""
}
