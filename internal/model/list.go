package model

// NumberStyle is how a level of a list labels its items.
type NumberStyle uint8

// The number styles. NumBullet labels every item with the same bullet.
const (
	NumBullet      NumberStyle = iota
	NumDecimal                 // 1, 2, 3
	NumLowerLetter             // a, b, c
	NumUpperLetter             // A, B, C
	NumLowerRoman              // i, ii, iii
	NumUpperRoman              // I, II, III
)

// ListLevels is how many levels a list has, as in Word.
const ListLevels = 9

// ListLevel is the label of the items of a level of a list, and their
// indents.
type ListLevel struct {
	Style NumberStyle
	// Text is the bullet, or the template of the number, whose %1 to %9
	// stand for the numbers of the item at each level, as in "%1.%2.".
	Text string
	// Picture is a picture bullet, shown in place of the bullet of Text.
	Picture *Picture
	// Start is the number of the first item.
	Start int
	// Indent is where the text of an item starts, Hanging how far before
	// it its label starts; in EMU.
	Indent, Hanging int64
}

// List is the numbering of the items of a list, on each of its levels.
type List struct {
	Levels [ListLevels]ListLevel
}

// Picture is a picture of a file: its bytes, its type, and its size, in
// EMU. The size of the picture of a bullet is its own, a point a pixel, as
// Word writes it: Word sizes the bullet from the text, scaled by the ratio
// of that size to the pixels of the picture.
type Picture struct {
	Data          []byte
	Type          PictureType
	Width, Height int64
}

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
