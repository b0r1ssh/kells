package kells

import (
	"reflect"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestDefaultFont(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		wb, _ := NewWorkbook(format)
		if name, size := wb.DefaultFont(); name != "Calibri" || size != Pt(11) {
			t.Errorf("a new workbook in %s of %v", name, size)
		}
		check(t, wb.SetDefaultFont("Georgia", Pt(12)))
		wb.model.Font.Bold, wb.model.Font.Color = model.Some(true), model.Some[model.Color](0x336699) // as files may have it
		s, _ := wb.AddSheet("S")
		check(t, s.SetCellText("A1", "like the others"))
		check(t, s.SetCellText("A2", "its own"))
		own, _ := s.Range("A2")
		own.SetFont("Calibri")
		check(t, own.SetSize(Pt(11)))
		own.SetBold(false)
		own.SetFontColor(RGB(0, 0, 0))
		check(t, s.SetCellText("A3", "italic"))
		i, _ := s.Range("A3")
		i.SetItalic(true)
		if format == Ods {
			wantIn(t, written(t, wb), "styles.xml", `<style:default-style style:family="table-cell">`, `fo:color="#336699"`, `<style:style style:name="Default" style:family="table-cell">`, `fo:color="#336699"`)
		}
		read := resaved(t, wb)
		if got, want := read.model.Font, wb.model.Font; got.Bold != want.Bold || got.Color != want.Color {
			t.Errorf("%v: default font %+v, want %+v", format, got, want)
		}
		if name, size := read.DefaultFont(); name != "Georgia" || size != Pt(12) {
			t.Errorf("%v: a default font of %s of %v", format, name, size)
		}
		if got, want := formattedCells(read), formattedCells(wb); !reflect.DeepEqual(got, want) {
			t.Errorf("%v:\n got %+v\nwant %+v", format, got, want)
		}
	}
	wb, _ := NewWorkbook(Ods)
	if wb.SetDefaultFont("", Pt(11)) == nil || wb.SetDefaultFont("Arial", 0) == nil || wb.SetDefaultFont("Arial", Pt(410)) == nil {
		t.Error("a default font without name or size was taken")
	}
}

// TestDefaultFontOds checks the font LibreOffice gives cells when a file
// states none, or no size.
func TestDefaultFontOds(t *testing.T) {
	t.Parallel()

	table := `<table:table table:name="S"><table:table-row><table:table-cell office:value-type="float" office:value="1"/></table:table-row></table:table>`
	if name, size := openBook(t, handmadeOds(t, "", table, "")).DefaultFont(); name != "Liberation Sans" || size != Pt(10) {
		t.Errorf("no default style: %s of %v", name, size)
	}
	style := `<style:default-style style:family="table-cell"><style:text-properties xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" fo:font-family="Arial"/></style:default-style>`
	if name, size := openBook(t, handmadeOds(t, style, table, "")).DefaultFont(); name != "Arial" || size != Pt(10) {
		t.Errorf("a default style without size: %s of %v", name, size)
	}
}

// A default font keeps the color of the text, that of the theme.
func TestDefaultFontColor(t *testing.T) {
	t.Parallel()

	wb, err := NewWorkbook(Xlsx)
	check(t, err)
	check(t, wb.SetThemeColor(Text1, RGB(0xFF, 0xFF, 0xFF)))
	check(t, wb.SetDefaultFont("Arial", Pt(10)))
	wantIn(t, written(t, wb), "xl/styles.xml", `<fonts count="1">`, `<color theme="1"/>`, `<name val="Arial"/>`)
}
