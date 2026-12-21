package kells

import (
	"fmt"
	"io"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odp"
	"github.com/b0r1ssh/kells/internal/pptx"
)

// Presentation is a slide show: Odp or Pptx, which kells writes and reads,
// or Ppt, which it reads.
type Presentation struct {
	format     Format
	model      model.Presentation
	protection protection
}

// NewPresentation returns an empty presentation in format, Odp or Pptx. Its
// properties give the time it was created as its dates of creation and of
// modification, revision 1 and kells as its application.
func NewPresentation(format Format) (*Presentation, error) {
	if err := checkNew(format, presentation); err != nil {
		return nil, err
	}
	return &Presentation{format: format, model: model.Presentation{Meta: newMeta()}}, nil
}

// Format returns the format of the presentation, the one it was created in.
func (pres *Presentation) Format() Format { return pres.format }

// SetPassword sets the password that Save and Write encrypt the
// presentation with: a pptx file as AgileAES256 does, an odp file as
// ODFAES256GCM does, unless enc chooses another encryption for the format
// it is saved in; each encryption applies to the formats of its family. An
// empty password removes the protection. A presentation opened with its
// password keeps it until SetPassword changes it, and the encryption it
// was read with, unless enc chooses another.
func (pres *Presentation) SetPassword(password string, enc ...Encryption) {
	pres.protection.set(password, enc)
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
	return &Slide{model: s, pres: &pres.model}
}

// Slides returns the slides of the presentation, in order.
func (pres *Presentation) Slides() []*Slide {
	slides := make([]*Slide, len(pres.model.Slides))
	for i, s := range pres.model.Slides {
		slides[i] = &Slide{model: s, pres: &pres.model}
	}
	return slides
}

// SetProperties replaces the properties of the presentation by p, after
// checking them: a field left empty is cleared. To change one property,
// read them with Properties, change it, then set them back.
func (pres *Presentation) SetProperties(p Properties) error {
	return setProperties(&pres.model.Meta, p)
}

// Properties returns the properties of the presentation.
func (pres *Presentation) Properties() Properties { return propertiesOf(&pres.model.Meta) }

// SetCustomProperty sets the custom property name to value, which is a
// string, an integer, a float, a bool or a time.Time. A property of that
// name keeps its place; a new one goes after the others.
func (pres *Presentation) SetCustomProperty(name string, value any) error {
	return setCustom(&pres.model.Meta, name, value)
}

// DeleteCustomProperty removes the custom property name. It fails when the
// presentation has no custom property of that name.
func (pres *Presentation) DeleteCustomProperty(name string) error {
	return deleteCustom(&pres.model.Meta, name)
}

// CustomProperties returns the custom properties of the presentation, in their
// order. Integers come as int64, floats as float64.
func (pres *Presentation) CustomProperties() []CustomProperty { return customOf(&pres.model.Meta) }

// Touch records a save of the presentation by the person called by, as office
// suites do on each save: the date of modification becomes now, the
// revision goes up by one and, when by is not empty, by becomes the last
// author. Save does not call it.
func (pres *Presentation) Touch(by string) { touch(&pres.model.Meta, by) }

// Save writes the presentation to the file at path, in the format its
// extension names: .odp or .pptx. When that format is not the format of
// the presentation, Save converts the presentation; the presentation keeps its format.
// In a pptx file, linked pictures at a relative path point to the full path
// from the folder of the file, as PowerPoint finds them only so.
func (pres *Presentation) Save(path string) error {
	f, err := saveFormat(path, presentation)
	if err != nil {
		return err
	}
	dir := saveDir(path)
	if err := saveFile(path, func(w io.Writer) error {
		return pres.protection.write(w, f, func(w io.Writer) error { return writePresentation(w, &pres.model, f, dir) })
	}); err != nil {
		return fmt.Errorf("kells: saving %s: %w", path, err)
	}
	return nil
}

// Write writes the presentation to w, in its format. Not knowing where
// the file goes, it keeps relative links to pictures as they are, which
// PowerPoint does not find: save the file with Save, or link to full paths
// or URLs.
func (pres *Presentation) Write(w io.Writer) error {
	if err := pres.protection.write(w, pres.format, func(w io.Writer) error { return writePresentation(w, &pres.model, pres.format, "") }); err != nil {
		return fmt.Errorf("kells: %w", err)
	}
	return nil
}

// writePresentation writes m to w in f, a format kells writes presentations in.
func writePresentation(w io.Writer, m *model.Presentation, f Format, dir string) error {
	switch f {
	case Pptx:
		return pptx.Write(w, m, dir)
	case Odp:
		return odp.Write(w, m)
	}
	return fmt.Errorf("writing %v: %w", f, ErrUnsupported)
}
