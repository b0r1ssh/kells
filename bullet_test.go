package kells

import (
	"bytes"
	"slices"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// bulletText returns a presentation of format with a slide whose text box has paragraphs of
// the levels.
func bulletText(t *testing.T, format Format, levels ...int) (*Presentation, []*Paragraph) {
	t.Helper()

	pres, _ := NewPresentation(format)
	box := pres.AddSlide().AddTextBox(Rect{X: Inch(1), Y: Inch(1), Width: Inch(5), Height: Inch(4)}, "")
	ps := box.Paragraphs()[:0]
	for i, level := range levels {
		p := box.AddParagraph(string(rune('a' + i)))
		check(t, p.SetLevel(level))
		ps = append(ps, p)
	}
	if first := box.Paragraphs()[0]; first.Text() == "" {
		check(t, box.RemoveParagraph(first))
	}
	return pres, ps
}

// The bullets, the pictures and the numbers of paragraphs are kept in both formats, and from
// one to the other.
func TestBullets(t *testing.T) {
	t.Parallel()

	picture := testPNG(t, 12, 12)
	for _, format := range []Format{Pptx, Odp} {
		pres, ps := bulletText(t, format, 1, 1, 1, 1, 2, 1, 1)
		check(t, ps[0].SetBullet("★"))
		check(t, ps[0].SetBulletColor(pres.ThemeColor(Accent2)))
		check(t, ps[0].SetBulletSize(80))
		check(t, ps[1].SetPictureBullet(picture))
		check(t, ps[2].SetNumbering(NumberDecimal, "%1."))
		check(t, ps[2].SetNumberingStart(4))
		check(t, ps[3].SetNumbering(NumberDecimal, "%1."))
		check(t, ps[4].SetNumbering(NumberUpperRoman, "(%2)"))
		check(t, ps[5].SetBullet("•"))
		check(t, ps[5].RemoveBullet())
		if f := ps[0].model.Format; f.IndentLeft != model.Some[int64](model.Inch/4) || f.FirstLine != model.Some[int64](-model.Inch/4) {
			t.Errorf("%v: no room is made for the bullet: %+v", format, f)
		}
		if f := ps[5].model.Format; f.IndentLeft != model.Some[int64](0) || f.FirstLine != model.Some[int64](0) {
			t.Errorf("%v: the room of the bullet removed is left: %+v", format, f)
		}

		all := presentations(t, pres)
		all["memory"] = pres
		for ext, read := range all {
			ps := read.Slides()[0].Shapes()[0].Paragraphs()
			if len(ps) != 7 {
				t.Fatalf("%v to %s: %d paragraphs", format, ext, len(ps))
			}
			if b, ok := ps[0].Bullet(); !ok || b != "★" {
				t.Errorf("%v to %s: the bullet is %q", format, ext, b)
			}
			if c, ok := ps[0].BulletColor(); !ok || c != read.ThemeColor(Accent2) || ps[0].BulletSize() != 80 {
				t.Errorf("%v to %s: the bullet is of %v, %d%%", format, ext, c, ps[0].BulletSize())
			}
			if data, ok := ps[1].PictureBullet(); !ok || !bytes.Equal(data, picture) {
				t.Errorf("%v to %s: the bullet is a picture of %d bytes", format, ext, len(data))
			}
			if _, ok := ps[1].Bullet(); ok {
				t.Errorf("%v to %s: a picture is a bullet of a character", format, ext)
			}
			for i, want := range map[int]struct {
				style    NumberStyle
				template string
				start    int
			}{2: {NumberDecimal, "%1.", 4}, 4: {NumberUpperRoman, "(%2)", 1}} {
				style, template, ok := ps[i].Numbering()
				start, _ := ps[i].NumberingStart()
				if !ok || style != want.style || template != want.template || start != want.start {
					t.Errorf("%v to %s: paragraph %d is numbered %v %q from %d", format, ext, i, style, template, start)
				}
			}
			if style, _, ok := ps[3].Numbering(); !ok || style != NumberDecimal {
				t.Errorf("%v to %s: the next paragraph is numbered %v, %v", format, ext, style, ok)
			}
			for _, i := range []int{5, 6} {
				_, bullet := ps[i].Bullet()
				_, picture := ps[i].PictureBullet()
				_, _, number := ps[i].Numbering()
				_, start := ps[i].NumberingStart()
				_, colored := ps[i].BulletColor()
				if bullet || picture || number || start || colored || ps[i].BulletSize() != 100 {
					t.Errorf("%v to %s: paragraph %d has a bullet", format, ext, i)
				}
			}
		}
	}
}

// A paragraph of the content of a slide shows the bullet of its level, which it changes for
// itself alone.
func TestBulletsOfLevels(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s, _ := pres.AddSlideWithLayout(TitleContentLayout)
		check(t, s.SetTitle("title"))
		var ps []*Paragraph
		for _, level := range []int{1, 1, 2} {
			p, err := s.AddContentParagraph("text", level)
			check(t, err)
			ps = append(ps, p)
		}
		title, _ := s.Placeholder(TitlePlaceholder)
		if _, ok := title.Paragraphs()[0].Bullet(); ok {
			t.Errorf("%v: the title has a bullet", format)
		}
		for i, p := range ps {
			if b, ok := p.Bullet(); !ok || b != "•" || p.model.Label != nil {
				t.Errorf("%v: paragraph %d has the bullet %q", format, i, b)
			}
		}
		// It keeps its indents, which have room for another bullet.
		check(t, ps[0].SetBulletSize(150))
		check(t, ps[2].SetNumbering(NumberDecimal, "%2."))
		if ps[0].model.Format != (model.ParagraphFormat{}) || ps[2].model.Format != (model.ParagraphFormat{}) {
			t.Errorf("%v: the paragraphs moved: %+v, %+v", format, ps[0].model.Format, ps[2].model.Format)
		}
		// Its number is that of its level, wherever it goes.
		check(t, ps[2].SetLevel(3))
		if _, template, _ := ps[2].Numbering(); template != "%3." {
			t.Errorf("%v: at level 3, the number is %q", format, template)
		}
		check(t, ps[1].RemoveBullet())
		if f := ps[1].model.Format; f.IndentLeft != model.Some[int64](0) || f.FirstLine != model.Some[int64](0) {
			t.Errorf("%v: without its bullet, the text is indented by %+v", format, f)
		}

		for ext, read := range presentations(t, pres) {
			ps := read.Slides()[0].ContentParagraphs()
			if b, ok := ps[0].Bullet(); !ok || b != "•" || ps[0].BulletSize() != 150 {
				t.Errorf("%v to %s: the first bullet is %q, of %d%%", format, ext, b, ps[0].BulletSize())
			}
			if b, ok := ps[1].Bullet(); ok {
				t.Errorf("%v to %s: the bullet removed is %q", format, ext, b)
			}
			if style, template, _ := ps[2].Numbering(); style != NumberDecimal || template != "%3." {
				t.Errorf("%v to %s: the last paragraph is numbered %v %q", format, ext, style, template)
			}
		}
	}
}

// The text boxes of slides and the shapes of sheets have bullets; the paragraphs of a document
// have those of their list.
func TestBulletsOfDocuments(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		p := doc.AddParagraph("text")
		for what, err := range map[string]error{"SetBullet": p.SetBullet("•"), "SetPictureBullet": p.SetPictureBullet(testPNG(t, 4, 4)),
			"SetNumbering": p.SetNumbering(NumberDecimal, "%1."), "RemoveBullet": p.RemoveBullet(), "SetNumberingStart": p.SetNumberingStart(2), "SetBulletColor": p.SetBulletColor(RGB(1, 2, 3)), "SetBulletSize": p.SetBulletSize(100)} {
			if err == nil {
				t.Errorf("%v: %s works on a paragraph of a document", format, what)
			}
		}
		if _, ok := p.Bullet(); ok {
			t.Errorf("%v: a paragraph of a document has a bullet", format)
		}
	}
	for _, format := range []Format{Xlsx, Ods} {
		wb, _ := NewWorkbook(format)
		sheet, err := wb.AddSheet("Sheet")
		check(t, err)
		box, err := sheet.AddTextBox("B2:D8", "one")
		check(t, err)
		check(t, box.Paragraphs()[0].SetBullet("–"))
		if b, ok := resaved(t, wb).Sheets()[0].Shapes()[0].Paragraphs()[0].Bullet(); !ok || b != "–" {
			t.Errorf("%v: the bullet is %q", format, b)
		}
	}
}

func TestBulletErrors(t *testing.T) {
	t.Parallel()

	_, ps := bulletText(t, Pptx, 1, 2)
	p := ps[0]
	for what, err := range map[string]error{
		"no bullet":                  p.SetBullet(""),
		"a bullet of two characters": p.SetBullet("->"),
		"a bullet of a control one":  p.SetBullet("\t"),
		"a bullet of no character":   p.SetBullet("\xff"),
		"no picture":                 p.SetPictureBullet([]byte("no")),
		"no style of number":         p.SetNumbering(0, "%1."),
		"an unknown style of number": p.SetNumbering(NumberUpperRoman+1, "%1."),
		"a number of no level":       p.SetNumbering(NumberDecimal, "."),
		"a number of the next level": p.SetNumbering(NumberDecimal, "%2."),
		"a number of two levels":     ps[1].SetNumbering(NumberDecimal, "%1.%2"),
		"a start without number":     p.SetNumberingStart(3),
		"a color without bullet":     p.SetBulletColor(RGB(0, 0, 0)),
		"a size without bullet":      p.SetBulletSize(100),
	} {
		if err == nil {
			t.Errorf("%s is set", what)
		}
	}
	check(t, p.SetNumbering(NumberLowerRoman, "%1)"))
	for _, start := range []int{0, 32768} {
		if p.SetNumberingStart(start) == nil {
			t.Errorf("the numbers start from %d", start)
		}
	}
	for _, size := range []int{24, 401} {
		if p.SetBulletSize(size) == nil {
			t.Errorf("the number is of %d%%", size)
		}
	}
	check(t, p.SetBulletSize(100))
	if n, _ := p.NumberingStart(); p.model.Label.Size != 0 || n != 1 {
		t.Errorf("the label is %+v", p.model.Label)
	}
	// A picture takes the place of a number, and keeps a character for the applications that
	// do not show it.
	check(t, p.SetPictureBullet(testPNG(t, 4, 4)))
	if l := p.model.Label; l.Style != model.NumBullet || !slices.Contains(bullets[:], l.Text) || l.Start != 0 {
		t.Errorf("the picture is %+v", l)
	}
}
