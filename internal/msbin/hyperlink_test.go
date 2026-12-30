package msbin

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/model"
)

// linkString returns a HyperlinkString of s, its length counting the NUL
// after it.
func linkString(s string) []byte {
	u := append(utf16.Encode([]rune(s)), 0)
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(u)))
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return b
}

// linkObject returns a Hyperlink Object of flags, then of the parts given.
func linkObject(flags uint32, parts ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 2)
	b = binary.LittleEndian.AppendUint32(b, flags)
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

func TestHyperlink(t *testing.T) {
	t.Parallel()

	url := func(s string) []byte {
		u := linkString(s)[4:] // the bytes of the string, its NUL among them
		return append(append(append([]byte{}, urlMoniker...), binary.LittleEndian.AppendUint32(nil, uint32(len(u)))...), u...)
	}
	file := func(up uint16, ansi, uni string) []byte {
		b := append(append([]byte{}, fileMoniker...), binary.LittleEndian.AppendUint16(nil, up)...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(ansi)+1))
		b = append(append(b, ansi...), 0)
		b = append(b, make([]byte, 2+2+20)...)
		if uni == "" {
			return binary.LittleEndian.AppendUint32(b, 0)
		}
		u := linkString(uni)[4:]
		u = u[:len(u)-2] // no NUL
		b = binary.LittleEndian.AppendUint32(b, uint32(4+2+len(u)))
		b = binary.LittleEndian.AppendUint32(b, uint32(len(u)))
		b = append(b, 3, 0)
		return append(b, u...)
	}
	ascii := func(b []byte) string { return string(b) }
	for _, c := range []struct {
		name string
		obj  []byte
		want string
	}{
		{"url and place", linkObject(0x01|0x08|0x10, linkString("Click"), url("https://example.com/a"), linkString("top")), "https://example.com/a#top"},
		{"saved as a string", linkObject(0x100|0x80, linkString("_blank"), linkString("https://example.com/")), "https://example.com/"},
		{"place alone", linkObject(0x08, linkString("Sheet2!A1")), "#Sheet2!A1"},
		{"file", linkObject(0x01, file(2, `docs\a.xls`, "")), "../../docs/a.xls"},
		{"file of Unicode", linkObject(0x01, file(0, "x", `dossier\café.doc`)), "dossier/café.doc"},
		{"cut short", linkObject(0x01|0x08, url("https://example.com/"))[:30], ""},
		{"none", linkObject(0), ""},
	} {
		got, ok := Hyperlink(c.obj, ascii)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, %v; want %q", c.name, got, ok, c.want)
		}
	}
	object := linkObject(0x01, url("https://example.com/"))
	for name, b := range map[string][]byte{"alone": object, "after its class": append(append([]byte{}, stdLink...), object...)} {
		if a := Click(map[uint16]Prop{PropHyperlink: {Complex: b}}, ascii); a != (model.Action{Kind: model.LinkAction, Target: "https://example.com/"}) {
			t.Errorf("%s: click %+v", name, a)
		}
	}
	if a := Click(map[uint16]Prop{PropHyperlink: {Value: 1}}, ascii); a.Kind != model.NoAction {
		t.Errorf("a simple property clicks %+v", a)
	}
}
