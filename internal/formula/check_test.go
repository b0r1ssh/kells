package formula

import (
	"strings"
	"testing"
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
