package msbin

import (
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// dib returns a .bmp file of 8 by 8 pixels of 1 bit, of the pixels bits
// in white over black, rows from the bottom, as PowerPoint writes the
// tiles of patterns.
func dib(bits [8]uint8) []byte {
	b := []byte{'B', 'M'}
	b = le.AppendUint32(b, 14+40+8+32)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 14+40+8)
	b = le.AppendUint32(b, 40)
	b = le.AppendUint32(b, 8)
	b = le.AppendUint32(b, 8)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 1)
	b = append(b, make([]byte, 24)...)
	b = append(b, 0, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0)
	for y := 7; y >= 0; y-- {
		b = append(b, bits[y], 0, 0, 0)
	}
	return b
}

func TestPictureFills(t *testing.T) {
	t.Parallel()

	tile, err := model.DecodePicture(dib(model.TrellisPattern.Bits()))
	if err != nil {
		t.Fatal(err)
	}
	photo := &model.Picture{Type: model.PNG, Data: []byte("photo"), PixelWidth: 40, PixelHeight: 30}
	blips := func(i int) *model.Picture {
		switch i {
		case 1:
			return tile
		case 2:
			return photo
		}
		return nil
	}
	const red, blue = 0x0000FF, 0xFF0000
	named := simple(PropFillType, fillPattern, PropFillColor, red, PropFillBackColor, blue, PropFillBlip, 3)
	named[PropFillBlipName] = Prop{Complex: []byte("L\x00i\x00g\x00h\x00t\x00 \x00v\x00e\x00r\x00t\x00i\x00c\x00a\x00l\x00\x00\x00")}
	for _, tt := range []struct {
		name    string
		props   map[uint16]Prop
		pattern *model.PatternFill
		picture *model.PictureFill
	}{
		{"pattern of its tile", simple(PropFillType, fillPattern, PropFillColor, red, PropFillBackColor, blue, PropFillBlip, 1),
			&model.PatternFill{Pattern: model.TrellisPattern, Foreground: 0xFF0000, Background: 0x0000FF}, nil},
		{"pattern of its name", named, &model.PatternFill{Pattern: model.LightVerticalPattern, Foreground: 0xFF0000, Background: 0x0000FF}, nil},
		{"tiled picture", simple(PropFillType, fillTexture, PropFillBlip, 2), nil, &model.PictureFill{Picture: photo, Tiled: true}},
		{"stretched picture", simple(PropFillType, fillPicture, PropFillBlip, 2), nil, &model.PictureFill{Picture: photo}},
		{"picture of no blip", simple(PropFillType, fillPicture, PropFillBlip, 9), nil, nil},
		{"tile of a pattern", simple(PropFillType, fillTexture, PropFillBlip, 1),
			&model.PatternFill{Pattern: model.TrellisPattern, Foreground: 0xFFFFFF, Background: 0x000000}, nil}, // its white pixels draw it
		{"pattern unknown", simple(PropFillType, fillPattern, PropFillBlip, 2), nil, nil},
	} {
		var sh model.Shape
		Paint(&sh, tt.props, scheme, blips, true, false)
		if !reflect.DeepEqual(sh.Pattern, tt.pattern) || !reflect.DeepEqual(sh.FillPicture, tt.picture) || !sh.HasFill {
			t.Errorf("%s: %+v %+v", tt.name, sh.Pattern, sh.FillPicture)
		}
	}
}

func TestPictureCrop(t *testing.T) {
	t.Parallel()

	sh := &model.Shape{Kind: model.PictureShape, Picture: &model.Picture{Type: model.PNG, PixelWidth: 4, PixelHeight: 4}}
	props := simple(PropCropFromTop, 0x4000, PropCropFromLeft, 0xFFFF0000, PropCropFromRight, 0x8000)
	if got := FinishPicture(sh, props, ""); got == nil || got.Crop != (model.Crop{Top: 0.25, Left: -1, Right: 0.5}) {
		t.Errorf("crop %+v", sh.Crop)
	}
}
