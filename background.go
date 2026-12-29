package kells

import "github.com/b0r1ssh/kells/internal/model"

// SetBackgroundColor fills the background of the slide, of the layout or of the
// master with c, in place of the one it has, or takes: a slide takes that of its
// layout, a layout that of its master, and a master the color Background1 of its theme,
// white at first.
func (pg page) SetBackgroundColor(c Color) { pg.themed().setFillColor(pg.background(), c) }

// BackgroundColor returns the color of the background, the first of a gradient,
// the foreground of a pattern, and false when it is a picture, or is taken as
// SetBackgroundColor says.
func (pg page) BackgroundColor() (Color, bool) { return fillColorOf(pg.background()) }

// SetBackgroundGradient fills the background with g, as SetBackgroundColor fills it
// with a color. It fails as Shape.SetGradient does.
func (pg page) SetBackgroundGradient(g Gradient) error {
	return pg.themed().setGradient(pg.background(), g)
}

// BackgroundGradient returns the gradient of the background, and false when it has
// none of its own.
func (pg page) BackgroundGradient() (Gradient, bool) { return gradientOf(pg.background()) }

// SetBackgroundPattern fills the background with the pattern p, its pixels in
// foreground over background, as SetBackgroundColor fills it with a color. It fails
// for a pattern kells does not know.
func (pg page) SetBackgroundPattern(p Pattern, foreground, background Color) error {
	return pg.themed().setPattern(pg.background(), p, foreground, background)
}

// BackgroundPattern returns the pattern of the background, its foreground and its
// background colors, and false when it has none of its own.
func (pg page) BackgroundPattern() (p Pattern, foreground, background Color, ok bool) {
	return patternOf(pg.background())
}

// SetBackgroundPicture fills the background with picture, a PNG, JPEG, GIF, TIFF,
// BMP, WebP, EMF, WMF or PICT, stretched over the slide, or tiled at its own size
// from the top left corner, as SetBackgroundColor fills it with a color. It fails for
// data that is no such picture.
func (pg page) SetBackgroundPicture(picture []byte, tiled bool) error {
	return setFillPicture(pg.background(), picture, tiled)
}

// BackgroundPicture returns the picture of the background, whether it is tiled, and
// false when it has none of its own.
func (pg page) BackgroundPicture() (picture []byte, tiled, ok bool) {
	return fillPictureOf(pg.background())
}

// RemoveBackground removes the background: the slide or the layout then takes that
// of what it follows, and a master that of its theme, as SetBackgroundColor says.
func (pg page) RemoveBackground() { *pg.background() = model.Filling{} }
