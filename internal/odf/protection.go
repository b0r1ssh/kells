package odf

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// The namespaces of settings.xml.
const (
	NSConfig = "urn:oasis:names:tc:opendocument:xmlns:config:1.0"
	// NSOOo is the namespace of the prefix of the names of the sets of
	// settings of LibreOffice, ooo:view-settings and the like, which it
	// reads as a namespace.
	NSOOo = "http://openoffice.org/2004/office"
)

// settingsName is the name of the file of the settings.
const settingsName = "settings.xml"

// maxCount bounds the iterations of a hash read, as LibreOffice bounds
// those of the keys of an encrypted file.
const maxCount = 10_000_000

// ReadModifyPassword returns the hash of the password asked before the
// file is changed that settings.xml of zr gives, as LibreOffice keeps it:
// PBKDF2 of its ModifyPasswordInfo. It returns nil for none, or for
// settings that do not parse.
func ReadModifyPassword(zr *zipx.Reader) []model.PasswordHash {
	b, err := zr.ReadFile(settingsName)
	if err != nil || !bytes.Contains(b, []byte("ModifyPasswordInfo")) {
		return nil
	}
	if b, err = xmlx.UTF8(b); err != nil {
		return nil
	}
	s, err := parseSettings(b)
	if err != nil || s.hash == nil {
		return nil
	}
	return []model.PasswordHash{*s.hash}
}

// settings is the text of settings.xml, and where the hash of the password
// to modify lies in it, or may go.
type settings struct {
	text  []byte
	infos [][2]int            // the sets of ModifyPasswordInfo
	hash  *model.PasswordHash // the first of them, if of PBKDF2
	// config and end start the end tags of the set of the configuration
	// and of the settings, -1 for none.
	config, end int
}

// parseSettings finds the hash of the password to modify in the text b of
// settings.xml, in UTF-8.
func parseSettings(b []byte) (*settings, error) {
	s := &settings{text: b, config: -1, end: -1}
	d := xml.NewDecoder(bytes.NewReader(b))
	var sets []string // the names of the sets open
	for {
		off := int(d.InputOffset())
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return s, nil
		}
		if err != nil {
			return nil, fmt.Errorf("settings: %w: %w", errs.ErrCorrupt, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name != (xml.Name{Space: NSConfig, Local: "config-item-set"}) {
				continue
			}
			name, _ := xmlx.Attr(t, NSConfig, "name")
			if name != "ModifyPasswordInfo" {
				sets = append(sets, name)
				continue
			}
			h, err := readInfo(d)
			if err != nil {
				return nil, err
			}
			s.infos = append(s.infos, [2]int{off, int(d.InputOffset())})
			if s.hash == nil {
				s.hash = h
			}
		case xml.EndElement:
			switch {
			case t.Name == (xml.Name{Space: NSConfig, Local: "config-item-set"}) && len(sets) > 0:
				if sets[len(sets)-1] == "ooo:configuration-settings" && s.config < 0 {
					s.config = off
				}
				sets = sets[:len(sets)-1]
			case t.Name == (xml.Name{Space: NSOffice, Local: "settings"}) && s.end < 0:
				s.end = off
			}
		}
	}
}

// readInfo reads the items of a set of ModifyPasswordInfo, up to its end,
// and returns the hash they give: nil but for one of PBKDF2.
func readInfo(d *xml.Decoder) (*model.PasswordHash, error) {
	items := map[string]string{}
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("settings: %w: %w", errs.ErrCorrupt, err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return infoHash(items), nil
		case xml.StartElement:
			name, _ := xmlx.Attr(t, NSConfig, "name")
			var text string
			if err := d.DecodeElement(&text, &t); err != nil {
				return nil, fmt.Errorf("settings: %w: %w", errs.ErrCorrupt, err)
			}
			items[name] = strings.TrimSpace(text)
		}
	}
}

// infoHash returns the hash of PBKDF2 that the items of a set of
// ModifyPasswordInfo give, nil for another or damaged.
func infoHash(items map[string]string) *model.PasswordHash {
	if items["algorithm-name"] != model.HashPBKDF2 {
		return nil
	}
	h := &model.PasswordHash{Algorithm: model.HashPBKDF2}
	var err error
	if h.Salt, err = base64.StdEncoding.DecodeString(items["salt"]); err != nil {
		return nil
	}
	if h.Hash, err = base64.StdEncoding.DecodeString(items["hash"]); err != nil || len(h.Hash) == 0 {
		return nil
	}
	if h.Count, err = strconv.Atoi(items["iteration-count"]); err != nil || h.Count < 1 || h.Count > maxCount {
		return nil
	}
	return h
}

// WithModifyPassword returns parts with the settings that hold h, the
// hash of the password asked before the file is changed, nil for none, and
// no other: the settings.xml of parts edited, or a new one when they have
// none and h is not nil.
func WithModifyPassword(parts []Part, h *model.PasswordHash) []Part {
	for i, p := range parts {
		if p.Name != settingsName {
			continue
		}
		write := p.Write
		parts[i].Write = func(w io.Writer) error {
			var b bytes.Buffer
			if err := write(&b); err != nil {
				return err
			}
			_, err := w.Write(settingsWith(b.Bytes(), h))
			return err
		}
		return parts
	}
	if h == nil {
		return parts
	}
	return append(parts, Part{Name: settingsName, MediaType: "text/xml", Write: func(w io.Writer) error {
		_, err := io.WriteString(w, newSettings(h))
		return err
	}})
}

// settingsWith returns the settings b, holding h, the hash of the password
// to modify, nil for none, and no other. Settings that do not parse give
// way to new ones when h is not nil, and stay as they are otherwise.
func settingsWith(b []byte, h *model.PasswordHash) []byte {
	if h == nil && !bytes.Contains(b, []byte("ModifyPasswordInfo")) {
		return b
	}
	text, err := xmlx.UTF8(b)
	var s *settings
	if err == nil {
		s, err = parseSettings(text)
	}
	if err != nil || h != nil && s.config < 0 && s.end < 0 {
		if h == nil {
			return b
		}
		return []byte(newSettings(h))
	}
	var out bytes.Buffer
	at := 0
	insert := func(off int, chunk string) {
		out.Write(s.text[at:off])
		out.WriteString(chunk)
		at = off
	}
	pending := ""
	if h != nil {
		pending = info(h)
		if s.config < 0 {
			pending = `<config:config-item-set xmlns:config="` + NSConfig + `" xmlns:ooo="` + NSOOo +
				`" config:name="ooo:configuration-settings">` + pending + `</config:config-item-set>`
		}
	}
	where := s.config
	if where < 0 {
		where = s.end
	}
	for _, r := range s.infos {
		if pending != "" && where <= r[0] {
			insert(where, pending)
			pending = ""
		}
		out.Write(s.text[at:r[0]])
		at = r[1]
	}
	if pending != "" {
		insert(where, pending)
	}
	out.Write(s.text[at:])
	return out.Bytes()
}

// info returns the set of ModifyPasswordInfo of the hash h, as LibreOffice
// writes it, its namespace declared for settings that bind another prefix.
func info(h *model.PasswordHash) string {
	b64 := base64.StdEncoding.EncodeToString
	item := func(name, typ, value string) string {
		return `<config:config-item config:name="` + name + `" config:type="` + typ + `">` + value + `</config:config-item>`
	}
	return `<config:config-item-set xmlns:config="` + NSConfig + `" config:name="ModifyPasswordInfo">` +
		item("algorithm-name", "string", model.HashPBKDF2) +
		item("salt", "base64Binary", b64(h.Salt)) +
		item("iteration-count", "int", strconv.Itoa(h.Count)) +
		item("hash", "base64Binary", b64(h.Hash)) +
		`</config:config-item-set>`
}

// newSettings returns settings.xml holding only h, the hash of the
// password to modify.
func newSettings(h *model.PasswordHash) string {
	return xmlx.Declaration + `<office:document-settings xmlns:office="` + NSOffice + `" xmlns:config="` + NSConfig +
		`" xmlns:ooo="` + NSOOo + `" office:version="` + Version + `"><office:settings>` +
		`<config:config-item-set config:name="ooo:configuration-settings">` + info(h) + `</config:config-item-set>` +
		`</office:settings></office:document-settings>`
}
