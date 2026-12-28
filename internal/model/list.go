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
	// Font is the font of the label, "" for that of the text: that of the
	// bullets of Word is a font of symbols, whose characters of private use
	// no other font draws.
	Font string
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
