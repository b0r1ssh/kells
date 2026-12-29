package kells

import "github.com/b0r1ssh/kells/internal/model"

// SetBackgroundColor fills every page of the document with c, behind the
// text, in place of the background it has.
func (d *Document) SetBackgroundColor(c Color) { d.themed().setFillColor(&d.model.Background, c) }

// BackgroundColor returns the color of the background of the pages, the
// first of a gradient, the foreground of a pattern, and false when they
// have none or a picture.
func (d *Document) BackgroundColor() (Color, bool) { return fillColorOf(&d.model.Background) }

// SetBackgroundGradient fills every page of the document with g, behind
// the text, in place of the background it has. It fails as
// Shape.SetGradient does.
func (d *Document) SetBackgroundGradient(g Gradient) error {
	return d.themed().setGradient(&d.model.Background, g)
}

// BackgroundGradient returns the gradient of the background of the pages,
// and false when they have none.
func (d *Document) BackgroundGradient() (Gradient, bool) { return gradientOf(&d.model.Background) }

// SetBackgroundPattern fills every page of the document with the pattern
// p, its pixels in foreground over background, behind the text, in place
// of the background it has. It fails for a pattern kells does not know.
func (d *Document) SetBackgroundPattern(p Pattern, foreground, background Color) error {
	return d.themed().setPattern(&d.model.Background, p, foreground, background)
}

// BackgroundPattern returns the pattern of the background of the pages,
// its foreground and its background colors, and false when they have
// none.
func (d *Document) BackgroundPattern() (p Pattern, foreground, background Color, ok bool) {
	return patternOf(&d.model.Background)
}

// SetBackgroundPicture fills every page of the document with picture, a
// PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT, stretched over the
// page, or tiled at its own size from its top left corner, behind the
// text, in place of the background it has. It fails for data that is no
// such picture.
func (d *Document) SetBackgroundPicture(picture []byte, tiled bool) error {
	return setFillPicture(&d.model.Background, picture, tiled)
}

// BackgroundPicture returns the picture of the background of the pages,
// whether it is tiled, and false when they have none.
func (d *Document) BackgroundPicture() (picture []byte, tiled, ok bool) {
	return fillPictureOf(&d.model.Background)
}

// RemoveBackground leaves the pages of the document without background:
// white.
func (d *Document) RemoveBackground() { d.model.Background = model.Filling{} }
