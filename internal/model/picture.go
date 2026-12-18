package model

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // the pictures kells reads the size of
	_ "image/jpeg" // the pictures kells reads the size of
	_ "image/png"  // the pictures kells reads the size of
)

// pictureTypes are the picture formats kells takes, by the name package
// image gives them.
var pictureTypes = map[string]PictureType{"png": PNG, "jpeg": JPEG, "gif": GIF}

// ErrNotPicture is the error of data that is no PNG, JPEG nor GIF picture.
var ErrNotPicture = errors.New("not a PNG, JPEG or GIF picture")

// DecodePicture returns a copy of data, a PNG, JPEG or GIF picture, with
// its type and its size in pixels.
func DecodePicture(data []byte) (*Picture, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrNotPicture
	}
	t, ok := pictureTypes[kind]
	if !ok {
		return nil, fmt.Errorf("a %s picture: %w", kind, ErrNotPicture)
	}
	return &Picture{Data: bytes.Clone(data), Type: t, PixelWidth: cfg.Width, PixelHeight: cfg.Height}, nil
}
