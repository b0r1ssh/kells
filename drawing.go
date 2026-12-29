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
	WrapTight                 // the text along its outline
	WrapThrough               // the text along its outline and in its hollows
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
	names := [...]string{"WrapInline", "WrapSquare", "WrapTopBottom", "WrapInFront", "WrapBehind", "WrapTight", "WrapThrough"}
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
	p.model.Runs = append(p.model.Runs, &model.Run{Shape: sh})
	return p.drawing(sh), nil
}

// drawing returns sh, a drawing of the text of the paragraph.
func (p *Paragraph) drawing(sh *model.Shape) *Shape {
	doc := p.doc
	if p.shape != nil {
		doc = p.shape.doc // a text box is a drawing of the document too
	}
	return &Shape{themed: p.themed, model: sh, doc: doc}
}

// AddPicture adds a picture, PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or
// PICT, at the end of the paragraph, in the line of its text, of the size
// of frame: of the size of the picture, 96 pixels an inch, when frame has
// neither width nor height, and in proportion when it has one. SetWrap
// makes it float at the position of frame. It fails in the paragraphs of
// slides, which take Slide.AddPicture.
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
// in front of its text, anchored to the paragraph at the position of frame:
// a rectangle, an ellipse or another shape of a preset geometry, filled in the
// first accent color of the theme, blue at first, with a darker outline as Word
// makes them, their text white and centered; a text box, in the first
// background color of the theme, white at first, with a black outline; or a
// line across frame, from its top left to its bottom right. A kind kells does
// not know adds a rectangle, as do Picture and TableFrame, which AddPicture and
// Document.AddTable add. SetWrap and SetAnchor place it otherwise. It fails in
// the paragraphs of slides and of shapes.
func (p *Paragraph) AddShape(kind ShapeKind, frame Rect) (*Shape, error) {
	sh := newDrawing(kind, frame, p.theme())
	sh.Wrap = model.WrapInFront
	return p.addDrawing(sh)
}

// newDrawing returns a shape of kind in frame, as the documents and the sheets
// of theme get it: as newShape does, but for the look of text boxes.
func newDrawing(kind ShapeKind, frame Rect, theme *model.Theme) *model.Shape {
	sh := newShape(kind, frame, theme)
	if sh.Kind == model.TextBoxShape {
		sh.Fill, sh.HasFill = theme.At(model.Background1), true
		sh.Line, sh.LineWidth, sh.HasLine = 0, int64(Pt(0.5)), true
	}
	return sh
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
			shapes = append(shapes, p.drawing(r.Shape))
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
	if w < WrapInline || w > WrapThrough {
		return fmt.Errorf("kells: unknown wrap %d", w)
	}
	sh.model.Wrap = model.Wrap(w)
	return nil
}

// Wrap returns how the text flows around a drawing of a document,
// WrapInline for one in the line of the text and for the shapes of slides.
func (sh *Shape) Wrap() Wrap { return Wrap(sh.model.Wrap) }

// SetAnchor sets what a floating drawing of a document is placed from both
// ways, at the position of its frame or as SetPosition aligns it: its
// paragraph, X from the left margin and Y from the top of the paragraph,
// or the page, from its edges. A drawing in the line of the text keeps it
// for when SetWrap makes it float. It fails for the shapes of slides,
// sheets and groups, and for unknown anchors.
func (sh *Shape) SetAnchor(a Anchor) error {
	if sh.doc == nil || sh.group != nil {
		return fmt.Errorf("kells: an anchor for the %v of a slide, a sheet or a group, placed by SetFrame or SetCells", sh.Kind())
	}
	if a < AnchorParagraph || a > AnchorPage {
		return fmt.Errorf("kells: unknown anchor %d", a)
	}
	from := model.FromText
	if a == AnchorPage {
		from = model.FromPage
	}
	sh.model.Across.From, sh.model.Down.From = from, from
	return nil
}

// Anchor returns what a floating drawing of a document is placed from:
// AnchorPage when it is the page both ways, else AnchorParagraph, as for
// the shapes of slides; Position says more.
func (sh *Shape) Anchor() Anchor {
	if model.OnPage(sh.model) {
		return AnchorPage
	}
	return AnchorParagraph
}

// PositionFrom is what a floating drawing of a document is placed from
// along one axis.
type PositionFrom int

// What drawings are placed from.
const (
	FromText        PositionFrom = iota // the column of the text across, the paragraph down
	FromMargin                          // the margins of the page
	FromPage                            // the edges of the page
	FromCharacter                       // the character the drawing is anchored to across, its line down
	FromStartMargin                     // the left margin across, the top margin down
	FromEndMargin                       // the right margin across, the bottom margin down
)

// PositionAlignment is how a floating drawing of a document is placed
// along one axis.
type PositionAlignment int

// How drawings are placed.
const (
	AtOffset        PositionAlignment = iota // at the position of its frame, X across and Y down
	PositionStart                            // at the left, or the top
	PositionCenter                           // in the middle
	PositionEnd                              // at the right, or the bottom
	PositionInside                           // on the side of the binding, which pages facing each other swap
	PositionOutside                          // on the other side
)

// Position is where a floating drawing of a document is placed along one
// axis: from what, and how.
type Position struct {
	From  PositionFrom
	Align PositionAlignment
}

// SetPosition sets where a floating drawing of a document is placed,
// across and down: from what, at the position of its frame or aligned. A
// drawing in the line of the text keeps it for when SetWrap makes it
// float. It fails for the shapes of slides, sheets and groups, and for
// positions kells does not know.
func (sh *Shape) SetPosition(across, down Position) error {
	if sh.doc == nil || sh.group != nil {
		return fmt.Errorf("kells: a position for the %v of a slide, a sheet or a group, placed by SetFrame or SetCells", sh.Kind())
	}
	for _, p := range []Position{across, down} {
		if p.From < FromText || p.From > FromEndMargin || p.Align < AtOffset || p.Align > PositionOutside {
			return fmt.Errorf("kells: unknown position %+v", p)
		}
	}
	sh.model.Across = model.Placement{From: model.PlaceFrom(across.From), Align: model.PlaceAlign(across.Align)}
	sh.model.Down = model.Placement{From: model.PlaceFrom(down.From), Align: model.PlaceAlign(down.Align)}
	return nil
}

// Position returns where a floating drawing of a document is placed,
// across and down.
func (sh *Shape) Position() (across, down Position) {
	a, d := sh.model.Across, sh.model.Down
	return Position{PositionFrom(a.From), PositionAlignment(a.Align)}, Position{PositionFrom(d.From), PositionAlignment(d.Align)}
}
