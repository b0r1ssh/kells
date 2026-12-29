package model

import (
	"strings"
	"unicode/utf8"
)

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
	NoLabel                    // none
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
	// Color is the color of the label, and Size its size in percent of that of
	// the text, 0 for the same; both are those of the text when unset.
	Color Opt[Color]
	Size  int
	// Start is the number of the first item.
	Start int
	// Indent is where the text of an item starts, Hanging how far before
	// it its label starts; in EMU.
	Indent, Hanging int64
}

// Unnumbered makes lv, a level of numbers of no format, show what Word and
// LibreOffice show of it: its text without the numbers, as a bullet, or no label.
func (lv *ListLevel) Unnumbered() {
	var b strings.Builder
	for i := 0; i < len(lv.Text); i++ {
		if lv.Text[i] == '%' && i+1 < len(lv.Text) && lv.Text[i+1] >= '1' && lv.Text[i+1] <= '9' {
			i++
			continue
		}
		b.WriteByte(lv.Text[i])
	}
	lv.Style, lv.Text = NumBullet, b.String()
	if strings.TrimSpace(lv.Text) == "" {
		lv.Style, lv.Text = NoLabel, ""
	}
}

// SymbolFont reports whether name is that of a font of symbols, whose characters are
// those of private use from U+F020 to U+F0FF.
func SymbolFont(name string) bool {
	switch strings.ToLower(name) {
	case "symbol", "wingdings", "wingdings 2", "wingdings 3", "webdings", "monotype sorts", "zapfdingbats":
		return true
	}
	return false
}

// SymbolChar returns char, a bullet in a font of symbols, as the character of private use
// that it stands for when it is given by its code in the font.
func SymbolChar(char string) string {
	if r, size := utf8.DecodeRuneInString(char); size == len(char) && r >= ' ' && r <= 0xFF {
		return string(0xF000 + r)
	}
	return char
}

// List is the numbering of the items of a list, on each of its levels.
type List struct {
	Levels [ListLevels]ListLevel
}
