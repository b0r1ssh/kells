package formula

import "testing"

func TestShift(t *testing.T) {
	for _, c := range []struct {
		in     string
		dr, dc int
		want   string
	}{
		{"A1+$B2", 1, 1, "B2+$B3"},
		{"SUM(A1:B2)*$C$3", 2, 0, "SUM(A3:B4)*$C$3"},
		{"Sheet2!A1+'My Sheet'!B$2", 1, 1, "Sheet2!B2+'My Sheet'!C$2"},
		{`IF(A1="B2",LOG10(A1),"x""A1")`, 1, 0, `IF(A2="B2",LOG10(A2),"x""A1")`},
		{"SUM(A:A)+SUM($B:C)+SUM(1:2)+SUM($3:$4)", 1, 1, "SUM(B:B)+SUM($B:D)+SUM(2:3)+SUM($3:$4)"},
		{"A1-1", -1, 0, "#REF!-1"},
		{"Table1[[#This Row],[A1]]+B1", 1, 0, "Table1[[#This Row],[A1]]+B2"},
		{"1.5E+3+E3", 1, 0, "1.5E+3+E4"},
		{"_xlfn.STDEV.S(A1:A3)", 0, 1, "_xlfn.STDEV.S(B1:B3)"},
		{"Année1+A1", 1, 0, "Année1+A2"},
		{"#DIV/0!+#N/A+A1", 1, 0, "#DIV/0!+#N/A+A2"},
		{"Sheet1:Sheet3!A1", 1, 0, "Sheet1:Sheet3!A2"},
		{"[1]Sheet1!A1", 1, 0, "[1]Sheet1!A2"},
		{"TRUE+XFD1+XFE1", 0, 1, "TRUE+#REF!+XFE1"},
		{"A1:B2", 0, 0, "A1:B2"},
	} {
		if got := Shift(c.in, c.dr, c.dc); got != c.want {
			t.Errorf("Shift(%q, %d, %d) = %q, want %q", c.in, c.dr, c.dc, got, c.want)
		}
	}
}

func TestUnprefix(t *testing.T) {
	for in, want := range map[string]string{
		`_xlfn.CONCAT(A1,"_xlfn.x")`:                `CONCAT(A1,"_xlfn.x")`,
		`_xlfn._xlws.FILTER(A1:A9,B1:B9>0)`:         `FILTER(A1:A9,B1:B9>0)`,
		`_xlfn.LET(_xlpm.x,1,_xlpm.x+'_xlfn.s'!A1)`: `LET(x,1,x+'_xlfn.s'!A1)`,
		`SUM(A1:A3)`: `SUM(A1:A3)`,
	} {
		if got := Unprefix(in); got != want {
			t.Errorf("Unprefix(%q) = %q, want %q", in, got, want)
		}
	}
}
