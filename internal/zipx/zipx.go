// Package zipx reads and writes the ZIP container of OOXML and ODF files.
//
// Reading is bounded by Limits, so that a crafted file (a ZIP bomb, sizes
// that lie) cannot exhaust memory. Writing streams each entry, and copies
// the entries of another archive, such as pictures, still compressed.
package zipx

import (
	"archive/zip"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/errs"
)

// Limits bounds what is read from one archive. A zero field takes its value
// from DefaultLimits.
type Limits struct {
	MaxFileSize  int64 // size of the archive
	MaxEntries   int   // number of entries
	MaxEntrySize int64 // decompressed size of one entry
	MaxTotalSize int64 // decompressed size of everything read
}

// DefaultLimits are the limits of a Reader given none.
var DefaultLimits = Limits{
	MaxFileSize:  1 << 30,   // 1 GiB
	MaxEntries:   20000,     //
	MaxEntrySize: 512 << 20, // 512 MiB
	MaxTotalSize: 2 << 30,   // 2 GiB
}

func (l Limits) normalize() Limits {
	if l.MaxFileSize <= 0 {
		l.MaxFileSize = DefaultLimits.MaxFileSize
	}
	if l.MaxEntries <= 0 {
		l.MaxEntries = DefaultLimits.MaxEntries
	}
	if l.MaxEntrySize <= 0 {
		l.MaxEntrySize = DefaultLimits.MaxEntrySize
	}
	if l.MaxTotalSize <= 0 {
		l.MaxTotalSize = DefaultLimits.MaxTotalSize
	}
	return l
}

// Reader reads the entries of an archive. Its methods may be called from
// several goroutines.
type Reader struct {
	files  []*zip.File
	byName map[string]*zip.File
	lim    Limits
	read   atomic.Int64 // decompressed bytes read so far
}

// NewReader opens the archive of size bytes in r. Nothing is decompressed
// yet, but the sizes the archive declares are checked against lim.
func NewReader(r io.ReaderAt, size int64, lim Limits) (*Reader, error) {
	lim = lim.normalize()
	if size > lim.MaxFileSize {
		return nil, fmt.Errorf("%w: archive of %d bytes", errs.ErrTooLarge, size)
	}
	zr, err := zip.NewReader(r, size)
	// An entry name such as "../x" is harmless here: nothing is extracted
	// to disk.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, damaged(err, "")
	}
	if len(zr.File) > lim.MaxEntries {
		return nil, fmt.Errorf("%w: %d entries", errs.ErrTooLarge, len(zr.File))
	}
	zx := &Reader{byName: make(map[string]*zip.File, len(zr.File)), lim: lim}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") { // a directory
			continue
		}
		key := normalize(f.Name)
		if _, dup := zx.byName[key]; dup {
			return nil, fmt.Errorf("%w: duplicate entry %q", errs.ErrCorrupt, f.Name)
		}
		if f.UncompressedSize64 > uint64(lim.MaxEntrySize) {
			return nil, fmt.Errorf("%w: %s is %d bytes", errs.ErrTooLarge, f.Name, f.UncompressedSize64)
		}
		zx.files = append(zx.files, f)
		zx.byName[key] = f
	}
	return zx, nil
}

// normalize turns an entry name into its lookup key: OOXML part names
// ignore case, and are written with a leading slash in relationships.
func normalize(name string) string {
	return strings.ToLower(strings.TrimPrefix(name, "/"))
}

// Files returns the entries of the archive in their order, directories
// left out.
func (r *Reader) Files() []*zip.File { return r.files }

// File returns the entry called name, with or without a leading slash and
// whatever its case, or nil.
func (r *Reader) File(name string) *zip.File { return r.byName[normalize(name)] }

// Open returns a reader of the decompressed content of the entry called
// name, which fails once the content exceeds the limits. The error wraps
// fs.ErrNotExist when there is no such entry.
func (r *Reader) Open(name string) (io.ReadCloser, error) {
	f := r.File(name)
	if f == nil {
		return nil, fmt.Errorf("zipx: %s: %w", name, fs.ErrNotExist)
	}
	return r.open(f)
}

func (r *Reader) open(f *zip.File) (*entryReader, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, damaged(err, f.Name)
	}
	return &entryReader{rc: rc, r: r, name: f.Name}, nil
}

// ReadFile returns the decompressed content of the entry called name.
func (r *Reader) ReadFile(name string) ([]byte, error) {
	f := r.File(name)
	if f == nil {
		return nil, fmt.Errorf("zipx: %s: %w", name, fs.ErrNotExist)
	}
	rc, err := r.open(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	// Room for the declared size and one byte more, so that reading the end
	// of the entry needs no growth; but the size can lie: past 1 MiB, the
	// buffer grows as the content comes.
	b := make([]byte, 0, min(f.UncompressedSize64, 1<<20)+1)
	for {
		if len(b) == cap(b) {
			b = append(b, 0)[:len(b)]
		}
		n, err := rc.Read(b[len(b):cap(b)])
		b = b[:len(b)+n]
		if errors.Is(err, io.EOF) {
			return b, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// entryReader reads an entry, bounded by the limits of its archive. The
// sizes an archive declares can lie: what is decompressed is counted.
type entryReader struct {
	rc   io.ReadCloser
	r    *Reader
	name string
	n    int64
}

func (e *entryReader) Read(b []byte) (int, error) {
	n, err := e.rc.Read(b)
	e.n += int64(n)
	total := e.r.read.Add(int64(n))
	switch {
	case e.n > e.r.lim.MaxEntrySize:
		return n, fmt.Errorf("%w: %s", errs.ErrTooLarge, e.name)
	case total > e.r.lim.MaxTotalSize:
		return n, fmt.Errorf("%w: total decompressed size", errs.ErrTooLarge)
	case err != nil && err != io.EOF:
		return n, damaged(err, e.name)
	}
	return n, err
}

func (e *entryReader) Close() error { return e.rc.Close() }

// damaged wraps err with errs.ErrCorrupt when it comes from the archive
// itself, the entry called name or, when name is empty, its structure,
// rather than from reading the file.
func damaged(err error, name string) error {
	where := "archive"
	if name != "" {
		where = name
	}
	var flateErr flate.CorruptInputError
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) ||
		errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.As(err, &flateErr) {
		return fmt.Errorf("%w: %s: %w", errs.ErrCorrupt, where, err)
	}
	return fmt.Errorf("zipx: %s: %w", where, err)
}

// Writer writes an archive, one entry after the other.
//
// Every entry has a valid date and says it needs ZIP 2.0, as Word and
// LibreOffice write them: PowerPoint repairs an odp file with an entry
// dated 0, month 0 and day 0, the date of an entry not given one; Word,
// PowerPoint and Excel repair any file with an entry that says it needs
// version 0, which CreateRaw writes when not told.
type Writer struct {
	zw *zip.Writer
}

// dosDate is the MS-DOS date of every entry, 1 January 1980, the first
// such date, as Word writes it: a fixed date makes the same document the
// same file.
const dosDate = 1<<5 | 1

// zipVersion20 is the version of ZIP that makes and reads every entry: 2.0,
// for compression.
const zipVersion20 = 20

// NewWriter returns a Writer of an archive to w.
func NewWriter(w io.Writer) *Writer { return &Writer{zw: zip.NewWriter(w)} }

// header returns the header of the entry called name, written with method.
func header(name string, method uint16) *zip.FileHeader {
	h := &zip.FileHeader{Name: name, Method: method, CreatorVersion: zipVersion20, ReaderVersion: zipVersion20}
	// Modified would add an extra field of the date: ODF wants none on
	// mimetype, and CreateRaw writes only the MS-DOS date.
	h.ModifiedDate = dosDate //nolint:staticcheck // see above
	setUTF8(h)
	return h
}

// Create starts the entry called name, compressed: its content is what is
// written to the returned writer, until the next call to the Writer.
func (w *Writer) Create(name string) (io.Writer, error) {
	return w.zw.CreateHeader(header(name, zip.Deflate))
}

// Stored writes the entry called name, of content b, without compression,
// data descriptor or extra field: ODF wants its first entry, "mimetype",
// written this way.
func (w *Writer) Stored(name string, b []byte) error {
	h := header(name, zip.Store)
	h.CRC32 = crc32.ChecksumIEEE(b)
	h.CompressedSize64 = uint64(len(b))
	h.UncompressedSize64 = uint64(len(b))
	fw, err := w.zw.CreateRaw(h)
	if err != nil {
		return err
	}
	_, err = fw.Write(b)
	return err
}

// Copy copies the entry f of another archive under the name name, as it
// is: still compressed, without decompressing it. It gets the date and
// version of every entry, and its sizes, known, in its local header.
func (w *Writer) Copy(name string, f *zip.File) error {
	h := header(name, f.Method)
	h.CRC32 = f.CRC32
	h.CompressedSize64 = f.CompressedSize64
	h.UncompressedSize64 = f.UncompressedSize64
	r, err := f.OpenRaw()
	if err != nil {
		return damaged(err, f.Name)
	}
	fw, err := w.zw.CreateRaw(h)
	if err != nil {
		return err
	}
	if _, err := io.Copy(fw, r); err != nil {
		return damaged(err, f.Name)
	}
	return nil
}

// Close ends the archive. It does not close the writer the archive is
// written to.
func (w *Writer) Close() error { return w.zw.Close() }

// setUTF8 flags the name of h as UTF-8 when it is not plain ASCII.
func setUTF8(h *zip.FileHeader) {
	h.Flags &^= 0x800
	for i := range len(h.Name) {
		if h.Name[i] >= utf8.RuneSelf {
			if utf8.ValidString(h.Name) {
				h.Flags |= 0x800
			}
			return
		}
	}
}
