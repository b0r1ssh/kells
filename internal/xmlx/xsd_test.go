package xmlx

import (
	"testing"
	"time"
)

func TestDateTime(t *testing.T) {
	t.Parallel()

	utc := time.Date(2026, 12, 17, 18, 5, 42, 0, time.UTC)
	tests := []struct {
		in   string
		want time.Time
	}{
		{"2026-12-17T18:05:42Z", utc},
		{"2026-12-17T19:05:42+01:00", utc},
		{" 2026-12-17T18:05:42 ", utc}, // LibreOffice: no time zone
		{"2026-12-17T18:05:42.250000000", utc.Add(250 * time.Millisecond)},
		{"2026-12-17", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)},
		{"yesterday", time.Time{}},
		{"", time.Time{}},
	}
	for _, tt := range tests {
		if got := ParseDateTime(tt.in); !got.Equal(tt.want) {
			t.Errorf("ParseDateTime(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
	paris := time.FixedZone("Paris", 3600)
	if got := FormatDateTime(utc.In(paris).Add(300 * time.Millisecond)); got != "2026-12-17T18:05:42Z" {
		t.Errorf("FormatDateTime = %q", got)
	}
	if got := FormatDateTime(time.Time{}); got != "" {
		t.Errorf("FormatDateTime(zero) = %q", got)
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		d time.Duration
		s string
	}{
		{90 * time.Minute, "PT1H30M"},
		{26*time.Hour + 5*time.Second, "PT26H5S"},
		{45 * time.Second, "PT45S"},
		{0, ""},
		{999 * time.Millisecond, ""},
	} {
		if got := FormatDuration(tt.d); got != tt.s {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.d, got, tt.s)
		}
		if tt.s != "" {
			if got := ParseDuration(tt.s); got != tt.d {
				t.Errorf("ParseDuration(%q) = %v, want %v", tt.s, got, tt.d)
			}
		}
	}
	for _, tt := range []struct {
		s string
		d time.Duration
	}{
		{"P1DT2H", 26 * time.Hour},
		{"PT0.5S", 500 * time.Millisecond},
		{"P1Y", 365 * 24 * time.Hour},
		{"-PT1H", 0},
		{"P99999999999Y", 0},
		{"1H", 0},
	} {
		if got := ParseDuration(tt.s); got != tt.d {
			t.Errorf("ParseDuration(%q) = %v, want %v", tt.s, got, tt.d)
		}
	}
}

func TestParseDate(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]time.Time{
		"2026-12-19":                    time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
		"2026-12-19T08:30:15":           time.Date(2026, 12, 19, 8, 30, 15, 0, time.UTC),
		"2026-12-19T08:30:15.25":        time.Date(2026, 12, 19, 8, 30, 15, 250000000, time.UTC),
		"2026-12-19T08:30:15Z":          time.Date(2026, 12, 19, 8, 30, 15, 0, time.UTC),
		"2026-12-19T08:30:15.5+05:00":   time.Date(2026, 12, 19, 8, 30, 15, 500000000, time.UTC), // as its clock shows it
		"1899-12-30T23:59:59.999999999": time.Date(1899, 12, 30, 23, 59, 59, 999999999, time.UTC),
	} {
		if got, ok := ParseDate(in); !ok || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("ParseDate(%q) = %v, %v, want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "19/12/2026", "2026-13-01", "2026-12-19 08:30", " 2026-12-19"} {
		if got, ok := ParseDate(in); ok {
			t.Errorf("ParseDate(%q) = %v", in, got)
		}
	}
}
