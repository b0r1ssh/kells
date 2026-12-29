package kells

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
)

// tableFile is a file of any kind: what the three families do alike with the
// styles of their tables.
type tableFile interface {
	File
	AddTableStyle(name StyleName) (*TableStyle, error)
	RemoveTableStyle(name StyleName) error
	TableStyle(name StyleName) (*TableStyle, bool)
	TableStyles() []*TableStyle
}

// styledTable is what the tables of the three families have in common.
type styledTable interface {
	SetStyle(name StyleName) error
	Style() StyleName
	HeaderRow() bool
	BandedRows() bool
}

// newTableFile returns a file of format with count tables of three rows and
// two columns, without style.
func newTableFile(t *testing.T, format Format, count int) tableFile {
	t.Helper()
	switch format {
	case Docx, Odt:
		doc, err := NewDocument(format)
		check(t, err)
		for range count {
			_, err := doc.AddTable(3, 2)
			check(t, err)
		}
		return doc
	case Pptx, Odp:
		pres, err := NewPresentation(format)
		check(t, err)
		for range count {
			slideTable(t, pres, 3, 2)
		}
		return pres
	}
	wb, err := NewWorkbook(format)
	check(t, err)
	s, err := wb.AddSheet("Data")
	check(t, err)
	for i := range count {
		_, err := s.AddTable(fmt.Sprintf("A%d:B%d", 5*i+1, 5*i+3), fmt.Sprintf("List%d", i))
		check(t, err)
	}
	check(t, wb.RemoveTableStyle(StyleTableMedium2)) // that of new tables
	return wb
}

// tablesOf returns the tables of f, in order.
func tablesOf(f tableFile) []styledTable {
	var tables []styledTable
	switch f := f.(type) {
	case *Document:
		for _, tb := range f.Tables() {
			tables = append(tables, tb)
		}
	case *Presentation:
		for _, tb := range slideTables(f) {
			tables = append(tables, tb)
		}
	case *Workbook:
		for _, tb := range f.Sheets()[0].Tables() {
			tables = append(tables, tb)
		}
	}
	return tables
}

// rereadTables writes f and reads it back.
func rereadTables(t *testing.T, f tableFile) tableFile {
	t.Helper()
	switch f := f.(type) {
	case *Document:
		return reread(t, f)
	case *Presentation:
		return rereadPresentation(t, f)
	}
	return resaved(t, f.(*Workbook))
}

// firstCell returns the first cell of row, from 1, of tb.
func firstCell(t *testing.T, tb styledTable, row int) interface {
	SetFillColor(c Color)
	FillColor() (Color, bool)
} {
	t.Helper()
	if tb, ok := tb.(*Table); ok {
		c, err := tb.Cell(row, 1)
		check(t, err)
		return c
	}
	sheet := tb.(*SheetTable)
	r, err := sheet.sheet.Range(cellRef(sheet.model.Range.Top+row-1, 0))
	check(t, err)
	return r
}

// wantFills checks the fills that the first cells of the rows of the tables of
// f show, "" for none.
func wantFills(t *testing.T, name string, f tableFile, want ...[3]string) {
	t.Helper()
	tables := tablesOf(f)
	got := make([][3]string, len(tables))
	for i, tb := range tables {
		for row := range got[i] {
			if c, ok := firstCell(t, tb, row+1).FillColor(); ok {
				got[i][row] = c.Hex()
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%v, %s: fills\n%q\nwant\n%q", f.Format(), name, got, want)
	}
}

// styleNames returns the names of the table styles of f.
func styleNames(f tableFile) []StyleName {
	styles := f.TableStyles()
	names := make([]StyleName, len(styles))
	for i, s := range styles {
		names[i] = s.Name()
	}
	return names
}

// A table style removed takes the look it gave its tables with it, but not what
// their cells set, and the styles based on it take its base: in the three
// families, and in the files saved, those read and saved again included.
func TestRemoveTableStyle(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt, Pptx, Odp, Xlsx, Ods} {
		f := newTableFile(t, format, 3)
		add := func(name, base StyleName, part TablePart, fill Color) *TableStyle {
			s, err := f.AddTableStyle(name)
			check(t, err)
			check(t, s.SetBasedOn(base))
			p, err := s.Part(part)
			check(t, err)
			p.SetFillColor(fill)
			return s
		}
		add("Base", "", TableWhole, RGB(1, 1, 1))
		add("Middle", "Base", TableHeaderRow, RGB(2, 2, 2))
		top := add("Top", "Middle", TableOddRows, RGB(3, 3, 3))
		tables := tablesOf(f)
		for i, name := range []StyleName{"Base", "Middle", "Top"} {
			check(t, tables[i].SetStyle(name))
		}
		firstCell(t, tables[1], 3).SetFillColor(RGB(9, 9, 9))
		wantFills(t, "before", f, [3]string{"010101", "010101", "010101"}, [3]string{"020202", "010101", "090909"}, [3]string{"020202", "030303", "010101"})

		check(t, f.RemoveTableStyle("MIDDLE"))
		if err := f.RemoveTableStyle("Middle"); err == nil {
			t.Errorf("%v: a style removed twice", format)
		}
		if err := f.RemoveTableStyle(StyleTableGrid); err == nil {
			t.Errorf("%v: a ready-made style no table has removed", format)
		}
		if _, ok := f.TableStyle("Middle"); ok || top.BasedOn() != "Base" || !slices.Equal(styleNames(f), []StyleName{"Base", "Top"}) {
			t.Errorf("%v: the styles %q are left, Top based on %q", format, styleNames(f), top.BasedOn())
		}
		// Without a style, a table of a sheet has its header row all the same.
		if tb := tables[1]; tb.Style() != "" || tb.HeaderRow() != (format == Xlsx || format == Ods) || tables[2].Style() != "Top" || !tables[2].HeaderRow() {
			t.Errorf("%v: styles %q and %q, header rows %v and %v", format, tb.Style(), tables[2].Style(), tb.HeaderRow(), tables[2].HeaderRow())
		}
		left := [][3]string{{"010101", "010101", "010101"}, {"", "", "090909"}, {"010101", "030303", "010101"}}
		wantFills(t, "once removed", f, left...)

		read := rereadTables(t, f)
		wantFills(t, "read again", read, left...)
		keeps := format != Odt && format != Ods // which have no table styles
		if names := styleNames(read); keeps && !slices.Equal(names, []StyleName{"Base", "Top"}) || !keeps && len(names) > 0 {
			t.Errorf("%v: the styles %q read again", format, names)
		}
		if !keeps {
			continue
		}

		// None is left in a file once all are removed.
		check(t, read.RemoveTableStyle("Top"))
		check(t, read.RemoveTableStyle("Base"))
		read = rereadTables(t, read)
		wantFills(t, "without styles", read, [3]string{}, [3]string{"", "", "090909"}, [3]string{})
		if names := styleNames(read); len(names) > 0 {
			t.Errorf("%v: the styles %q come back", format, names)
		}
	}
}

// The style a file gives new tables stays that one, whatever the ID kells
// writes it under, until it is removed: new tables then have that of Office.
func TestStyleOfNewTables(t *testing.T) {
	t.Parallel()

	const house = "{6C462B91-8C94-8C2A-A903-45B341B840C8}" // the ID kells gives "House"
	for _, tt := range []struct {
		format        Format
		part          string
		edits         [][3]string // of the file kells writes: a part, what it holds and what goes in its place
		kept, removed string      // what the part holds then
	}{
		{
			Docx, "word/settings.xml", [][3]string{
				{"word/settings.xml", docxCompat, `<w:clickAndTypeStyle w:val="Corps-1"/><w:defaultTableStyle w:val="Maison-1"/>` + docxCompat},
				{"word/styles.xml", `w:styleId="House"`, `w:styleId="Maison-1"`},
				{"word/styles.xml", `w:styleId="Body"`, `w:styleId="Corps-1"`},
				{"word/document.xml", `<w:tblStyle w:val="House"/>`, `<w:tblStyle w:val="Maison-1"/>`},
			},
			`<w:clickAndTypeStyle w:val="Body"/><w:defaultTableStyle w:val="House"/><w:compat>`, `<w:clickAndTypeStyle w:val="Body"/><w:compat>`,
		},
		{
			Pptx, "ppt/tableStyles.xml", [][3]string{{"ppt/tableStyles.xml", ` def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"`, ` def="` + house + `"`}},
			` def="` + house + `"><a:tblStyle `, ` def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`,
		},
		{
			Xlsx, "xl/styles.xml", [][3]string{{"xl/styles.xml", ` defaultTableStyle="TableStyleMedium2" defaultPivotStyle="PivotStyleLight16"`, ` defaultTableStyle="house" defaultPivotStyle="PivotStyleLight1"`}},
			`<tableStyles count="1" defaultTableStyle="house" defaultPivotStyle="PivotStyleLight1"><tableStyle `, `<tableStyles count="0" defaultTableStyle="TableStyleMedium2" defaultPivotStyle="PivotStyleLight1"/>`,
		},
	} {
		f := newTableFile(t, tt.format, 1)
		s, err := f.AddTableStyle("House")
		check(t, err)
		whole, _ := s.Part(TableWhole)
		whole.SetBold(true)
		check(t, tablesOf(f)[0].SetStyle("House"))
		if doc, ok := f.(*Document); ok {
			_, err := doc.AddParagraphStyle("Body")
			check(t, err)
		}
		var b bytes.Buffer
		check(t, f.Write(&b))
		parts, names := readZip(t, b.Bytes())
		for _, e := range tt.edits {
			edit(t, parts, e[0], e[1], e[2])
		}
		src := rebuild(t, parts, names)
		read, err := openTables(src)
		check(t, err)
		wantIn(t, written(t, read), tt.part, tt.kept)
		check(t, read.RemoveTableStyle("House"))
		wantIn(t, written(t, read), tt.part, tt.removed)
	}
}

// openTables reads the file src, of any kind.
func openTables(src []byte) (tableFile, error) {
	r, size := bytes.NewReader(src), int64(len(src))
	if doc, err := ReadDocument(r, size); err == nil {
		return doc, nil
	}
	if pres, err := ReadPresentation(r, size); err == nil {
		return pres, nil
	}
	return ReadWorkbook(r, size)
}
