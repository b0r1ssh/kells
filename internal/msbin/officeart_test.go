package msbin

import (
	"bytes"
	"encoding/binary"
	"image"
	imgcolor "image/color"
	"image/png"
	"reflect"
	"slices"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"github.com/b0r1ssh/kells/internal/model"
)

// rec returns an OfficeArt record of instance and typ, whose body is data.
func rec(instance, typ uint16, data ...[]byte) []byte {
	body := bytes.Join(data, nil)
	b := binary.LittleEndian.AppendUint16(nil, instance<<4)
	b = binary.LittleEndian.AppendUint16(b, typ)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(body)))
	return append(b, body...)
}

// fopt returns the body of a table of properties: each identifier and
// value, then the data of the complex ones.
func fopt(props ...any) []byte {
	var head, extra []byte
	for i := 0; i < len(props); i += 2 {
		id := props[i].(int)
		switch v := props[i+1].(type) {
		case uint32:
			head = binary.LittleEndian.AppendUint16(head, uint16(id))
			head = binary.LittleEndian.AppendUint32(head, v)
		case []byte:
			head = binary.LittleEndian.AppendUint16(head, uint16(id)|0x8000)
			head = binary.LittleEndian.AppendUint32(head, uint32(len(v)))
			extra = append(extra, v...)
		}
	}
	return append(head, extra...)
}

// utf16z returns s in UTF-16 with a NUL.
func utf16z(s string) []byte {
	var b []byte
	for _, r := range s + "\x00" {
		b = binary.LittleEndian.AppendUint16(b, uint16(r))
	}
	return b
}

// testPNG returns a PNG picture of width by height pixels.
func testPNG(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRecords(t *testing.T) {
	t.Parallel()

	fsp := rec(75, RecFSP, binary.LittleEndian.AppendUint32(nil, 1026), make([]byte, 4))
	sp := rec(0, RecSpContainer, fsp, rec(2, RecFOPT, fopt(PropPib, uint32(3), PropDescription, utf16z("a dot"))))
	r, end, ok := ReadRecord(sp, 0)
	if !ok || end != len(sp) || r.Type != RecSpContainer || len(r.Children()) != 2 {
		t.Fatalf("record %+v, end %d, %v", r, end, ok)
	}
	if id, ok := ShapeID(r); !ok || id != 1026 {
		t.Errorf("shape id %d, %v", id, ok)
	}
	if c, ok := r.Child(RecFOPT); !ok || c.Instance != 2 {
		t.Errorf("FOPT %+v, %v", c, ok)
	}
	if _, ok := r.Child(RecFBSE); ok {
		t.Errorf("a child the record has not")
	}
	props := ShapeProps(r)
	if props[PropPib].Value != 3 || props[PropDescription].Text() != "a dot" {
		t.Errorf("properties %+v", props)
	}

	// A record longer than its bytes, cut to them; no record past them.
	cut := sp[:20]
	if r, end, ok := ReadRecord(cut, 0); !ok || end != 20 || len(r.Data) != 12 {
		t.Errorf("cut record %+v, end %d, %v", r, end, ok)
	}
	if _, _, ok := ReadRecord(sp, len(sp)-4); ok {
		t.Errorf("a record of no header read")
	}
	if _, ok := ShapeID(Record{Type: RecSpContainer}); ok {
		t.Errorf("the id of a shape of no FSP")
	}
}

func TestShapeBooleans(t *testing.T) {
	t.Parallel()

	// The tertiary table sets a boolean of its own; the first one says the
	// shape is behind the text, which stays.
	behind := uint32(BehindDocument | BehindDocument<<16)
	other := uint32(1<<15 | 1<<31)
	sp := rec(0, RecSpContainer,
		rec(1, RecFOPT, fopt(PropGroupShape, behind)),
		rec(1, RecTertiaryFOPT, fopt(PropGroupShape, other)),
	)
	r, _, _ := ReadRecord(sp, 0)
	p := ShapeProps(r)[PropGroupShape]
	if on, set := p.Bool(BehindDocument); !on || !set {
		t.Errorf("behind the text %v, %v of %#x", on, set, p.Value)
	}
	if on, set := p.Bool(1 << 15); !on || !set {
		t.Errorf("the other boolean %v, %v of %#x", on, set, p.Value)
	}
	if on, set := (Prop{}).Bool(BehindDocument); on || set {
		t.Errorf("a boolean of no property %v, %v", on, set)
	}
	// A complex property longer than its table, cut to it.
	head := fopt(PropDescription, utf16z("long"))
	r, _, _ = ReadRecord(rec(0, RecSpContainer, rec(1, RecFOPT, head[:len(head)-4])), 0)
	if got := ShapeProps(r)[PropDescription].Text(); got != "lon" {
		t.Errorf("cut text %q", got)
	}
}

// TestShapeRecords checks a table of properties whose length covers the
// records after it: they are records of the shape, and its properties
// those of the table alone.
func TestShapeRecords(t *testing.T) {
	t.Parallel()

	anchor := rec(0, RecClientAnchor, make([]byte, 8))
	sp := rec(0, RecSpContainer,
		rec(0, RecFSP, make([]byte, 8)),
		rec(2, RecFOPT, fopt(PropFillColor, uint32(0x0000FF), PropDescription, utf16z("alt")), anchor),
		rec(0, RecClientData),
	)
	r, _, _ := ReadRecord(sp, 0)
	recs := ShapeRecords(r)
	types := make([]uint16, 0, len(recs))
	for _, c := range recs {
		types = append(types, c.Type)
	}
	if want := []uint16{RecFSP, RecFOPT, RecClientAnchor, RecClientData}; !reflect.DeepEqual(types, want) {
		t.Errorf("records %#x, want %#x", types, want)
	}
	props := ShapeProps(r)
	if len(props) != 2 || props[PropFillColor].Value != 0x0000FF || props[PropDescription].Text() != "alt" {
		t.Errorf("properties %+v", props)
	}
}

// encodedBMP returns m encoded as a BMP file.
func encodedBMP(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := bmp.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBlip(t *testing.T) {
	t.Parallel()

	pngData := testPNG(t, 3, 2)
	var tiffData bytes.Buffer
	if err := tiff.Encode(&tiffData, image.NewGray(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	// Bitmaps of 24 bits, of a palette of 256 grays and of two colors it
	// states, which a DIB holds without the 14 bytes of the header of its
	// file.
	rgb := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := range rgb.Pix {
		rgb.Pix[i] = 0xFF
	}
	bmp24 := encodedBMP(t, rgb)
	bmpGray := encodedBMP(t, image.NewGray(image.Rect(0, 0, 3, 2)))
	bmp2 := encodedBMP(t, image.NewPaletted(image.Rect(0, 0, 3, 2), imgcolor.Palette{imgcolor.Black, imgcolor.White}))
	dib := func(b []byte) []byte { return b[14:] }
	uid := make([]byte, 16)
	for _, tt := range []struct {
		name string
		blip []byte
		typ  model.PictureType
		data []byte // nil for no picture
	}{
		{"PNG", rec(0x6E0, recBlipPNG, uid, []byte{0xFF}, pngData), model.PNG, pngData},
		{"PNG of two ids", rec(0x6E1, recBlipPNG, uid, uid, []byte{0xFF}, pngData), model.PNG, pngData},
		{"JPEG of a PNG", rec(0x46A, recBlipJPEG, uid, []byte{0xFF}, pngData), model.PNG, pngData}, // the data say what it is
		{"TIFF", rec(0x6E4, recBlipTIFF, uid, []byte{0xFF}, tiffData.Bytes()), model.TIFF, tiffData.Bytes()},
		{"DIB of 24 bits", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, dib(bmp24)), model.BMP, bmp24},
		{"DIB of grays", rec(0x7A9, recBlipDIB, uid, uid, []byte{0xFF}, dib(bmpGray)), model.BMP, bmpGray},
		{"DIB of two colors", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, dib(bmp2)), model.BMP, bmp2},
		{"EMF", rec(0x3D4, 0xF01A, uid, make([]byte, 40)), 0, nil},
		{"cut", rec(0x6E0, recBlipPNG, uid), 0, nil},
		{"no picture", rec(0x6E0, recBlipPNG, uid, []byte{0xFF}, []byte("garbage")), 0, nil},
		{"DIB too short", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, dib(bmp24)[:39]), 0, nil},
		{"DIB of a header past it", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, append(le.AppendUint32(nil, 999), dib(bmp24)[4:]...)), 0, nil},
		{"DIB of colors past it", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, slices.Concat(dib(bmpGray)[:32], le.AppendUint32(nil, 1<<20), dib(bmpGray)[36:])), 0, nil},
		{"DIB of masks", rec(0x7A8, recBlipDIB, uid, []byte{0xFF}, slices.Concat(dib(bmp24)[:16], le.AppendUint32(nil, 3), dib(bmp24)[20:])), 0, nil}, // BI_BITFIELDS, which package bmp does not read
	} {
		r, _, _ := ReadRecord(tt.blip, 0)
		pic := Blip(r)
		if (pic != nil) != (tt.data != nil) || pic != nil && (pic.Type != tt.typ || pic.PixelWidth != 3 || pic.PixelHeight != 2 || !bytes.Equal(pic.Data, tt.data)) {
			t.Errorf("%s: %+v", tt.name, pic)
		}
	}
}

func TestPicture(t *testing.T) {
	t.Parallel()

	blip := rec(0x6E0, recBlipPNG, make([]byte, 16), []byte{0xFF}, testPNG(t, 4, 4))
	// fbse returns an OfficeArtFBSE of a name of cbName bytes, at foDelay
	// of the stream that keeps the pictures, followed by blips.
	fbse := func(foDelay uint32, cbName int, blips ...[]byte) Record {
		b := make([]byte, 36+cbName)
		binary.LittleEndian.PutUint32(b[28:], foDelay)
		b[33] = byte(cbName)
		r, _, _ := ReadRecord(rec(2, RecFBSE, append(b, bytes.Join(blips, nil)...)), 0)
		return r
	}
	delay := append([]byte("prefix"), blip...)
	for _, tt := range []struct {
		name string
		fbse Record
		ok   bool
	}{
		{"embedded", fbse(0xFFFFFFFF, 0, blip), true},
		{"after a name", fbse(0xFFFFFFFF, 4, blip), true},
		{"in the delay stream", fbse(6, 0), true},
		{"past the delay stream", fbse(1000, 0), false},
		{"no blip", fbse(0xFFFFFFFF, 0), false},
		{"another record", Record{Type: RecFSP, Data: make([]byte, 40)}, false},
		{"cut", Record{Type: RecFBSE, Data: make([]byte, 20)}, false},
	} {
		if pic := Picture(tt.fbse, delay); (pic != nil) != tt.ok || pic != nil && pic.PixelWidth != 4 {
			t.Errorf("%s: %+v", tt.name, pic)
		}
	}
	if got := (Record{Data: rec(0, RecFSP), Type: RecSpContainer}).Children(); !reflect.DeepEqual(got, []Record{{Type: RecFSP, Data: []byte{}}}) {
		t.Errorf("children %+v", got)
	}
}

func TestFinishPicture(t *testing.T) {
	t.Parallel()

	pic := &model.Picture{Type: model.PNG}
	for _, tt := range []struct {
		name    string
		picture *model.Picture
		props   map[uint16]Prop
		link    string
		want    *model.Shape
	}{
		{"held", pic, nil, "", &model.Shape{Picture: pic}},
		{"held, of a link that keeps it", pic, nil, "a.png", &model.Shape{Picture: pic}},
		{"linked", nil, nil, "a.png", &model.Shape{PictureLink: "a.png"}},
		{"linked by its shape", pic, map[uint16]Prop{
			PropPibFlags:    {Value: PibLinkToFile | PibDoNotSave},
			PropPibName:     {Complex: utf16z("b.png")},
			PropDescription: {Complex: utf16z("alt")},
		}, "", &model.Shape{PictureLink: "b.png", Alt: "alt"}},
		{"neither", nil, nil, "", nil},
	} {
		got := FinishPicture(&model.Shape{Picture: tt.picture}, tt.props, tt.link)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

// FuzzBlip fuzzes the pictures of blips, of every type kells reads:
// reading them may give none, never panic.
func FuzzBlip(f *testing.F) {
	var tiffData bytes.Buffer
	if err := tiff.Encode(&tiffData, image.NewGray(image.Rect(0, 0, 3, 2)), nil); err != nil {
		f.Fatal(err)
	}
	var bmpData bytes.Buffer
	if err := bmp.Encode(&bmpData, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		f.Fatal(err)
	}
	uid := make([]byte, 17)
	f.Add(uint16(recBlipTIFF), append(slices.Clone(uid), tiffData.Bytes()...))
	f.Add(uint16(recBlipDIB), append(slices.Clone(uid), bmpData.Bytes()[14:]...))
	f.Add(uint16(recBlipPNG), append(slices.Clone(uid), testPNG(f, 3, 2)...))
	f.Add(uint16(recBlipEMF), metafileBlip(f, testEMF(), 10, 10, 914400, 457200, true))
	f.Add(uint16(recBlipWMF), metafileBlip(f, testWMF, 1440, 720, 914400, 457200, false))
	f.Fuzz(func(t *testing.T, typ uint16, data []byte) {
		_ = Blip(Record{Type: typ, Data: data})
	})
}

// A shape takes from the one of its master the look and the text that it does not set, each
// boolean for itself, not its picture, its geometry nor its names.
func TestInherited(t *testing.T) {
	t.Parallel()

	own := simple(PropFillColor, 1, PropFillBools, Filled<<16) // which says that it is not filled
	of := simple(PropFillColor, 2, PropFillBools, Filled<<16|Filled|1<<16|1, PropLineColor, 3, PropRotation, 4, PropTextLeft, 5,
		PropPib, 6, PropGeoRight, 7, PropDescription, 8, PropGText, 9)
	want := simple(PropFillColor, 1, PropFillBools, Filled<<16|1<<16|1, PropLineColor, 3, PropRotation, 4, PropTextLeft, 5)
	if got := Inherited(own, of); !reflect.DeepEqual(got, want) {
		t.Errorf("the properties are %v, want %v", got, want)
	}
	if !reflect.DeepEqual(own, simple(PropFillColor, 1, PropFillBools, Filled<<16)) {
		t.Errorf("those of the shape become %v", own)
	}
}

// Some writers leave the header of an array out of its size: the data after it are where
// they are.
func TestSizesOfArrays(t *testing.T) {
	t.Parallel()

	array := msoArrayOf(8, []byte("vertex 1"), []byte("vertex 2"), []byte("vertex 3"))
	for _, header := range []uint32{0, 6} {
		body := fopt(PropVertices, array, PropDescription, utf16z("name"))
		le.PutUint32(body[2:], uint32(len(array))-header)
		r, _, _ := ReadRecord(rec(0, RecSpContainer, rec(2, RecFOPT, body)), 0)
		props := ShapeProps(r)
		if got := props[PropVertices].Complex; !bytes.Equal(got, array) || props[PropDescription].Text() != "name" {
			t.Errorf("%d bytes left out: the array %q, the name %q", header, got, props[PropDescription].Text())
		}
	}
}

// A group turned and mirrored has its shapes where Office shows them, which mirrors it once
// turned.
func TestGroupTurned(t *testing.T) {
	t.Parallel()

	u32s := func(vs ...uint32) (b []byte) {
		for _, v := range vs {
			b = le.AppendUint32(b, v)
		}
		return b
	}
	member := rec(0, RecSpContainer, rec(1, RecFSP, u32s(2, 0)), rec(0, RecChildAnchor, u32s(10, 10, 30, 50)))
	self := rec(0, RecSpContainer, rec(0, RecFSPGR, u32s(0, 0, 100, 100)), rec(0, RecFSP, u32s(1, FSPFlipH)), rec(1, RecFOPT, fopt(PropRotation, uint32(30<<16))))
	r, _, _ := ReadRecord(rec(0, RecSpgrContainer, self, member), 0)
	g := Group(r, model.Rect{Width: 10000, Height: 10000}, func(_ Record, self bool) *model.Shape {
		if self {
			return nil
		}
		return &model.Shape{Kind: model.DrawnShape}
	})
	if g == nil || len(g.Shapes) != 1 {
		t.Fatalf("the group reads as %+v", g)
	}
	// Its center, 3000 left of that of the group and 2000 above, turned by 30 degrees then
	// mirrored.
	sh := g.Shapes[0]
	x, y := g.Frame.X+sh.Frame.X+sh.Frame.Width/2, g.Frame.Y+sh.Frame.Y+sh.Frame.Height/2
	if near := func(a, b int64) bool { return a-b <= 2 && b-a <= 2 }; !near(x, 5000+1598) || !near(y, 5000-3232) || sh.Rotation != 330*60000 || !sh.FlipH || sh.FlipV {
		t.Errorf("the shape is at %d, %d, turned by %d, %v %v", x, y, sh.Rotation/60000, sh.FlipH, sh.FlipV)
	}
}
