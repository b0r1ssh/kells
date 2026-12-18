package formula

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestCheck(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		" = SUM(A1:A3) ":               "SUM(A1:A3)",
		`"a ""quoted"" ("&'It''s'!A1`:  `"a ""quoted"" ("&'It''s'!A1`,
		"SUM(T[It''s],T[a'[b])":        "SUM(T[It''s],T[a'[b])",
		strings.Repeat("é", MaxLength): strings.Repeat("é", MaxLength),
	} {
		if got, err := Check(in); err != nil || got != want {
			t.Errorf("Check(%.40q) = %.40q, %v, want %.40q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "=", "==A1", "SUM(A1", "A1)", "(]", `"a`, "'a", "T[a", "T[a'", strings.Repeat("😀", MaxLength/2+1)} {
		if _, err := Check(in); err == nil {
			t.Errorf("Check(%.40q) succeeded", in)
		}
	}
}

func TestStated(t *testing.T) {
	t.Parallel()

	for f, want := range map[string]bool{
		"Table1[Col]": true, "[1]Sheet1!A1": true, "'[b c.xlsx]S'!A1": true,
		"PrevSheet": true, `INDIRECT("'"&PrevSheet&"'!C6")`: true, "Sales*2": true, "Data!Rates+1": true, "SUM(A1:Last)": true, "'col 1' 'row 1'": true,
		"A1+1": false, `"[1]"&A1`: false, `"a""["`: false, "SUM (A1:$B$2)": false, "SUM(A:A,$1:$3,2:4)": false, "'my sheet'!A1&Sheet2!$B2": false,
		"SUM(Sheet1:Sheet3!A1:B2)": false, "IF(true,#N/A,1.5E-3)": false, "LET(x,1,x+A1)": false, "SUM({1,2;3,4})": false, "A1#": false, "SUM((A1,B1) A1:C1)": false, "PI()*2%": false,
	} {
		if got := Linked(f); got != want {
			t.Errorf("Linked(%q) = %v", f, got)
		}
		c := model.Cell{Col: 2, Type: model.FormulaCell, Text: f, Format: 3}
		if got := Stated(&c); *got != c {
			t.Errorf("%q, whose value is unknown: %+v", f, got)
		}
		c.SetResult(model.Cell{Type: model.TextCell, Text: "x"})
		got := Stated(&c)
		if value := (model.Cell{Col: 2, Type: model.TextCell, Text: "x", Format: 3}); want && *got != value || !want && *got != c {
			t.Errorf("%q: %+v", f, got)
		}
	}
}
