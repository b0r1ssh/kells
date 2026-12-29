package model

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The table styles of Excel, a family of seven after the other, as
// presetTableStyles.xml of ECMA-376 defines the one of the first accent color,
// t4: the bold text, its color and the fill of each part, then its lines, of its
// top, left, bottom and right and between its rows (H) and its columns (V).
var excelFamilies = []struct {
	name   string // of the first of the seven
	first  int
	accent string
	black  string // the first one, "" for the same in black and gray
}{
	{"TableStyleLight", 1, `whole t4-25 TB thin t4; odd rows on t4+80; odd columns on t4+80; first column bold t4-25; last column bold t4-25; ` +
		`header bold t4-25 B thin t4; total bold t4-25 T thin t4`, ""},
	{"TableStyleLight", 8, `whole t1 TLBR thin t4; odd rows T thin t4; even rows T thin t4; odd columns L thin t4; even columns L thin t4; ` +
		`first column bold t1; last column bold t1; header bold t0 on t4; total bold t1 T double t4`, ""},
	{"TableStyleLight", 15, `whole t1 TLBRHV thin t4; odd rows on t4+80; odd columns on t4+80; first column bold t1; last column bold t1; ` +
		`header bold t1 B medium t4; total bold t1 T double t4`, ""},
	{"TableStyleMedium", 1, `whole t1 TLBRH thin t4+40; odd rows on t4+80; odd columns on t4+80; first column bold t1; last column bold t1; ` +
		`header bold t0 on t4; total bold t1 T double t4`, ""},
	{"TableStyleMedium", 8, `whole t1 on t4+80 HV thin t0; odd rows on t4+60; odd columns on t4+60; first column bold t0 on t4; last column bold t0 on t4; ` +
		`header bold t0 on t4 B thick t0; total bold t0 on t4 T thick t0`, ""},
	{"TableStyleMedium", 15, `whole t1 TB medium t1; odd rows on t0-15; odd columns on t0-15; first column bold t0 on t4; last column bold t0 on t4; ` +
		`header bold t0 on t4 B medium t1; total T double t1`,
		`whole t1 TB medium t1 LRHV thin t1; odd rows on t0-15; odd columns on t0-15; first column bold t0 on t1; last column bold t0 on t1; ` +
			`header bold t0 on t1 B medium t1; total T double t1`},
	{"TableStyleMedium", 22, `whole t1 on t4+80 TLBRHV thin t4+40; odd rows on t4+60; odd columns on t4+60; first column bold t1; last column bold t1; ` +
		`header bold t1; total bold t1 T medium t4`, ""},
	{"TableStyleDark", 1, `whole t0 on t4; odd rows on t4-25; odd columns on t4-25; first column bold t0 on t4-25 R medium t0; ` +
		`last column bold t0 on t4-25 L medium t0; header bold t0 on t1 B medium t0; total bold t0 on t4-50 T medium t0`,
		`whole t0 on t1+45; odd rows on t1+25; odd columns on t1+25; first column bold t0 on t1+25 R medium t0; ` +
			`last column bold t0 on t1+25 L medium t0; header bold t0 on t1 B medium t0; total bold t0 on t1+15 T medium t0`},
}

func TestExcelTableStyles(t *testing.T) {
	t.Parallel()

	// A theme whose colors, and their tints, are all others.
	th := &Theme{Colors: [...]Color{0xFFFFFF, 0x000000, 0xEEECE1, 0x1F497D, 0x103050, 0x301050, 0x503010, 0x105030, 0x305010, 0x501030, 0, 0}}
	names := map[Color]string{}
	for i := range 10 {
		for percent, tint := range map[string]float64{
			"": 0, "+80": lighter80, "+60": lighter60, "+45": lighter45, "+40": lighter40, "+25": lighter25, "+15": lighter15,
			"-15": darker15, "-25": darker25, "-35": darker35, "-50": darker50,
		} {
			if c := Tint(th.At(ThemeColor(i)), tint); names[c] == "" || percent == "" {
				names[c] = "t" + strconv.Itoa(i) + percent
			}
		}
	}
	check := func(name, want string) {
		t.Helper()
		s := ExcelTableStyle(strings.ToUpper(name), th)
		if s == nil || s.Name != name {
			t.Errorf("%s: %+v", name, s)
			return
		}
		if got := describe(s, names); got != want {
			t.Errorf("%s\n%s\nwant\n%s", name, got, want)
		}
	}
	black := strings.NewReplacer("t4-25", "t1", "t4+40", "t1", "t4+80", "t0-15", "t4+60", "t0-35", "t4", "t1")
	for _, f := range excelFamilies {
		first := f.black
		if first == "" {
			first = black.Replace(f.accent)
		}
		check(f.name+strconv.Itoa(f.first), first)
		for k := 1; k < 7; k++ {
			check(f.name+strconv.Itoa(f.first+k), strings.ReplaceAll(f.accent, "t4", "t"+strconv.Itoa(3+k)))
		}
	}
	for n, colors := range [][3]string{{"t0-15", "t0-35", "t1"}, {"t4+80", "t4+60", "t5"}, {"t6+80", "t6+60", "t7"}, {"t8+80", "t8+60", "t9"}} {
		check("TableStyleDark"+strconv.Itoa(8+n), fmt.Sprintf("whole on %s; odd rows on %s; odd columns on %[2]s; first column bold t1; last column bold t1; "+
			"header t0 on %[3]s; total bold t1 T double t1", colors[0], colors[1], colors[2]))
	}

	for _, name := range []string{"", "TableStyle", "TableStyleLight0", "TableStyleLight22", "TableStyleMedium29", "TableStyleDark12", "TableStyleMedium02",
		"TableStyleMedium+2", "TableStyleMedium", "PivotStyleLight16"} {
		if s := ExcelTableStyle(name, nil); s != nil {
			t.Errorf("%q is a style of Excel, %q", name, s.Name)
		}
	}
	if s := BuiltinTableStyle("tablestylemedium2", nil); s == nil || s.Parts[HeaderRow].Fill != fill((*Theme)(nil).At(Accent1)) {
		t.Errorf("in the theme of kells, TableStyleMedium2 is %+v", s)
	}
}

// describe returns what s sets, its colors by their names, as excelFamilies.
func describe(s *TableStyle, names map[Color]string) string {
	widths := map[BorderStyle]string{BorderThin: "thin", BorderMedium: "medium", BorderThick: "thick", BorderDouble: "double"}
	var parts []string
	for part, name := range [TableParts]string{"whole", "odd rows", "even rows", "odd columns", "even columns", "first column", "last column", "header", "total"} {
		f := s.Parts[part]
		if f == (PartFormat{}) {
			continue
		}
		if f.Run.Bold.Value {
			name += " bold"
		}
		if f.Run.Color.Set {
			name += " " + names[f.Run.Color.Value]
		}
		if f.Fill.Set {
			name += " on " + names[f.Fill.Value.Color]
		}
		done := map[Border]bool{}
		for _, l := range f.Lines {
			if !l.Set || done[l.Value] {
				continue
			}
			done[l.Value] = true
			name += " "
			for i, o := range f.Lines {
				if o == l {
					name += "TLBRHV"[i : i+1]
				}
			}
			name += " " + widths[l.Value.Style] + " " + names[l.Value.Color]
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, "; ")
}
