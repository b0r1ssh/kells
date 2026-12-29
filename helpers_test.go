package kells

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// check fails the test at once when err is not nil: for the setters a test
// builds its files with, which may not fail.
func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// buildZip returns an archive of the entries of files, name then content.
func buildZip(t testing.TB, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		w, err := zw.Create(files[i])
		check(t, err)
		_, err = w.Write([]byte(files[i+1]))
		check(t, err)
	}
	check(t, zw.Close())
	return b.Bytes()
}

// testPNG returns a PNG picture of width by height pixels.
func testPNG(t testing.TB, width, height int) []byte {
	t.Helper()
	var b bytes.Buffer
	check(t, png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height))))
	return b.Bytes()
}

// rebuild returns the archive of parts, the entries of names in their
// order, then those of extra, name then content.
func rebuild(t *testing.T, parts map[string][]byte, names []string, extra ...string) []byte {
	t.Helper()

	var files []string
	for _, n := range names {
		files = append(files, n, string(parts[n]))
	}
	return buildZip(t, append(files, extra...)...)
}

// edit replaces old by new in the part called name, which must hold it.
func edit(t *testing.T, parts map[string][]byte, name, old, new string) {
	t.Helper()

	if !bytes.Contains(parts[name], []byte(old)) {
		t.Fatalf("no %q in %s", old, name)
	}
	parts[name] = bytes.Replace(parts[name], []byte(old), []byte(new), 1)
}

// openBook returns the workbook src.
func openBook(t *testing.T, src []byte) *Workbook {
	t.Helper()
	wb, err := ReadWorkbook(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	return wb
}

// written returns the parts of f once written, whose relationships it
// checks.
func written(t *testing.T, f File) map[string][]byte {
	t.Helper()
	var b bytes.Buffer
	check(t, f.Write(&b))
	parts, _ := readZip(t, b.Bytes())
	if parts["xl/workbook.xml"] != nil {
		checkPackage(t, b.Bytes())
	}
	return parts
}

// wantIn checks that the part called name holds each of wants, in order.
func wantIn(t *testing.T, parts map[string][]byte, name string, wants ...string) {
	t.Helper()
	rest := string(parts[name])
	for _, w := range wants {
		i := strings.Index(rest, w)
		if i < 0 {
			t.Errorf("%s lacks, or has out of order,\n%s\nin\n%s", name, w, parts[name])
			return
		}
		rest = rest[i+len(w):]
	}
}

// wantNone checks that the part called name holds none of not.
func wantNone(t *testing.T, parts map[string][]byte, name string, not ...string) {
	t.Helper()
	for _, n := range not {
		if strings.Contains(string(parts[name]), n) {
			t.Errorf("%s holds %s:\n%s", name, n, parts[name])
		}
	}
}

// accent is the color of new shapes: the first accent color of the theme of
// new files.
var accent = colorOf(model.DefaultTheme.At(model.Accent1))

// odfLink returns the element that links the color called name of an ODF style
// to the color to of the theme, changed by changes: the type of each, then its
// value.
func odfLink(name, to string, changes ...string) string {
	link := `<loext:` + name + `-complex-color loext:theme-type="` + to + `" loext:color-type="theme"`
	if len(changes) == 0 {
		return link + `/>`
	}
	link += `>`
	for i := 0; i < len(changes); i += 2 {
		link += `<loext:transformation loext:type="` + changes[i] + `" loext:value="` + changes[i+1] + `"/>`
	}
	return link + `</loext:` + name + `-complex-color>`
}

// sheetNames returns the names of the sheets of wb, the active one after
// "*".
func sheetNames(wb *Workbook) []string {
	names := make([]string, len(wb.model.Sheets))
	for i, s := range wb.model.Sheets {
		names[i] = s.Name
		if i == wb.model.Active {
			names[i] = "*" + s.Name
		}
	}
	return names
}

// testMetafiles are pictures of nothing in the metafile formats kells
// takes, 96 by 48 pixels: an EMF, a WMF with a placeable header, and a
// PICT file.
func testMetafiles() map[string][]byte {
	emf := make([]byte, 108)
	for i, v := range []uint32{1, 88, 0, 0, 95, 47, 0, 0, 2540, 1270} {
		binary.LittleEndian.PutUint32(emf[4*i:], v)
	}
	copy(emf[40:], " EMF")
	for i, v := range []uint32{0x10000, 108, 2} {
		binary.LittleEndian.PutUint32(emf[44+4*i:], v)
	}
	for i, v := range []uint32{14, 20, 0, 16, 20} {
		binary.LittleEndian.PutUint32(emf[88+4*i:], v)
	}
	wmf := []byte{0xD7, 0xCD, 0xC6, 0x9A, 0, 0, 0, 0, 0, 0, 0xA0, 0x05, 0xD0, 0x02, 0xA0, 0x05, 0, 0, 0, 0, 0, 0,
		1, 0, 9, 0, 0, 3, 12, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0}
	var sum uint16
	for i := 0; i < 20; i += 2 {
		sum ^= binary.LittleEndian.Uint16(wmf[i:])
	}
	binary.LittleEndian.PutUint16(wmf[20:], sum)
	pict := append(make([]byte, 512), 0, 0, 0, 0, 0, 0, 0, 36, 0, 72, 0x00, 0x11, 0x02, 0xFF, 0x0C, 0x00)
	pict = append(pict, make([]byte, 24)...)
	pict = append(pict, 0x00, 0xFF)
	return map[string][]byte{"emf": emf, "wmf": wmf, "pict": pict}
}

// layoutOf returns the layout of kind of the first master of pres.
func layoutOf(t *testing.T, pres *Presentation, kind LayoutKind) *Layout {
	t.Helper()

	l, err := pres.Layout(kind)
	check(t, err)
	return l
}

// slideOf returns a slide of l added to its presentation.
func slideOf(t *testing.T, l *Layout) *Slide {
	t.Helper()

	s, err := l.AddSlide()
	check(t, err)
	return s
}

// addSlides adds the slides of other to pres, of its own layouts of their kinds.
func addSlides(pres, other *Presentation) {
	for _, s := range other.model.Slides {
		s.Layout = pres.model.Layout(s.Layout.Kind)
		pres.model.Slides = append(pres.model.Slides, s)
	}
}
