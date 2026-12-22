package msbin

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/model"
)

// prop is a property of a set built by a test: its identifier, then its
// value, type first.
type prop struct {
	id    uint32
	value []byte
}

// typed returns a value of type vt, padded to four bytes.
func typed(vt uint16, data ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint16(nil, vt)
	b = append(b, 0, 0)
	for _, d := range data {
		b = append(b, d...)
	}
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func u16(n uint16) []byte { return binary.LittleEndian.AppendUint16(nil, n) }
func u32(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }
func u64(n uint64) []byte { return binary.LittleEndian.AppendUint64(nil, n) }

// codePage returns the code page property of a set.
func codePage(cp uint16) prop { return prop{pidCodePage, typed(vtI2, u16(cp))} }

// lpstr returns a VT_LPSTR of the bytes s, with their NUL.
func lpstr(s string) []byte { return typed(vtLPSTR, u32(uint32(len(s)+1)), []byte(s+"\x00")) }

// lpwstr returns a VT_LPWSTR of s, with its NUL.
func lpwstr(s string) []byte {
	u := utf16.Encode([]rune(s + "\x00"))
	b := u32(uint32(len(u)))
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return typed(vtLPWSTR, b)
}

// filetime returns a VT_FILETIME of t, or of 0 for the zero time.
func filetime(t time.Time) []byte {
	if t.IsZero() {
		return typed(vtFileTime, u64(0))
	}
	return typed(vtFileTime, u64(uint64(t.UnixNano()/100+116444736000000000)))
}

// dict returns the dictionary of names, by identifier, in code page cp.
func dict(cp uint16, names ...any) prop {
	b := u32(uint32(len(names) / 2))
	for i := 0; i < len(names); i += 2 {
		id, name := names[i].(uint32), names[i+1].(string)
		b = append(b, u32(id)...)
		if cp == CodePageUTF16 {
			u := utf16.Encode([]rune(name + "\x00"))
			b = append(b, u32(uint32(len(u)))...)
			for _, c := range u {
				b = binary.LittleEndian.AppendUint16(b, c)
			}
			for len(b)%4 != 0 {
				b = append(b, 0)
			}
		} else {
			b = append(b, u32(uint32(len(name)+1))...)
			b = append(b, name+"\x00"...)
		}
	}
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return prop{pidDictionary, b}
}

// set returns a property set of props.
func set(props ...prop) []byte {
	head := 8 + 8*len(props)
	var body []byte
	ids := make([]byte, 0, 8*len(props))
	for _, p := range props {
		ids = append(ids, u32(p.id)...)
		ids = append(ids, u32(uint32(head+len(body)))...)
		body = append(body, p.value...)
	}
	b := u32(uint32(head + len(body)))
	b = append(b, u32(uint32(len(props)))...)
	return append(append(b, ids...), body...)
}

// propertyStream returns a stream of the property sets, after their
// FMTIDs.
func propertyStream(sets ...any) []byte {
	n := len(sets) / 2
	b := append(u16(0xFFFE), 0, 0)    // byte order, version 0
	b = append(b, u32(0x00020006)...) // Windows
	b = append(b, make([]byte, 16)...)
	b = append(b, u32(uint32(n))...)
	off := 28 + 20*n
	var body []byte
	for i := 0; i < len(sets); i += 2 {
		fmtid, s := sets[i].([16]byte), sets[i+1].([]byte)
		b = append(b, fmtid[:]...)
		b = append(b, u32(uint32(off+len(body)))...)
		body = append(body, s...)
	}
	return append(b, body...)
}

// compound returns the compound file of the streams, by name.
func compound(t testing.TB, streams ...any) *cfb.Reader {
	t.Helper()
	root := cfb.NewRoot()
	for i := 0; i < len(streams); i += 2 {
		if err := root.AddStream(streams[i].(string), streams[i+1].([]byte)); err != nil {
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

var (
	created  = time.Date(2003, 4, 5, 6, 7, 8, 0, time.UTC)
	modified = time.Date(2024, 12, 31, 23, 59, 59, 500_000_000, time.UTC)
)

// summarySet returns the summary information of a file, in Windows-1252
// but its author.
func summarySet() []byte {
	return set(
		codePage(1252),
		prop{pidTitle, lpstr("Caf\xe9 \x80 menu")},
		prop{pidSubject, lpstr("Food")},
		prop{pidAuthor, typed(vtLPWSTR, lpwstr("Zoë")[4:])},
		prop{pidKeywords, lpstr("a; b, c")},
		prop{pidComments, lpstr("  notes  ")},
		prop{0x07, lpstr("Normal.dot")}, // the template, which kells does not keep
		prop{pidLastAuthor, lpstr("Max")},
		prop{pidRevision, lpstr("12")},
		prop{pidEditTime, typed(vtFileTime, u64(uint64(90*time.Minute/100)))},
		prop{pidCreated, filetime(created)},
		prop{pidLastSaved, filetime(modified)},
		prop{pidAppName, lpstr("Microsoft Office Word")},
	)
}

func TestMeta(t *testing.T) {
	t.Parallel()

	ole := 45658.75 // 2025-01-01 18:00
	user := set(
		codePage(1252),
		dict(1252,
			uint32(2), "Text", uint32(3), "Wide", uint32(4), "Count", uint32(5), "Short",
			uint32(6), "Big", uint32(7), "Done", uint32(8), "Not done", uint32(9), "Ratio",
			uint32(10), "Single", uint32(11), "Due", uint32(12), "Ole date", uint32(13), "Long",
			uint32(14), "Price", uint32(15), "Blob", uint32(16), "Text", uint32(17), "No date",
			uint32(18), "Byte", uint32(19), "Infinite", uint32(20), ""),
		prop{2, lpstr("caf\xe9")},
		prop{3, lpwstr("日本")},
		prop{4, typed(vtI4, u32(math.MaxUint32))}, // -1
		prop{5, typed(vtI2, u16(7))},
		prop{6, typed(vtUI4, u32(math.MaxUint32))},
		prop{7, typed(vtBool, u16(0xFFFF))},
		prop{8, typed(vtBool, u16(0))},
		prop{9, typed(vtR8, u64(math.Float64bits(0.25)))},
		prop{10, typed(vtR4, u32(math.Float32bits(1.5)))},
		prop{11, filetime(created)},
		prop{12, typed(vtDate, u64(math.Float64bits(ole)))},
		prop{13, typed(vtI8, u64(1<<40))},
		prop{14, typed(vtCY, u64(123456))},          // 12.3456
		prop{15, typed(0x41, u32(2), []byte("ab"))}, // a blob, which kells does not keep
		prop{16, lpstr("second")},                   // a name another property took
		prop{17, filetime(time.Time{})},             // no date
		prop{18, typed(vtUI1, []byte{200})},
		prop{19, typed(vtR8, u64(math.Float64bits(math.Inf(1))))},
		prop{20, lpstr("no name")},
		prop{21, lpstr("not in the dictionary")},
	)
	doc := set(
		codePage(1252),
		prop{pidCategory, lpstr("Recipes")},
		prop{pidManager, lpstr("Ann")},
		prop{pidCompany, lpstr("Kells & Co")},
		prop{pidLanguage, lpstr("fr-FR")},
		prop{0x07, typed(vtI4, u32(3))}, // the slides, which kells does not keep
	)
	c := compound(t,
		"WordDocument", []byte{0},
		summaryStream, propertyStream(fmtidSummary, summarySet()),
		docSummaryStream, propertyStream(fmtidDocSummary, doc, fmtidUser, user),
	)
	want := model.Meta{
		Title:          "Café € menu",
		Subject:        "Food",
		Author:         "Zoë",
		Keywords:       []string{"a", "b", "c"},
		Description:    "  notes  ",
		Category:       "Recipes",
		Company:        "Kells & Co",
		Manager:        "Ann",
		Language:       "fr-FR",
		Created:        created,
		Modified:       modified,
		LastModifiedBy: "Max",
		Revision:       12,
		EditingTime:    90 * time.Minute,
		Application:    "Microsoft Office Word",
		Custom: []model.Property{
			{Name: "Text", Value: "café"},
			{Name: "Wide", Value: "日本"},
			{Name: "Count", Value: int64(-1)},
			{Name: "Short", Value: int64(7)},
			{Name: "Big", Value: int64(math.MaxUint32)},
			{Name: "Done", Value: true},
			{Name: "Not done", Value: false},
			{Name: "Ratio", Value: 0.25},
			{Name: "Single", Value: 1.5},
			{Name: "Due", Value: created},
			{Name: "Ole date", Value: time.Date(2025, 1, 1, 18, 0, 0, 0, time.UTC)},
			{Name: "Long", Value: int64(1 << 40)},
			{Name: "Price", Value: 12.3456},
			{Name: "Byte", Value: int64(200)},
		},
	}
	if got := Meta(c); !reflect.DeepEqual(got, want) {
		t.Errorf("read\n%+v\nwant\n%+v", got, want)
	}
}

// TestMetaCodePages checks the strings of sets in other code pages than
// Windows-1252, the names of their custom properties included.
func TestMetaCodePages(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		cp          uint16
		title, name string
		want        string
	}{
		{932, "\x93\xfa\x96\x7b", "\x96\xbc", "日本"},
		{1251, "\xcf\xf0\xe8", "\xe8\xec\xff", "При"},
		{CodePageUTF8, "日本", "名", "日本"},
	} {
		c := compound(t,
			summaryStream, propertyStream(fmtidSummary, set(codePage(tt.cp), prop{pidTitle, lpstr(tt.title)})),
			docSummaryStream, propertyStream(fmtidDocSummary, set(codePage(tt.cp)),
				fmtidUser, set(codePage(tt.cp), dict(tt.cp, uint32(2), tt.name), prop{2, lpstr(tt.title)})),
		)
		m := Meta(c)
		name := Decode([]byte(tt.name), int(tt.cp))
		if m.Title != tt.want || len(m.Custom) != 1 || m.Custom[0] != (model.Property{Name: name, Value: tt.want}) {
			t.Errorf("code page %d: title %q, custom %+v, want %q", tt.cp, m.Title, m.Custom, tt.want)
		}
	}

	// In UTF-16, a VT_LPSTR counts bytes, and the dictionary pads its names
	// to four bytes.
	title := lpwstr("Zoë")[8:] // the characters, their NUL included
	user := set(codePage(CodePageUTF16), dict(CodePageUTF16, uint32(2), "Ünë", uint32(3), "Two"),
		prop{2, typed(vtLPSTR, u32(uint32(len(title))), title)}, prop{3, typed(vtBool, u16(1))})
	c := compound(t,
		summaryStream, propertyStream(fmtidSummary, set(codePage(CodePageUTF16), prop{pidTitle, typed(vtLPSTR, u32(uint32(len(title))), title)})),
		docSummaryStream, propertyStream(fmtidDocSummary, set(), fmtidUser, user),
	)
	want := []model.Property{{Name: "Ünë", Value: "Zoë"}, {Name: "Two", Value: true}}
	if m := Meta(c); m.Title != "Zoë" || !reflect.DeepEqual(m.Custom, want) {
		t.Errorf("UTF-16: title %q, custom %+v", m.Title, m.Custom)
	}
}

// TestMetaDamaged checks files whose property sets are missing or
// damaged: what they damage is left out, without a panic.
func TestMetaDamaged(t *testing.T) {
	t.Parallel()

	if m := Meta(compound(t, "WordDocument", []byte{0})); !reflect.DeepEqual(m, model.Meta{}) {
		t.Errorf("no property sets: %+v", m)
	}
	if m := Meta(compound(t, summaryStream, []byte("not a property set"))); !reflect.DeepEqual(m, model.Meta{}) {
		t.Errorf("garbage: %+v", m)
	}
	// A set whose size is smaller than its properties.
	small := summarySet()
	copy(small, u32(8))
	if m := Meta(compound(t, summaryStream, propertyStream(fmtidSummary, small))); m.Title != "Café € menu" || m.Revision != 12 {
		t.Errorf("a set of a size too small: %+v", m)
	}
	// A set of the summary information under another FMTID.
	if m := Meta(compound(t, summaryStream, propertyStream(fmtidUser, summarySet()))); m.Title != "" {
		t.Errorf("summary information under another FMTID read: %+v", m)
	}
	// The summary information as a storage.
	root := cfb.NewRoot()
	if _, err := root.AddStorage(summaryStream); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := root.WriteTo(&b); err != nil {
		t.Fatal(err)
	}
	c, err := cfb.Open(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if m := Meta(c); !reflect.DeepEqual(m, model.Meta{}) {
		t.Errorf("a storage: %+v", m)
	}

	full := propertyStream(fmtidSummary, summarySet())
	for n := range full {
		checkUTF8(t, propertySets(full[:n]))
	}
	// Offsets and sizes far away, one word at a time.
	for i := 24; i+4 <= len(full); i += 4 {
		bad := bytes.Clone(full)
		copy(bad[i:], []byte{0xFF, 0xFF, 0xFF, 0xFF})
		checkUTF8(t, propertySets(bad))
	}
}

// checkUTF8 reads the sets as Meta does, and checks that their strings are
// UTF-8.
func checkUTF8(t *testing.T, sets map[[16]byte]*propertySet) {
	t.Helper()
	for _, s := range sets {
		var m model.Meta
		summary(&m, s)
		m.Custom = custom(s)
		for _, v := range []string{m.Title, m.Subject, m.Author, m.Description, m.LastModifiedBy, m.Application} {
			if !utf8.ValidString(v) {
				t.Fatalf("%q is not UTF-8", v)
			}
		}
		for _, p := range m.Custom {
			if v, ok := p.Value.(string); !utf8.ValidString(p.Name) || ok && !utf8.ValidString(v) {
				t.Fatalf("%+v is not UTF-8", p)
			}
		}
	}
}

func TestFileTime(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		ft   uint64
		want time.Time
	}{
		{0, time.Time{}},
		{116444736000000000, time.Unix(0, 0).UTC()},
		{1, time.Date(1601, 1, 1, 0, 0, 0, 100, time.UTC)},
		{math.MaxInt64, time.Time{}}, // after 9999
		{math.MaxUint64, time.Time{}},
	} {
		if got := fileTime(tt.ft); !got.Equal(tt.want) {
			t.Errorf("FILETIME %d read as %v, want %v", tt.ft, got, tt.want)
		}
	}
}

// FuzzPropertySets fuzzes the streams of property sets: whatever their
// bytes, reading them may not panic, and gives UTF-8.
func FuzzPropertySets(f *testing.F) {
	f.Add(propertyStream(fmtidSummary, summarySet()))
	f.Add(propertyStream(fmtidDocSummary, set(codePage(1252), prop{pidCompany, lpstr("Kells")}),
		fmtidUser, set(codePage(CodePageUTF16), dict(CodePageUTF16, uint32(2), "Name"), prop{2, lpwstr("value")})))
	f.Fuzz(func(t *testing.T, b []byte) {
		checkUTF8(t, propertySets(b))
	})
}

// TestValue checks the types of custom values TestMeta leaves out, and the
// values kells does not keep.
func TestValue(t *testing.T) {
	t.Parallel()

	s := &propertySet{cp: 1252}
	for _, tt := range []struct {
		v    []byte
		want any
	}{
		{typed(vtI1, []byte{0xFF}), int64(-1)},
		{typed(vtUI2, u16(math.MaxUint16)), int64(math.MaxUint16)},
		{typed(vtInt, u32(math.MaxUint32)), int64(-1)},
		{typed(vtUInt, u32(math.MaxUint32)), int64(math.MaxUint32)},
		{typed(vtUI8, u64(math.MaxInt64)), int64(math.MaxInt64)},
		{typed(vtUI8, u64(math.MaxInt64+1)), nil}, // too large for an int64
		{typed(vtR4, u32(math.Float32bits(float32(math.NaN())))), nil},
		{typed(vtDate, u64(math.Float64bits(-1.25))), time.Date(1899, 12, 29, 6, 0, 0, 0, time.UTC)},
		{typed(vtDate, u64(math.Float64bits(3e6))), nil}, // after 9999
		{typed(vtI4)[:4], nil},                           // cut
		{typed(vtR8, u32(0))[:8], nil},
	} {
		got, ok := s.value(tt.v)
		if ok != (tt.want != nil) || ok && got != tt.want {
			t.Errorf("% x read as %v, %v, want %v", tt.v, got, ok, tt.want)
		}
	}
}
