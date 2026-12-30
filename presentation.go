package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Presentation is a slide show: Odp or Pptx, which kells writes and reads,
// or Ppt, which it reads.
type Presentation struct {
	file
	model *model.Presentation
}

// newPresentation returns the presentation of the model m, of a file in
// format saved again with the protection prot.
func newPresentation(format Format, m *model.Presentation, prot protection) *Presentation {
	return &Presentation{file: file{format: format, protection: prot, anyModel: m}, model: m}
}

// NewPresentation returns an empty presentation in format, Odp or Pptx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application.
func NewPresentation(format Format) (*Presentation, error) {
	if err := checkNew(format, presentation); err != nil {
		return nil, err
	}
	return newPresentation(format, &model.Presentation{File: model.File{Meta: newMeta()}}, protection{}), nil
}

// SetSlideSize sets the size of every slide of the presentation, from 1
// to 56 inches each way, as PowerPoint allows, such as kells.Cm(25.4) by
// kells.Cm(19.05) for 4:3. A new presentation has slides of 16:9, 33.867
// by 19.05 cm. The shapes keep their position and their size.
func (pres *Presentation) SetSlideSize(width, height Length) error {
	for _, l := range []Length{width, height} {
		if l < Inch(1) || l > Inch(56) {
			return fmt.Errorf("kells: slide size %v by %v out of the range of 1 to 56 inches", width, height)
		}
	}
	pres.model.SlideWidth, pres.model.SlideHeight = int64(width), int64(height)
	return nil
}

// SlideSize returns the width and the height of the slides of the
// presentation.
func (pres *Presentation) SlideSize() (width, height Length) {
	w, h := pres.model.SlideSize()
	return Length(w), Length(h)
}

// AddSlide adds a blank slide at the end of the presentation.
func (pres *Presentation) AddSlide() *Slide {
	s := &model.Slide{}
	pres.model.Slides = append(pres.model.Slides, s)
	return &Slide{model: s, pres: pres.model}
}

// Slides returns the slides of the presentation, in order.
func (pres *Presentation) Slides() []*Slide {
	slides := make([]*Slide, len(pres.model.Slides))
	for i, s := range pres.model.Slides {
		slides[i] = &Slide{model: s, pres: pres.model}
	}
	return slides
}
