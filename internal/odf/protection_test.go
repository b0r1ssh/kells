package odf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/crypt/protect"
	"github.com/b0r1ssh/kells/internal/model"
)

// loInfo is the set LibreOffice 26.8 wrote for the password "kells", with
// the salt 0, 1, … 15.
const loInfo = `<config:config-item-set config:name="ModifyPasswordInfo">` +
	`<config:config-item config:name="algorithm-name" config:type="string">PBKDF2</config:config-item>` +
	`<config:config-item config:name="salt" config:type="base64Binary">AAECAwQFBgcICQoLDA0ODw==</config:config-item>` +
	`<config:config-item config:name="iteration-count" config:type="int">100000</config:config-item>` +
	`<config:config-item config:name="hash" config:type="base64Binary">h16Qj3U0/+sdTVJ4OiXepw==</config:config-item>` +
	`</config:config-item-set>`

func settingsText(config string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>` +
		`<office:document-settings xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0" xmlns:ooo="http://openoffice.org/2004/office">` +
		`<office:settings><config:config-item-set config:name="ooo:view-settings"><config:config-item config:name="VisibleAreaTop" config:type="int">0</config:config-item></config:config-item-set>` +
		config + `</office:settings></office:document-settings>`
}

// hashOf returns the hash settings hold, failing when they do not parse.
func hashOf(t *testing.T, b []byte) *model.PasswordHash {
	t.Helper()
	s, err := parseSettings(b)
	if err != nil {
		t.Fatalf("%v:\n%s", err, b)
	}
	if len(s.infos) > 1 {
		t.Errorf("%d sets of ModifyPasswordInfo", len(s.infos))
	}
	return s.hash
}

func TestReadModifyPassword(t *testing.T) {
	t.Parallel()
	b := []byte(settingsText(`<config:config-item-set config:name="ooo:configuration-settings">` + loInfo + `</config:config-item-set>`))
	h := hashOf(t, b)
	if h == nil || h.Count != 100000 || !protect.Check(*h, "kells") || protect.Check(*h, "kell") {
		t.Fatalf("the hash of LibreOffice: %+v", h)
	}
	for name, bad := range map[string]string{
		"Office":     strings.Replace(loInfo, ">PBKDF2<", ">SHA-512<", 1),
		"no hash":    strings.Replace(loInfo, "h16Qj3U0/+sdTVJ4OiXepw==", "", 1),
		"iterations": strings.Replace(loInfo, ">100000<", ">10000001<", 1),
	} {
		if h := hashOf(t, []byte(settingsText(bad))); h != nil {
			t.Errorf("%s: %+v", name, h)
		}
	}
}

func TestSettingsWith(t *testing.T) {
	t.Parallel()
	h := &protect.New("bonjour")[1]
	config := func(inner string) string {
		return `<config:config-item-set config:name="ooo:configuration-settings"><config:config-item config:name="LoadReadonly" config:type="boolean">false</config:config-item>` + inner + `</config:config-item-set>`
	}
	python := strings.NewReplacer("<office:", "<ns0:", "</office:", "</ns0:", " office:", " ns0:", "xmlns:office=", "xmlns:ns0=",
		"<config:", "<ns1:", "</config:", "</ns1:", " config:", " ns1:", "xmlns:config=", "xmlns:ns1=").Replace(settingsText(config("")))
	for name, b := range map[string]string{
		"without a hash":                 settingsText(config("")),
		"with a hash":                    settingsText(config(loInfo)),
		"without the configuration":      settingsText(""),
		"of other prefixes":              python,
		"in ISO-8859-1":                  strings.Replace(settingsText(config("")), `encoding="UTF-8"`, `encoding="ISO-8859-1"`, 1),
		"that do not parse":              "<office:document-settings",
		"of a hash outside the settings": settingsText(config("")) + "",
	} {
		got := settingsWith([]byte(b), h)
		if g := hashOf(t, got); g == nil || !protect.Check(*g, "bonjour") {
			t.Errorf("%s: no hash of bonjour in\n%s", name, got)
		}
		if name != "that do not parse" && !bytes.Contains(got, []byte(`config:name="VisibleAreaTop"`)) && !bytes.Contains(got, []byte(`ns1:name="VisibleAreaTop"`)) {
			t.Errorf("%s: the other settings are lost:\n%s", name, got)
		}
		removed := settingsWith(got, nil)
		if s, err := parseSettings(removed); err != nil || len(s.infos) != 0 {
			t.Errorf("%s: removed, %v:\n%s", name, err, removed)
		}
	}
	plain := []byte(settingsText(config("")))
	if got := settingsWith(plain, nil); !bytes.Equal(got, plain) {
		t.Error("settings without a hash changed")
	}
}

func TestWithModifyPassword(t *testing.T) {
	t.Parallel()
	h := &protect.New("x")[1]
	parts := []Part{{Name: "content.xml", Write: XML(nil)}}
	if got := WithModifyPassword(parts, nil); len(got) != 1 {
		t.Errorf("without a hash, %d parts", len(got))
	}
	got := WithModifyPassword(parts, h)
	if len(got) != 2 || got[1].Name != "settings.xml" {
		t.Fatalf("parts %+v", got)
	}
	var b bytes.Buffer
	if err := got[1].Write(&b); err != nil {
		t.Fatal(err)
	}
	if g := hashOf(t, b.Bytes()); g == nil || !protect.Check(*g, "x") {
		t.Errorf("new settings:\n%s", b.String())
	}
}

// FuzzSettings fuzzes settings.xml: reading and editing the hash of the
// password to modify may not panic, and settings that parse still parse
// once edited, with the hash put in them.
func FuzzSettings(f *testing.F) {
	f.Add([]byte(settingsText(`<config:config-item-set config:name="ooo:configuration-settings">` + loInfo + `</config:config-item-set>`)))
	f.Add([]byte(settingsText("")))
	h := &model.PasswordHash{Algorithm: model.HashPBKDF2, Salt: []byte("0123456789abcdef"), Count: 1, Hash: []byte("fedcba9876543210")}
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = settingsWith(b, nil)
		out := settingsWith(b, h)
		if _, err := parseSettings(b); err != nil {
			return
		}
		s, err := parseSettings(out)
		if err != nil || s.hash == nil || !bytes.Equal(s.hash.Hash, h.Hash) {
			t.Fatalf("edited, %v, %+v:\n%s", err, s, out)
		}
	})
}
