package kells

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // the pictures of bullets
	_ "image/jpeg" // the pictures of bullets
	_ "image/png"  // the pictures of bullets
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/b0r1ssh/kells/internal/model"
)

// List is a list of a document. Its nine levels, from 1, each label their
// items with a bullet, a picture or a number, and indent them; the
// paragraphs of the list are its items, which AddItem adds.
type List struct {
	model *model.List
	doc   *model.Document
}

// NumberStyle is how a level of a list numbers its items.
type NumberStyle int

// The number styles.
const (
	NumberDecimal     NumberStyle = iota + 1 // 1, 2, 3
	NumberLowerLetter                        // a, b, c
	NumberUpperLetter                        // A, B, C
	NumberLowerRoman                         // i, ii, iii
	NumberUpperRoman                         // I, II, III
)

// String returns the name of the style, such as "NumberDecimal".
func (s NumberStyle) String() string {
	names := [...]string{"", "NumberDecimal", "NumberLowerLetter", "NumberUpperLetter", "NumberLowerRoman", "NumberUpperRoman"}
	if s > 0 && int(s) < len(names) {
		return names[s]
	}
	return "NumberStyle(" + strconv.Itoa(int(s)) + ")"
}

// The labels and indents of new lists, those Word gives its lists: half
// an inch more for each level, the label a quarter of an inch before the
// text.
var (
	bullets       = [3]string{"•", "◦", "▪"}
	numberStyles  = [3]model.NumberStyle{model.NumDecimal, model.NumLowerLetter, model.NumLowerRoman}
	levelIndent   = Inch(0.5)
	levelHanging  = Inch(0.25)
	maxListIndent = Inch(22) // as in Word
)

// AddBulletList adds a list of bullets to the document: •, ◦ and ▪ in turn
// down its levels, each indented half an inch more than the one above.
func (d *Document) AddBulletList() *List {
	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NumBullet, Text: bullets[i%3], Start: 1,
			Indent: int64(levelIndent) * int64(i+1), Hanging: int64(levelHanging)}
	}
	return d.addList(l)
}

// AddNumberedList adds a numbered list to the document: 1. a. i. in turn
// down its levels, each counting from 1 and indented half an inch more
// than the one above.
func (d *Document) AddNumberedList() *List {
	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: numberStyles[i%3], Text: "%" + strconv.Itoa(i+1) + ".", Start: 1,
			Indent: int64(levelIndent) * int64(i+1), Hanging: int64(levelHanging)}
	}
	return d.addList(l)
}

func (d *Document) addList(l *model.List) *List {
	d.model.Lists = append(d.model.Lists, l)
	return &List{model: l, doc: &d.model}
}

// Lists returns the lists of the document, in the order they were added.
func (d *Document) Lists() []*List {
	lists := make([]*List, len(d.model.Lists))
	for i, l := range d.model.Lists {
		lists[i] = &List{model: l, doc: &d.model}
	}
	return lists
}

// AddItem adds an item of text to the list at the end of the document, at
// level 1 to 9: a level under 1 counts as 1, over 9 as 9.
func (l *List) AddItem(text string, level int) *Paragraph {
	p := newParagraph(text)
	p.List, p.ListLevel = l.model, min(max(level, 1), model.ListLevels)-1
	l.doc.Body = append(l.doc.Body, p)
	return wrapParagraph(p, l.doc)
}

// level returns level n of the list, from 1.
func (l *List) level(n int) (*model.ListLevel, error) {
	if n < 1 || n > model.ListLevels {
		return nil, fmt.Errorf("kells: list level %d out of the range of 1 to %d", n, model.ListLevels)
	}
	return &l.model.Levels[n-1], nil
}

// at returns level n of the list, from 1, or an empty level out of range.
func (l *List) at(n int) model.ListLevel {
	if lv, err := l.level(n); err == nil {
		return *lv
	}
	return model.ListLevel{}
}

// SetBullet labels the items of level with bullet, one character such as
// "•" or "–", as ODF wants it.
func (l *List) SetBullet(level int, bullet string) error {
	lv, err := l.level(level)
	if err != nil {
		return err
	}
	if r, size := utf8.DecodeRuneInString(bullet); size == 0 || size != len(bullet) || r == utf8.RuneError || unicode.IsControl(r) {
		return fmt.Errorf("kells: bullet %q: not one character", bullet)
	}
	lv.Style, lv.Text, lv.Picture = model.NumBullet, bullet, nil
	return nil
}

// Bullet returns the bullet of level, and whether its items have one: not
// a number nor a picture.
func (l *List) Bullet(level int) (string, bool) {
	lv := l.at(level)
	if lv.Style != model.NumBullet || lv.Picture != nil || lv.Text == "" {
		return "", false
	}
	return lv.Text, true
}

// SetPictureBullet labels the items of level with a picture, PNG, JPEG or
// GIF, shown height high, from 1 to 72 points, its width in proportion.
// Applications that cannot show it show a bullet.
func (l *List) SetPictureBullet(level int, picture []byte, height Length) error {
	lv, err := l.level(level)
	if err != nil {
		return err
	}
	if height < Pt(1) || height > Pt(72) {
		return fmt.Errorf("kells: picture bullet height %v out of the range of 1 to 72 points", height)
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(picture))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return fmt.Errorf("kells: picture bullet: not a PNG, JPEG or GIF picture")
	}
	types := map[string]model.PictureType{"png": model.PNG, "jpeg": model.JPEG, "gif": model.GIF}
	width := int64(height) * int64(cfg.Width) / int64(cfg.Height)
	if lv.Style != model.NumBullet || lv.Text == "" {
		lv.Text = bullets[0]
	}
	lv.Style = model.NumBullet
	lv.Picture = &model.Picture{Data: bytes.Clone(picture), Type: types[kind], Width: max(width, 1), Height: int64(height)}
	return nil
}

// PictureBullet returns the picture of the bullet of level and its height,
// and whether it has one.
func (l *List) PictureBullet(level int) ([]byte, Length, bool) {
	lv := l.at(level)
	if lv.Picture == nil {
		return nil, 0, false
	}
	return bytes.Clone(lv.Picture.Data), Length(lv.Picture.Height), true
}

// SetNumbering numbers the items of level in style, their label made of
// template, where %1 to %9 stand for the numbers of the item at levels 1
// to 9: "%1." shows 1., "(%2)" (a), "%1.%2." 1.1. The template holds
// the number of level, and only those of the levels above it.
func (l *List) SetNumbering(level int, style NumberStyle, template string) error {
	lv, err := l.level(level)
	if err != nil {
		return err
	}
	if style < NumberDecimal || style > NumberUpperRoman {
		return fmt.Errorf("kells: unknown number style %d", style)
	}
	if err := checkTemplate(template, level); err != nil {
		return err
	}
	lv.Style, lv.Text, lv.Picture = model.NumberStyle(style), template, nil
	return nil
}

// checkTemplate checks the template of the numbers of level.
func checkTemplate(template string, level int) error {
	bad := func(why string) error { return fmt.Errorf("kells: number template %q: %s", template, why) }
	if utf8.RuneCountInString(template) > 32 || strings.IndexFunc(template, unicode.IsControl) >= 0 {
		return bad("over 32 characters, or with control characters")
	}
	own := false
	for i := 0; i < len(template); i++ {
		if template[i] != '%' {
			continue
		}
		if i+1 == len(template) || template[i+1] < '1' || template[i+1] > '9' {
			return bad("% not followed by a level from 1 to 9")
		}
		n := int(template[i+1] - '0')
		if n > level {
			return bad("the number of level " + strconv.Itoa(n) + ", below level " + strconv.Itoa(level))
		}
		own = own || n == level
		i++
	}
	if !own {
		return bad("without %" + strconv.Itoa(level) + ", the number of its level")
	}
	return nil
}

// Numbering returns the number style and the template of the labels of
// level, and whether its items are numbered.
func (l *List) Numbering(level int) (NumberStyle, string, bool) {
	lv := l.at(level)
	if lv.Style == model.NumBullet {
		return 0, "", false
	}
	return NumberStyle(lv.Style), lv.Text, true
}

// SetStart sets the number of the first item of level, from 1 to 32767.
func (l *List) SetStart(level, start int) error {
	lv, err := l.level(level)
	if err != nil {
		return err
	}
	if start < 1 || start > 32767 {
		return fmt.Errorf("kells: list start %d out of the range of 1 to 32767", start)
	}
	lv.Start = start
	return nil
}

// Start returns the number of the first item of level.
func (l *List) Start(level int) int { return l.at(level).Start }

// SetIndent sets where the text of the items of level starts, indent from
// the margin, and how far before it their label starts, hanging; both
// from 0 to 22 inches.
func (l *List) SetIndent(level int, indent, hanging Length) error {
	lv, err := l.level(level)
	if err != nil {
		return err
	}
	if indent < 0 || indent > maxListIndent || hanging < 0 || hanging > maxListIndent {
		return fmt.Errorf("kells: list indents %v and %v out of the range of 0 to 22 inches", indent, hanging)
	}
	lv.Indent, lv.Hanging = int64(indent), int64(hanging)
	return nil
}

// Indent returns where the text of the items of level starts, and how far
// before it their label starts.
func (l *List) Indent(level int) (indent, hanging Length) {
	lv := l.at(level)
	return Length(lv.Indent), Length(lv.Hanging)
}

// SetList makes the paragraph an item of list, at level 1 to 9. It fails
// for a list of another document, or a paragraph of a text box.
func (p *Paragraph) SetList(list *List, level int) error {
	switch {
	case p.doc == nil:
		return fmt.Errorf("kells: the paragraphs of text boxes are not list items")
	case list == nil || list.doc != p.doc:
		return fmt.Errorf("kells: a list of another document")
	case level < 1 || level > model.ListLevels:
		return fmt.Errorf("kells: list level %d out of the range of 1 to %d", level, model.ListLevels)
	}
	p.model.List, p.model.ListLevel = list.model, level-1
	return nil
}

// List returns the list the paragraph is an item of, and its level, and
// whether it is a list item.
func (p *Paragraph) List() (*List, int, bool) {
	if p.model.List == nil {
		return nil, 0, false
	}
	return &List{model: p.model.List, doc: p.doc}, p.model.ListLevel + 1, true
}

// RemoveFromList makes the paragraph a plain paragraph again, not a list
// item.
func (p *Paragraph) RemoveFromList() {
	p.model.List, p.model.ListLevel, p.model.Restart = nil, 0, 0
}

// SetNumberingRestart restarts the numbering of the level of the item at
// start, from 1 to 32767, the next items of the list counting on from it;
// 0 removes the restart. It fails for a paragraph that is not a list item.
func (p *Paragraph) SetNumberingRestart(start int) error {
	if p.model.List == nil {
		return fmt.Errorf("kells: a numbering restart on a paragraph that is not a list item")
	}
	if start < 0 || start > 32767 {
		return fmt.Errorf("kells: numbering restart %d out of the range of 1 to 32767", start)
	}
	p.model.Restart = start
	return nil
}

// NumberingRestart returns the number the item restarts the numbering of
// its level at, and whether it restarts it.
func (p *Paragraph) NumberingRestart() (int, bool) {
	return p.model.Restart, p.model.Restart > 0
}
