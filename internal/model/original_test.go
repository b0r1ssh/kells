package model

import "testing"

func TestOriginal(t *testing.T) {
	t.Parallel()

	o := &Original{Format: "f", Links: []OriginalLink{
		{ID: "1", Kind: "place", Target: "#A1"}, {ID: "2", Kind: "site", Target: "theme.xml", External: true}, {ID: "3", Kind: "theme", Target: "theme.xml"},
	}}
	var none *Original
	if o.Of("f") != o || o.Of("g") != nil || none.Of("f") != nil {
		t.Error("Of gives what another format kept")
	}
	if l, ok := o.Link("theme.xml"); !ok || l.ID != "3" {
		t.Errorf("the link to the theme is %+v, %v", l, ok)
	}
	if _, ok := o.Link("#A1"); ok {
		t.Error("a place in the content is taken for a part")
	}
	for _, c := range []struct {
		l    OriginalLink
		part bool
	}{{OriginalLink{Target: "a.xml"}, true}, {OriginalLink{Target: "#A1"}, false}, {OriginalLink{Target: "https://x", External: true}, false}} {
		if c.l.ToPart() != c.part {
			t.Errorf("%+v: ToPart() = %v", c.l, !c.part)
		}
	}
}
