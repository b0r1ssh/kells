package xmlx

import (
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// WriteDocument writes an XML document to w: the declaration, then what fn
// writes.
func WriteDocument(w io.Writer, fn func(x *Writer)) error {
	x := NewWriter(w)
	x.Declaration()
	fn(x)
	return x.Flush()
}

// LeafUnlessEmpty writes the element called name holding the text s, and
// nothing when s is empty.
func (x *Writer) LeafUnlessEmpty(name, s string) {
	if s != "" {
		x.Leaf(name, s)
	}
}

// FormatDateTime formats t as an xsd:dateTime in UTC, to the second, as
// OOXML and ODF write dates; "" for the zero time.
func FormatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// ParseDateTime parses an xsd:dateTime, or an xsd:date, as the files write
// them: with or without a time zone, which LibreOffice leaves out (the time
// is then taken as UTC), and with or without fractions of a second. It
// returns the zero time for text of another form.
func ParseDateTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// ParseDate parses an xsd:dateTime, or an xsd:date, as the values of cells
// hold them, and reports whether s is one: the date is the one its clock
// shows, given in UTC whatever its time zone.
func ParseDate(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05.999999999Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC), true
		}
	}
	return time.Time{}, false
}

// FormatDuration formats d as an xsd:duration, to the second, such as
// "PT1H30M"; "" for a duration under a second.
func FormatDuration(d time.Duration) string {
	d = d.Truncate(time.Second)
	if d <= 0 {
		return ""
	}
	h, m, s := int64(d/time.Hour), int64(d%time.Hour/time.Minute), int64(d%time.Minute/time.Second)
	b := []byte("PT")
	if h > 0 {
		b = strconv.AppendInt(b, h, 10)
		b = append(b, 'H')
	}
	if m > 0 {
		b = strconv.AppendInt(b, m, 10)
		b = append(b, 'M')
	}
	if s > 0 {
		b = strconv.AppendInt(b, s, 10)
		b = append(b, 'S')
	}
	return string(b)
}

var durationForm = regexp.MustCompile(`^P(?:(\d+)Y)?(?:(\d+)M)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// ParseDuration parses an xsd:duration, counting a year as 365 days and a
// month as 30. It returns 0 for text of another form, a negative duration
// or one too long for a time.Duration.
func ParseDuration(s string) time.Duration {
	g := durationForm.FindStringSubmatch(strings.TrimSpace(s))
	if g == nil {
		return 0
	}
	units := [...]time.Duration{365 * 24 * time.Hour, 30 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second}
	var d float64
	for i, unit := range units {
		if g[i+1] == "" {
			continue
		}
		f, err := strconv.ParseFloat(g[i+1], 64)
		if err != nil {
			return 0
		}
		d += f * float64(unit)
	}
	if d >= 1<<62 {
		return 0
	}
	return time.Duration(d)
}
