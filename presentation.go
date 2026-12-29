package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Presentation is a slide show: Odp or Pptx, which kells writes and reads,
// or Ppt, which it reads.
type Presentation struct {
	file[*model.Presentation]
}

// NewPresentation returns an empty presentation in format, Odp or Pptx, of one
// master, whose layouts are of every kind but OtherLayout. Its properties give the
// time it was created as its dates of creation and of modification, revision 1 and
// kells as its application.
func NewPresentation(format Format) (*Presentation, error) {
	if err := checkNew(format, presentation); err != nil {
		return nil, err
	}
	m := &model.Presentation{File: model.File{Meta: newMeta()}}
	m.Complete()
	return &Presentation{file[*model.Presentation]{format: format, formats: presentationFormats, model: m}}, nil
}

// SetSlideSize sets the size of every slide of the presentation, from 1
// to 56 inches each way, as PowerPoint allows, such as kells.Cm(25.4) by
// kells.Cm(19.05) for 4:3. A new presentation has slides of 16:9, 33.867
// by 19.05 cm. The shapes of the slides keep their position and their size, but the
// placeholders that take them from their layout: those of the masters and of their
// layouts are scaled with the slides.
func (pres *Presentation) SetSlideSize(width, height Length) error {
	for _, l := range []Length{width, height} {
		if l < Inch(1) || l > Inch(56) {
			return fmt.Errorf("kells: slide size %v by %v out of the range of 1 to 56 inches", width, height)
		}
	}
	pres.model.Resize(int64(width), int64(height))
	return nil
}

// SlideSize returns the width and the height of the slides of the
// presentation.
func (pres *Presentation) SlideSize() (width, height Length) {
	w, h := pres.model.SlideSize()
	return Length(w), Length(h)
}

// AddSlide adds a blank slide at the end of the presentation: of the blank layout of
// its first master, which gets one when it has none.
func (pres *Presentation) AddSlide() *Slide {
	return addSlide(pres.model, pres.model.Layout(model.BlankLayout))
}

// addSlide adds a slide of layout l at the end of pres.
func addSlide(pres *model.Presentation, l *model.Layout) *Slide {
	s := l.NewSlide()
	pres.Slides = append(pres.Slides, s)
	return wrapSlide(s, pres)
}

// Slides returns the slides of the presentation, in order.
func (pres *Presentation) Slides() []*Slide {
	slides := make([]*Slide, len(pres.model.Slides))
	for i, s := range pres.model.Slides {
		slides[i] = wrapSlide(s, pres.model)
	}
	return slides
}
