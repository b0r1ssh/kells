package zipx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/errs"
)

const mime = "application/vnd.oasis.opendocument.text"

// build writes an archive with the entries of files, name then content,
// "mimetype" stored and the others compressed.
func build(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		name, content := files[i], files[i+1]
		if name == "mimetype" {
			if err := w.Stored(name, []byte(content)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// check fails the test at once when err is not nil.
func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, b []byte, lim Limits) *Reader {
	t.Helper()
	r, err := NewReader(bytes.NewReader(b), int64(len(b)), lim)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	content := strings.Repeat("<p>hello</p>", 1000)
	b := build(t, "mimetype", mime, "content.xml", content, "Pictures/é.png", "png")
	r := open(t, b, Limits{})
	names := make([]string, 0, len(r.Files()))
	for _, f := range r.Files() {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, " "); got != "mimetype content.xml Pictures/é.png" {
		t.Fatalf("entries = %s", got)
	}
	got, err := r.ReadFile("/CONTENT.xml")
	if err != nil || string(got) != content {
		t.Fatalf("ReadFile = %d bytes, %v", len(got), err)
	}
	if f := r.File("Pictures/é.png"); f == nil || f.Flags&0x800 == 0 {
		t.Error("non-ASCII name not flagged UTF-8")
	}
}

// TestMimetype checks the first entry as ODF wants it: stored, with no
// extra field and no data descriptor, so that its name is at offset 30 and
// its content right after.
func TestMimetype(t *testing.T) {
	t.Parallel()

	b := build(t, "mimetype", mime, "content.xml", "<x/>")
	if string(b[30:38]) != "mimetype" || string(b[38:38+len(mime)]) != mime {
		t.Fatalf("archive starts with %q", b[:38+len(mime)])
	}
	f := open(t, b, Limits{}).File("mimetype")
	if f.Method != zip.Store || f.Flags&0x8 != 0 || len(f.Extra) != 0 {
		t.Errorf("mimetype: method %d, flags %#x, extra %d bytes", f.Method, f.Flags, len(f.Extra))
	}
}

func TestCopy(t *testing.T) {
	t.Parallel()

	data := strings.Repeat("pixels", 5000)
	src := open(t, build(t, "word/media/image1.png", data), Limits{})
	var b bytes.Buffer
	w := NewWriter(&b)
	f := src.File("word/media/image1.png")
	if err := w.Copy("Pictures/image1.png", f); err != nil {
		t.Fatal(err)
	}
	if err := w.Copy("Pictures/ü.png", f); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dst := open(t, b.Bytes(), Limits{})
	for _, name := range []string{"Pictures/image1.png", "Pictures/ü.png"} {
		got, err := dst.ReadFile(name)
		if err != nil || string(got) != data {
			t.Fatalf("%s: %d bytes, %v", name, len(got), err)
		}
		c := dst.File(name)
		if c.CompressedSize64 != f.CompressedSize64 || c.CRC32 != f.CRC32 {
			t.Errorf("%s was not copied raw", name)
		}
	}
	if dst.File("Pictures/ü.png").Flags&0x800 == 0 {
		t.Error("renamed copy not flagged UTF-8")
	}
	if dst.File("Pictures/image1.png").Flags&0x800 != 0 {
		t.Error("ASCII name flagged UTF-8")
	}
}

func TestMissing(t *testing.T) {
	t.Parallel()

	r := open(t, build(t, "a.xml", "<a/>"), Limits{})
	if _, err := r.Open("b.xml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Open = %v", err)
	}
	if _, err := r.ReadFile("b.xml"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadFile = %v", err)
	}
}

func TestDirectoriesSkipped(t *testing.T) {
	t.Parallel()

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	_, err := zw.Create("Pictures/")
	check(t, err)
	w, err := zw.Create("Pictures/a.png")
	check(t, err)
	_, err = w.Write([]byte("a"))
	check(t, err)
	check(t, zw.Close())
	r := open(t, b.Bytes(), Limits{})
	if len(r.Files()) != 1 || r.File("Pictures/") != nil {
		t.Errorf("directory entry kept: %d entries", len(r.Files()))
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()

	b := build(t, "a.xml", strings.Repeat("a", 60), "b.xml", strings.Repeat("b", 60))
	tests := []struct {
		name string
		lim  Limits
	}{
		{"file size", Limits{MaxFileSize: int64(len(b)) - 1}},
		{"entries", Limits{MaxEntries: 1}},
		{"entry size", Limits{MaxEntrySize: 59}},
	}
	for _, tt := range tests {
		if _, err := NewReader(bytes.NewReader(b), int64(len(b)), tt.lim); !errors.Is(err, errs.ErrTooLarge) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	r := open(t, b, Limits{MaxTotalSize: 100})
	if _, err := r.ReadFile("a.xml"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadFile("b.xml"); !errors.Is(err, errs.ErrTooLarge) {
		t.Errorf("total size: %v", err)
	}
}

// TestLyingSize reads an entry that inflates to more than its header says.
func TestLyingSize(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("x", 1<<20)
	var c bytes.Buffer
	cw := NewWriter(&c)
	fw, err := cw.Create("big.xml")
	check(t, err)
	_, err = io.WriteString(fw, big)
	check(t, err)
	check(t, cw.Close())
	f := open(t, c.Bytes(), Limits{}).File("big.xml")
	raw, err := f.OpenRaw()
	check(t, err)
	compressed, err := io.ReadAll(raw)
	check(t, err)

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	h := &zip.FileHeader{Name: "big.xml", Method: zip.Deflate, CRC32: f.CRC32,
		CompressedSize64: uint64(len(compressed)), UncompressedSize64: 10}
	w, err := zw.CreateRaw(h)
	check(t, err)
	_, err = w.Write(compressed)
	check(t, err)
	check(t, zw.Close())

	r := open(t, b.Bytes(), Limits{MaxEntrySize: 1000})
	_, err = r.ReadFile("big.xml")
	if !errors.Is(err, errs.ErrCorrupt) && !errors.Is(err, errs.ErrTooLarge) {
		t.Fatalf("ReadFile = %v", err)
	}
	if n := r.read.Load(); n > 1<<16 {
		t.Errorf("%d bytes inflated", n)
	}
}

func TestCorrupt(t *testing.T) {
	t.Parallel()

	if _, err := NewReader(strings.NewReader("not a zip"), 9, Limits{}); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("garbage: %v", err)
	}

	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for range 2 {
		w, err := zw.Create("dup.xml")
		check(t, err)
		_, err = w.Write([]byte("<a/>"))
		check(t, err)
	}
	check(t, zw.Close())
	if _, err := NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), Limits{}); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("duplicate: %v", err)
	}

	data := build(t, "a.xml", strings.Repeat("abcdefgh", 1000))
	f := open(t, data, Limits{}).File("a.xml")
	off, _ := f.DataOffset()
	for i := off; i < off+int64(f.CompressedSize64); i++ {
		data[i] ^= 0x55
	}
	if _, err := open(t, data, Limits{}).ReadFile("a.xml"); !errors.Is(err, errs.ErrCorrupt) {
		t.Errorf("damaged data: %v", err)
	}
}

// TestHeaders checks that every entry has a valid date and says it needs
// ZIP 2.0, which Office wants, and that stored and copied entries have
// their sizes in their local header, which ODF wants of mimetype.
func TestHeaders(t *testing.T) {
	t.Parallel()

	src := open(t, build(t, "a.png", strings.Repeat("pixels", 100)), Limits{})
	var b bytes.Buffer
	w := NewWriter(&b)
	check(t, w.Stored("mimetype", []byte(mime)))
	fw, err := w.Create("content.xml")
	check(t, err)
	_, err = io.WriteString(fw, strings.Repeat("<x/>", 1000))
	check(t, err)
	_, err = w.Create("Pictures/")
	check(t, err)
	check(t, w.Copy("Pictures/a.png", src.File("a.png")))
	check(t, w.Close())

	r := open(t, b.Bytes(), Limits{})
	for _, f := range r.Files() {
		if f.ModifiedDate != 1<<5|1 { //nolint:staticcheck // the MS-DOS date is what is checked
			t.Errorf("%s: MS-DOS date %#x, want 1 January 1980", f.Name, f.ModifiedDate) //nolint:staticcheck // idem
		}
		if f.ReaderVersion != 20 || f.CreatorVersion != 20 {
			t.Errorf("%s: versions %d and %d, want 2.0", f.Name, f.CreatorVersion, f.ReaderVersion)
		}
		// The local header: signature, version, flags, method, time, date,
		// CRC, sizes.
		off, err := f.DataOffset()
		check(t, err)
		h := b.Bytes()[off-30-int64(len(f.Name)) : off]
		u16 := func(i int) uint16 { return uint16(h[i]) | uint16(h[i+1])<<8 }
		u32 := func(i int) uint32 { return uint32(u16(i)) | uint32(u16(i+2))<<16 }
		if string(h[:4]) != "PK\x03\x04" || u16(4) != 20 || u16(12) != 1<<5|1 {
			t.Errorf("%s: local header of version %d, date %#x", f.Name, u16(4), u16(12))
		}
		if f.Name == "content.xml" {
			continue // its sizes follow its data
		}
		if f.Flags&0x8 != 0 || u32(14) != f.CRC32 || uint64(u32(18)) != f.CompressedSize64 || uint64(u32(22)) != f.UncompressedSize64 {
			t.Errorf("%s: local header without the CRC and sizes", f.Name)
		}
	}
	if got, err := r.ReadFile("content.xml"); err != nil || len(got) != 4000 {
		t.Errorf("content.xml: %d bytes, %v", len(got), err)
	}
}
