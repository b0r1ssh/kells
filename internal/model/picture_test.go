package model

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// webpPicture is a picture of 3 by 2 pixels cwebp encoded, lossless.
var webpPicture = []byte("\x52\x49\x46\x46\x26\x00\x00\x00\x57\x45\x42\x50\x56\x50\x38\x4c\x19\x00\x00\x00\x2f\x02\x40\x00\x00\x1f\x30\x50\xf3\x2f\x20\x28\xf2\x7f\xb4\xf9\x0f\x6e\x22\x30\x39\x11\xfd\x8f\x00\x00")

func TestPictureType(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		t               PictureType
		extension, kind string
	}{
		{PNG, "png", "image/png"},
		{JPEG, "jpeg", "image/jpeg"},
		{GIF, "gif", "image/gif"},
		{TIFF, "tiff", "image/tiff"},
		{BMP, "bmp", "image/bmp"},
		{WebP, "webp", "image/webp"},
		{EMF, "emf", "image/x-emf"},
		{WMF, "wmf", "image/x-wmf"},
		{PICT, "pict", "image/pict"},
		{PictureType(99), "png", "image/png"}, // a type kells does not know
	} {
		if got := tt.t.Extension(); got != tt.extension {
			t.Errorf("type %d has the extension %q, want %q", tt.t, got, tt.extension)
		}
		if got := tt.t.MediaType(); got != tt.kind {
			t.Errorf("type %d has the media type %q, want %q", tt.t, got, tt.kind)
		}
	}
}

// encoded returns a picture of 3 by 2 pixels encoded by encode.
func encoded(t *testing.T, encode func(io.Writer, image.Image) error) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{R: 0xFF, A: 0xFF})
	var b bytes.Buffer
	if err := encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDecodePicture(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		data []byte
		want PictureType
	}{
		{encoded(t, png.Encode), PNG},
		{encoded(t, func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) }), JPEG},
		{encoded(t, func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) }), GIF},
		{encoded(t, func(w io.Writer, m image.Image) error { return tiff.Encode(w, m, nil) }), TIFF},
		{encoded(t, bmp.Encode), BMP},
		{webpPicture, WebP},
	} {
		data := bytes.Clone(tt.data)
		p, err := DecodePicture(data)
		if err != nil {
			t.Fatalf("%s picture: %v", tt.want.Extension(), err)
		}
		if p.Type != tt.want || p.PixelWidth != 3 || p.PixelHeight != 2 || !bytes.Equal(p.Data, tt.data) {
			t.Errorf("%s picture read as a %s of %d by %d pixels, its bytes the same: %v",
				tt.want.Extension(), p.Type.Extension(), p.PixelWidth, p.PixelHeight, bytes.Equal(p.Data, tt.data))
		}
		// The picture keeps a copy: changing data changes nothing of it.
		data[0] ^= 0xFF
		if !bytes.Equal(p.Data, tt.data) {
			t.Errorf("%s picture changed with the bytes it was read from", tt.want.Extension())
		}
	}
}

func TestDecodePictureErrors(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		data []byte
	}{
		{"nil", nil},
		{"empty", []byte{}},
		{"text", []byte("not a picture")},
		{"cut PNG", encoded(t, png.Encode)[:20]},
	} {
		p, err := DecodePicture(tt.data)
		if p != nil || !errors.Is(err, ErrNotPicture) {
			t.Errorf("%s: %v, %v, want %v", tt.name, p, err, ErrNotPicture)
		}
	}
}
