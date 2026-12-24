package kells

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
)

// decodePicture returns a copy of picture, PNG, JPEG, GIF, TIFF, BMP,
// WebP, EMF, WMF or PICT, with its type and its size in pixels, those of
// a metafile 96 an inch.
func decodePicture(picture []byte) (*model.Picture, error) {
	pic, err := model.DecodePicture(picture)
	if err != nil {
		return nil, fmt.Errorf("kells: %w", err)
	}
	return pic, nil
}

// pixelSize is the size of a pixel of a picture shown at its own size, as
// office suites show a picture without resolution: 96 pixels an inch.
const pixelSize = Length(model.Pixel)

// pictureFrame returns the frame a picture of pic shows in: frame, of the
// size of the picture when it has neither width nor height, and of the
// width or the height in proportion when it has one of them alone.
func pictureFrame(frame Rect, pic *model.Picture) Rect {
	w, h := Length(pic.PixelWidth)*pixelSize, Length(pic.PixelHeight)*pixelSize
	switch {
	case frame.Width <= 0 && frame.Height <= 0:
		frame.Width, frame.Height = w, h
	case frame.Width <= 0:
		frame.Width = frame.Height * w / h
	case frame.Height <= 0:
		frame.Height = frame.Width * h / w
	}
	return frame
}

// AddPicture adds a picture, PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or
// PICT, in frame, in front of the other shapes, without fill nor outline.
// A frame without width nor height takes the size of the picture, 96
// pixels an inch; one with a width or a height alone takes the other in
// proportion.
func (s *Slide) AddPicture(frame Rect, picture []byte) (*Shape, error) {
	pic, err := decodePicture(picture)
	if err != nil {
		return nil, err
	}
	sh := &model.Shape{Kind: model.PictureShape, Frame: modelRect(pictureFrame(frame, pic)), Picture: pic}
	s.model.Shapes = append(s.model.Shapes, sh)
	return &Shape{model: sh, in: &s.model.Shapes, pres: s.pres}, nil
}

// AddLinkedPicture adds a picture kept out of the file, at target: a URL,
// or a path, relative to the file or full. Office suites show it when they
// find it; PowerPoint only by a full path, which Save writes.
// It fails for an empty target, or a frame without width or height, which
// kells cannot take from a picture it does not read.
func (s *Slide) AddLinkedPicture(frame Rect, target string) (*Shape, error) {
	if err := checkTarget(target); err != nil {
		return nil, err
	}
	if frame.Width <= 0 || frame.Height <= 0 {
		return nil, fmt.Errorf("kells: linked picture %q without width or height", target)
	}
	sh := &model.Shape{Kind: model.PictureShape, Frame: modelRect(frame), PictureLink: target}
	s.model.Shapes = append(s.model.Shapes, sh)
	return &Shape{model: sh, in: &s.model.Shapes, pres: s.pres}, nil
}

func checkTarget(target string) error {
	if strings.TrimSpace(target) == "" || strings.IndexFunc(target, unicode.IsControl) >= 0 {
		return fmt.Errorf("kells: picture link %q empty or with control characters", target)
	}
	return nil
}

// SetPicture puts picture, PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or
// PICT, in a picture, in place of the one it shows, in the same frame. It
// fails for shapes other than pictures.
func (sh *Shape) SetPicture(picture []byte) error {
	if sh.model.Kind != model.PictureShape {
		return fmt.Errorf("kells: a picture in a %v", sh.Kind())
	}
	pic, err := decodePicture(picture)
	if err != nil {
		return err
	}
	sh.model.Picture, sh.model.PictureLink = pic, ""
	return nil
}

// Picture returns the picture a picture holds, and false for a linked
// picture or another shape.
func (sh *Shape) Picture() ([]byte, bool) {
	if sh.model.Picture == nil {
		return nil, false
	}
	return bytes.Clone(sh.model.Picture.Data), true
}

// SetPictureLink makes a picture show the picture at target, kept out of
// the file, in the same frame. It fails for shapes other than pictures and
// an empty target.
func (sh *Shape) SetPictureLink(target string) error {
	if sh.model.Kind != model.PictureShape {
		return fmt.Errorf("kells: a picture link in a %v", sh.Kind())
	}
	if err := checkTarget(target); err != nil {
		return err
	}
	sh.model.Picture, sh.model.PictureLink = nil, target
	return nil
}

// PictureLink returns the target of a linked picture, and false for a
// picture the file holds or another shape.
func (sh *Shape) PictureLink() (string, bool) {
	return sh.model.PictureLink, sh.model.PictureLink != ""
}

// SetAltText sets the alternative text of the shape, which screen readers
// say in place of what it shows; "" removes it.
func (sh *Shape) SetAltText(text string) { sh.model.Alt = text }

// AltText returns the alternative text of the shape, "" when it has none.
func (sh *Shape) AltText() string { return sh.model.Alt }
