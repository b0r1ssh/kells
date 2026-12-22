package msbin

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The streams of the property sets of a binary file ([MS-OLEPS]).
const (
	summaryStream    = "\x05SummaryInformation"
	docSummaryStream = "\x05DocumentSummaryInformation"
)

// maxStream is the size of the largest stream of property sets read: a
// few kilobytes, more with the thumbnail of a file.
const maxStream = 16 << 20

// The FMTIDs of the property sets, as stored.
var (
	// FMTID_SummaryInformation, {F29F85E0-4FF9-1068-AB91-08002B27B3D9}.
	fmtidSummary = [16]byte{0xE0, 0x85, 0x9F, 0xF2, 0xF9, 0x4F, 0x68, 0x10, 0xAB, 0x91, 0x08, 0x00, 0x2B, 0x27, 0xB3, 0xD9}
	// FMTID_DocSummaryInformation, {D5CDD502-2E9C-101B-9397-08002B2CF9AE}.
	fmtidDocSummary = [16]byte{0x02, 0xD5, 0xCD, 0xD5, 0x9C, 0x2E, 0x1B, 0x10, 0x93, 0x97, 0x08, 0x00, 0x2B, 0x2C, 0xF9, 0xAE}
	// FMTID_UserDefinedProperties, {D5CDD505-2E9C-101B-9397-08002B2CF9AE}:
	// the custom properties, after the document summary information.
	fmtidUser = [16]byte{0x05, 0xD5, 0xCD, 0xD5, 0x9C, 0x2E, 0x1B, 0x10, 0x93, 0x97, 0x08, 0x00, 0x2B, 0x2C, 0xF9, 0xAE}
)

// The identifiers of the properties read.
const (
	pidDictionary = 0x00 // the names of the custom properties
	pidCodePage   = 0x01

	// Of the summary information.
	pidTitle      = 0x02
	pidSubject    = 0x03
	pidAuthor     = 0x04
	pidKeywords   = 0x05
	pidComments   = 0x06
	pidLastAuthor = 0x08
	pidRevision   = 0x09
	pidEditTime   = 0x0A
	pidCreated    = 0x0C
	pidLastSaved  = 0x0D
	pidAppName    = 0x12

	// Of the document summary information ([MS-OSHARED] 2.3.3.2.2.1).
	pidCategory = 0x02
	pidManager  = 0x0E
	pidCompany  = 0x0F
	pidLanguage = 0x1C
)

// The types of the values read.
const (
	vtI2       = 0x0002
	vtI4       = 0x0003
	vtR4       = 0x0004
	vtR8       = 0x0005
	vtCY       = 0x0006 // a currency: an integer of ten thousandths
	vtDate     = 0x0007 // days since 30 December 1899
	vtBool     = 0x000B
	vtI1       = 0x0010
	vtUI1      = 0x0011
	vtUI2      = 0x0012
	vtUI4      = 0x0013
	vtI8       = 0x0014
	vtUI8      = 0x0015
	vtInt      = 0x0016
	vtUInt     = 0x0017
	vtLPSTR    = 0x001E // in the code page of its set
	vtLPWSTR   = 0x001F // in UTF-16
	vtFileTime = 0x0040
)

var le = binary.LittleEndian

// Meta returns the properties of the binary file c, from its property
// sets. A stream, a property set or a property that is missing or damaged
// is left out, without an error: the content of the file does not need
// them.
func Meta(c *cfb.Reader) model.Meta {
	return MetaOf(stream(c, summaryStream), stream(c, docSummaryStream))
}

// MetaOf returns the properties of the streams of the summary information
// and of the document summary information, as Meta reads them.
func MetaOf(summaryInfo, docSummaryInfo []byte) model.Meta {
	var m model.Meta
	if s := propertySets(summaryInfo)[fmtidSummary]; s != nil {
		summary(&m, s)
	}
	sets := propertySets(docSummaryInfo)
	if s := sets[fmtidDocSummary]; s != nil {
		m.Category = s.text(pidCategory)
		m.Manager = s.text(pidManager)
		m.Company = s.text(pidCompany)
		m.Language = s.text(pidLanguage)
	}
	if s := sets[fmtidUser]; s != nil {
		m.Custom = custom(s)
	}
	return m
}

// stream returns the bytes of the stream name of c, what it holds of them
// when it is damaged, nil when it has none.
func stream(c *cfb.Reader, name string) []byte {
	e := c.Root.Find(name)
	if e == nil || e.Kind != cfb.KindStream || e.Size > maxStream {
		return nil
	}
	b, _ := e.Bytes() // a damaged stream gives what could be read
	return b
}

// summary reads the summary information s into m.
func summary(m *model.Meta, s *propertySet) {
	m.Title = s.text(pidTitle)
	m.Subject = s.text(pidSubject)
	m.Author = s.text(pidAuthor)
	m.Keywords = model.SplitKeywords(s.text(pidKeywords))
	m.Description = s.text(pidComments)
	m.LastModifiedBy = s.text(pidLastAuthor)
	m.Application = s.text(pidAppName)
	if n, err := strconv.Atoi(strings.TrimSpace(s.text(pidRevision))); err == nil && n > 0 {
		m.Revision = n
	}
	// The editing time is a FILETIME that holds a duration.
	if v := s.values[pidEditTime]; len(v) >= 12 && le.Uint16(v) == vtFileTime {
		if d := le.Uint64(v[4:]); d < math.MaxInt64/100 {
			m.EditingTime = time.Duration(d) * 100
		}
	}
	m.Created = s.time(pidCreated)
	m.Modified = s.time(pidLastSaved)
}

// propertySet is a property set of a stream.
type propertySet struct {
	ids []uint32 // in the order of the set, each once
	// values holds each property from its type to the end of the stream:
	// its value says its size.
	values map[uint32][]byte
	cp     int // the code page of its strings
}

// propertySets returns the property sets of the stream b, by FMTID; none
// for a stream that is not one.
func propertySets(b []byte) map[[16]byte]*propertySet {
	if len(b) < 28 || le.Uint16(b) != 0xFFFE {
		return nil
	}
	sets := map[[16]byte]*propertySet{}
	n := min(le.Uint32(b[24:]), 2) // [MS-OLEPS] allows no more
	for i := range int(n) {
		at := 28 + 20*i
		if at+20 > len(b) {
			break
		}
		fmtid := [16]byte(b[at:])
		off := int64(le.Uint32(b[at+16:]))
		if _, dup := sets[fmtid]; dup || off+8 > int64(len(b)) {
			continue
		}
		sets[fmtid] = readSet(b[off:])
	}
	return sets
}

// readSet reads the property set at the start of b, up to the end of its
// stream: some programs write a size of the set smaller than its
// properties, which LibreOffice and Apache POI read all the same.
func readSet(b []byte) *propertySet {
	s := &propertySet{values: map[uint32][]byte{}, cp: 1252}
	n := min(int64(le.Uint32(b[4:])), int64(len(b)-8)/8)
	for k := range int(n) {
		id := le.Uint32(b[8+8*k:])
		off := int64(le.Uint32(b[12+8*k:]))
		if _, dup := s.values[id]; dup || off < 8 || off+4 > int64(len(b)) {
			continue
		}
		s.ids = append(s.ids, id)
		s.values[id] = b[off:]
	}
	// The code page, a VT_I2 that holds an unsigned value, such as 65001.
	if v := s.values[pidCodePage]; len(v) >= 6 && le.Uint16(v) == vtI2 {
		s.cp = int(le.Uint16(v[4:]))
	}
	return s
}

// text returns the string property id of s, "" when it has none.
func (s *propertySet) text(id uint32) string {
	t, _ := s.str(s.values[id])
	return t
}

// str decodes the string at the start of v: a VT_LPSTR in the code page of
// s, or a VT_LPWSTR. Its size is cut to what v holds, and the string at
// its first NUL.
func (s *propertySet) str(v []byte) (string, bool) {
	if len(v) < 8 {
		return "", false
	}
	n := int64(le.Uint32(v[4:]))
	data := v[8:]
	var t string
	switch le.Uint16(v) {
	case vtLPSTR: // n bytes, its NUL included
		t = Decode(data[:min(n, int64(len(data)))], s.cp)
	case vtLPWSTR: // n characters, its NUL included
		t = binx.UTF16(data[:min(2*n, int64(len(data)))])
	default:
		return "", false
	}
	if i := strings.IndexByte(t, 0); i >= 0 {
		t = t[:i]
	}
	return t, true
}

// time returns the date property id of s, a VT_FILETIME; the zero time
// when it has none.
func (s *propertySet) time(id uint32) time.Time {
	if v := s.values[id]; len(v) >= 12 && le.Uint16(v) == vtFileTime {
		return fileTime(le.Uint64(v[4:]))
	}
	return time.Time{}
}

// fileTime returns the time of a FILETIME, in 100 nanoseconds since 1601;
// the zero time for 0, which Office writes for a date it does not know,
// and for a time after 9999.
func fileTime(ft uint64) time.Time {
	const unixEpoch = 116444736000000000 // 1970-01-01 as a FILETIME
	if ft == 0 || ft > math.MaxInt64 {
		return time.Time{}
	}
	d := int64(ft) - unixEpoch
	t := time.Unix(d/1e7, d%1e7*100).UTC()
	if t.Year() > 9999 {
		return time.Time{}
	}
	return t
}

// custom returns the custom properties of the set s, each with its name in
// its dictionary, in the order of the set. A property without a name, of
// a name another one took, or of a type kells does not keep is left out.
func custom(s *propertySet) []model.Property {
	names := dictionary(s.values[pidDictionary], s.cp)
	var props []model.Property
	seen := map[string]bool{}
	for _, id := range s.ids {
		name := names[id]
		if id == pidDictionary || id == pidCodePage || name == "" || seen[name] {
			continue
		}
		if v, ok := s.value(s.values[id]); ok {
			props = append(props, model.Property{Name: name, Value: v})
			seen[name] = true
		}
	}
	return props
}

// dictionary returns the names of the properties of a set, by identifier
// ([MS-OLEPS] 2.17): each of length characters, its NUL included, in
// UTF-16 padded to four bytes in code page 1200, in bytes in the others.
func dictionary(v []byte, cp int) map[uint32]string {
	names := map[uint32]string{}
	if len(v) < 4 {
		return names
	}
	n, p := int64(le.Uint32(v)), int64(4)
	for i := int64(0); i < n && p+8 <= int64(len(v)); i++ {
		id, size := le.Uint32(v[p:]), int64(le.Uint32(v[p+4:]))
		p += 8
		if cp == CodePageUTF16 {
			size *= 2
		}
		if p+size > int64(len(v)) {
			break
		}
		name := Decode(v[p:p+size], cp)
		if i := strings.IndexByte(name, 0); i >= 0 {
			name = name[:i]
		}
		if _, dup := names[id]; !dup {
			names[id] = name
		}
		p += size
		if cp == CodePageUTF16 {
			p += (4 - p%4) % 4
		}
	}
	return names
}

// value decodes the value at the start of v as kells keeps custom
// properties: a string, an int64, a float64, a bool or a time.Time.
func (s *propertySet) value(v []byte) (any, bool) {
	if len(v) < 8 {
		return nil, false
	}
	switch le.Uint16(v) {
	case vtLPSTR, vtLPWSTR:
		return s.str(v)
	case vtI1:
		return int64(int8(v[4])), true
	case vtUI1:
		return int64(v[4]), true
	case vtI2:
		return int64(int16(le.Uint16(v[4:]))), true
	case vtUI2:
		return int64(le.Uint16(v[4:])), true
	case vtI4, vtInt:
		return int64(int32(le.Uint32(v[4:]))), true
	case vtUI4, vtUInt:
		return int64(le.Uint32(v[4:])), true
	case vtBool: // VARIANT_TRUE is 0xFFFF
		return le.Uint16(v[4:]) != 0, true
	case vtR4:
		return finite(float64(math.Float32frombits(le.Uint32(v[4:]))))
	}
	if len(v) < 12 {
		return nil, false
	}
	switch u := le.Uint64(v[4:]); le.Uint16(v) {
	case vtI8:
		return int64(u), true
	case vtUI8:
		if u <= math.MaxInt64 {
			return int64(u), true
		}
	case vtR8:
		return finite(math.Float64frombits(u))
	case vtCY:
		return float64(int64(u)) / 10000, true
	case vtFileTime:
		if t := fileTime(u); !t.IsZero() {
			return t, true
		}
	case vtDate:
		// Days from year 100 to 9999, as OLE dates go; the fraction of a
		// day is the time, after midnight even before 1899.
		if days := math.Float64frombits(u); days > -657435 && days < 2958466 {
			whole := math.Trunc(days)
			t := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(whole))
			return t.Add(time.Duration(math.Abs(days-whole) * float64(24*time.Hour))).Round(time.Millisecond), true
		}
	}
	return nil, false
}

// finite returns f when it is a number, neither infinite nor NaN.
func finite(f float64) (any, bool) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, false
	}
	return f, true
}
