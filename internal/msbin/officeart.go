package msbin

import (
	"maps"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The types of the OfficeArt records read ([MS-ODRAW] 2.2): the drawings
// and pictures the binary formats share.
const (
	RecDggContainer    = 0xF000
	RecBStoreContainer = 0xF001
	RecDgContainer     = 0xF002
	RecSpgrContainer   = 0xF003
	RecSpContainer     = 0xF004
	RecFBSE            = 0xF007
	RecFSPGR           = 0xF009
	RecFSP             = 0xF00A
	RecFOPT            = 0xF00B
	RecClientTextbox   = 0xF00D
	RecChildAnchor     = 0xF00F
	RecClientAnchor    = 0xF010
	RecClientData      = 0xF011
	RecSecondaryFOPT   = 0xF121
	RecTertiaryFOPT    = 0xF122

	recBlipJPEG     = 0xF01D
	recBlipPNG      = 0xF01E
	recBlipDIB      = 0xF01F
	recBlipTIFF     = 0xF029
	recBlipJPEGCMYK = 0xF02A
)

// The properties of shapes read ([MS-ODRAW] 2.3).
const (
	PropLTxid       = 0x0080 // the text box of the shape: its index from 1, in the high word
	PropGText       = 0x00C0 // the text of WordArt
	PropPib         = 0x0104 // the picture, from 1 in the pictures of the drawing group
	PropPibName     = 0x0105 // where a picture linked to is
	PropPibFlags    = 0x0106 // what PropPibName is
	PropDescription = 0x0381 // the alternative text
	PropHyperlink   = 0x0382 // the Hyperlink Object a click on the shape opens
	PropPosH        = 0x038F // how a shape is placed across: 0 at its offset, then left, center, right, inside, outside
	PropPosRelH     = 0x0390 // what a shape is placed from across: 0 the margin, 1 the page, 2 the text
	PropPosV        = 0x0391 // how it is placed down: 0 at its offset, then top, center, bottom, inside, outside
	PropPosRelV     = 0x0392 // what it is placed from down: 0 the margin, 1 the page, 2 the text
	PropGroupShape  = 0x03BF // the booleans of shapes, behind the text among them
)

// The booleans of PropGroupShape: each a bit of value, and a bit that
// says it is set, 16 bits above.
const (
	BehindDocument = 1 << 5 // the shape is behind the text
)

// The flags of PropPibFlags.
const (
	PibDoNotSave  = 0x04 // the file keeps no copy of the picture
	PibLinkToFile = 0x08 // the picture is linked to the file PropPibName names
)

// Record is an OfficeArt record: its instance and its type, then its body.
type Record struct {
	Instance uint16
	Type     uint16
	Data     []byte
}

// ReadRecord returns the record at off of b and where it ends; false when
// b holds no record header there. A record longer than what b holds is
// cut to it.
func ReadRecord(b []byte, off int) (Record, int, bool) {
	if off < 0 || off > len(b)-8 {
		return Record{}, 0, false
	}
	start, end := off+8, len(b)
	if n := int64(le.Uint32(b[off+4:])); n < int64(end-start) {
		end = start + int(n)
	}
	return Record{Instance: le.Uint16(b[off:]) >> 4, Type: le.Uint16(b[off+2:]), Data: b[start:end]}, end, true
}

// Children returns the records the container r holds.
func (r Record) Children() []Record {
	var out []Record
	for off := 0; ; {
		c, next, ok := ReadRecord(r.Data, off)
		if !ok {
			return out
		}
		out = append(out, c)
		off = next
	}
}

// Child returns the first record of type typ the container r holds.
func (r Record) Child(typ uint16) (Record, bool) {
	for off := 0; ; {
		c, next, ok := ReadRecord(r.Data, off)
		if !ok {
			return Record{}, false
		}
		if c.Type == typ {
			return c, true
		}
		off = next
	}
}

// Prop is a property of a shape: its value, and the data of a complex
// property.
type Prop struct {
	Value   uint32
	Complex []byte
}

// Text returns the complex property p as the UTF-16 text it holds, up to
// its first NUL.
func (p Prop) Text() string { return binx.UTF16Z(p.Complex) }

// isFOPT reports whether a record of type typ is a table of properties.
func isFOPT(typ uint16) bool {
	return typ == RecFOPT || typ == RecSecondaryFOPT || typ == RecTertiaryFOPT
}

// ShapeRecords returns the records of the SpContainer sp. Some writers
// give a table of properties a length that covers the records after it:
// those are returned after it, as the records of sp they are.
func ShapeRecords(sp Record) []Record {
	var out []Record
	queue := sp.Children()
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		out = append(out, c)
		if !isFOPT(c.Type) {
			continue
		}
		if n := propsLen(c); n < len(c.Data) {
			if more := (Record{Data: c.Data[n:]}).Children(); len(more) > 0 && more[0].Type >= 0xF000 {
				queue = append(more, queue...)
			}
		}
	}
	return out
}

// propsLen returns the length of the properties of the table of
// properties c: their identifiers and values, then the data of the complex
// ones.
func propsLen(c Record) int {
	n := min(int(c.Instance), len(c.Data)/6)
	end := 6 * n
	for i := range n {
		if id := le.Uint16(c.Data[6*i:]); id&0x8000 != 0 { // fComplex
			end += complexLen(id&0x3FFF, le.Uint32(c.Data[6*i+2:]), c.Data[end:])
		}
	}
	return end
}

// arrays are the complex properties that hold an IMsoArray: the vertices of a shape, their
// segments, its sites and their angles, its handles, its guides, the box of its text, the
// colors of its shade, its dashes and the outline that text wraps around.
var arrays = map[uint16]bool{PropVertices: true, PropSegmentInfo: true, 0x0151: true, 0x0152: true, 0x0155: true, PropGuides: true,
	0x0157: true, PropFillShadeColors: true, 0x01CF: true, 0x0383: true}

// complexLen returns the length of the data of the complex property id, at the start of rest:
// size, its value, to which some writers, LibreOffice among them, do not add the header of an
// array.
func complexLen(id uint16, size uint32, rest []byte) int {
	n := int64(size)
	if n > 0 && arrays[id] && int64(binx.U16(rest, 0))*elementLen(rest) == n {
		n += 6
	}
	return int(min(n, int64(len(rest))))
}

// ShapeProps returns the properties of the shape of the SpContainer sp:
// those of its tables of properties, by identifier, the booleans that
// several give merged.
func ShapeProps(sp Record) map[uint16]Prop {
	props := map[uint16]Prop{}
	for _, c := range ShapeRecords(sp) {
		if !isFOPT(c.Type) {
			continue
		}
		// The identifiers and values, then the data of the complex ones,
		// in their order.
		n := min(int(c.Instance), len(c.Data)/6)
		extra := 6 * n
		for i := range n {
			id := le.Uint16(c.Data[6*i:])
			p := Prop{Value: le.Uint32(c.Data[6*i+2:])}
			if id&0x8000 != 0 { // fComplex
				size := complexLen(id&0x3FFF, p.Value, c.Data[extra:])
				p.Complex = c.Data[extra : extra+size]
				extra += size
			}
			id &= 0x3FFF
			if old, ok := props[id]; ok && id&0x3F == 0x3F && p.Complex == nil && old.Complex == nil {
				// The booleans another table of the shape gives: each
				// table states those whose bits of use it sets.
				use := p.Value >> 16
				p.Value = old.Value&^(use|use<<16) | p.Value&(use|use<<16)
			}
			props[id] = p
		}
	}
	return props
}

// ShapeID returns the identifier of the shape of the SpContainer sp, from
// its FSP.
func ShapeID(sp Record) (uint32, bool) {
	f, ok := sp.Child(RecFSP)
	if !ok || len(f.Data) < 4 {
		return 0, false
	}
	return le.Uint32(f.Data), true
}

// The flags of an FSP read ([MS-ODRAW] 2.2.40).
const (
	FSPFlipH      = 0x0040
	FSPFlipV      = 0x0080
	FSPConnector  = 0x0100
	FSPBackground = 0x0400 // the shape of the background of a page
)

// The types of shapes kells tells apart (MSOSPT).
const (
	SptRectangle         = 1
	SptRoundRectangle    = 2
	SptEllipse           = 3
	SptLine              = 20
	SptStraightConnector = 32
	SptTextBox           = 202
)

// ShapeType returns the type of the shape of the SpContainer sp, MSOSPT,
// and the flags of its FSP.
func ShapeType(sp Record) (typ uint16, flags uint32, ok bool) {
	f, ok := sp.Child(RecFSP)
	if !ok || len(f.Data) < 8 {
		return 0, 0, false
	}
	return f.Instance, le.Uint32(f.Data[4:]), true
}

// Picture returns the picture of the OfficeArtFBSE fbse: the blip that
// follows it, or the one at its offset of delay, the stream that keeps
// the pictures of the file; nil for none, or one of a format kells does
// not take ([MS-ODRAW] 2.2.32).
func Picture(fbse Record, delay []byte) *model.Picture {
	if fbse.Type != RecFBSE || len(fbse.Data) < 36 {
		return nil
	}
	blip, _, ok := ReadRecord(fbse.Data, 36+int(fbse.Data[33]))
	if !ok {
		if off := le.Uint32(fbse.Data[28:]); off != 0xFFFFFFFF {
			blip, _, ok = ReadRecord(delay, int(min(int64(off), int64(len(delay)))))
		}
	}
	if !ok {
		return nil
	}
	return Blip(blip)
}

// Blip returns the picture of the OfficeArtBlip record b: a PNG, JPEG,
// TIFF or DIB picture after its ids, two when its instance is odd, and a
// byte, or an EMF, WMF or PICT metafile as metafile reads it; nil for
// another ([MS-ODRAW] 2.2.23). A DIB, a bitmap without the header of its
// file, is a BMP picture.
func Blip(b Record) *model.Picture {
	var data []byte
	switch b.Type {
	case recBlipPNG, recBlipJPEG, recBlipJPEGCMYK, recBlipTIFF, recBlipDIB:
		skip := 16*(1+int(b.Instance&1)) + 1
		if len(b.Data) <= skip {
			return nil
		}
		data = b.Data[skip:]
	case recBlipEMF, recBlipWMF, recBlipPICT:
		data = metafile(b)
	default:
		return nil
	}
	if b.Type == recBlipDIB {
		if data = bmpOfDIB(data); data == nil {
			return nil
		}
	}
	pic, err := model.DecodePicture(data)
	if err != nil {
		return nil
	}
	return pic
}

// bmpOfDIB returns the BMP file of the device-independent bitmap dib: dib
// after the header of a file, which says where its pixels start, past its
// header and its colors; nil for a header too short.
func bmpOfDIB(dib []byte) []byte {
	if len(dib) < 40 {
		return nil
	}
	size, bits := le.Uint32(dib), le.Uint16(dib[14:])
	if size < 40 || int64(size) > int64(len(dib)) {
		return nil
	}
	// The colors it states; those of all its values for a bitmap of a
	// palette that states none.
	colors := le.Uint32(dib[32:])
	if colors == 0 && bits <= 8 {
		colors = 1 << bits
	}
	offset := 14 + int64(size) + 4*int64(colors)
	if le.Uint32(dib[16:]) == 3 && size == 40 { // the masks of BI_BITFIELDS
		offset += 12
	}
	if offset > 14+int64(len(dib)) {
		return nil
	}
	b := make([]byte, 14, 14+len(dib))
	b[0], b[1] = 'B', 'M'
	le.PutUint32(b[2:], uint32(len(b)+len(dib)))
	le.PutUint32(b[10:], uint32(offset))
	return append(b, dib...)
}

// FinishPicture gives the picture shape sh its alternative text and its
// link, of its properties props or link, the target the file gives it
// otherwise: a picture the file keeps wins over a link, unless the file
// says to keep no copy of it. It returns nil for a shape with neither a
// picture nor a link.
func FinishPicture(sh *model.Shape, props map[uint16]Prop, link string) *model.Shape {
	sh.Alt = props[PropDescription].Text()
	flags := props[PropPibFlags].Value
	if link == "" && flags&PibLinkToFile != 0 {
		link = props[PropPibName].Text()
	}
	if link != "" && (sh.Picture == nil || flags&PibDoNotSave != 0) {
		sh.Picture, sh.PictureLink = nil, link
	}
	if sh.Picture == nil && sh.PictureLink == "" {
		return nil
	}
	fix := func(id uint16) float64 {
		if p, ok := props[id]; ok && p.Complex == nil {
			return float64(int32(p.Value)) / 65536
		}
		return 0
	}
	sh.Crop = model.Crop{Top: fix(PropCropFromTop), Bottom: fix(PropCropFromBottom), Left: fix(PropCropFromLeft), Right: fix(PropCropFromRight)}
	model.SettleCrop(&sh.Crop)
	return sh
}

// The edges of a picture its frame cuts off, 16.16 fixed point
// proportions of its size.
const (
	PropCropFromTop    = 0x0100
	PropCropFromBottom = 0x0101
	PropCropFromLeft   = 0x0102
	PropCropFromRight  = 0x0103
)

// PropMaster is the property that names the shape of a master, by its ID, that a shape
// takes after: see Inherited.
const PropMaster = 0x0301

// Inherited returns the properties props of a shape that takes after another, of the
// properties of: with those of its look and of its text that it does not set.
func Inherited(props, of map[uint16]Prop) map[uint16]Prop {
	all := maps.Clone(props)
	for id, under := range of {
		text, look := id >= PropTextLeft && id < PropGText, id >= PropFillType && id < 0x0300
		if id != PropRotation && !text && !look {
			continue // its picture, its geometry or its names
		}
		own, ok := props[id]
		switch {
		case !ok:
			all[id] = under
		case id&0x3F == 0x3F: // booleans, each set by a bit of the high half
			set := own.Value &^ 0xFFFF
			own.Value |= under.Value &^ (set | set>>16)
			all[id] = own
		}
	}
	return all
}

// Bool returns the boolean bit of the property p, of booleans, and
// whether p sets it.
func (p Prop) Bool(bit uint32) (on, set bool) {
	return p.Value&bit != 0, p.Value&(bit<<16) != 0
}
