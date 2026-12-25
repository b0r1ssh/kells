package kells

import (
	"bytes"
	"reflect"
	"testing"
)

// TestSlideBackgrounds writes and reads the backgrounds of slides: a
// gradient, a pattern, a picture tiled and stretched, and a color.
func TestSlideBackgrounds(t *testing.T) {
	t.Parallel()

	pic := testPNG(t, 16, 8)
	gradient := Gradient{Kind: RadialGradient, FocusX: 0.5, FocusY: 0.5,
		Stops: []GradientStop{{0, RGB(0xFF, 0xFF, 0xFF), 0}, {1, RGB(0x1F, 0x4E, 0x79), 0}}}
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		check(t, pres.AddSlide().SetBackgroundGradient(gradient))
		check(t, pres.AddSlide().SetBackgroundPattern(DottedDiamondPattern, RGB(0x70, 0x30, 0xA0), RGB(0xFF, 0xFF, 0xFF)))
		check(t, pres.AddSlide().SetBackgroundPicture(pic, true))
		check(t, pres.AddSlide().SetBackgroundPicture(pic, false))
		pres.AddSlide().SetBackgroundColor(RGB(0xDD, 0xEB, 0xF7))
		pres.AddSlide()
		s := rereadPresentation(t, pres).Slides()
		if g, ok := s[0].BackgroundGradient(); !ok || !reflect.DeepEqual(g, gradient) {
			t.Errorf("%v: gradient %+v", format, g)
		}
		if p, fg, bg, ok := s[1].BackgroundPattern(); !ok || p != DottedDiamondPattern || fg != RGB(0x70, 0x30, 0xA0) || bg != RGB(0xFF, 0xFF, 0xFF) {
			t.Errorf("%v: pattern %v %v %v", format, p, fg, bg)
		}
		for i, tiled := range []bool{true, false} {
			if got, gotTiled, ok := s[2+i].BackgroundPicture(); !ok || !bytes.Equal(got, pic) || gotTiled != tiled {
				t.Errorf("%v: slide %d picture of %d bytes, tiled %v", format, 3+i, len(got), gotTiled)
			}
		}
		if c, ok := s[4].BackgroundColor(); !ok || c != RGB(0xDD, 0xEB, 0xF7) {
			t.Errorf("%v: color %v", format, c)
		}
		if _, ok := s[5].BackgroundColor(); ok {
			t.Errorf("%v: a background of its own", format)
		}
		if _, _, ok := s[5].BackgroundPicture(); ok {
			t.Errorf("%v: a picture of its own", format)
		}
	}
	// A slide takes one background at a time; an unknown pattern is none.
	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	check(t, s.SetBackgroundGradient(gradient))
	s.SetBackgroundColor(RGB(1, 2, 3))
	if _, ok := s.BackgroundGradient(); ok {
		t.Error("a gradient after a color")
	}
	if err := s.SetBackgroundPattern(Pattern(99), RGB(0, 0, 0), RGB(0, 0, 0)); err == nil {
		t.Error("an unknown pattern set")
	}
	if err := s.SetBackgroundGradient(Gradient{}); err == nil {
		t.Error("a gradient of no stops set")
	}
	s.RemoveBackground()
	if _, ok := s.BackgroundColor(); ok {
		t.Error("a background after its removal")
	}
}
