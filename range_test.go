package kells

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestRanges(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	s, _ := book.AddSheet("Data")
	for ref, want := range map[string]string{"B2": "B2", "a1:c3": "A1:C3", "C3:A1": "A1:C3", "B1:A2": "A1:B2", "XFD1048576": "XFD1048576"} {
		r, err := s.Range(ref)
		if err != nil || r.Ref() != want {
			t.Errorf("Range(%q) = %v, %v, want %s", ref, r, err, want)
		}
	}
	for _, ref := range []string{"", "A", "A1:", ":B2", "A1:B2:C3", "A0", "A1:XFE1", "A1:B1048576"} {
		if _, err := s.Range(ref); err == nil {
			t.Errorf("Range(%q) succeeded", ref)
		}
	}
}

func TestRangeFormat(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellText("A1", "kept"))
	r, _ := s.Range("A1:B2")
	r.SetFont("Arial")
	check(t, r.SetSize(Pt(12)))
	r.SetBold(true)
	r.SetItalic(false)
	r.SetStrikethrough(true)
	check(t, r.SetUnderline(UnderlineDouble))
	r.SetFontColor(RGB(0xFF, 0xFF, 0xFF))
	r.SetFillColor(RGB(0x44, 0x72, 0xC4))
	check(t, r.SetAlignment(AlignCenter))
	check(t, r.SetVerticalAlignment(AlignMiddle))
	r.SetWrapText(true)
	check(t, r.SetNumberFormat("0.0%"))

	// Every cell of the range takes the format, the value of A1 kept.
	for _, ref := range []string{"A1", "B2"} {
		c, _ := s.Range(ref)
		if c.Font() != "Arial" || c.NumberFormat() != "0.0%" {
			t.Errorf("%s: font %q, format %q", ref, c.Font(), c.NumberFormat())
		}
		if size, _ := c.Size(); size != Pt(12) {
			t.Errorf("%s: size %v", ref, size)
		}
	}
	if text, _ := s.CellText("A1"); text != "kept" {
		t.Errorf("A1 holds %q", text)
	}
	if c, _ := s.Cell("B2"); c.Type != EmptyCell {
		t.Errorf("B2 got a value: %+v", c)
	}
	for name, tt := range map[string]struct {
		get    func() (bool, bool)
		wantOn bool
	}{"Bold": {r.Bold, true}, "Italic": {r.Italic, false}, "Strikethrough": {r.Strikethrough, true}, "WrapText": {r.WrapText, true}} {
		if on, set := tt.get(); on != tt.wantOn || !set {
			t.Errorf("%s() = %v, %v", name, on, set)
		}
	}
	if u, _ := r.Underline(); u != UnderlineDouble {
		t.Errorf("Underline() = %v", u)
	}
	if c, _ := r.FontColor(); c != RGB(0xFF, 0xFF, 0xFF) {
		t.Errorf("FontColor() = %v", c)
	}
	if c, ok := r.FillColor(); !ok || c != RGB(0x44, 0x72, 0xC4) {
		t.Errorf("FillColor() = %v, %v", c, ok)
	}
	if a, _ := r.Alignment(); a != AlignCenter {
		t.Errorf("Alignment() = %v", a)
	}
	if v, _ := r.VerticalAlignment(); v != AlignMiddle {
		t.Errorf("VerticalAlignment() = %v", v)
	}

	// A value set afterwards keeps the format.
	check(t, s.SetCellNumber("B2", 0.25))
	b2, _ := s.Range("B2")
	if b2.NumberFormat() != "0.0%" {
		t.Error("SetCellNumber dropped the format")
	}
	r.RemoveFill()
	if _, ok := r.FillColor(); ok {
		t.Error("RemoveFill kept the fill")
	}
	check(t, r.SetNumberFormat("general"))
	if r.NumberFormat() != "" {
		t.Errorf("General kept as %q", r.NumberFormat())
	}

	for name, err := range map[string]error{
		"size 0":       r.SetSize(0),
		"size 410":     r.SetSize(Pt(410)),
		"underline":    r.SetUnderline(UnderlineWavy),
		"alignment":    r.SetAlignment(Alignment(9)),
		"vertical":     r.SetVerticalAlignment(VerticalAlignment(9)),
		"long format":  r.SetNumberFormat(strings.Repeat("0", 256)),
		"border style": r.SetBorder(BorderAll, BorderStyle(9), RGB(0, 0, 0)),
		"border sides": r.SetBorder(0, BorderThin, RGB(0, 0, 0)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	empty, _ := s.Range("F9")
	if _, set := empty.Bold(); set || empty.Font() != "" {
		t.Error("a cell without format reads one")
	}
}

func TestRangeBorders(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	s, _ := book.AddSheet("Data")
	all, _ := s.Range("A1:C3")
	check(t, all.SetBorder(BorderAll, BorderThin, RGB(0x80, 0x80, 0x80)))
	check(t, all.SetBorder(BorderOutline, BorderThick, RGB(0, 0, 0)))
	thin, thick := RGB(0x80, 0x80, 0x80), RGB(0, 0, 0)
	for _, tt := range []struct {
		ref                      string
		top, bottom, left, right BorderStyle
	}{
		{"A1", BorderThick, BorderThin, BorderThick, BorderThin},
		{"B2", BorderThin, BorderThin, BorderThin, BorderThin},
		{"C3", BorderThin, BorderThick, BorderThin, BorderThick},
		{"C1", BorderThick, BorderThin, BorderThin, BorderThick},
	} {
		c, _ := s.Range(tt.ref)
		for _, side := range []struct {
			side BorderSides
			want BorderStyle
		}{{BorderTop, tt.top}, {BorderBottom, tt.bottom}, {BorderLeft, tt.left}, {BorderRight, tt.right}} {
			style, col := c.Border(side.side)
			wantColor := thin
			if side.want == BorderThick {
				wantColor = thick
			}
			if style != side.want || col != wantColor {
				t.Errorf("%s side %d: %v %v, want %v %v", tt.ref, side.side, style, col, side.want, wantColor)
			}
		}
	}
	check(t, all.SetBorder(BorderAll, BorderNone, RGB(1, 2, 3)))
	b2, _ := s.Range("B2")
	if style, col := b2.Border(BorderTop); style != BorderNone || col != (Color{}) {
		t.Errorf("BorderNone left %v %v", style, col)
	}
}

func TestFormatsKeptOnce(t *testing.T) {
	t.Parallel()

	// A cell holds the place of its format, so that it stays small.
	if n := unsafe.Sizeof(model.Cell{}); n > 80 {
		t.Errorf("a cell takes %d bytes", n)
	}
	book, _ := NewWorkbook(Xlsx)
	s1, _ := book.AddSheet("One")
	s2, _ := book.AddSheet("Two")
	r1, _ := s1.Range("A1:J1000")
	r1.SetBold(true)
	r2, _ := s2.Range("B2")
	r2.SetBold(true)
	if n := len(book.model.Formats); n != 1 {
		t.Errorf("one format kept %d times", n)
	}
	c1, c2 := s1.model.Cell(999, 9), s2.model.Cell(1, 1)
	if c1.Format == 0 || c1.Format != c2.Format {
		t.Errorf("formats %d and %d", c1.Format, c2.Format)
	}
	// Around the range, the 4 corners and the 4 sides take a format each;
	// the inside keeps the bold one.
	check(t, r1.SetBorder(BorderOutline, BorderThin, RGB(0, 0, 0)))
	if n := len(book.model.Formats); n != 9 {
		t.Errorf("%d formats, want 9", n)
	}
	if inside := s1.model.Cell(500, 5); inside.Format != c2.Format {
		t.Errorf("the inside took format %d", inside.Format)
	}
}

// styledWorkbook returns a workbook whose cells take every format S2
// writes.
func styledWorkbook(t *testing.T, format Format) *Workbook {
	t.Helper()
	book, _ := NewWorkbook(format)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellText("A1", "Region"))
	check(t, s.SetCellNumber("B1", 1234.5))
	check(t, s.SetCellNumber("C1", 0.25))
	check(t, s.SetCellDate("D1", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)))
	check(t, s.SetCellDate("E1", time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)))
	h, _ := s.Range("A1")
	h.SetBold(true)
	h.SetFont("Arial")
	check(t, h.SetSize(Pt(12)))
	h.SetFontColor(RGB(0xFF, 0xFF, 0xFF))
	h.SetFillColor(RGB(0x44, 0x72, 0xC4))
	check(t, h.SetAlignment(AlignCenter))
	check(t, h.SetVerticalAlignment(AlignMiddle))
	h.SetWrapText(true)
	check(t, h.SetBorder(BorderTop, BorderThin, RGB(0, 0, 0)))
	check(t, h.SetBorder(BorderBottom, BorderDouble, RGB(0xC0, 0, 0)))
	b, _ := s.Range("B1")
	check(t, b.SetNumberFormat("#,##0.00"))
	c, _ := s.Range("C1")
	check(t, c.SetNumberFormat("0.0%"))
	d, _ := s.Range("D1")
	check(t, d.SetNumberFormat("dd/mm/yyyy"))
	empty, _ := s.Range("F1")
	empty.SetFillColor(RGB(0xFF, 0xF2, 0xCC))
	return book
}

func TestCellStylesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Xlsx: {
			"xl/styles.xml": {
				`<numFmts count="3"><numFmt numFmtId="164" formatCode="0.0%"/><numFmt numFmtId="165" formatCode="dd/mm/yyyy"/><numFmt numFmtId="166" formatCode="yyyy-mm-dd"/></numFmts>`,
				`<fonts count="2"><font><sz val="11"/><color theme="1"/><name val="Calibri"/><family val="2"/><scheme val="minor"/></font><font><b/><sz val="12"/><color rgb="FFFFFFFF"/><name val="Arial"/><family val="2"/></font></fonts>`,
				`<fills count="4"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF4472C4"/><bgColor indexed="64"/></patternFill></fill><fill><patternFill patternType="solid"><fgColor rgb="FFFFF2CC"/>`,
				`<borders count="2"><border><left/><right/><top/><bottom/><diagonal/></border><border><left/><right/><top style="thin"><color rgb="FF000000"/></top><bottom style="double"><color rgb="FFC00000"/></bottom><diagonal/></border></borders>`,
				`<xf numFmtId="0" fontId="1" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf>`,
				`<xf numFmtId="4" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>`,
				`<xf numFmtId="0" fontId="0" fillId="3" borderId="0" xfId="0" applyFill="1"/>`,
			},
			"xl/worksheets/sheet1.xml": {
				`<c r="A1" s="1" t="s"><v>0</v></c><c r="B1" s="2"><v>1234.5</v></c><c r="C1" s="3"><v>0.25</v></c><c r="D1" s="4"><v>46373</v></c><c r="E1" s="5"><v>46373</v></c><c r="F1" s="6"/>`,
			},
		},
		Ods: {
			"styles.xml": {`<style:default-style style:family="table-cell"><style:text-properties style:font-name="Calibri" style:font-name-asian="Calibri" style:font-name-complex="Calibri" fo:font-size="11pt" style:font-size-asian="11pt" style:font-size-complex="11pt"`},
			"content.xml": {
				`<office:font-face-decls><style:font-face style:name="Arial" svg:font-family="Arial"/></office:font-face-decls>`,
				`<style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties fo:background-color="#4472C4" fo:border-top="0.74pt solid #000000" fo:border-bottom="2.01pt double #C00000" style:border-line-width-bottom="0.03cm 0.03cm 0.03cm" fo:wrap-option="wrap" style:vertical-align="middle" style:text-align-source="fix"/><style:paragraph-properties fo:text-align="center"/><style:text-properties style:font-name="Arial" fo:font-size="12pt"`,
				`<style:style style:name="ce2" style:family="table-cell" style:data-style-name="N1"/>`,
				`<table:table-cell table:style-name="ce2" office:value-type="float" office:value="1234.5"><text:p>1,234.50</text:p></table:table-cell>`,
				`<table:table-cell table:style-name="ce3" office:value-type="percentage" office:value="0.25"><text:p>25.0%</text:p></table:table-cell>`,
				`<table:table-cell table:style-name="ce4" office:value-type="date" office:date-value="2026-12-17"><text:p>17/12/2026</text:p></table:table-cell>`,
				`<table:table-cell table:style-name="ce5" office:value-type="date" office:date-value="2026-12-17"><text:p>2026-12-17</text:p></table:table-cell>`,
				`<table:table-cell table:style-name="ce6"/>`,
				`<number:percentage-style style:name="N2">`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := styledWorkbook(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}
