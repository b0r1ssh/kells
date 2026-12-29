package kells

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// presentations returns pres written and read again in its format, and converted to the
// other one, by the extension of each.
func presentations(t *testing.T, pres *Presentation) map[string]*Presentation {
	t.Helper()

	all := map[string]*Presentation{}
	for _, ext := range []string{"pptx", "odp"} {
		all[ext] = savedAs(t, pres, ext).(*Presentation)
	}
	return all
}

// masterNames returns the names of the masters of pres, each before those of its layouts.
func masterNames(pres *Presentation) []string {
	var names []string
	for _, m := range pres.Masters() {
		names = append(names, "["+m.Name()+"]")
		for _, l := range m.Layouts() {
			names = append(names, l.Name())
		}
	}
	return names
}

func TestMasters(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		first := pres.Masters()[0]
		if len(pres.Masters()) != 1 || first.Name() != "Kells" || len(first.Layouts()) != 6 {
			t.Fatalf("%v: a new presentation has the masters %q", format, masterNames(pres))
		}
		first.SetName("Plain")
		second := pres.AddMaster("Blue")
		check(t, second.SetThemeColor(Accent1, RGB(0, 0, 0xC0)))
		check(t, second.SetThemeFonts("Georgia", "Verdana"))
		second.SetBackgroundColor(second.ThemeColor(Accent1).Lighter(0.8))
		if second.SetThemeColor(99, RGB(0, 0, 0)) == nil || second.SetThemeFonts("", "Verdana") == nil {
			t.Errorf("%v: a master takes a wrong theme", format)
		}
		if c := pres.ThemeColor(Accent1); c != accent || first.ThemeColor(Accent1) != accent {
			t.Errorf("%v: the first accent color of the first master became %v", format, c)
		}
		plain, blue := slideOf(t, first.Layouts()[1]), slideOf(t, second.Layouts()[1])
		check(t, plain.SetTitle("plain"))
		check(t, blue.SetTitle("blue"))
		if blue.Layout().Master().Name() != "Blue" || blue.Layout().Name() != "Title and Content" {
			t.Errorf("%v: a slide of the second master has the layout %q of %q", format, blue.Layout().Name(), blue.Layout().Master().Name())
		}

		for ext, read := range presentations(t, pres) {
			ms := read.Masters()
			if want := masterNames(pres); !slices.Equal(masterNames(read), want) {
				t.Fatalf("%v to %s: the masters are %q, want %q", format, ext, masterNames(read), want)
			}
			if h, b := ms[1].ThemeFonts(); h != "Georgia" || b != "Verdana" || ms[1].ThemeColor(Accent1) != second.ThemeColor(Accent1) {
				t.Errorf("%v to %s: the second theme has the fonts %q and %q and the color %v", format, ext, h, b, ms[1].ThemeColor(Accent1))
			}
			if h, b := ms[0].ThemeFonts(); h != "Calibri Light" || b != "Calibri" || ms[0].ThemeColor(Accent1) != accent {
				t.Errorf("%v to %s: the first theme has the fonts %q and %q and the color %v", format, ext, h, b, ms[0].ThemeColor(Accent1))
			}
			if c, ok := ms[1].BackgroundColor(); !ok || c != second.ThemeColor(Accent1).Lighter(0.8) {
				t.Errorf("%v to %s: the background of the second master is %v", format, ext, c)
			}
			if _, ok := ms[0].BackgroundColor(); ok {
				t.Errorf("%v to %s: the first master has a background", format, ext)
			}
			s := read.Slides()[1]
			if title, _ := s.Title(); title != "blue" || s.Layout().Master().Name() != "Blue" || s.Layout().Kind() != TitleContentLayout {
				t.Errorf("%v to %s: the second slide is %q, of %q", format, ext, title, s.Layout().Master().Name())
			}
			if _, ok := s.BackgroundColor(); ok {
				t.Errorf("%v to %s: the slide has the background of its master for its own", format, ext)
			}
		}

		// The theme of the first master is that of the presentation.
		check(t, first.SetThemeColor(Accent2, RGB(1, 2, 3)))
		if c := pres.ThemeColor(Accent2); c.Hex() != "010203" {
			t.Errorf("%v: the presentation has the color %v", format, c)
		}
		other, _ := NewPresentation(format)
		for what, err := range map[string]error{
			"none":                 pres.RemoveMaster(nil),
			"one of another":       pres.RemoveMaster(other.Masters()[0]),
			"the only one":         other.RemoveMaster(other.Masters()[0]),
			"one that slides have": pres.RemoveMaster(first),
		} {
			if err == nil {
				t.Errorf("%v: %s is removed", format, what)
			}
		}
		check(t, plain.SetLayout(second.Layouts()[0]))
		check(t, pres.RemoveMaster(first))
		if len(pres.Masters()) != 1 || pres.Masters()[0].Name() != "Blue" || pres.ThemeColor(Accent1).Hex() != "0000C0" {
			t.Errorf("%v: left are the masters %q", format, masterNames(pres))
		}
		if h, b := pres.ThemeFonts(); h != "Georgia" || b != "Verdana" {
			t.Errorf("%v: the presentation has the fonts %q and %q", format, h, b)
		}
	}
}

func TestLayouts(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		m := pres.Masters()[0]
		if _, err := m.AddLayout(OtherLayout + 1); err == nil {
			t.Errorf("%v: a layout of an unknown kind is added", format)
		}
		chart, err := m.AddLayout(OtherLayout)
		check(t, err)
		chart.SetName("Chart and notes")
		left, right := Rect{X: Inch(1), Y: Inch(2), Width: Inch(5), Height: Inch(4)}, Rect{X: Inch(7), Y: Inch(2), Width: Inch(5), Height: Inch(4)}
		for _, p := range []struct {
			role  Placeholder
			frame Rect
		}{{TitlePlaceholder, Rect{X: Inch(1), Y: Inch(0.5), Width: Inch(11), Height: Inch(1)}}, {ChartPlaceholder, left}, {TextPlaceholder, right}, {NumberPlaceholder, Rect{X: Inch(12), Y: Inch(7), Width: Inch(1), Height: Inch(0.4)}}} {
			sh, err := chart.AddPlaceholder(p.role, p.frame)
			check(t, err)
			if sh.Placeholder() != p.role || sh.Frame() != p.frame {
				t.Errorf("%v: a %v at %+v", format, sh.Placeholder(), sh.Frame())
			}
		}
		for _, role := range []Placeholder{NoPlaceholder, -1, NumberPlaceholder + 1, TitlePlaceholder, NumberPlaceholder} {
			if _, err := chart.AddPlaceholder(role, left); err == nil {
				t.Errorf("%v: a %v is added to the layout", format, role)
			}
		}
		if ps := chart.Placeholders(); len(ps) != 4 || ps[1].Placeholder() != ChartPlaceholder || chart.Kind() != OtherLayout {
			t.Errorf("%v: the layout is of %v, of %d placeholders", format, chart.Kind(), len(ps))
		}

		s := slideOf(t, chart)
		check(t, s.SetTitle("Sales"))
		if _, ok := s.Placeholder(ChartPlaceholder); !ok || len(s.Placeholders()) != 3 || s.Layout().Name() != "Chart and notes" {
			t.Errorf("%v: the slide of layout %q has %d placeholders", format, s.Layout().Name(), len(s.Placeholders()))
		}
		notes, _ := s.Placeholder(TextPlaceholder)
		notes.AddParagraph("Up by a third")
		s.AddTextBox(left, "a box")
		if len(s.Placeholders()) != 3 || len(s.Shapes()) != 4 {
			t.Errorf("%v: %d placeholders among %d shapes", format, len(s.Placeholders()), len(s.Shapes()))
		}

		for what, err := range map[string]error{"no layout": m.RemoveLayout(nil), "one that a slide has": m.RemoveLayout(chart), "one of another master": pres.AddMaster("Other").RemoveLayout(chart)} {
			if err == nil {
				t.Errorf("%v: %s is removed", format, what)
			}
		}
		check(t, m.RemoveLayout(layoutOf(t, pres, TwoContentLayout)))
		for ext, read := range presentations(t, pres) {
			s := read.Slides()[0]
			l := s.Layout()
			var roles []string
			for _, sh := range l.Placeholders() {
				roles = append(roles, sh.Placeholder().String())
			}
			if l.Name() != "Chart and notes" || !slices.Equal(roles, []string{"title", "chart", "text", "slide number"}) {
				t.Errorf("%v to %s: the layout %q has %q", format, ext, l.Name(), roles)
			}
			sh, ok := s.Placeholder(TextPlaceholder)
			if !ok || sh.Text() != "Up by a third" {
				t.Fatalf("%v to %s: the text of the slide is lost", format, ext)
			}
			if f := sh.Frame(); absLength(f.X-right.X) > 360 || absLength(f.Width-right.Width) > 360 {
				t.Errorf("%v to %s: the text is at %+v", format, ext, f)
			}
			if slices.Contains(masterNames(read), "Two Content") && slices.Index(masterNames(read), "Two Content") < slices.Index(masterNames(read), "[Other]") {
				t.Errorf("%v to %s: the layout removed is back: %q", format, ext, masterNames(read))
			}
		}
	}
}

func absLength(l Length) Length { return max(l, -l) }

// Shapes of a master and of a layout show behind those of the slides, but where they are
// hidden, and are found on their page alone.
func TestShapesOfMasters(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		m, bar := pres.Masters()[0], Rect{Width: Inch(13), Height: Inch(0.3)}
		m.AddShape(Rectangle, bar).SetFillColor(pres.ThemeColor(Accent2))
		_, err := m.AddPicture(Rect{X: Inch(12), Y: Inch(6.5), Width: Inch(0.5), Height: Inch(0.5)}, testPNG(t, 8, 8))
		check(t, err)
		title := layoutOf(t, pres, TitleLayout)
		title.SetMasterShapesHidden(true)
		title.AddTextBox(Rect{X: Inch(1), Y: Inch(6), Width: Inch(3), Height: Inch(0.5)}, "Confidential")
		check(t, title.SetBackgroundGradient(Gradient{Kind: LinearGradient, Angle: 90, Stops: []GradientStop{{0, RGB(255, 255, 255), 0}, {1, RGB(200, 220, 240), 0}}}))
		slideOf(t, title)
		plain := slideOf(t, layoutOf(t, pres, TitleOnlyLayout))
		plain.SetMasterShapesHidden(true)
		if len(plain.Shapes()) != 1 || len(m.Shapes()) != 4 {
			t.Errorf("%v: %d shapes on the slide, %d on the master", format, len(plain.Shapes()), len(m.Shapes()))
		}

		for ext, read := range presentations(t, pres) {
			m, s := read.Masters()[0], read.Slides()
			shapes, l := m.Shapes(), s[0].Layout()
			if len(shapes) != 4 || shapes[2].Kind() != Rectangle || shapes[3].Kind() != Picture {
				t.Fatalf("%v to %s: %d shapes on the master", format, ext, len(shapes))
			}
			if c, _ := shapes[2].FillColor(); c != read.ThemeColor(Accent2) {
				t.Errorf("%v to %s: the bar is %v", format, ext, c)
			}
			if !l.MasterShapesHidden() || s[0].MasterShapesHidden() || !s[1].MasterShapesHidden() || s[1].Layout().MasterShapesHidden() {
				t.Errorf("%v to %s: the shapes of the master show, or not, on other pages", format, ext)
			}
			boxes := l.Shapes()
			if n := len(boxes); n != 3 || boxes[n-1].Text() != "Confidential" {
				t.Errorf("%v to %s: %d shapes on the layout", format, ext, n)
			}
			if g, ok := l.BackgroundGradient(); !ok || len(g.Stops) != 2 || g.Angle != 90 {
				t.Errorf("%v to %s: the background of the layout is %+v", format, ext, g)
			}
			if _, ok := s[0].BackgroundGradient(); ok || len(s[0].Shapes()) != 2 || len(s[1].Shapes()) != 1 {
				t.Errorf("%v to %s: the slides have %d and %d shapes, and a background", format, ext, len(s[0].Shapes()), len(s[1].Shapes()))
			}
			// The shapes of a master are removed as those of a slide.
			check(t, m.RemoveShape(shapes[2]))
			l.RemoveBackground()
			l.SetMasterShapesHidden(false)
			read = rereadPresentation(t, read)
			if l := read.Slides()[0].Layout(); len(read.Masters()[0].Shapes()) != 3 || l.MasterShapesHidden() {
				t.Errorf("%v to %s: %d shapes left on the master", format, ext, len(read.Masters()[0].Shapes()))
			} else if _, ok := l.BackgroundGradient(); ok {
				t.Errorf("%v to %s: the layout has its background still", format, ext)
			}
		}
	}
}

// A placeholder shows what its layout and its master give it, until it sets, or removes, its
// own.
func TestLooksOfPlaceholders(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		m := pres.Masters()[0]
		of, _ := m.Placeholder(TitlePlaceholder)
		of.SetFillColor(pres.ThemeColor(Accent1))
		check(t, of.SetOutline(RGB(0x80, 0, 0), Pt(2)))
		check(t, of.SetGlow(Glow{Radius: Pt(5), Color: RGB(0, 0x80, 0)}))
		check(t, of.SetVerticalAlignment(AlignTop))
		l := layoutOf(t, pres, TitleContentLayout)
		content, _ := l.Placeholder(ContentPlaceholder)
		content.SetFrame(Rect{X: Inch(2), Y: Inch(2), Width: Inch(8), Height: Inch(4)})

		first, second := slideOf(t, l), slideOf(t, l)
		check(t, first.SetTitle("as its master"))
		check(t, second.SetTitle("its own"))
		own, _ := second.Placeholder(TitlePlaceholder)
		own.SetFillColor(RGB(0xFF, 0xFF, 0))
		own.RemoveOutline()
		own.RemoveGlow()
		check(t, own.SetVerticalAlignment(AlignBottom))
		moved, _ := second.Placeholder(ContentPlaceholder)
		moved.SetFrame(Rect{X: Inch(3), Y: Inch(3), Width: Inch(6), Height: Inch(3)})

		for ext, read := range presentations(t, pres) {
			s := read.Slides()
			sh, _ := s[0].Placeholder(TitlePlaceholder)
			fill, _ := sh.FillColor()
			line, width, _ := sh.Outline()
			_, glows := sh.Glow()
			if v, _ := sh.VerticalAlignment(); fill != read.ThemeColor(Accent1) || line != RGB(0x80, 0, 0) || absLength(width-Pt(2)) > 360 || !glows || v != AlignTop {
				t.Errorf("%v to %s: the title shows a fill %v, an outline %v of %v, a glow %v, aligned %v", format, ext, fill, line, width, glows, v)
			}
			if sh, _ := s[0].Placeholder(ContentPlaceholder); absLength(sh.Frame().X-Inch(2)) > 360 || absLength(sh.Frame().Height-Inch(4)) > 360 {
				t.Errorf("%v to %s: the content is at %+v", format, ext, sh.Frame())
			}
			sh, _ = s[1].Placeholder(TitlePlaceholder)
			fill, _ = sh.FillColor()
			_, _, lined := sh.Outline()
			_, glows = sh.Glow()
			if v, _ := sh.VerticalAlignment(); fill != RGB(0xFF, 0xFF, 0) || lined || glows || v != AlignBottom {
				t.Errorf("%v to %s: the title of its own look shows a fill %v, an outline %v, a glow %v, aligned %v", format, ext, fill, lined, glows, v)
			}
			if sh, _ := s[1].Placeholder(ContentPlaceholder); absLength(sh.Frame().X-Inch(3)) > 360 || absLength(sh.Frame().Height-Inch(3)) > 360 {
				t.Errorf("%v to %s: the content moved is at %+v", format, ext, sh.Frame())
			}

			// What changes in the master or the layout changes for the slides that follow them.
			of, _ := read.Masters()[0].Placeholder(TitlePlaceholder)
			of.SetFillColor(RGB(1, 2, 3))
			sh, _ = s[0].Placeholder(TitlePlaceholder)
			if c, _ := sh.FillColor(); c.Hex() != "010203" {
				t.Errorf("%v to %s: the title does not follow its master: %v", format, ext, c)
			}
		}
	}
}

// A layout removed, or one of a master removed, gives no slide any more.
func TestSlidesOfRemovedLayouts(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		s := slideOf(t, layoutOf(t, pres, TitleOnlyLayout))
		l, err := pres.Masters()[0].AddLayout(TwoContentLayout)
		check(t, err)
		check(t, pres.Masters()[0].RemoveLayout(l))
		m := pres.AddMaster("Second")
		of := m.Layouts()[0]
		check(t, pres.RemoveMaster(m))
		for what, l := range map[string]*Layout{"a layout removed": l, "one of a master removed": of} {
			if _, err := l.AddSlide(); err == nil {
				t.Errorf("%v: %s gives a slide", format, what)
			}
			if err := s.SetLayout(l); err == nil {
				t.Errorf("%v: a slide takes %s", format, what)
			}
		}
		if read := rereadPresentation(t, pres); len(read.Slides()) != 1 || len(read.Masters()) != 1 {
			t.Errorf("%v: %d slides and %d masters are read", format, len(read.Slides()), len(read.Masters()))
		}
	}
}

// Placeholders cannot be grouped, as in office suites.
func TestPlaceholdersNotGrouped(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := slideOf(t, layoutOf(t, pres, TitleOnlyLayout))
	box := s.AddTextBox(Rect{Width: Inch(1), Height: Inch(1)}, "box")
	title, _ := s.Placeholder(TitlePlaceholder)
	if _, err := s.GroupShapes(box, title); err == nil {
		t.Error("a title is grouped")
	}
}

// The names of slides are kept, and a copy has none.
func TestSlideNames(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		named, other := pres.AddSlide(), pres.AddSlide()
		if named.Name() != "" {
			t.Errorf("%v: a new slide is called %q", format, named.Name())
		}
		named.SetName("Q3 & <forecast>")
		copied, err := pres.DuplicateSlide(1)
		check(t, err)
		if copied.Name() != "" || other.Name() != "" {
			t.Errorf("%v: the copy is called %q", format, copied.Name())
		}
		for ext, read := range presentations(t, pres) {
			var names []string
			for _, s := range read.Slides() {
				names = append(names, s.Name())
			}
			if !slices.Equal(names, []string{"Q3 & <forecast>", "", ""}) {
				t.Errorf("%v to %s: the slides are called %q", format, ext, names)
			}
		}
	}
}

// A master changed in a file read is the only part of it that changes.
func TestChangeOneMaster(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	pres.AddMaster("Second")
	slideOf(t, layoutOf(t, pres, TitleLayout))
	path := filepath.Join(t.TempDir(), "masters.pptx")
	check(t, pres.Save(path))
	read, err := OpenPresentation(path)
	check(t, err)
	before := written(t, read)
	read.Masters()[1].AddShape(Ellipse, Rect{Width: Inch(1), Height: Inch(1)})
	after := written(t, read)
	var changed []string
	for name := range after {
		if string(after[name]) != string(before[name]) {
			changed = append(changed, name)
		}
	}
	if !slices.Equal(changed, []string{"ppt/slideMasters/slideMaster2.xml"}) || len(after) != len(before) {
		t.Errorf("changed are %q", changed)
	}
	if !strings.Contains(string(after["ppt/slideMasters/slideMaster2.xml"]), `prst="ellipse"`) {
		t.Error("the shape is not written")
	}
}

// The styles of the text of a master, and what a layout sets in their place, are what the
// text of the slides shows.
func TestTextStyles(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		m := pres.Masters()[0]
		l := layoutOf(t, pres, TitleContentLayout)
		style := func(pg interface {
			Placeholder(role Placeholder) (*Shape, bool)
		}, role Placeholder, level int) *TextStyle {
			sh, ok := pg.Placeholder(role)
			if !ok {
				t.Fatalf("%v: no %v", format, role)
			}
			st, err := sh.TextStyle(level)
			check(t, err)
			return st
		}
		title := style(m, TitlePlaceholder, 1)
		title.SetBold(true)
		check(t, title.SetAlignment(AlignCenter))
		title.SetColor(m.ThemeColor(Accent1))
		first := style(m, ContentPlaceholder, 1)
		if b, ok := first.Bullet(); !ok || b != "•" {
			t.Errorf("%v: the content has the bullet %q", format, b)
		}
		check(t, first.SetBullet("–"))
		check(t, first.SetBulletColor(RGB(0xC0, 0, 0)))
		check(t, style(m, ContentPlaceholder, 2).SetNumbering(NumberLowerLetter, "%2)"))
		check(t, style(l, ContentPlaceholder, 1).SetSize(Pt(20)))
		if b, ok := style(l, ContentPlaceholder, 1).Bullet(); !ok || b != "–" {
			t.Errorf("%v: the layout has the bullet %q", format, b)
		}
		if m.model.Content[0].Run.Size != model.Some[int64](28*model.Point) || !m.model.Content[0].Run.Color.Set {
			t.Errorf("%v: the style of the master is %+v", format, m.model.Content[0])
		}

		s := slideOf(t, l)
		check(t, s.SetTitle("title"))
		for i, text := range []string{"one", "two"} {
			_, err := s.AddContentParagraph(text, i+1)
			check(t, err)
		}
		for ext, read := range presentations(t, pres) {
			s := read.Slides()[0]
			m := read.Masters()[0]
			sh, _ := m.Placeholder(TitlePlaceholder)
			st, err := sh.TextStyle(1)
			check(t, err)
			if bold, _ := st.Bold(); !bold {
				t.Errorf("%v to %s: the titles are not bold", format, ext)
			}
			if a, _ := st.Alignment(); a != AlignCenter {
				t.Errorf("%v to %s: the titles are aligned %v", format, ext, a)
			}
			if c, _ := st.Color(); c != read.ThemeColor(Accent1) {
				t.Errorf("%v to %s: the titles are %v", format, ext, c)
			}
			ps := s.ContentParagraphs()
			if b, _ := ps[0].Bullet(); b != "–" {
				t.Errorf("%v to %s: the first level has the bullet %q", format, ext, b)
			}
			if c, ok := ps[0].BulletColor(); !ok || c != RGB(0xC0, 0, 0) {
				t.Errorf("%v to %s: the first bullet is %v", format, ext, c)
			}
			if n, template, _ := ps[1].Numbering(); n != NumberLowerLetter || template != "%2)" {
				t.Errorf("%v to %s: the second level is numbered %v %q", format, ext, n, template)
			}
			sh, _ = s.Layout().Placeholder(ContentPlaceholder)
			st, err = sh.TextStyle(1)
			check(t, err)
			if size, _ := st.Size(); size != Pt(20) {
				t.Errorf("%v to %s: the layout has a text of %v", format, ext, size)
			}
		}

		// A shape that is no placeholder of a layout or a master has no text style.
		box := m.AddTextBox(Rect{Width: Inch(1), Height: Inch(1)}, "box")
		of, _ := s.Placeholder(TitlePlaceholder)
		on, _ := m.Placeholder(TitlePlaceholder)
		for what, get := range map[string]func() (*TextStyle, error){
			"a text box":       func() (*TextStyle, error) { return box.TextStyle(1) },
			"a title of slide": func() (*TextStyle, error) { return of.TextStyle(1) },
			"level 0":          func() (*TextStyle, error) { return on.TextStyle(0) },
			"level 10":         func() (*TextStyle, error) { return on.TextStyle(10) },
		} {
			if _, err := get(); err == nil {
				t.Errorf("%v: %s has a text style", format, what)
			}
		}

		// Another placeholder of a master has one of its own.
		date := &model.Shape{Placeholder: model.DatePlaceholder, Frame: model.Rect{Width: model.Inch, Height: model.Inch}}
		m.model.Shapes = append(m.model.Shapes, date)
		style(m, DatePlaceholder, 1).SetItalic(true)
		if len(date.Levels) != 1 || date.Levels[0].Run.Italic != model.Some(true) {
			t.Errorf("%v: the date has the style %+v", format, date.Levels)
		}
	}
}
