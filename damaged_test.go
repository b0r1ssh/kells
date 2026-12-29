package kells

import (
	"bytes"
	"errors"
	"io/fs"
	"slices"
	"testing"
)

// fullFile returns a file of the format f with text and a picture, and
// what its kind has besides: a style and a header, notes, or a second
// sheet.
func fullFile(t *testing.T, f Format) File {
	t.Helper()

	file, err := newFile(f.kind(), f)
	check(t, err)
	picture := testPNG(t, 4, 2)
	switch file := file.(type) {
	case *Document:
		check(t, file.AddParagraph("Title").SetStyle("Title"))
		_, err := file.AddParagraph("").AddPicture(Rect{}, picture)
		check(t, err)
		h, err := file.AddHeader(AllPages)
		check(t, err)
		h.AddParagraph("Header")
	case *Presentation:
		s, frame := file.AddSlide(), Rect{Width: Cm(2), Height: Cm(1)}
		s.AddTextBox(frame, "text")
		s.AddNotesParagraph("Notes")
		_, err := s.AddPicture(frame, picture)
		check(t, err)
	case *Workbook:
		for _, name := range []string{"One", "Two"} {
			s, err := file.AddSheet(name)
			check(t, err)
			check(t, s.SetCellText("A1", "text"))
			_, err = s.AddPicture("B2", picture)
			check(t, err)
		}
	}
	return file
}

// TestMissingParts takes each part out of a file in turn. A file opens
// without its styles, its theme or its pictures, as in office suites; one
// that lost some of its text does not: saved again, it would lose it for
// good.
func TestMissingParts(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		format Format
		want   []string // the parts without which the file does not open
	}{
		{Docx, []string{"_rels/.rels", "word/document.xml", "word/_rels/document.xml.rels", "word/header1.xml"}},
		{Odt, []string{"content.xml"}},
		{Pptx, []string{"_rels/.rels", "ppt/presentation.xml", "ppt/_rels/presentation.xml.rels", "ppt/notesSlides/notesSlide1.xml", "ppt/slides/slide1.xml"}},
		{Odp, []string{"content.xml"}},
		{Xlsx, []string{"_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml", "xl/sharedStrings.xml"}},
		{Ods, []string{"content.xml"}},
	} {
		parts, names := readZip(t, bytesOf(t, fullFile(t, tt.format)))
		var got []string
		for i, n := range names {
			if n == "mimetype" || n == "[Content_Types].xml" {
				continue // without it, any ZIP archive
			}
			_, err := readFrom(tt.format.kind(), rebuild(t, parts, slices.Delete(slices.Clone(names), i, i+1)))
			if err == nil {
				continue
			}
			got = append(got, n)
			if !errors.Is(err, ErrCorrupt) || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%v without %s: %v, want ErrCorrupt", tt.format, n, err)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%v does not open without\n%q, want\n%q", tt.format, got, tt.want)
		}
	}
}

// TestSheetsLeftOut checks that a workbook opens without the sheets kells
// does not read: a chart, and a module of Visual Basic, for which Excel
// writes no relationship.
func TestSheetsLeftOut(t *testing.T) {
	t.Parallel()

	parts, names := readZip(t, bytesOf(t, fullFile(t, Xlsx)))
	edit(t, parts, "xl/workbook.xml", "</sheets>", `<sheet name="Module" sheetId="8" r:id=""/><sheet name="Chart" sheetId="9" r:id="chart"/></sheets>`)
	edit(t, parts, "xl/_rels/workbook.xml.rels", "</Relationships>",
		`<Relationship Id="chart" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`)
	if got := len(openBook(t, rebuild(t, parts, names)).Sheets()); got != 2 {
		t.Errorf("%d sheets, want 2", got)
	}
}

// TestOtherContent checks that a part that holds something else than its
// content, or that of another version of the format, does not read as an
// empty one.
func TestOtherContent(t *testing.T) {
	t.Parallel()

	const spreadsheetML = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	for _, tt := range []struct {
		format         Format
		part, old, new string
		want           error
	}{
		{Docx, "word/document.xml", "w:document", "w:hdr", ErrCorrupt},
		{Docx, "word/header1.xml", "w:hdr", "w:document", ErrCorrupt},
		{Pptx, "ppt/presentation.xml", "p:presentation", "p:sld", ErrCorrupt},
		{Pptx, "ppt/slides/slide1.xml", "p:sld", "p:notes", ErrCorrupt},
		{Pptx, "ppt/notesSlides/notesSlide1.xml", "p:notes", "p:sld", ErrCorrupt},
		{Xlsx, "xl/worksheets/sheet1.xml", "worksheet", "chartsheet", ErrCorrupt},
		// The beta of Office 2007.
		{Xlsx, "xl/workbook.xml", spreadsheetML, "http://schemas.microsoft.com/office/excel/2006/2", ErrUnsupported},
		{Xlsx, "xl/sharedStrings.xml", spreadsheetML, "http://schemas.microsoft.com/office/excel/2006/2", ErrUnsupported},
		{Xlsx, "xl/_rels/workbook.xml.rels", `Id="rId1"`, `Id="other"`, ErrCorrupt},
		{Odt, "content.xml", "office:text", "office:texture-mode", ErrCorrupt},
		{Odp, "content.xml", "office:presentation", "office:drawing", ErrCorrupt},
		{Ods, "content.xml", "office:body", "office:bodies", ErrCorrupt},
	} {
		parts, names := readZip(t, bytesOf(t, fullFile(t, tt.format)))
		data := parts[tt.part]
		if parts[tt.part] = bytes.ReplaceAll(data, []byte(tt.old), []byte(tt.new)); bytes.Equal(parts[tt.part], data) {
			t.Fatalf("no %q in %s", tt.old, tt.part)
		}
		if _, err := readFrom(tt.format.kind(), rebuild(t, parts, names)); !errors.Is(err, tt.want) {
			t.Errorf("%s of %q: %v, want %v", tt.part, tt.new, err, tt.want)
		}
	}
}
