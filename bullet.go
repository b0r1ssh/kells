package kells

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
)

// bulletFormatting has the setters and getters of what is before a paragraph of a
// slide: a bullet, a picture or a number.
type bulletFormatting struct {
	place themed
	// room returns the format of the paragraph, whose indents make room for the bullet,
	// and level its level, from 1.
	room  func() *model.ParagraphFormat
	level func() int
	// under returns what a paragraph there takes at a level where it sets nothing, nil
	// for nothing.
	under func(level int) model.TextLevel
	// get returns the label the paragraph sets, and false for none, and set sets it;
	// nil for a paragraph that has none of its own, as those of a document.
	get func() (model.ListLevel, bool)
	set func(l model.ListLevel)
}

// errNoBullet is the error of a bullet on a paragraph that has none of its own.
var errNoBullet = errors.New("kells: a paragraph of a document has no bullet of its own, but that of its list")

// taken returns what the paragraph takes where it sets nothing.
func (b bulletFormatting) taken() model.TextLevel {
	if b.under == nil {
		return model.TextLevel{}
	}
	return b.under(b.level())
}

// shown returns the label the paragraph shows: its own, or that of its level.
func (b bulletFormatting) shown() model.ListLevel {
	none := model.ListLevel{Style: model.NoLabel}
	if b.get == nil {
		return none
	}
	if l, ok := b.get(); ok {
		return l
	}
	if l := b.taken().Label; l.Set {
		return l.Value
	}
	return none
}

// label gives the paragraph the label that change makes of the one it shows, with
// room for it before the text when there is none.
func (b bulletFormatting) label(change func(l *model.ListLevel)) error {
	if b.get == nil {
		return errNoBullet
	}
	l := b.shown()
	if l.Style == model.NoLabel {
		l = model.ListLevel{}
		if f, all := b.room(), b.indents(); all.FirstLine.Value >= 0 {
			f.IndentLeft = model.Some(all.IndentLeft.Value + int64(levelHanging))
			f.FirstLine = model.Some(-int64(levelHanging))
		}
	}
	change(&l)
	b.set(l)
	return nil
}

// indents returns the format of the paragraph with what it takes where it sets nothing.
func (b bulletFormatting) indents() model.ParagraphFormat {
	return b.taken().Paragraph.Overlay(*b.room())
}

// SetBullet puts bullet, one character such as "•" or "–", before the paragraph, of
// the color and the size of the one it had, or else of its text, a quarter of an inch
// before it when the paragraph has no room for it. It fails for a paragraph of a
// document, which has the bullet of its list.
func (b bulletFormatting) SetBullet(bullet string) error {
	if err := checkBullet(bullet); err != nil {
		return err
	}
	return b.label(func(l *model.ListLevel) {
		l.Style, l.Text, l.Font, l.Picture, l.Start = model.NumBullet, bullet, "", nil, 0
	})
}

// checkBullet fails for a bullet that is not one character, as ODF wants it.
func checkBullet(bullet string) error {
	if r, size := utf8.DecodeRuneInString(bullet); size == 0 || size != len(bullet) || r == utf8.RuneError || unicode.IsControl(r) {
		return fmt.Errorf("kells: bullet %q: not one character", bullet)
	}
	return nil
}

// Bullet returns the bullet the paragraph shows, its own or that of its level, and
// false when it shows none, a picture or a number.
func (b bulletFormatting) Bullet() (string, bool) {
	l := b.shown()
	if l.Style != model.NumBullet || l.Picture != nil || l.Text == "" {
		return "", false
	}
	return l.Text, true
}

// SetPictureBullet puts a picture, PNG, JPEG, GIF, TIFF, BMP, WebP, EMF, WMF or PICT,
// before the paragraph, as SetBullet puts a bullet: as high as its text. An
// application that cannot show it shows a bullet.
func (b bulletFormatting) SetPictureBullet(picture []byte) error {
	pic, err := decodePicture(picture)
	if err != nil {
		return err
	}
	return b.label(func(l *model.ListLevel) {
		if l.Style != model.NumBullet || l.Text == "" {
			l.Text, l.Font = bullets[0], ""
		}
		l.Style, l.Picture, l.Start = model.NumBullet, pic, 0
	})
}

// PictureBullet returns the picture the paragraph shows as its bullet, its own or
// that of its level, and false when it shows none.
func (b bulletFormatting) PictureBullet() ([]byte, bool) {
	l := b.shown()
	if l.Picture == nil {
		return nil, false
	}
	return bytes.Clone(l.Picture.Data), true
}

// SetNumbering puts a number of style before the paragraph, as SetBullet puts a
// bullet: that of the paragraph among those of its level, numbered alike, that follow
// one another, in template, where % followed by the level stands for it, as in
// List.SetNumbering: at level 1, "%1." shows 1., "(%1)" (1) and "%1)" 1), the ones that
// PowerPoint has; it shows another template as the nearest of them. It fails for a
// paragraph of a document, which has the number of its list.
func (b bulletFormatting) SetNumbering(style NumberStyle, template string) error {
	if style < NumberDecimal || style > NumberUpperRoman {
		return fmt.Errorf("kells: unknown number style %d", style)
	}
	if b.get == nil {
		return errNoBullet
	}
	if err := checkTemplate(template, b.level()); err != nil {
		return err
	}
	if n := strings.Count(template, "%"); n > 1 {
		return fmt.Errorf("kells: number template %q: the paragraphs of slides show the number of their level alone", template)
	}
	return b.label(func(l *model.ListLevel) {
		l.Style, l.Text, l.Font, l.Picture, l.Start = model.NumberStyle(style), template, "", nil, 1
	})
}

// Numbering returns the style and the template of the number the paragraph shows, its
// own or that of its level, and false when it shows none.
func (b bulletFormatting) Numbering() (NumberStyle, string, bool) {
	l := b.shown()
	if l.Style == model.NumBullet || l.Style == model.NoLabel {
		return 0, "", false
	}
	return NumberStyle(l.Style), l.Text, true
}

// SetNumberingStart makes the numbers start from start, 1 to 32767, at the paragraph,
// the next ones that start alike counting on from it. It fails for a paragraph that
// shows no number.
func (b bulletFormatting) SetNumberingStart(start int) error {
	if _, _, ok := b.Numbering(); !ok {
		return fmt.Errorf("kells: a start for the numbers of a paragraph that shows none")
	}
	if start < 1 || start > 32767 {
		return fmt.Errorf("kells: numbering start %d out of the range of 1 to 32767", start)
	}
	return b.label(func(l *model.ListLevel) { l.Start = start })
}

// NumberingStart returns the number that those the paragraph shows start from, and
// false when it shows none.
func (b bulletFormatting) NumberingStart() (int, bool) {
	if _, _, ok := b.Numbering(); !ok {
		return 0, false
	}
	return max(b.shown().Start, 1), true
}

// SetBulletColor sets the color of the bullet or of the number, that of the text at
// first. It fails for a paragraph that shows none.
func (b bulletFormatting) SetBulletColor(c Color) error {
	if b.shown().Style == model.NoLabel {
		return fmt.Errorf("kells: a color for the bullet of a paragraph that shows none")
	}
	return b.label(func(l *model.ListLevel) { l.Color = model.Some(b.place.own(c)) })
}

// BulletColor returns the color of the bullet or of the number, and false for that of
// the text.
func (b bulletFormatting) BulletColor() (Color, bool) { return color(b.shown().Color) }

// SetBulletSize sets the size of the bullet or of the number, in percent of that of
// the text, from 25 to 400, as in PowerPoint; 100 at first. It fails for a paragraph
// that shows none.
func (b bulletFormatting) SetBulletSize(percent int) error {
	if b.shown().Style == model.NoLabel {
		return fmt.Errorf("kells: a size for the bullet of a paragraph that shows none")
	}
	if percent < 25 || percent > 400 {
		return fmt.Errorf("kells: bullet size %d%% out of the range of 25 to 400", percent)
	}
	if percent == 100 {
		percent = 0
	}
	return b.label(func(l *model.ListLevel) { l.Size = percent })
}

// BulletSize returns the size of the bullet or of the number, in percent of that of
// the text.
func (b bulletFormatting) BulletSize() int {
	if size := b.shown().Size; size > 0 {
		return size
	}
	return 100
}

// RemoveBullet leaves the paragraph without bullet nor number, its first line where
// its bullet was. It fails for a paragraph of a document: RemoveFromList.
func (b bulletFormatting) RemoveBullet() error {
	if b.get == nil {
		return errNoBullet
	}
	if f, all := b.room(), b.indents(); b.shown().Style != model.NoLabel && all.FirstLine.Value < 0 {
		f.IndentLeft, f.FirstLine = model.Some(all.IndentLeft.Value+all.FirstLine.Value), model.Some[int64](0)
	}
	b.set(model.ListLevel{Style: model.NoLabel})
	return nil
}
