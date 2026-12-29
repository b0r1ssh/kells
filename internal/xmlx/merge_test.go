package xmlx

import "testing"

// What changes of an element goes in that of the file, whose rest stays.
func TestMerge(t *testing.T) {
	t.Parallel()

	order := Order{"a": {"b", "c|d", "e", "x"}, "b": {"f"}}
	for _, tt := range []struct{ name, raw, was, is, want string }{
		{"nothing", `<a own="1"><z/></a>`, `<a><b/></a>`, `<a><b/></a>`, `<a own="1"><z/></a>`},
		{"an attribute", `<a own='1' n="2"/>`, `<a n="2"/>`, `<a n="3"/>`, `<a own='1' n="3"/>`},
		{"an attribute added and one taken out", `<a own="1" n="2"/>`, `<a n="2"/>`, `<a m="3"/>`, `<a own="1" m="3"/>`},
		{"an element of a choice", `<a><b/><z/><c n="1"/><e/></a>`, `<a><c/></a>`, `<a><d/></a>`, `<a><b/><z/><d/><e/></a>`},
		{"an element that the file does not have", `<a><b/><e/><x/></a>`, `<a><c/></a>`, `<a><c n="1"/></a>`, `<a><b/><c n="1"/><e/><x/></a>`},
		{"the last element", `<a><b/></a>`, `<a/>`, `<a><x/></a>`, `<a><b/><x/></a>`},
		{"an element taken out", `<a><b/><c/><e/></a>`, `<a><c/></a>`, `<a/>`, `<a><b/><e/></a>`},
		{"several of a name", `<a><b/><e i="1"/><e i="2"/><x/></a>`, `<a><e/><e/></a>`, `<a><e/></a>`, `<a><b/><e i="1"/><x/></a>`},
		{"deep", `<p:a><p:b own="1" n="1"><y/></p:b></p:a>`, `<p:a><p:b n="1"/></p:a>`, `<p:a><p:b n="2"><p:f/></p:b></p:a>`, `<p:a><p:b own="1" n="2"><y/><p:f/></p:b></p:a>`},
		{"one of several", `<a><e i="1" own="1"/><e i="2" own="1"/><e i="3" own="1"/></a>`, `<a><e i="1"/><e i="2"/><e i="3"/></a>`, `<a><e i="1"/><e i="4"/><e i="3"/></a>`, `<a><e i="1" own="1"/><e i="4"/><e i="3" own="1"/></a>`},
		{"one deep of several", `<a><b own="1"/><b n="1" own="1"/></a>`, `<a><b/><b n="1"/></a>`, `<a><b/><b n="2"/></a>`, `<a><b own="1"/><b n="2" own="1"/></a>`},
		{"one more of several", `<a><e i="1" own="1"/><e i="3" own="1"/></a>`, `<a><e i="1"/><e i="3"/></a>`, `<a><e i="1"/><e i="2"/><e i="3"/></a>`, `<a><e i="1" own="1"/><e i="2"/><e i="3" own="1"/></a>`},
		{"an element that the order does not name", `<a><b/><z own="1"/></a>`, `<a><z/></a>`, `<a><z n="1"/></a>`, `<a><z n="1"/></a>`},
		{"an element taken whole", `<a><e own="1"><y/></e></a>`, `<a><e n="1"/></a>`, `<a><e n="2"/></a>`, `<a><e n="2"/></a>`},
		{"another element", `<g/>`, `<a/>`, `<a n="1"/>`, `<a n="1"/>`},
		{"a damaged element", `<a><b></a>`, `<a/>`, `<a n="1"/>`, `<a n="1"/>`},
	} {
		if got := string(Merge([]byte(tt.raw), []byte(tt.was), []byte(tt.is), order)); got != tt.want {
			t.Errorf("%s: merged into\n%s, want\n%s", tt.name, got, tt.want)
		}
	}
}
