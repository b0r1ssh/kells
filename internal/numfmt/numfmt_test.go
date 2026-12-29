package numfmt

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestFormat(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		v    float64
		code string
		want string
	}{
		{0.1 + 0.2, "General", "0.3"},
		{1234567, "General", "1234567"},
		{-0.5, "General", "-0.5"},
		{1e20, "General", "1E+20"},
		{-1.5e-12, "General", "-1.5E-12"},
		{0.609756097560977, "General", "0.609756098"},
		{12345678901.5, "General", "12345678902"},
		{0.00000123, "General", "0.00000123"},
		{12.5, "Standard", "12.5"},
		{3, `General" pcs"`, "3 pcs"},
		{1234.567, "0", "1235"},
		{1234.567, "0.00", "1234.57"},
		{1234.5, "#,##0.00", "1,234.50"},
		{1234567.891, "#,##0", "1,234,568"},
		{0.5, "#.##", ".5"},
		{2.5, "0.0#", "2.5"},
		{2.567, "0.0#", "2.57"},
		{0.153, "0%", "15%"},
		{0.1534, "0.0%", "15.3%"},
		{-0.25, "0%", "-25%"},
		{1234.5, `"$"#,##0.00`, "$1,234.50"},
		{1234.5, `[$€-40C] #,##0`, "€ 1,235"},
		{1234.5, `#,##0\ "kg"`, "1,235 kg"},
		{-1234, "#,##0;(#,##0)", "(1,234)"},
		{-1234, "#,##0;[Red]-#,##0", "-1,234"},
		{0, `#,##0;-#,##0;"-"`, "-"},
		{-1234, "#,##0", "-1,234"},
		{-0.0001, "0.00", "0.00"},
		{1234567, "#,##0,", "1,235"},
		{1234567, `0.0,,"M"`, "1.2M"},
		{1021000000, `[>999999]#,,"M";[>999]#,"K";#`, "1021M"},
		{1234567, `#,##0,`, "1,235"},
		{1234567, `0.00,`, "1234.57"},
		{12345, "0.00E+00", "1.23E+04"},
		{0.00012, "0.0E+0", "1.2E-4"},
		{42.33333333, "# ?/?", "42 1/3"},
		{-4.2, "# ?/?", "-4 1/5"},
		{9999.9, "# ??/??", "9999 9/10"},
		{38.13333333, "# ??/??", "38 2/15"},
		{0.3125, "# ???/???", "5/16"},
		{3.14159265, "# ???/???", "3 16/113"},
		{1.5, "?/?", "3/2"},
		{2.375, "# ?/8", "2 3/8"},
		{2.37, "# ??/100", "2 37/100"},
		{5, "# ?/?", "5"},
		{0.999, "# ?/?", "1"},
		{0.5, "0 ?/?", "0 1/2"},
		{367, `[$-F800]dddd", "mmmm\ dd", "yyyy`, "Tuesday, January 1, 1901"},
		{1.0 / 24, `[$-F400]h:mm:ss\ AM/PM`, "1:00:00 AM"},
		{1500, `[>=1000]0.0,"K";0`, "1.5K"},
		{999, `[>=1000]0.0,"K";0`, "999"},
		{2500000, `[>=1000000]0.0,,"M";[>=1000]0.0,"K";0`, "2.5M"},
		{-5, `[>=1000000]0.0,,"M";[>=1000]0.0,"K";0`, "-5"},
		{5551234, `[<=9999999]###-####;(###) ###-####`, "555-1234"},
		{5, `[Red][<=9]0;[Blue]"big"`, "5"},
		{12, `[Red][<=9]0;[Blue]"big"`, "big"},
		{0.25, "_(* #,##0.00_);_(* (#,##0.00);_(* \"-\"??_);_(@_)", "0.25"},
		{45291, "yyyy-mm-dd", "2023-12-31"},
		{45291, "bbbb/mm/dd", "2566/12/31"},
		{45291, "d/m/bb", "31/12/66"},
		{45291, "d-mmm-yy", "31-Dec-23"},
		{45291, "dddd d mmmm yyyy", "Sunday 31 December 2023"},
		{45291.75, "yyyy-mm-dd h:mm", "2023-12-31 18:00"},
		{45291.75, "h:mm AM/PM", "6:00 PM"},
		{0.0208333333, "mm:ss", "30:00"},
		{1.5, "[h]:mm:ss", "36:00:00"},
		{19278.607951388889, "dd-mmm-yyyy hh:mm:ss.000", "11-Oct-1952 14:35:27.000"},
		{37653.170208437, "hh:mm:ss.000", "04:05:06.009"},
		{0.5000005, "mm:ss.0", "00:00.0"},
		{0.99999999, "hh:mm:ss.00", "00:00:00.00"},
		{59, "yyyy-mm-dd", "1900-02-28"},
		{61, "yyyy-mm-dd", "1900-03-01"},
		{math.NaN(), "0.00", "NaN"},
		{57.22, ";;;", ""},
		{-3, "0;", ""},
		{0, "0;-0;;@", ""},
		{-3, "0;-0;;@", "-3"},
	} {
		if got := Format(c.v, c.code, false); got != c.want {
			t.Errorf("Format(%v, %q) = %q, want %q", c.v, c.code, got, c.want)
		}
	}
	if got := Format(0, "yyyy-mm-dd", true); got != "1904-01-01" {
		t.Errorf("1904 date system: %q", got)
	}
	if !IsDate(Builtin(14)) || IsDate(Builtin(4)) || IsDate(`0.0 "days"`) {
		t.Error("IsDate")
	}
}

func TestRound(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		x        float64
		decimals int
		in, frac string
	}{
		{1234.5, 0, "1235", ""},
		{1.005, 2, "1", "01"},
		{9.995, 2, "10", "00"},
		{0.3, 3, "0", "300"},
		{999.6, 0, "1000", ""},
		{1e21, 1, "1000000000000000000000", "0"},
	} {
		if in, frac := round(c.x, c.decimals); in != c.in || frac != c.frac {
			t.Errorf("round(%v, %d) = %s.%s, want %s.%s", c.x, c.decimals, in, frac, c.in, c.frac)
		}
	}
}

func FuzzFormat(f *testing.F) {
	for _, code := range []string{"General", "#,##0.00", "0.0%", `"$"#,##0;[Red](#,##0);"-"`, "yyyy-mm-dd h:mm AM/PM", "[h]:mm:ss", "0.00E+00", `[$€-40C] #,##0`, "# ?/?", `\`, `"`, "[", "a/p", "mmmmm dddd"} {
		f.Add(1234.5678, code, false)
		f.Add(-0.5, code, true)
	}
	f.Fuzz(func(t *testing.T, v float64, code string, date1904 bool) {
		Format(v, code, date1904)
		IsDate(code)
	})
}

func TestTime(t *testing.T) {
	t.Parallel()

	for _, date1904 := range []bool{false, true} {
		for _, want := range []time.Time{
			time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 18, 13, 45, 30, 0, time.UTC),
			time.Date(1905, 3, 1, 23, 59, 59, 500000000, time.UTC), time.Date(9999, 12, 31, 12, 0, 0, 0, time.UTC),
		} {
			got, ok := Time(Serial(want, date1904), date1904)
			if !ok || !got.Equal(want) {
				t.Errorf("1904 %v: %v gave %v", date1904, want, got)
			}
		}
	}
	if got, _ := Time(1, false); !got.Equal(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("serial 1: %v", got)
	}
	if got, _ := Time(0.5, false); !got.Equal(time.Date(1899, 12, 31, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("serial 0.5: %v", got)
	}
	for _, v := range []float64{math.NaN(), 1e10, -1e10, 60, 60.5} {
		if _, ok := Time(v, false); ok {
			t.Errorf("%v: a date", v)
		}
	}
}

func TestID(t *testing.T) {
	for code, want := range map[string]int{"0": 1, "#,##0.00": 4, "d-mmm": 16, "@": 49, ShortDate: 14, ShortDateTime: 22, "#,##0 ;[Red](#,##0)": 38} {
		if id, ok := ID(code); !ok || id != want || Builtin(id) != code {
			t.Errorf("ID(%q) = %d, %v, want %d", code, id, ok, want)
		}
	}
	// General has no code, and those of one language are no one else's.
	for _, code := range []string{"General", "", "yyyy-mm-dd", `mm\-dd\-yy`, Builtin(44), Builtin(5)} {
		if id, ok := ID(code); ok {
			t.Errorf("ID(%q) = %d", code, id)
		}
	}
	for code, want := range map[string]string{ShortDate: `mm\-dd\-yy`, ShortDateTime: `m\/d\/yy h:mm`, "0.0": "0.0"} {
		if got := Literal(code); got != want {
			t.Errorf("Literal(%q) = %q", code, got)
		}
		if got := Format(46374.5, want, false); want != "0.0" && got == Format(46374.5, code, false) {
			t.Errorf("%q and %q are both shown as %s", code, want, got)
		}
	}
	if got := Format(46374.5, ShortDateTime, false); got != "2026-12-18 12:00" {
		t.Errorf("a short date and time shown as %s", got)
	}
}

// TestColorName checks that each color has one name, which gives it back.
func TestColorName(t *testing.T) {
	t.Parallel()

	for name, c := range colorNames {
		if got := ColorName(c); strings.ToLower(got) != name || got == name {
			t.Errorf("ColorName(%06X) = %q, want %q capitalized", c, got, name)
		}
	}
	for name, want := range map[string]uint32{"Color10": 0x008000, "COLOR 46": 0xFF6600, " red ": 0xFF0000, "Color3": 0xFF0000} {
		if got, ok := NamedColor(name); !ok || got != want {
			t.Errorf("NamedColor(%q) = %06X, %v, want %06X", name, got, ok, want)
		}
	}
	for _, name := range []string{"", "Color", "Color0", "Color57", "Colorx", "Orange"} {
		if got, ok := NamedColor(name); ok {
			t.Errorf("NamedColor(%q) = %06X", name, got)
		}
	}
	for c, want := range map[uint32]string{0x008000: "Color10", 0xFF6600: "Color46", 0xFF0000: "Red"} {
		if got := ColorName(c); got != want {
			t.Errorf("ColorName(%06X) = %q, want %q", c, got, want)
		}
	}
	if got := ColorName(0x123456); got != "" {
		t.Errorf("a color without a name is %q", got)
	}
}
