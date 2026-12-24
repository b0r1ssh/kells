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
// float at the position of their frame, from their anchor: see SetAnchor.
const (
	WrapInline    Wrap = iota // in the line of the text, as a character
	WrapSquare                // the text on both sides of its frame
	WrapTopBottom             // the text above and below it, none beside
	WrapInFront               // over the text, which ignores it
	WrapBehind                // under the text, which ignores it
)

// Anchor is what a floating drawing of a document is placed from.
type Anchor int

// The anchors.
const (
	AnchorParagraph Anchor = iota // X from the left margin, Y from the top of its paragraph
	AnchorPage                    // X from the left edge of the page, Y from its top edge
)

// String returns the name of the anchor, such as "AnchorPage".
func (a Anchor) String() string {
	names := [...]string{"AnchorParagraph", "AnchorPage"}
	if a >= 0 && int(a) < len(names) {
		return names[a]
	}
	return "Anchor(" + strconv.Itoa(int(a)) + ")"
}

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
		return nil, fmt.Errorf("kells: a %v in the paragraph of a slide or a shape: add it to the slide", (&Shape{model: sh}).Kind())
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

// AddShape adds a shape of kind kind at the end of the paragraph, floating
// in front of its text, anchored to the paragraph at the position of
// frame: a rectangle or an ellipse, filled in blue with a darker outline
// as Word makes them, their text white and centered; a text box, white
// with a black outline; or a line across frame, from its top left to its
// bottom right. A kind kells does not know adds a rectangle, as do Picture
// and TableFrame, which AddPicture and Document.AddTable add. SetWrap and
// SetAnchor place it otherwise. It fails in the paragraphs of slides and
// of shapes.
func (p *Paragraph) AddShape(kind ShapeKind, frame Rect) (*Shape, error) {
	sh := newShape(kind, frame)
	if sh.Kind == model.TextBoxShape {
		sh.Fill, sh.HasFill = 0xFFFFFF, true
		sh.Line, sh.LineWidth, sh.HasLine = 0, int64(Pt(0.5)), true
	}
	sh.Wrap = model.WrapInFront
	return p.addDrawing(sh)
}

// AddLine adds a straight line from start to end at the end of the
// paragraph, floating in front of its text, as AddShape adds it.
func (p *Paragraph) AddLine(start, end Point) (*Shape, error) {
	sh, err := p.AddShape(Line, Rect{})
	if err == nil {
		sh.setEndpoints(start, end)
	}
	return sh, err
}

// AddTextBox adds a text box of frame holding text, one paragraph per
// line, at the end of the paragraph, floating in front of its text, as
// AddShape adds it.
func (p *Paragraph) AddTextBox(frame Rect, text string) (*Shape, error) {
	sh, err := p.AddShape(TextBox, frame)
	if err == nil {
		sh.model.Paragraphs = textLines(text)
	}
	return sh, err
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
// line of the text with WrapInline, or floating at the position of its
// frame, from its anchor: see SetAnchor. It fails for the shapes of slides
// and unknown wraps.
func (sh *Shape) SetWrap(w Wrap) error {
	if sh.doc == nil || sh.group != nil {
		return fmt.Errorf("kells: a wrap for the %v of a slide, a sheet or a group, where no text flows", sh.Kind())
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

// SetAnchor sets what a floating drawing of a document is placed from, at
// the position of its frame: its paragraph, X from the left margin and Y
// from the top of the paragraph, or the page, from its edges. A drawing in
// the line of the text keeps it for when SetWrap makes it float. It fails
// for the shapes of slides and unknown anchors.
func (sh *Shape) SetAnchor(a Anchor) error {
	if sh.doc == nil || sh.group != nil {
		return fmt.Errorf("kells: an anchor for the %v of a slide, a sheet or a group, placed by SetFrame or SetCells", sh.Kind())
	}
	if a < AnchorParagraph || a > AnchorPage {
		return fmt.Errorf("kells: unknown anchor %d", a)
	}
	sh.model.Anchor = model.Anchor(a)
	return nil
}

// Anchor returns what a floating drawing of a document is placed from,
// AnchorParagraph for the shapes of slides.
func (sh *Shape) Anchor() Anchor { return Anchor(sh.model.Anchor) }
