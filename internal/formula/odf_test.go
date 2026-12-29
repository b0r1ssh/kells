package formula

import (
	"strings"
	"testing"
)

func TestFromODF(t *testing.T) {
	for in, want := range map[string]string{
		`of:=SUM([.A1:.B2];[Sheet2.C3])`:                 `SUM(A1:B2,Sheet2!C3)`,
		`of:=[$Sheet1.$A$1]+[.$B2]*2`:                    `Sheet1!$A$1+$B2*2`,
		`of:=['My sheet'.A1]&"a;b"`:                      `'My sheet'!A1&"a;b"`,
		`of:=SUM([.A:.A])+SUM([.1:.$3])`:                 `SUM(A:A)+SUM(1:$3)`,
		`of:=SUM([.A1]~[.B1])`:                           `SUM((A1,B1))`,
		`of:=INDEX([.A1:.B2]~[.C1:.D2];1;1;2)`:           `INDEX((A1:B2,C1:D2),1,1,2)`,
		`of:=SUM([.A1:.B5]![.B2:.C3])`:                   `SUM(A1:B5 B2:C3)`,
		`of:=SUM({1;2|3;4})`:                             `SUM({1,2;3,4})`,
		`of:=COM.MICROSOFT.CONCAT([.A1];[.B1])`:          `CONCAT(A1,B1)`,
		`of:=LEGACY.CHIDIST(1;2)`:                        `CHIDIST(1,2)`,
		`of:=[.#REF!]+1`:                                 `#REF!+1`,
		`of:=SUM([Sheet1.A1:Sheet3.B2])`:                 `SUM(Sheet1:Sheet3!A1:B2)`,
		`of:=SUM([$Sheet1.A1:$Sheet1.B2])`:               `SUM(Sheet1!A1:B2)`,
		`of:=IF(ISERROR([.A1]);#N/A;1.5E-3)`:             `IF(ISERROR(A1),#N/A,1.5E-3)`,
		`msoxl:=_xlfn.CONCAT(A1,B1)`:                     `CONCAT(A1,B1)`,
		`oooc:=SUM([.A1:.A3])`:                           `SUM(A1:A3)`,
		`of:=['file:///tmp/b.ods'#$Sheet1.A1]`:           `'[file:///tmp/b.ods]Sheet1'!A1`,
		`of:=MyName*2`:                                   `MyName*2`,
		`of:=COM.MICROSOFT.LET(_xlpm.x;[.A1];_xlpm.x+1)`: `LET(x,A1,x+1)`,
		`of:=COM.MICROSOFT.LET(x;[.A1];x+1)`:             `LET(x,A1,x+1)`,
		`of:=['A1'.B2]+['it''s'.C3]`:                     `'A1'!B2+'it''s'!C3`,
	} {
		if got := FromODF(in); got != want {
			t.Errorf("FromODF(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`$Sheet1.$A$1:.$B$2`:             `Sheet1!$A$1:$B$2`,
		`Sheet1.A1:Sheet1.C10 Sheet1.E1`: `Sheet1!A1:C10,Sheet1!E1`,
		`'a b'.$A$1:'a b'.$A$4`:          `'a b'!$A$1:$A$4`,
	} {
		if got := ODFAddress(in); got != want {
			t.Errorf("ODFAddress(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`Core Mandatory.B217`: `'Core Mandatory'!B217`,
		`Notes.A1`:            `Notes!A1`,
		`Sheet1.A1:B3`:        `Sheet1!A1:B3`,
	} {
		if got := ODFTarget(in); got != want {
			t.Errorf("ODFTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrefix(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"SUM(A1:A3)", "SUM(A1:A3)"},
		{"CONCAT(A1,B1)&concat(\"IFS(\")", "_xlfn.CONCAT(A1,B1)&_xlfn.concat(\"IFS(\")"},
		{"ORG.LIBREOFFICE.FOURIER(A1:B2,1)", "_xlfn.ORG.LIBREOFFICE.FOURIER(A1:B2,1)"},
		{"FILTER(A1:A9,B1:B9>0)", "_xlfn._xlws.FILTER(A1:A9,B1:B9>0)"},
		{"LET(x,1,y,x+1,x*y)", "_xlfn.LET(_xlpm.x,1,_xlpm.y,_xlpm.x+1,_xlpm.x*_xlpm.y)"},
		{"LAMBDA(a,b,a+b)(1,2)", "_xlfn.LAMBDA(_xlpm.a,_xlpm.b,_xlpm.a+_xlpm.b)(1,2)"},
		{"'IFS'!A1+XLOOKUP(1,A:A,B:B)", "'IFS'!A1+_xlfn.XLOOKUP(1,A:A,B:B)"},
	} {
		if got := Prefix(c.in); got != c.want {
			t.Errorf("Prefix(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := Unprefix(Prefix(c.in)); got != c.in {
			t.Errorf("Unprefix(Prefix(%q)) = %q", c.in, got)
		}
	}
}

func TestToODF(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"SUM(A1:B2,Sheet2!C3)", "of:=SUM([.A1:.B2];[$Sheet2.C3])"},
		{"'My sheet'!$A$1+1", "of:=[$'My sheet'.$A$1]+1"},
		{"SUM(Sheet1:Sheet3!A1)", "of:=SUM([$Sheet1.A1:$Sheet3.A1])"},
		{"SUM(A:A)+SUM($1:$3)", "of:=SUM([.A:.A])+SUM([.$1:.$3])"},
		{"SUM((A1,B2))", "of:=SUM(([.A1]~[.B2]))"},
		{"SUM(A1:B2 B1:C3)", "of:=SUM([.A1:.B2]![.B1:.C3])"},
		{"A1 + B1", "of:=[.A1] + [.B1]"},
		{`IF(A1="x,y",TRUE,FALSE())`, `of:=IF([.A1]="x,y";TRUE();FALSE())`},
		{"{1,2;3,4}", "of:={1;2|3;4}"},
		{"FORMULATEXT(A1)&#N/A", "of:=FORMULA([.A1])&#N/A"},
		{"LOG10(100)+MyName", "of:=LOG10(100)+MyName"},
		{"LET(x,A1,y,x+1,x*y)+z", "of:=COM.MICROSOFT.LET(_xlpm.x;[.A1];_xlpm.y;_xlpm.x+1;_xlpm.x*_xlpm.y)+z"},
		{"LAMBDA(Data,Data+1)(2)", "of:=COM.MICROSOFT.LAMBDA(_xlpm.Data;_xlpm.Data+1)(2)"},
		{"Table1[Col]", "msoxl:=Table1[Col]"},
		{"[1]Sheet1!A1", "msoxl:=[1]Sheet1!A1"},
		{"SUM(Table1[Col])", "msoxl:=SUM(Table1[Col])"},
		{"VLOOKUP(A2,'[csco.xls]Sheet1'!$A$2:$B$3,2)", "of:=VLOOKUP([.A2];['csco.xls'#$Sheet1.$A$2:.$B$3];2)"},
		{"{1,TRUE;FALSE,2}", "of:={1;TRUE|FALSE;2}"},
		{"'Page '!#REF!", "of:=[$'Page '.#REF!]"},
		{"SUM(Sheet1!#REF!,1)", "of:=SUM([$Sheet1.#REF!];1)"},
	} {
		if got := ToODF(c.in); got != c.want {
			t.Errorf("ToODF(%q) = %q, want %q", c.in, got, c.want)
		}
		if c.in == "Table1[Col]" || c.in == "[1]Sheet1!A1" || c.in == "A1 + B1" {
			continue
		}
		if back := FromODF(ToODF(c.in)); back != c.in && !strings.Contains(c.in, "TRUE") {
			t.Errorf("FromODF(ToODF(%q)) = %q", c.in, back)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"Sheet1!$A$1:$B$2", "$Sheet1.$A$1:.$B$2"},
		{"'a b'!$A$1,'a b'!$C:$D", "$'a b'.$A$1 $'a b'.$C:.$D"},
	} {
		if got, ok := ToODFAddress(c.in); !ok || got != c.want {
			t.Errorf("ToODFAddress(%q) = %q, want %q", c.in, got, c.want)
		}
		if back := ODFAddress(c.want); back != c.in {
			t.Errorf("ODFAddress(%q) = %q", c.want, back)
		}
	}
	for in, want := range map[string]string{"Sheet1!A1": "Sheet1.A1", "'a.b'!B2:C3": "a.b.B2:.C3", "MyName": "MyName"} {
		if got := ToODFTarget(in); got != want {
			t.Errorf("ToODFTarget(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestFunctionsODF checks that the names of functions go to OpenFormula
// and back.
func TestFunctionsODF(t *testing.T) {
	for _, f := range []string{"F.DIST", "FDIST", "SKEW.P", "CONCAT", "CHIDIST", "SUM", "FORMULATEXT", "XLOOKUP"} {
		if back := FunctionFromODF(FunctionToODF(f)); back != f {
			t.Errorf("%s → %s → %s", f, FunctionToODF(f), back)
		}
	}
}
