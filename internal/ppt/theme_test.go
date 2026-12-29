package ppt

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
)

// schemeAtom returns the ColorSchemeAtom of the colors cs, those of a slide.
func schemeAtom(cs ...model.Color) []byte {
	vs := make([]uint32, len(cs))
	for i, c := range cs {
		vs[i] = uint32(c>>16&0xFF | c&0xFF00 | c&0xFF<<16)
	}
	return rec(rtColorSchemeAtom, 1, le32(vs...))
}

// The first master gives the theme: the colors of its scheme, with the accents
// that PowerPoint 2007 makes of them, or the theme it keeps, and the fonts of
// its text. The slides of another scheme show its colors all the same.
func TestReadTheme(t *testing.T) {
	t.Parallel()

	const (
		main, second = 0x80000000, 0x80000001
		theme2007    = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="T">`
	)
	scheme := []model.Color{0x003366, 0xFFFFFF, 0x001122, 0xFFFF99, 0xBBE0E3, 0x333399, 0x009999, 0x99CC00}
	other := []model.Color{0xFFFFFF, 0x202020, 0x808080, 0x800000, 0xBBE0E3, 0xFF8000, 0x009999, 0x99CC00}
	// A box filled with the fills color, its text in the first accent, then
	// without any; a text box and a title without a color.
	colored := styles(2, 0, le32(0), append(le32(cfColor), 0, 0, 0, 5))
	text := func(typ uint32, recs ...[]byte) []byte {
		return rec(0xF00D, 0, append([][]byte{rec(rtTextHeaderAtom, 0, le32(typ)), rec(rtTextCharsAtom, 0, utf16le("x"))}, recs...)...)
	}
	shapes := func() []byte {
		return drawingOn(background(0x08000000),
			shape(1, 0, anchor(0, 0, 100, 100), props(0x0181, 0x08000004), text(4, colored)),
			shape(1, 0, anchor(0, 0, 100, 100), props(0x0181, 0x08000004), text(4)),
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), text(4)),
			shape(sptTextBox, 0, anchor(0, 0, 100, 100), text(0), placeholder(0x0D)),
			group([4]int32{0, 0, 100, 100}, append(props(propTableProperties, 1), anchor(0, 0, 100, 100)...), shape(1, 0, childAnchor(0, 0, 100, 100), textbox("x"))),
		)
	}
	master := func(scheme []model.Color, recs ...[]byte) []byte {
		title := rec(rtTxMasterStyleAtom, txTitle, le16(1), le32(0), le32(cfTypeface|cfColor), le16(1), []byte{0, 0, 0, 3})
		return rec(rtMainMaster, 0, append([][]byte{schemeAtom(scheme...), drawingOn(background(0x08000000)), title}, recs...)...)
	}
	fonts := rec(rtEnvironment, 0, rec(rtFontCollection, 0, fontAtom("Arial"), fontAtom("Georgia")))
	read := func(first []byte) *model.Presentation {
		t.Helper()
		doc := document(4320, 1, fonts, slideListOf(0, persistAtom(2, 256), persistAtom(3, 257), persistAtom(4, 258)), slideListOf(1, persistAtom(5, main), persistAtom(6, second)))
		p, _, err := readWith(compound(t, builtFile(doc, [][]byte{
			slide(main, fMasterScheme|fMasterBackground, shapes()), slide(second, fMasterScheme|fMasterBackground, shapes()), slide(main, 0, schemeAtom(other...), shapes()),
		}, [][]byte{first, master(other)})), "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// shown returns what a slide shows: its background, the fill and the text of
	// the first box, the text of the second, of the text box, of the title and
	// of the cell.
	shown := func(s *model.Slide) (background model.Filling, fill model.Color, texts [5]model.Opt[model.Color]) {
		for i := range texts {
			sh := s.Shapes[i]
			if sh.Table != nil {
				texts[i] = sh.Table.Cells[0][0].Paragraphs[0].Runs[0].Format.Color
			} else {
				texts[i] = sh.Paragraphs[0].Runs[0].Format.Color
			}
		}
		return s.Background, s.Shapes[0].Fill, texts
	}
	unset := model.Opt[model.Color]{}
	check := func(name string, p *model.Presentation, want model.Theme) {
		t.Helper()
		if *p.Theme != want {
			t.Fatalf("%s: the theme reads as %+v, want %+v", name, *p.Theme, want)
		}
		background, fill, texts := shown(p.Slides[0])
		if background != (model.Filling{}) || fill != want.At(model.Accent1) || texts != [5]model.Opt[model.Color]{model.Some(want.At(model.Accent2)), unset, unset, unset, unset} {
			t.Errorf("%s: the slide of the theme shows %+v, %s and %+v", name, background, fill.Hex(), texts)
		}
		for i, s := range p.Slides[1:] {
			background, fill, texts := shown(s)
			dark, title := model.Some[model.Color](0x202020), model.Some[model.Color](0x800000)
			if !background.Plain(0xFFFFFF) || fill != want.At(model.Accent1) || texts != [5]model.Opt[model.Color]{model.Some[model.Color](0xFF8000), dark, dark, title, dark} {
				t.Errorf("%s: slide %d, of another scheme, shows %+v, %s and %+v", name, i+2, background, fill.Hex(), texts)
			}
		}
	}

	made := model.Theme{
		Colors: [model.ThemeColors]model.Color{0x003366, 0xFFFFFF, 0x001122, 0xFFFF99, 0xBBE0E3, 0x333399, 0xAAADB8, 0xDADADA, 0xDAEDEF, 0x2D2D8A, 0x009999, 0x99CC00},
		Fonts:  model.DefaultTheme.Fonts,
	}
	made.Fonts[model.HeadingFont] = "Georgia"
	check("a scheme", read(master(scheme)), made)

	// The theme kept with the master gives what a scheme has not, if it has its
	// colors.
	kept := made
	kept.Colors[model.Accent3], kept.Colors[model.Accent6] = 0x123456, 0x654321
	kept.Fonts = [model.ThemeFonts]string{model.HeadingFont: "Verdana", model.BodyFont: "Tahoma"}
	want := kept
	want.Fonts[model.HeadingFont] = "Georgia"
	pack := func(th *model.Theme) []byte {
		return rec(rtRoundTripTheme, 0, packed(t, themePart, dml.ThemeXML(th, dml.DefaultColorMap)))
	}
	check("a theme", read(master(scheme, pack(&kept))), want)
	changed := kept
	changed.Colors[model.Accent2] = 0x990000
	check("a theme of other colors", read(master(scheme, pack(&changed))), made)
	check("a damaged theme", read(master(scheme, rec(rtRoundTripTheme, 0, packed(t, themePart, theme2007)))), made)

	// The map of its colors gives those of the scheme too.
	swapped := kept
	swapped.Colors[model.Background1], swapped.Colors[model.Text1], swapped.Colors[model.Background2], swapped.Colors[model.Text2] = kept.Colors[model.Text1], kept.Colors[model.Background1], kept.Colors[model.Text2], kept.Colors[model.Background2]
	colorMap := rec(rtRoundTripColorMap, 0, []byte(`<a:clrMap xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`))
	check("a theme and its map", read(master(scheme, pack(&swapped), colorMap)), want)
}

// A table style in the fonts of the theme kept with the master has them by name
// where the text of the master gives the presentation others.
func TestFontsOfTableStyle(t *testing.T) {
	t.Parallel()

	const (
		main   = 0x80000000
		ns     = ` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
		styles = `<a:tblStyleLst` + ns + ` def=""><a:tblStyle styleId="{0A1B2C3D-0000-4000-8000-000000000001}" styleName="House">` +
			`<a:firstRow><a:tcTxStyle><a:fontRef idx="major"/></a:tcTxStyle><a:tcStyle><a:tcBdr/></a:tcStyle></a:firstRow></a:tblStyle></a:tblStyleLst>`
	)
	title := rec(rtTxMasterStyleAtom, txTitle, le16(1), le32(0), le32(cfTypeface), le16(0))
	for _, tt := range []struct {
		name, want string
		master     [][]byte
	}{
		{"the same", "+mj-lt", nil},
		{"others", "Calibri Light", [][]byte{title}},
	} {
		master := append([][]byte{drawing(), rec(rtRoundTripTheme, 0, packed(t, themePart, dml.ThemeXML(nil, dml.DefaultColorMap)))}, tt.master...)
		doc := document(4320, 1, rec(rtEnvironment, 0, rec(rtFontCollection, 0, fontAtom("Georgia"))), slideListOf(0, persistAtom(2, 256)), slideListOf(1, persistAtom(3, main)),
			rec(rtRoundTripTableStyles, 0, packed(t, tableStylesPart, styles)))
		p, _, err := readWith(compound(t, builtFile(doc, [][]byte{slide(main, 0, drawing())}, [][]byte{rec(rtMainMaster, 0, master...)})), "")
		if err != nil {
			t.Fatal(err)
		}
		if len(p.TableStyles) != 1 || p.TableStyles[0].Parts[model.HeaderRow].Run.Font != tt.want {
			t.Errorf("%s: the theme has the fonts %q, and the styles are %+v", tt.name, p.Theme.OrDefault().Fonts, p.TableStyles)
		}
	}
}

// Without a master, or without the scheme of one, a presentation has the theme
// of the scheme PowerPoint gives it then.
func TestReadNoTheme(t *testing.T) {
	t.Parallel()

	const main = 0x80000000
	for _, tt := range []struct {
		name   string
		master []byte
		want   model.Color
	}{
		{"no scheme", rec(rtMainMaster, 0), 0xBBE0E3},
		{"a scheme cut short", rec(rtMainMaster, 0, schemeAtom(0xFFFFFF, 0)), 0xBBE0E3},
		{"no master", rec(rtSlide, 0), model.DefaultTheme.Colors[model.Accent1]},
	} {
		doc := document(4320, 1, slideListOf(0, persistAtom(2, 256)), slideListOf(1, persistAtom(3, main)))
		box := shape(1, 0, anchor(0, 0, 100, 100), props(0x0181, 0x08000004))
		p, _, err := readWith(compound(t, builtFile(doc, [][]byte{slide(main, fMasterScheme, drawing(box))}, [][]byte{tt.master})), "")
		if err != nil {
			t.Fatal(err)
		}
		accent := p.Theme.At(model.Accent1)
		if fill := p.Slides[0].Shapes[0].Fill; accent.RGB() != tt.want || fill.RGB() != 0xBBE0E3 || (fill == accent) != (tt.want == 0xBBE0E3) {
			t.Errorf("%s: the first accent reads as %s, and the shape as %s", tt.name, accent.Hex(), fill.Hex())
		}
	}
}
