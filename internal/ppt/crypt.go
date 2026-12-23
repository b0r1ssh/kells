package ppt

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// defaultPassword is the password PowerPoint encrypts a file with when it
// protects it from changes alone: it opens such a file without asking
// ([MS-PPT] 2.3.7).
const defaultPassword = "/01Hannes Ruescher/01"

// openKey returns the key of the encryption header info, a
// CryptSession10Container, of password, and whether the file needs it: a
// file of the default password opens with none, or with any.
func openKey(info []byte, password string) (*offcrypto.BinaryKey, bool, error) {
	if password != "" {
		key, err := offcrypto.NewBinaryKey(info, password)
		if err == nil {
			return key, true, nil
		}
		if !errors.Is(err, errs.ErrPassword) {
			return nil, false, err
		}
		if k, e := offcrypto.NewBinaryKey(info, defaultPassword); e == nil {
			return k, false, nil
		}
		return nil, false, err
	}
	key, err := offcrypto.NewBinaryKey(info, defaultPassword)
	if errors.Is(err, errs.ErrPassword) {
		return nil, false, fmt.Errorf("the file is protected by a password: %w", errs.ErrPassword)
	}
	return key, false, err
}

// decrypt decrypts the streams of a file encrypted with the key of crypt,
// its encryption header, the persist object cryptRef, of password: each
// persist object, over its header and its body, with the key of its id;
// each field of each picture with that of block 0 ([MS-PPT] 2.3.7). The
// edits, their persist directories and the header stay plain. It returns
// the key, and whether the file needs the password.
func (rd *reader) decrypt(crypt record, cryptRef uint32, password string) (*offcrypto.BinaryKey, bool, error) {
	key, protected, err := openKey(crypt.Data, password)
	if err != nil {
		return nil, false, err
	}
	// The streams are decrypted in copies, as the caller gave them.
	rd.doc, rd.pics = bytes.Clone(rd.doc), bytes.Clone(rd.pics)
	type object struct {
		off int
		id  uint32
	}
	objects := make([]object, 0, len(rd.persist))
	for id, off := range rd.persist {
		if id != cryptRef && off >= 0 && off+8 <= len(rd.doc) {
			objects = append(objects, object{off, id})
		}
	}
	slices.SortFunc(objects, func(a, b object) int {
		if a.off != b.off {
			return a.off - b.off
		}
		return int(int64(a.id) - int64(b.id))
	})
	for i, o := range objects {
		if i > 0 && objects[i-1].off == o.off {
			continue // one object, of the first id
		}
		// An object ends where its header says, or where the next one
		// starts, as objects do not overlap: each byte is decrypted once.
		next := len(rd.doc)
		for _, n := range objects[i+1:] {
			if n.off > o.off {
				next = n.off
				break
			}
		}
		c, err := key.Cipher(o.id)
		if err != nil {
			return nil, false, err
		}
		head := rd.doc[o.off : o.off+8]
		c.XORKeyStream(head, head)
		end := min(next, len(rd.doc))
		if n := int64(binx.U32(head, 4)); int64(o.off)+8+n < int64(end) {
			end = o.off + 8 + int(n)
		}
		if end > o.off+8 {
			c.XORKeyStream(rd.doc[o.off+8:end], rd.doc[o.off+8:end])
		}
	}
	if err := decryptPictures(rd.pics, key); err != nil {
		return nil, false, err
	}
	return key, protected, nil
}

// twoUIDs are the instances of the blips that hold a second identifier.
var twoUIDs = map[uint16]bool{0x217: true, 0x3D5: true, 0x46B: true, 0x543: true, 0x6E1: true, 0x6E3: true, 0x6E5: true, 0x7A9: true}

// decryptPictures decrypts in place the Pictures stream pics, each field
// of each picture on its own with the key of block 0, as Apache POI reads
// them: the fields that say where the next ones are, the headers of the
// records and the size of a name, are read once decrypted. What follows a
// record that is no picture is left as it is.
func decryptPictures(pics []byte, key *offcrypto.BinaryKey) error {
	block0, err := key.Cipher(0)
	if err != nil {
		return err
	}
	field := func(at, n int) {
		if at < 0 || n <= 0 || at >= len(pics) {
			return
		}
		end := len(pics)
		if int64(at)+int64(n) < int64(end) {
			end = at + n
		}
		c := *block0 // a copy starts the key stream of block 0 again
		c.XORKeyStream(pics[at:end], pics[at:end])
	}
	for off := 0; off+8 <= len(pics); {
		field(off, 8)
		inst, typ := binx.U16(pics, off)>>4, binx.U16(pics, off+2)
		if typ != msbin.RecFBSE && (typ < 0xF018 || typ > 0xF117) {
			return nil
		}
		end := len(pics)
		if n := int64(binx.U32(pics, off+4)); int64(off)+8+n < int64(end) {
			end = off + 8 + int(n)
		}
		p := off + 8
		if typ == msbin.RecFBSE { // an OfficeArtFBSE that holds its blip
			for _, n := range []int{1, 1, 16, 2, 4, 4, 4, 1, 1, 1, 1} {
				field(p, n)
				p += n
			}
			n := int(binx.U8(pics, off+8+33)) // the size of its name
			field(p, n)
			p += n
			if p+8 > end {
				off = end
				continue
			}
			field(p, 8)
			inst, typ = binx.U16(pics, p)>>4, binx.U16(pics, p+2)
			p += 8
		}
		uids := 1
		if twoUIDs[inst] {
			uids = 2
		}
		for range uids {
			field(p, 16)
			p += 16
		}
		if typ >= 0xF01A && typ <= 0xF01C { // EMF, WMF and PICT: the header of a metafile
			field(p, 34)
			p += 34
		} else { // a tag
			field(p, 1)
			p++
		}
		field(p, end-p)
		off = end
	}
	return nil
}

// encryption returns the encryption header of the .ppt file of the
// compound file c, its edits read, and false when it is not encrypted.
func encryption(c *cfb.Reader) (record, bool, error) {
	root := c.Root
	if d := root.Find("PP97_DUALSTORAGE"); d != nil && d.IsStorage() {
		root = d
	}
	doc, err := stream(root, "PowerPoint Document")
	if err != nil {
		return record{}, false, err
	}
	cu, err := stream(root, "Current User")
	if err == nil && cu == nil && root != c.Root {
		cu, err = stream(c.Root, "Current User")
	}
	if err != nil {
		return record{}, false, err
	}
	rd := &reader{doc: doc}
	_, cryptRef, err := rd.currentEdit(cu)
	if err != nil {
		return record{}, false, err
	}
	crypt, ok := rd.object(cryptRef, rtCryptSession10Container)
	return crypt, ok && cryptRef != 0, nil
}

// IsEncrypted reports whether the .ppt file of the compound file c is
// encrypted, with a password or with the default one PowerPoint opens
// without asking.
func IsEncrypted(c *cfb.Reader) (bool, error) {
	_, encrypted, err := encryption(c)
	return encrypted, err
}

// Meta returns the properties of the .ppt file of the compound file c,
// those encrypted with password when it is encrypted, or those its
// streams keep plain when the password does not open it.
func Meta(c *cfb.Reader, password string) model.Meta {
	crypt, encrypted, err := encryption(c)
	if err != nil || !encrypted {
		return msbin.Meta(c)
	}
	key, _, err := openKey(crypt.Data, password)
	if err != nil {
		return msbin.Meta(c)
	}
	return key.Meta(c)
}
