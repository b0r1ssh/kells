package ppt

import (
	"bytes"
	"crypto/rc4"
	"crypto/sha1"
	"encoding/binary"
	"slices"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
)

// The records of the .ppt files the tests build: rec returns a record of
// its type and instance, its body the concatenation of data; containers
// have the version 0xF.

func rec(typ, inst uint16, data ...[]byte) []byte {
	body := bytes.Join(data, nil)
	var ver uint16
	if typ >= 0xF000 && typ <= 0xF004 || containerTypes[typ] {
		ver = 0xF
	}
	b := make([]byte, 8, 8+len(body))
	binary.LittleEndian.PutUint16(b, ver|inst<<4)
	binary.LittleEndian.PutUint16(b[2:], typ)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(body)))
	return append(b, body...)
}

// containerTypes are the types of the records of [MS-PPT] that hold
// others, which the tests build.
var containerTypes = map[uint16]bool{rtDocument: true, rtSlide: true, rtEnvironment: true, rtMainMaster: true,
	rtExternalObjectList: true, rtDrawing: true, rtFontCollection: true, rtExternalHyperlink: true,
	rtHeadersFooters: true, rtSlideListWithText: true, rtInteractiveInfo: true, rtCryptSession10Container: true,
	rtDocInfoList: true, rtProgTags: true, rtProgBinaryTag: true, rtBlipCollection9: true, rtOutlineTextProps9: true}

const rtProgBinaryTag = 0x138A

func le32(vs ...uint32) []byte {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	return b
}

func le16(vs ...uint16) []byte {
	b := make([]byte, 2*len(vs))
	for i, v := range vs {
		binary.LittleEndian.PutUint16(b[2*i:], v)
	}
	return b
}

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	return le16(u...)
}

// fontAtom returns the FontEntityAtom of the font name.
func fontAtom(name string) []byte {
	b := make([]byte, 68)
	copy(b, utf16le(name))
	return rec(rtFontEntityAtom, 0, b)
}

// pptFile builds the PowerPoint Document stream of a .ppt file: its
// persist objects, then an edit.
type pptFile struct {
	doc     []byte
	persist map[uint32]int
}

func newFile() *pptFile { return &pptFile{persist: map[uint32]int{}} }

// add appends the persist object r of id.
func (f *pptFile) add(id uint32, r []byte) {
	f.persist[id] = len(f.doc)
	f.doc = append(f.doc, r...)
}

// edit appends an edit of the objects added since the last, its document
// the object 1 and its encryption header cryptRef, after the edit at
// prev, and returns where it starts.
func (f *pptFile) edit(cryptRef uint32, prev int) int {
	ids := make([]uint32, 0, len(f.persist))
	for id := range f.persist {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	dir := make([]byte, 0, 8*len(ids))
	for _, id := range ids {
		dir = append(dir, le32(id|1<<20, uint32(f.persist[id]))...)
	}
	f.persist = map[uint32]int{}
	at := len(f.doc)
	f.doc = append(f.doc, rec(rtPersistDirectoryAtom, 0, dir)...)
	ue := len(f.doc)
	f.doc = append(f.doc, rec(rtUserEditAtom, 0, le32(0, 0x03000000, uint32(prev), uint32(at), 1, 100, 1, cryptRef))...)
	return ue
}

// currentUser returns a Current User stream that points to the edit at
// off, its token that of a plain file.
func currentUser(off int) []byte {
	return rec(rtCurrentUserAtom, 0, le32(0x14, tokenPlain, uint32(off)), le16(0, 0x03F4), []byte{3, 0}, le16(0))
}

// compound returns a compound file of the streams, by their names.
func compound(t *testing.T, streams map[string][]byte) *cfb.Reader {
	t.Helper()
	root := cfb.NewRoot()
	names := make([]string, 0, len(streams))
	for name := range streams {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := root.AddStream(name, streams[name]); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The records of drawings.

// shape returns an SpContainer of the shape type typ and flags, its other
// records those given.
func shape(typ uint16, flags uint32, recs ...[]byte) []byte {
	return rec(0xF004, 0, append([][]byte{rec(0xF00A, typ, le32(1025, flags|0x0A00))}, recs...)...)
}

// anchor returns a ClientAnchor of the rectangle, in master units.
func anchor(left, top, right, bottom int16) []byte {
	return rec(0xF010, 0, le16(uint16(top), uint16(left), uint16(right), uint16(bottom)))
}

// props returns an OfficeArtFOPT of the simple properties, given as pairs
// of an id and a value.
func props(pairs ...uint32) []byte {
	var b []byte
	for i := 0; i+1 < len(pairs); i += 2 {
		b = append(b, le16(uint16(pairs[i]))...)
		b = append(b, le32(pairs[i+1])...)
	}
	return rec(0xF00B, uint16(len(pairs)/2), b)
}

// drawing returns the PPDrawing of the shapes, after the shape of their
// top group.
func drawing(shapes ...[]byte) []byte {
	top := rec(0xF004, 0, rec(0xF009, 0, le32(0, 0, 0, 0)), rec(0xF00A, 0, le32(1024, 0x0005)))
	return rec(rtDrawing, 0, rec(0xF002, 0, rec(0xF003, 0, append([][]byte{top}, shapes...)...)))
}

// slide returns a SlideContainer of a blank slide of the master masterID
// and flags, its other records those given.
func slide(masterID uint32, flags uint16, recs ...[]byte) []byte {
	return slideOf(16, masterID, 0, flags, recs...)
}

// slideOf returns a SlideContainer of the layout geom, the master
// masterID, the notes notesID and flags, its other records those given.
func slideOf(geom, masterID, notesID uint32, flags uint16, recs ...[]byte) []byte {
	atom := rec(rtSlideAtom, 0, le32(geom), make([]byte, 8), le32(masterID, notesID), le16(flags, 0))
	return rec(rtSlide, 0, append([][]byte{atom}, recs...)...)
}

// drawingOn returns the PPDrawing of the shapes, on the background bg.
func drawingOn(bg []byte, shapes ...[]byte) []byte {
	top := rec(0xF004, 0, rec(0xF009, 0, le32(0, 0, 0, 0)), rec(0xF00A, 0, le32(1024, 0x0005)))
	return rec(rtDrawing, 0, rec(0xF002, 0, rec(0xF003, 0, append([][]byte{top}, shapes...)...), bg))
}

// background returns the shape of a background of the fill color c, an
// OfficeArtCOLORREF.
func background(c uint32) []byte {
	return shape(1, fspBackground, props(0x0181, c))
}

// placeholder returns the ClientData of a placeholder of type pt.
func placeholder(pt byte) []byte {
	return rec(0xF011, 0, rec(rtPlaceholderAtom, 0, le32(0), []byte{pt, 0}, le16(0)))
}

// slideList returns a SlideListWithText of instance inst, of the persist
// ids and slide ids given as pairs, each followed by the records of texts.
func slideListOf(inst uint16, entries ...[]byte) []byte {
	return rec(rtSlideListWithText, inst, entries...)
}

func persistAtom(ref, slideID uint32) []byte {
	return rec(rtSlidePersistAtom, 0, le32(ref, 0, 0, slideID, 0))
}

// styles returns a StyleTextPropAtom of one run of paragraphs, of the mask
// and values pf, and of one run of characters, of the mask and values cf,
// each over n characters.
func styles(n uint32, level uint16, pf, cf []byte) []byte {
	return rec(rtStyleTextPropAtom, 0, le32(n), le16(level), pf, le32(n), cf)
}

// document returns a DocumentContainer of a DocumentAtom of slides 10
// inches wide and h master units high, and of the first number, then the
// records given.
func document(h int32, first uint16, recs ...[]byte) []byte {
	atom := rec(rtDocumentAtom, 0, le32(5760, uint32(h), 0, 0, 0, 0, 0, 0), le16(first, 0), make([]byte, 4))
	return rec(rtDocument, 0, append([][]byte{atom}, recs...)...)
}

// group returns an SpgrContainer of the space l, t, r, b, of the
// properties of its own shape and anchor, and of the shapes given.
func group(space [4]int32, own []byte, shapes ...[]byte) []byte {
	self := rec(0xF004, 0, rec(0xF009, 0, le32(uint32(space[0]), uint32(space[1]), uint32(space[2]), uint32(space[3]))),
		rec(0xF00A, 0, le32(1030, 0x0201)), own)
	return rec(0xF003, 0, append([][]byte{self}, shapes...)...)
}

// childAnchor returns the ChildAnchor of a shape of a group, in the space
// of the group.
func childAnchor(l, t, r, b int32) []byte {
	return rec(0xF00F, 0, le32(uint32(l), uint32(t), uint32(r), uint32(b)))
}

// textbox returns a ClientTextbox of the text s.
func textbox(s string) []byte {
	return rec(0xF00D, 0, rec(rtTextHeaderAtom, 0, le32(4)), rec(rtTextCharsAtom, 0, utf16le(s)))
}

// fbse returns an OfficeArtFBSE of a PNG picture: the blip after it, or,
// when blip is nil, the offset delay of its blip in the Pictures stream.
func fbse(blip []byte, delay uint32) []byte {
	head := make([]byte, 36)
	head[0], head[1] = 6, 6 // PNG
	if blip != nil {
		delay = 0xFFFFFFFF
	}
	binary.LittleEndian.PutUint32(head[28:], delay)
	return rec(0xF007, 6, head, blip)
}

// pngBlip returns an OfficeArtBlipPNG of the PNG picture b.
func pngBlip(b []byte) []byte {
	return rec(0xF01E, 0x6E0, make([]byte, 17), b)
}

// The encryption of the .ppt files the tests build, with RC4 CryptoAPI,
// as PowerPoint encrypts them and kells never does.

// cryptoAPI returns the encryption header of RC4 CryptoAPI of password, of
// keys of 128 bits, its properties encrypted unless plainProps.
func cryptoAPI(password string, plainProps bool) []byte {
	salt, verifier := []byte("0123456789abcdef"), []byte("fedcba9876543210")
	base := sha1.Sum(append(append([]byte{}, salt...), utf16le(password)...))
	key := sha1.Sum(append(base[:], le32(0)...))
	c, _ := rc4.NewCipher(key[:16])
	hash := sha1.Sum(verifier)
	enc := make([]byte, 16+sha1.Size)
	c.XORKeyStream(enc, append(append([]byte{}, verifier...), hash[:]...))
	flags := uint32(0x04)
	if plainProps {
		flags |= 0x08
	}
	csp := utf16le("Microsoft Enhanced Cryptographic Provider v1.0\x00")
	b := append([]byte{4, 0, 2, 0}, le32(flags, uint32(32+len(csp)), 0x04, 0, 0x6801, 0x8004, 128, 1, 0, 0)...)
	b = append(b, csp...)
	b = append(append(b, le32(16)...), salt...)
	b = append(b, enc[:16]...)
	return append(append(b, le32(sha1.Size)...), enc[16:]...)
}

// cipherOf returns the cipher of block of key, and fails tb when key gives
// none.
func cipherOf(tb testing.TB, key *offcrypto.BinaryKey, block uint32) *rc4.Cipher {
	tb.Helper()
	c, err := key.Cipher(block)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

// encryptObjects encrypts the persist objects of f added since its last
// edit, but the encryption header except, each over its header and its
// body with the key of its id.
func (f *pptFile) encryptObjects(tb testing.TB, key *offcrypto.BinaryKey, except uint32) {
	tb.Helper()
	for id, off := range f.persist {
		if id == except {
			continue
		}
		obj := f.doc[off : off+8+int(binary.LittleEndian.Uint32(f.doc[off+4:]))]
		cipherOf(tb, key, id).XORKeyStream(obj, obj)
	}
}

// encryptPictures returns the Pictures stream plain encrypted, each field
// of each picture with the key of block 0.
func encryptPictures(tb testing.TB, plain []byte, key *offcrypto.BinaryKey) []byte {
	tb.Helper()
	out := bytes.Clone(plain)
	le := binary.LittleEndian
	field := func(at, n int) { cipherOf(tb, key, 0).XORKeyStream(out[at:at+n], out[at:at+n]) }
	for off := 0; off+8 <= len(plain); {
		field(off, 8)
		inst, typ := le.Uint16(plain[off:])>>4, le.Uint16(plain[off+2:])
		end := off + 8 + int(le.Uint32(plain[off+4:]))
		p := off + 8
		if typ == 0xF007 {
			for _, n := range []int{1, 1, 16, 2, 4, 4, 4, 1, 1, 1, 1} {
				field(p, n)
				p += n
			}
			n := int(plain[off+8+33])
			field(p, n)
			p += n
			field(p, 8)
			inst, typ = le.Uint16(plain[p:])>>4, le.Uint16(plain[p+2:])
			p += 8
		}
		for range 1 + int(inst&1) {
			field(p, 16)
			p += 16
		}
		if typ >= 0xF01A && typ <= 0xF01C {
			field(p, 34)
			p += 34
		} else {
			field(p, 1)
			p++
		}
		field(p, end-p)
		off = end
	}
	return out
}

// encryptSummary returns an EncryptedSummary stream of the summary
// information summary alone.
func encryptSummary(tb testing.TB, key *offcrypto.BinaryKey, summary []byte) []byte {
	tb.Helper()
	name := utf16le("\x05SummaryInformation")
	b := make([]byte, 8, 8+len(summary)+24+len(name))
	at := len(b)
	b = append(b, summary...)
	cipherOf(tb, key, 0).XORKeyStream(b[at:], b[at:])
	desc := le32(1, uint32(at), uint32(len(summary)))
	desc = append(desc, le16(0)...)
	desc = append(desc, byte(len(name)/2), 1)
	desc = append(append(append(desc, le32(0)...), name...), le16(0)...)
	off := len(b)
	b = append(b, desc...)
	cipherOf(tb, key, 0).XORKeyStream(b[off:], b[off:])
	binary.LittleEndian.PutUint32(b, uint32(off))
	binary.LittleEndian.PutUint32(b[4:], uint32(len(desc)))
	cipherOf(tb, key, 0).XORKeyStream(b[:8], b[:8])
	return b
}
