package model

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// PictureType is the format of a picture.
type PictureType uint8

// The picture types.
const (
	PNG PictureType = iota
	JPEG
	GIF
)

// Extension returns the file extension of the pictures of type t.
func (t PictureType) Extension() string {
	switch t {
	case JPEG:
		return "jpeg"
	case GIF:
		return "gif"
	}
	return "png"
}

// MediaType returns the media type of the pictures of type t.
func (t PictureType) MediaType() string { return "image/" + t.Extension() }

// pictureTypes are the picture formats kells takes, by the name package
// image gives them.
var pictureTypes = map[string]PictureType{"png": PNG, "jpeg": JPEG, "gif": GIF}

// ErrNotPicture is the error of data that is no PNG, JPEG nor GIF picture.
var ErrNotPicture = errors.New("not a PNG, JPEG or GIF picture")

// Picture is a picture a file holds: its bytes, its type, and its size in
// pixels.
type Picture struct {
	Data                    []byte
	Type                    PictureType
	PixelWidth, PixelHeight int
}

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
