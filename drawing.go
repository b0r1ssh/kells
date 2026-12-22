package kells

import (
	"fmt"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
)

// Wrap is how the text of a document flows around a drawing, such as a
// picture.
type Wrap int

// The wraps. A drawing WrapInline sits in the line of the text; the others
// float, anchored to their paragraph at the position of their frame: X
// from the left margin, Y from the top of the paragraph.
const (
	WrapInline    Wrap = iota // in the line of the text, as a character
	WrapSquare                // the text on both sides of its frame
	WrapTopBottom             // the text above and below it, none beside
	WrapInFront               // over the text, which ignores it
	WrapBehind                // under the text, which ignores it
)

// String returns the name of the wrap, such as "WrapSquare".
func (w Wrap) String() string {
	names := [...]string{"WrapInline", "WrapSquare", "WrapTopBottom", "WrapInFront", "WrapBehind"}
	if w >= 0 && int(w) < len(names) {
		return names[w]
	}
	return "Wrap(" + strconv.Itoa(int(w)) + ")"
}

// addDrawing adds sh at the end of the paragraph, in place of text.
func (p *Paragraph) addDrawing(sh *model.Shape) (*Shape, error) {
	if p.doc == nil {
		return nil, fmt.Errorf("kells: a picture in the paragraph of a slide: use Slide.AddPicture")
	}
	p.model.Runs = append(p.model.Runs, model.Run{Shape: sh})
	return &Shape{model: sh, doc: p.doc}, nil
}

// AddPicture adds a picture, PNG, JPEG, GIF, TIFF, BMP or WebP, at the end
// of the paragraph, in the line of its text, of the size of frame: of the
// size of the picture, 96 pixels an inch, when frame has neither width nor
// height, and in proportion when it has one. SetWrap makes it float at the
// position of frame. It fails in the paragraphs of slides, which take
// Slide.AddPicture.
func (p *Paragraph) AddPicture(frame Rect, picture []byte) (*Shape, error) {
	pic, err := decodePicture(picture)
	if err != nil {
		return nil, err
	}
	return p.addDrawing(&model.Shape{Kind: model.PictureShape, Frame: modelRect(pictureFrame(frame, pic)), Picture: pic})
}

// AddLinkedPicture adds a picture kept out of the file, at target, a URL
// or a path, relative to the file or full, at the end of the paragraph, in
// the line of its text, of the size of frame. Office suites show it when
// they find it; Word only by a full path, which Save writes. It fails for an empty target, a frame without width or height, and
// in the paragraphs of slides.
func (p *Paragraph) AddLinkedPicture(frame Rect, target string) (*Shape, error) {
	if err := checkTarget(target); err != nil {
		return nil, err
	}
	if frame.Width <= 0 || frame.Height <= 0 {
		return nil, fmt.Errorf("kells: linked picture %q without width or height", target)
	}
	return p.addDrawing(&model.Shape{Kind: model.PictureShape, Frame: modelRect(frame), PictureLink: target})
}

// Shapes returns the drawings of the paragraph, such as its pictures, in
// order.
func (p *Paragraph) Shapes() []*Shape {
	var shapes []*Shape
	for _, r := range p.model.Runs {
		if r.Shape != nil {
			shapes = append(shapes, &Shape{model: r.Shape, doc: p.doc})
		}
	}
	return shapes
}

// SetWrap sets how the text flows around a drawing of a document: in the
// line of the text with WrapInline, or floating, anchored to its
// paragraph at the position of its frame, X from the left margin and Y
// from the top of the paragraph. It fails for the shapes of slides and
// unknown wraps.
func (sh *Shape) SetWrap(w Wrap) error {
	if sh.doc == nil {
		return fmt.Errorf("kells: a wrap for the %v of a slide, where no text flows", sh.Kind())
	}
	if w < WrapInline || w > WrapBehind {
		return fmt.Errorf("kells: unknown wrap %d", w)
	}
	sh.model.Wrap = model.Wrap(w)
	return nil
}

// Wrap returns how the text flows around a drawing of a document,
// WrapInline for one in the line of the text and for the shapes of slides.
func (sh *Shape) Wrap() Wrap { return Wrap(sh.model.Wrap) }
