package kells

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestRunGettersUnset(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	r := doc.AddParagraph("").AddText("x")
	if r.Font() != "" || r.EastAsianFont() != "" || r.ComplexScriptFont() != "" || r.Language() != "" {
		t.Error("fonts or language set")
	}
	for name, get := range map[string]func() (bool, bool){
		"Bold": r.Bold, "Italic": r.Italic, "Strikethrough": r.Strikethrough, "AllCaps": r.AllCaps,
		"SmallCaps": r.SmallCaps, "Superscript": r.Superscript, "Subscript": r.Subscript,
	} {
		if on, set := get(); on || set {
			t.Errorf("%s() = %v, %v", name, on, set)
		}
	}
	if v, set := r.Size(); v != 0 || set {
		t.Errorf("Size() = %v, %v", v, set)
	}
	if v, set := r.LetterSpacing(); v != 0 || set {
		t.Errorf("LetterSpacing() = %v, %v", v, set)
	}
	if v, set := r.Underline(); v != UnderlineNone || set {
		t.Errorf("Underline() = %v, %v", v, set)
	}
	if c, set := r.Color(); c != (Color{}) || set {
		t.Errorf("Color() = %v, %v", c, set)
	}
	if c, set := r.Highlight(); c != (Color{}) || set {
		t.Errorf("Highlight() = %v, %v", c, set)
	}
}

func TestRunGetters(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	r := doc.AddParagraph("").AddText("x")
	r.SetFont("Arial")
	r.SetEastAsianFont("MS Mincho")
	r.SetComplexScriptFont("Arial Unicode MS")
	check(t, r.SetLanguage("fr-FR"))
	check(t, r.SetSize(Pt(14)))
	r.SetBold(true)
	r.SetItalic(false)
	r.SetStrikethrough(true)
	r.SetAllCaps(false)
	r.SetSmallCaps(true)
	r.SetColor(RGB(0xC0, 0x12, 0x34))
	r.SetHighlight(RGB(0xFF, 0xFF, 0))
	check(t, r.SetLetterSpacing(-Pt(0.5)))

	if r.Font() != "Arial" || r.EastAsianFont() != "MS Mincho" || r.ComplexScriptFont() != "Arial Unicode MS" || r.Language() != "fr-FR" {
		t.Errorf("fonts %q %q %q, language %q", r.Font(), r.EastAsianFont(), r.ComplexScriptFont(), r.Language())
	}
	for name, tt := range map[string]struct {
		get    func() (bool, bool)
		wantOn bool
	}{
		"Bold": {r.Bold, true}, "Italic": {r.Italic, false}, "Strikethrough": {r.Strikethrough, true},
		"AllCaps": {r.AllCaps, false}, "SmallCaps": {r.SmallCaps, true},
	} {
		if on, set := tt.get(); on != tt.wantOn || !set {
			t.Errorf("%s() = %v, %v, want %v, true", name, on, set, tt.wantOn)
		}
	}
	if v, set := r.Size(); v != Pt(14) || !set {
		t.Errorf("Size() = %v, %v", v, set)
	}
	if v, set := r.LetterSpacing(); v != -Pt(0.5) || !set {
		t.Errorf("LetterSpacing() = %v, %v", v, set)
	}
	if c, set := r.Color(); c != RGB(0xC0, 0x12, 0x34) || !set {
		t.Errorf("Color() = %v, %v", c, set)
	}
	if c, set := r.Highlight(); c != RGB(0xFF, 0xFF, 0) || !set {
		t.Errorf("Highlight() = %v, %v", c, set)
	}
	for u := UnderlineNone; u <= UnderlineWavy; u++ {
		check(t, r.SetUnderline(u))
		if got, set := r.Underline(); got != u || !set {
			t.Errorf("Underline() = %v, %v, want %v", got, set, u)
		}
	}

	r.SetSuperscript(true)
	if on, set := r.Superscript(); !on || !set {
		t.Errorf("Superscript() = %v, %v", on, set)
	}
	if on, set := r.Subscript(); on || !set {
		t.Errorf("Subscript() of a superscript = %v, %v", on, set)
	}
	r.SetSubscript(true)
	if on, _ := r.Subscript(); !on {
		t.Error("Subscript() off after SetSubscript(true)")
	}
	r.SetSubscript(false)
	if sup, _ := r.Superscript(); sup {
		t.Error("Superscript() on after SetSubscript(false)")
	}
	if sub, set := r.Subscript(); sub || !set {
		t.Errorf("Subscript() = %v, %v after SetSubscript(false)", sub, set)
	}
}

func TestParagraphGetters(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	p := doc.AddParagraph("x")
	if _, set := p.Alignment(); set {
		t.Error("Alignment set")
	}
	if _, _, _, set := p.Indentation(); set {
		t.Error("Indentation set")
	}
	if _, _, set := p.Spacing(); set {
		t.Error("Spacing set")
	}
	if _, set := p.LineSpacing(); set {
		t.Error("LineSpacing set")
	}
	if on, set := p.RightToLeft(); on || set {
		t.Error("RightToLeft set")
	}

	for a := AlignLeft; a <= AlignJustify; a++ {
		check(t, p.SetAlignment(a))
		if got, set := p.Alignment(); got != a || !set {
			t.Errorf("Alignment() = %v, %v, want %v", got, set, a)
		}
	}
	p.SetIndentation(Cm(1), Cm(0.5), -Cm(0.5))
	if l, r, f, set := p.Indentation(); l != Cm(1) || r != Cm(0.5) || f != -Cm(0.5) || !set {
		t.Errorf("Indentation() = %v %v %v %v", l, r, f, set)
	}
	check(t, p.SetSpacing(Pt(6), Pt(12)))
	if b, a, set := p.Spacing(); b != Pt(6) || a != Pt(12) || !set {
		t.Errorf("Spacing() = %v %v %v", b, a, set)
	}
	p.SetRightToLeft(false)
	if on, set := p.RightToLeft(); on || !set {
		t.Errorf("RightToLeft() = %v, %v", on, set)
	}
	for _, tt := range []struct {
		set  func() error
		want LineSpacing
	}{
		{func() error { return p.SetLineSpacingMultiple(1.5) }, LineSpacing{Rule: LineSpacingMultiple, Multiple: 1.5}},
		{func() error { return p.SetLineSpacingExact(Pt(18)) }, LineSpacing{Rule: LineSpacingExact, Height: Pt(18)}},
		{func() error { return p.SetLineSpacingAtLeast(Pt(14)) }, LineSpacing{Rule: LineSpacingAtLeast, Height: Pt(14)}},
	} {
		if err := tt.set(); err != nil {
			t.Fatal(err)
		}
		if got, set := p.LineSpacing(); got != tt.want || !set {
			t.Errorf("LineSpacing() = %+v, %v, want %+v", got, set, tt.want)
		}
	}

	// A file read may set one indent alone.
	q := doc.AddParagraph("y")
	q.model.Format.IndentLeft = model.Some(int64(Cm(2)))
	if l, r, f, set := q.Indentation(); l != Cm(2) || r != 0 || f != 0 || !set {
		t.Errorf("Indentation() of a left indent alone = %v %v %v %v", l, r, f, set)
	}
	q.model.Format.SpaceAfter = model.Some(int64(Pt(3)))
	if b, a, set := q.Spacing(); b != 0 || a != Pt(3) || !set {
		t.Errorf("Spacing() of a space after alone = %v %v %v", b, a, set)
	}
}

// TestTextBoxGetters checks that the paragraphs of text boxes, which share
// the type of those of documents, read back the same.
func TestTextBoxGetters(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(10), Height: Cm(2)}, "")
	p := box.Paragraphs()[0]
	r := p.AddText("x")
	r.SetBold(true)
	check(t, p.SetAlignment(AlignCenter))
	again := pres.Slides()[0].Shapes()[0].Paragraphs()[0]
	if a, _ := again.Alignment(); a != AlignCenter {
		t.Errorf("Alignment() = %v", a)
	}
	if on, _ := again.Runs()[0].Bold(); !on {
		t.Error("Bold() off")
	}
}
