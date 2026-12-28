// Package ppt reads PowerPoint 97 to 2003 presentations, .ppt files
// ([MS-PPT], whose drawings follow [MS-ODRAW]), into the presentation
// model. kells does not write them.
//
// A .ppt file is a compound file. Its PowerPoint Document stream is a
// sequence of records; the Current User stream points to the last edit
// of the file, whose persist directory, with those of the edits before
// it, gives where each persist object, the document or a slide, is in
// that stream. Each save may append an edit: the newest edit of an
// object wins.
//
// A file protected by a password is encrypted with RC4 CryptoAPI: each
// persist object with the key of its id, each field of the pictures with
// that of block 0, and the properties in the EncryptedSummary stream,
// unless they stay plain. The edits, their persist directories and the
// encryption header stay plain.
//
// Every offset and size read is checked, since the files are untrusted:
// what a file damages is left out, never a panic.
package ppt

import (
	"encoding/xml"
	"fmt"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	// The headerToken of a CurrentUserAtom, of a file plain or encrypted.
	tokenPlain     = 0xE391C05F
	tokenEncrypted = 0xF3D1C4DF

	// maxEdits bounds the chain of edits, one per save.
	maxEdits = 4096
	// maxDepth bounds the nesting of groups of shapes.
	maxDepth = 32
)

// emuPerMaster2 is twice the size of a master unit, 1/576 inch, in EMU,
// which is not a whole number.
const emuPerMaster2 = 3175

// masterToEMU returns the length of v master units in EMU.
func masterToEMU(v int64) int64 { return v * emuPerMaster2 / 2 }

// errOld is the error of a file of PowerPoint 95 or older, a format of
// its own.
var errOld = fmt.Errorf("PowerPoint 95 and older files: %w", errs.ErrUnsupported)

// reader holds the PowerPoint Document and Pictures streams of a .ppt
// file, and what is read of them.
type reader struct {
	doc, pics []byte
	// bstore are the pictures of the drawing group, and pictures those
	// read of them, by their index from 1: a picture several shapes show
	// is read once, and shared, as pictures are.
	bstore   []record
	pictures map[int]*model.Picture
	// persist gives where each persist object is in doc, by its id.
	persist map[uint32]int
	// fonts are the fonts of the text, by their index; links the targets
	// of the hyperlinks, by their id.
	fonts []string
	links map[uint32]string
	// env is the environment, which holds the master style of the text of
	// shapes.
	env record
	// places are the places of the hyperlinks to slides of the
	// presentation, by their id; jumps the shapes a click on which goes to
	// one, with that place.
	places map[uint32]string
	jumps  map[*model.Shape]string
	// masters gives the persist id of each master, by its slide id, and
	// schemes the color scheme of each master read, by its slide id.
	masters map[uint32]uint32
	schemes map[uint32][]model.Color
	// firstNumber is the number of the first slide; hf the headers and
	// footers of the slides that give none of their own.
	firstNumber int
	hf          headerFooter
	// notesByID gives the notes of the slides, by the id of their notes,
	// and notesBySlide by the id of the slide they state.
	notesByID, notesBySlide map[uint32]listEntry
	// firstMaster is the master of the first slide, whose text styles give
	// the fonts of the theme.
	firstMaster uint32
	// tables are the definitions of the table styles, themes the themes of
	// the masters, by their slide ids, and unpacked how many bytes the
	// packages of the file gave.
	tables   *dml.TableStyles
	themes   map[uint32]*dml.Theme
	unpacked int64
	// read are the persist ids of the slides and notes read: a file may
	// not list one twice, which would read it again for each time.
	read map[uint32]bool
	p    *model.Presentation
}

// Read reads the presentation of the compound file of src, a .ppt file:
// its properties, the size of its slides and its slides, in order, with
// their shapes. An encrypted file is decrypted with src.Password, and
// src.Protected reports whether it needs it: a file PowerPoint encrypts
// with its default password, as it protects a file from changes alone,
// opens without one.
// A password that does not open the file gives an error matching
// errs.ErrPassword.
func (Codec) Read(src *codec.Source) (*model.Presentation, error) {
	c, password := src.CFB, src.Password
	root := c.Root
	// A file saved for both PowerPoint 95 and 97 keeps the streams of 97
	// in a storage of their own.
	if d := root.Find("PP97_DUALSTORAGE"); d != nil && d.IsStorage() {
		root = d
	}
	doc, err := stream(root, "PowerPoint Document")
	if err != nil {
		return nil, err
	}
	cu, err := stream(root, "Current User")
	if err == nil && cu == nil && root != c.Root {
		cu, err = stream(c.Root, "Current User")
	}
	switch {
	case err != nil:
		return nil, err
	case doc == nil && root.Find("PP40") != nil:
		return nil, errOld
	case doc == nil || cu == nil:
		return nil, fmt.Errorf("no PowerPoint Document or Current User stream: %w", errs.ErrCorrupt)
	}
	// A damaged Pictures stream loses the pictures, not the slides.
	pics, _ := stream(root, "Pictures")
	p, key, protected, err := read(doc, cu, pics, password)
	if err != nil {
		return nil, err
	}
	p.Meta = key.Meta(c)
	src.Protected = protected
	return p, nil
}

// Codec reads ppt files, which kells does not write: see [codec.Reader].
type Codec struct{}

// read reads the presentation of the PowerPoint Document stream doc, of
// the Current User stream cu and the Pictures stream pics, decrypted with
// password when encrypted. It returns the key of an encrypted file, nil
// for another, and whether it needs the password.
func read(doc, cu, pics []byte, password string) (*model.Presentation, *offcrypto.BinaryKey, bool, error) {
	rd := &reader{doc: doc, pics: pics, pictures: map[int]*model.Picture{}, links: map[uint32]string{}, places: map[uint32]string{}, jumps: map[*model.Shape]string{}, masters: map[uint32]uint32{},
		schemes: map[uint32][]model.Color{}, firstNumber: 1, read: map[uint32]bool{}, p: &model.Presentation{},
		notesByID: map[uint32]listEntry{}, notesBySlide: map[uint32]listEntry{},
		tables: &dml.TableStyles{}, themes: map[uint32]*dml.Theme{}}
	docRef, cryptRef, err := rd.currentEdit(cu)
	if err != nil {
		return nil, nil, false, err
	}
	var key *offcrypto.BinaryKey
	protected := false
	if crypt, ok := rd.object(cryptRef, rtCryptSession10Container); ok && cryptRef != 0 {
		if key, protected, err = rd.decrypt(crypt, cryptRef, password); err != nil {
			return nil, nil, false, err
		}
	}
	d, ok := rd.object(docRef, rtDocument)
	if !ok {
		return nil, nil, false, fmt.Errorf("no document: %w", errs.ErrCorrupt)
	}
	rd.readDocument(d)
	return rd.p, key, protected, nil
}

// stream returns the bytes of the stream name of the storage s, nil when
// it has none.
func stream(s *cfb.Entry, name string) ([]byte, error) {
	e := s.Find(name)
	if e == nil || e.Kind != cfb.KindStream {
		return nil, nil
	}
	b, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("stream %s: %w: %w", name, errs.ErrCorrupt, err)
	}
	return b, nil
}

// currentEdit reads the Current User stream cu, then the persist
// directories of the edits from the last one it points to. It returns the
// persist ids of the document and of the encryption header, 0 for none.
func (rd *reader) currentEdit(cu []byte) (docRef, cryptRef uint32, err error) {
	cur, _, ok := readRecord(cu, 0)
	if !ok || cur.Type != rtCurrentUserAtom || len(cur.Data) < 12 {
		if len(cu) >= 4 && int64(binx.U32(cu, 0))+4 == int64(len(cu)) {
			return 0, 0, errOld // its Current User is a size and a name
		}
		return 0, 0, fmt.Errorf("no current user: %w", errs.ErrCorrupt)
	}
	// The token tells an encrypted file, but PowerPoint 2002 writes the
	// plain one for them too: the last edit tells for sure.
	if t := binx.U32(cur.Data, 4); t != tokenPlain && t != tokenEncrypted {
		return 0, 0, fmt.Errorf("current user of an unknown token: %w", errs.ErrCorrupt)
	}
	return rd.persistDirectory(int(binx.U32(cur.Data, 8)))
}

// persistDirectory follows the chain of edits from the last one, at off,
// and fills rd.persist. It returns the persist ids of the document and of
// the encryption header the last edit gives, 0 for none.
func (rd *reader) persistDirectory(off int) (docRef, cryptRef uint32, err error) {
	rd.persist = map[uint32]int{}
	seen := map[int]bool{}
	low := len(rd.doc) // where the records of the edits read start
	for n := range maxEdits {
		ue, _, ok := readRecord(rd.doc, off)
		if seen[off] || !ok || ue.Type != rtUserEditAtom || len(ue.Data) < 28 {
			if n == 0 {
				return 0, 0, fmt.Errorf("no edit at offset %d: %w", off, errs.ErrCorrupt)
			}
			// A damaged link to the previous edit. Each save appends its
			// records to the stream, so the previous edit is the last one
			// before the records of those read.
			if off = rd.previousEdit(low); off < 0 || seen[off] {
				break
			}
			ue, _, _ = readRecord(rd.doc, off)
		}
		seen[off] = true
		low = min(low, off)
		if n == 0 {
			docRef = binx.U32(ue.Data, 16)
			if len(ue.Data) >= 32 {
				cryptRef = binx.U32(ue.Data, 28)
			}
		}
		at := int(binx.U32(ue.Data, 12))
		dir, _, ok := readRecord(rd.doc, at)
		if !ok || dir.Type != rtPersistDirectoryAtom {
			if n == 0 {
				return 0, 0, fmt.Errorf("no persist directory: %w", errs.ErrCorrupt)
			}
			break
		}
		low = min(low, at)
		// Entries of ids from a first one, each a count and an id in a
		// word, then the offsets of their objects.
		for p := 0; p+4 <= len(dir.Data); {
			v := binx.U32(dir.Data, p)
			id, count := v&0xFFFFF, int(v>>20)
			p += 4
			for i := 0; i < count && p+4 <= len(dir.Data); i++ {
				o := int(binx.U32(dir.Data, p))
				if _, ok := rd.persist[id+uint32(i)]; !ok { // newer edits come first
					rd.persist[id+uint32(i)] = o
				}
				low = min(low, o)
				p += 4
			}
		}
		prev := int(binx.U32(ue.Data, 8))
		if prev == 0 {
			break
		}
		off = prev
	}
	return docRef, cryptRef, nil
}

// previousEdit returns the offset of the last edit that starts before
// offset end and whose persist directory precedes it, or -1.
func (rd *reader) previousEdit(end int) int {
	b := rd.doc
	for i := min(end, len(b)) - 8; i >= 0; i-- {
		if binx.U16(b, i) != 0 || binx.U16(b, i+2) != rtUserEditAtom {
			continue
		}
		if n := binx.U32(b, i+4); (n != 28 && n != 32) || i+8+int(n) > len(b) {
			continue
		}
		if dir := int(binx.U32(b, i+20)); dir < i && binx.U16(b, dir+2) == rtPersistDirectoryAtom {
			return i
		}
	}
	return -1
}

// object returns the persist object ref, if it is a record of type typ.
func (rd *reader) object(ref uint32, typ uint16) (record, bool) {
	off, ok := rd.persist[ref]
	if !ok {
		return record{}, false
	}
	r, _, ok := readRecord(rd.doc, off)
	return r, ok && r.Type == typ
}

// readDocument reads the presentation of the document container d: the
// size of its slides, its fonts, hyperlinks, headers and footers, then its
// slides.
func (rd *reader) readDocument(d record) {
	var slides []listEntry
	w, h := int64(5760), int64(4320) // 10 by 7.5 inches
	for _, c := range d.Children() {
		switch c.Type {
		case rtDocumentAtom:
			if x, y := binx.I32(c.Data, 0), binx.I32(c.Data, 4); x > 0 && y > 0 {
				w, h = int64(x), int64(y)
			}
			if n := binx.U16(c.Data, 32); n > 0 {
				rd.firstNumber = int(n)
			}
		case rtSlideListWithText:
			list := slideList(c)
			switch c.Instance {
			case 0:
				slides = list
			case 1:
				for _, e := range list {
					rd.masters[e.slideID] = e.ref
				}
			case 2:
				rd.listNotes(list)
			}
		case rtEnvironment:
			rd.env = c
			rd.readFonts(c)
		case rtExternalObjectList:
			rd.readLinks(c)
		case rtDrawingGroup:
			if dgg, ok := c.Child(msbin.RecDggContainer); ok {
				if store, ok := dgg.Child(msbin.RecBStoreContainer); ok {
					rd.bstore = store.Children()
				}
			}
		case rtHeadersFooters:
			if c.Instance == 3 { // those of the slides; 4 are those of notes
				rd.hf = readHeadersFooters(c, headerFooter{})
			}
		case rtRoundTripTableStyles:
			rd.readPackaged(c.Data, tableStylesPart, xmlx.NewRawReader, func(x *xmlx.Reader, root xml.StartElement) (err error) {
				rd.tables, err = dml.ReadTableStyles(x, root)
				return err
			})
		}
	}
	if w, h = masterToEMU(w), masterToEMU(h); w != model.DefaultSlideWidth || h != model.DefaultSlideHeight {
		rd.p.SlideWidth, rd.p.SlideHeight = w, h
	}
	for i, e := range slides {
		rd.p.Slides = append(rd.p.Slides, rd.slide(rd.firstNumber+i, e))
	}
	rd.resolveJumps(slides)
	if first := rd.theme(rd.firstMaster); first != nil {
		rd.p.TableStyles = rd.tables.Shown(first)
	}
}

// readThemeFonts reads the fonts of the theme: those the text styles of
// the master of the first slide give the first level of titles and of
// bodies, none when they are those of PowerPoint.
func (rd *reader) readThemeFonts() {
	m, ok := rd.mainMaster(rd.firstMaster)
	if !ok {
		return
	}
	font := func(typ uint16) (font string) {
		masterStyle(m, typ, func(level int, _ pfRun, cf cfRun) {
			if level == 0 && cf.mask&cfTypeface != 0 && int(cf.font) < len(rd.fonts) {
				font = rd.fonts[cf.font]
			}
		})
		return font
	}
	if f := font(txTitle); f != model.DefaultHeadingFont {
		rd.p.HeadingFont = f
	}
	if f := font(txBody); f != model.DefaultBodyFont {
		rd.p.BodyFont = f
	}
}

// mainMaster returns the main master of the master whose slide id is id:
// itself, or the one a master of title slides follows.
func (rd *reader) mainMaster(id uint32) (record, bool) {
	ref, ok := rd.masters[id]
	if !ok {
		return record{}, false
	}
	if m, ok := rd.object(ref, rtMainMaster); ok {
		return m, true
	}
	if t, ok := rd.object(ref, rtSlide); ok {
		if a, ok := t.Child(rtSlideAtom); ok {
			if main, ok := rd.masters[binx.U32(a.Data, 12)]; ok {
				return rd.object(main, rtMainMaster)
			}
		}
	}
	return record{}, false
}

// master returns the master whose slide id is id: a main master, or a
// master of title slides.
func (rd *reader) master(id uint32) (record, bool) {
	ref, ok := rd.masters[id]
	if !ok {
		return record{}, false
	}
	if m, ok := rd.object(ref, rtMainMaster); ok {
		return m, true
	}
	return rd.object(ref, rtSlide)
}

// picture returns the picture i, from 1, of the drawing group: nil for
// none, or one in a format kells does not take.
func (rd *reader) picture(i int) *model.Picture {
	if i < 1 || i > len(rd.bstore) {
		return nil
	}
	pic, ok := rd.pictures[i]
	if !ok {
		pic = msbin.Picture(rd.bstore[i-1], rd.pics)
		rd.pictures[i] = pic
	}
	return pic
}

// readFonts reads the fonts of the environment env, by their index.
func (rd *reader) readFonts(env record) {
	fc, ok := env.Child(rtFontCollection)
	if !ok {
		return
	}
	for _, f := range fc.Children() {
		if f.Type == rtFontEntityAtom {
			rd.fonts = append(rd.fonts, binx.UTF16Z(f.Data[:min(len(f.Data), 64)]))
		}
	}
}

// readLinks reads the targets of the hyperlinks of the list of external
// objects list: a URL or a path, and where in it, after a #; and the
// places of those to a slide of the presentation, which have only one.
func (rd *reader) readLinks(list record) {
	for _, h := range list.Children() {
		if h.Type != rtExternalHyperlink {
			continue
		}
		var id uint32
		var target, location string
		for _, c := range h.Children() {
			switch {
			case c.Type == rtExternalHyperlinkAtom:
				id = binx.U32(c.Data, 0)
			case c.Type == rtCString && c.Instance == 1:
				target = binx.UTF16Z(c.Data)
			case c.Type == rtCString && c.Instance == 3:
				location = binx.UTF16Z(c.Data)
			}
		}
		if target != "" && location != "" {
			target += "#" + location
		}
		if target != "" {
			rd.links[id] = target
		} else if location != "" {
			rd.places[id] = location
		}
	}
}
