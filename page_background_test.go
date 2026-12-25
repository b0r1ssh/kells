package kells

import (
	"bytes"
	"reflect"
	"testing"
)

// TestPageBackgrounds writes and reads the backgrounds of the pages of
// documents: a color, a linear gradient of three stops, one from a focus,
// a pattern, and a picture tiled and stretched. Word's VML draws a
// gradient from a focus in rectangles.
func TestPageBackgrounds(t *testing.T) {
	t.Parallel()

	pic := testPNG(t, 16, 8)
	linear := Gradient{Angle: 90, Stops: []GradientStop{{0, RGB(0x1F, 0x4E, 0x79), 0}, {0.5, RGB(0xFF, 0xFF, 0xFF), 0}, {1, RGB(0xC5, 0x5A, 0x11), 0}}}
	focus := Gradient{Kind: RectangularGradient, FocusX: 0.5, FocusY: 0.5, Stops: []GradientStop{{0, RGB(0xFF, 0xFF, 0xFF), 0}, {1, RGB(0x70, 0x30, 0xA0), 0}}}
	for _, format := range []Format{Docx, Odt} {
		cases := []struct {
			set   func(d *Document) error
			check func(d *Document) bool
		}{
			{func(d *Document) error { d.SetBackgroundColor(RGB(0xE2, 0xF0, 0xD9)); return nil },
				func(d *Document) bool { c, ok := d.BackgroundColor(); return ok && c == RGB(0xE2, 0xF0, 0xD9) }},
			{func(d *Document) error { return d.SetBackgroundGradient(linear) },
				func(d *Document) bool { g, ok := d.BackgroundGradient(); return ok && reflect.DeepEqual(g, linear) }},
			{func(d *Document) error { return d.SetBackgroundGradient(focus) },
				func(d *Document) bool { g, ok := d.BackgroundGradient(); return ok && reflect.DeepEqual(g, focus) }},
			{func(d *Document) error {
				return d.SetBackgroundPattern(LargeGridPattern, RGB(0xBF, 0xBF, 0xBF), RGB(0xFF, 0xFF, 0xFF))
			},
				func(d *Document) bool {
					p, fg, bg, ok := d.BackgroundPattern()
					return ok && p == LargeGridPattern && fg == RGB(0xBF, 0xBF, 0xBF) && bg == RGB(0xFF, 0xFF, 0xFF)
				}},
			{func(d *Document) error { return d.SetBackgroundPicture(pic, true) },
				func(d *Document) bool {
					got, tiled, ok := d.BackgroundPicture()
					return ok && tiled && bytes.Equal(got, pic)
				}},
			{func(d *Document) error { return d.SetBackgroundPicture(pic, false) },
				func(d *Document) bool {
					got, tiled, ok := d.BackgroundPicture()
					return ok && !tiled && bytes.Equal(got, pic)
				}},
			{func(d *Document) error { return nil },
				func(d *Document) bool {
					_, ok := d.BackgroundColor()
					_, _, pic := d.BackgroundPicture()
					return !ok && !pic
				}},
		}
		for i, c := range cases {
			doc, _ := NewDocument(format)
			doc.AddParagraph("page")
			check(t, c.set(doc))
			if read := reread(t, doc); !c.check(read) {
				t.Errorf("%v: background %d not read back", format, i)
			}
		}
	}
	doc, _ := NewDocument(Docx)
	if err := doc.SetBackgroundPattern(Pattern(-2), RGB(0, 0, 0), RGB(0, 0, 0)); err == nil {
		t.Error("an unknown pattern set")
	}
	doc.SetBackgroundColor(RGB(1, 1, 1))
	doc.RemoveBackground()
	if _, ok := doc.BackgroundColor(); ok {
		t.Error("a background after its removal")
	}
}
