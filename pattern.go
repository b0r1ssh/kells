package kells

import (
	"bytes"
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// Pattern is a preset pattern of Office: a tile of 8 by 8 pixels repeated
// over the shape, its pixels drawn in a foreground color over a
// background.
type Pattern int

// The patterns, which Office shows but the plain horizontal, vertical and
// diagonal lines, the cross and the diagonal cross, of older versions.
const (
	Percent5Pattern Pattern = iota
	Percent10Pattern
	Percent20Pattern
	Percent25Pattern
	Percent30Pattern
	Percent40Pattern
	Percent50Pattern
	Percent60Pattern
	Percent70Pattern
	Percent75Pattern
	Percent80Pattern
	Percent90Pattern
	HorizontalPattern
	VerticalPattern
	LightHorizontalPattern
	LightVerticalPattern
	DarkHorizontalPattern
	DarkVerticalPattern
	NarrowHorizontalPattern
	NarrowVerticalPattern
	DashedHorizontalPattern
	DashedVerticalPattern
	CrossPattern
	DownwardDiagonalPattern
	UpwardDiagonalPattern
	LightDownwardDiagonalPattern
	LightUpwardDiagonalPattern
	DarkDownwardDiagonalPattern
	DarkUpwardDiagonalPattern
	WideDownwardDiagonalPattern
	WideUpwardDiagonalPattern
	DashedDownwardDiagonalPattern
	DashedUpwardDiagonalPattern
	DiagonalCrossPattern
	SmallCheckerBoardPattern
	LargeCheckerBoardPattern
	SmallGridPattern
	LargeGridPattern
	DottedGridPattern
	SmallConfettiPattern
	LargeConfettiPattern
	HorizontalBrickPattern
	DiagonalBrickPattern
	SolidDiamondPattern
	OutlinedDiamondPattern
	DottedDiamondPattern
	PlaidPattern
	SpherePattern
	WeavePattern
	DivotPattern
	ShinglePattern
	WavePattern
	TrellisPattern
	ZigZagPattern
)

// String returns the name Office shows of the pattern: "5%", "Light
// horizontal"...
func (p Pattern) String() string { return model.Pattern(p).String() }

// filled fails for a line, a group or a table, which have no fill.
func (sh *Shape) filled(what string) error {
	switch sh.model.Kind {
	case model.LineShape, model.GroupShape, model.TableShape:
		return fmt.Errorf("kells: %s for a %v, which has no fill", what, sh.Kind())
	}
	return nil
}

// SetPattern fills the shape with the pattern p, its pixels in foreground
// over background, in place of another fill. It fails for a pattern kells
// does not know, and for a line, a group or a table.
func (sh *Shape) SetPattern(p Pattern, foreground, background Color) error {
	if err := sh.filled("a pattern"); err != nil {
		return err
	}
	return sh.refill(func(f *model.Filling) error { return sh.setPattern(f, p, foreground, background) })
}

// setPattern fills f with the pattern p in place of another fill, of the
// transparency it had. It fails for a pattern kells does not know.
func (t themed) setPattern(f *model.Filling, p Pattern, foreground, background Color) error {
	if p < Percent5Pattern || p > ZigZagPattern {
		return fmt.Errorf("kells: unknown pattern %d", p)
	}
	pf := &model.PatternFill{Pattern: model.Pattern(p), Foreground: t.own(foreground), Background: t.own(background)}
	*f = model.Filling{HasFill: true, Fill: pf.Foreground, Pattern: pf, FillTransparency: f.FillTransparency}
	return nil
}

// Pattern returns the pattern the shape is filled with, its foreground and
// its background colors, and false when it has none.
func (sh *Shape) Pattern() (p Pattern, foreground, background Color, ok bool) {
	return patternOf(&sh.shown().Filling)
}

// patternOf returns the pattern that fills f, and false for none.
func patternOf(f *model.Filling) (p Pattern, foreground, background Color, ok bool) {
	m := f.Pattern
	if m == nil || !f.HasFill {
		return 0, Color{}, Color{}, false
	}
	return Pattern(m.Pattern), colorOf(m.Foreground), colorOf(m.Background), true
}

// SetFillPicture fills the shape with picture, PNG, JPEG, GIF, TIFF, BMP,
// WebP, EMF, WMF or PICT, stretched over the shape, or tiled at its own
// size from the top left corner, in place of another fill. It fails for a
// picture kells does not read, and for a line, a group or a table.
func (sh *Shape) SetFillPicture(picture []byte, tiled bool) error {
	if err := sh.filled("a picture fill"); err != nil {
		return err
	}
	return sh.refill(func(f *model.Filling) error { return setFillPicture(f, picture, tiled) })
}

// setFillPicture fills f with picture, tiled or not, in place of another
// fill, of the transparency it had, as SetFillPicture does.
func setFillPicture(f *model.Filling, picture []byte, tiled bool) error {
	pic, err := decodePicture(picture)
	if err != nil {
		return err
	}
	*f = model.Filling{HasFill: true, FillPicture: &model.PictureFill{Picture: pic, Tiled: tiled}, FillTransparency: f.FillTransparency}
	return nil
}

// FillPicture returns the picture the shape is filled with, whether it is
// tiled, and false when it has none.
func (sh *Shape) FillPicture() (picture []byte, tiled, ok bool) {
	return fillPictureOf(&sh.shown().Filling)
}

// fillPictureOf returns the picture that fills f, whether it is tiled, and
// false for none.
func fillPictureOf(f *model.Filling) (picture []byte, tiled, ok bool) {
	m := f.FillPicture
	if m == nil || m.Picture == nil || !f.HasFill {
		return nil, false, false
	}
	return bytes.Clone(m.Picture.Data), m.Tiled, true
}
