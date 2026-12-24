package ppt

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// interactive returns the ClientData of a click of the action, the
// hyperlink id and the jump of an InteractiveInfoAtom, and of the records
// given.
func interactive(action byte, link uint32, jump byte, recs ...[]byte) []byte {
	atom := rec(rtInteractiveInfoAtom, 0, le32(0, link), []byte{action, 0, jump, 0, 0, 0, 0, 0})
	return rec(0xF011, 0, rec(rtInteractiveInfo, 0, append([][]byte{atom}, recs...)...))
}

// exHyperlink returns an external hyperlink of id, of its target and its
// place, either empty for none.
func exHyperlink(id uint32, target, place string) []byte {
	recs := [][]byte{rec(rtExternalHyperlinkAtom, 0, le32(id))}
	if target != "" {
		recs = append(recs, rec(rtCString, 1, utf16le(target)))
	}
	if place != "" {
		recs = append(recs, rec(rtCString, 3, utf16le(place)))
	}
	return rec(rtExternalHyperlink, 0, recs...)
}

// TestReadActions reads what a click on shapes does: open a link, go to a
// slide by its id, go to the next slide, run a program, and a macro, which
// kells leaves out; and a group of a link.
func TestReadActions(t *testing.T) {
	t.Parallel()

	links := rec(rtExternalObjectList, 0, exHyperlink(1, "https://example.com/", ""), exHyperlink(2, "", "257,2,Second"))
	doc := document(4320, 1, slideListOf(0, persistAtom(2, 256), persistAtom(3, 257)), links)
	box := func(i int16, data []byte) []byte { return shape(1, 0, anchor(100*i, 0, 100*i+50, 50), data) }
	first := slide(0, 0, drawing(
		box(0, interactive(iiHyperlink, 1, 0)),
		box(1, interactive(iiHyperlink, 2, 0)),
		box(2, interactive(iiJump, 0, 1)),
		box(3, interactive(iiRunProgram, 0, 0, rec(rtCString, 2, utf16le("calc.exe")))),
		box(4, interactive(1, 0, 0, rec(rtCString, 2, utf16le("Macro1")))),
		group([4]int32{0, 0, 10, 10}, append(anchor(0, 100, 50, 150), interactive(iiJump, 0, 6)...),
			shape(1, 0, childAnchor(0, 0, 10, 10))),
	))
	p, _, err := readWith(compound(t, builtFile(doc, [][]byte{first, slide(0, 0, drawing())}, nil)), "")
	if err != nil {
		t.Fatal(err)
	}
	got := p.Slides[0].Shapes
	want := []model.Action{
		{Kind: model.LinkAction, Target: "https://example.com/"},
		{Kind: model.SlideAction, Slide: p.Slides[1]},
		{Kind: model.NextSlideAction},
		{Kind: model.ProgramAction, Target: "calc.exe"},
		{},
		{Kind: model.EndShowAction},
	}
	if len(got) != len(want) {
		t.Fatalf("%d shapes", len(got))
	}
	for i, w := range want {
		if got[i].Action != w {
			t.Errorf("shape %d does %+v, want %+v", i, got[i].Action, w)
		}
	}
}
