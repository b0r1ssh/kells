package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestTables(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, err := doc.AddTable(3, 4)
	check(t, err)
	if tb.Rows() != 3 || tb.Columns() != 4 || len(doc.Tables()) != 1 {
		t.Errorf("a table of %d by %d, %d tables", tb.Rows(), tb.Columns(), len(doc.Tables()))
	}
	// New cells have thin black borders, as Word and LibreOffice insert them.
	c, err := tb.Cell(2, 3)
	check(t, err)
	for _, side := range []BorderSides{BorderTop, BorderBottom, BorderLeft, BorderRight} {
		if style, col := c.Border(side); style != BorderThin || col != RGB(0, 0, 0) {
			t.Errorf("new border %d: %v %v", side, style, col)
		}
	}
	if tb.ColumnWidths() != nil {
		t.Error("a new table has column widths")
	}

	c.AddParagraph("one")
	c.AddParagraph("two\tparts")
	if c.Text() != "one\ntwo\tparts" || len(c.Paragraphs()) != 2 {
		t.Errorf("Text() = %q", c.Text())
	}
	c.SetFillColor(RGB(0xFF, 0xF2, 0xCC))
	if col, ok := c.FillColor(); !ok || col != RGB(0xFF, 0xF2, 0xCC) {
		t.Errorf("FillColor() = %v, %v", col, ok)
	}
	c.RemoveFill()
	if _, ok := c.FillColor(); ok {
		t.Error("RemoveFill kept the fill")
	}
	check(t, c.SetBorder(BorderTop|BorderLeft, BorderDashed, RGB(0, 0, 0xC0)))
	if style, col := c.Border(BorderTop); style != BorderDashed || col != RGB(0, 0, 0xC0) {
		t.Errorf("top border %v %v", style, col)
	}
	if style, _ := c.Border(BorderBottom); style != BorderThin {
		t.Error("SetBorder changed the bottom")
	}
	check(t, c.SetBorder(BorderOutline, BorderNone, Color{}))
	if style, col := c.Border(BorderRight); style != BorderNone || col != (Color{}) {
		t.Errorf("BorderNone left %v %v", style, col)
	}

	check(t, tb.SetColumnWidths(Cm(2), Cm(3), Cm(4), Cm(5)))
	if w := tb.ColumnWidths(); len(w) != 4 || w[3] != Cm(5) {
		t.Errorf("ColumnWidths() = %v", w)
	}
	check(t, tb.SetColumnWidths())
	if tb.ColumnWidths() != nil {
		t.Error("SetColumnWidths() kept the widths")
	}

	other, _ := NewDocument(Odt)
	for name, err := range map[string]error{
		"no rows":      func() error { _, err := other.AddTable(0, 1); return err }(),
		"64 columns":   func() error { _, err := other.AddTable(1, 64); return err }(),
		"row 0":        func() error { _, err := tb.Cell(0, 1); return err }(),
		"column 5":     func() error { _, err := tb.Cell(1, 5); return err }(),
		"three widths": tb.SetColumnWidths(Cm(1), Cm(1), Cm(1)),
		"zero width":   tb.SetColumnWidths(Cm(1), 0, Cm(1), Cm(1)),
		"too wide":     tb.SetColumnWidths(Inch(6), Inch(6), Inch(6), Inch(6)),
		"border style": tb.SetBorder(BorderAll, BorderStyle(9), Color{}),
		"border sides": c.SetBorder(0, BorderThin, Color{}),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTableBorders(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	tb, _ := doc.AddTable(3, 3)
	// A side a cell shares with another is one line: both cells draw it.
	mid, _ := tb.Cell(2, 2)
	check(t, mid.SetBorder(BorderBottom|BorderRight, BorderDashed, RGB(0, 0, 0xC0)))
	below, _ := tb.Cell(3, 2)
	right, _ := tb.Cell(2, 3)
	if style, col := below.Border(BorderTop); style != BorderDashed || col != RGB(0, 0, 0xC0) {
		t.Errorf("the cell below: top %v %v", style, col)
	}
	if style, _ := right.Border(BorderLeft); style != BorderDashed {
		t.Errorf("the cell on the right: left %v", style)
	}
	corner, _ := tb.Cell(3, 3)
	check(t, corner.SetBorder(BorderBottom|BorderRight, BorderThick, RGB(0, 0, 0))) // no cell across: nothing else

	check(t, tb.SetBorder(BorderAll, BorderThin, RGB(0x80, 0x80, 0x80)))
	check(t, tb.SetBorder(BorderOutline, BorderThick, RGB(0, 0, 0)))
	for _, tt := range []struct {
		row, col                 int
		top, bottom, left, right BorderStyle
	}{
		{1, 1, BorderThick, BorderThin, BorderThick, BorderThin},
		{2, 2, BorderThin, BorderThin, BorderThin, BorderThin},
		{3, 3, BorderThin, BorderThick, BorderThin, BorderThick},
	} {
		c, _ := tb.Cell(tt.row, tt.col)
		for side, want := range map[BorderSides]BorderStyle{BorderTop: tt.top, BorderBottom: tt.bottom, BorderLeft: tt.left, BorderRight: tt.right} {
			if style, _ := c.Border(side); style != want {
				t.Errorf("cell %d, %d side %d: %v, want %v", tt.row, tt.col, side, style, want)
			}
		}
	}
}

func TestTableMerges(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(4, 4)
	check(t, tb.MergeCells(1, 1, 1, 4))
	check(t, tb.MergeCells(2, 1, 3, 1))
	for _, tt := range []struct{ row, col, rows, cols int }{
		{1, 1, 1, 4}, {1, 2, 0, 0}, {2, 1, 3, 1}, {4, 1, 0, 0}, {2, 2, 1, 1}, {5, 1, 0, 0},
	} {
		if rows, cols := tb.CellSpan(tt.row, tt.col); rows != tt.rows || cols != tt.cols {
			t.Errorf("CellSpan(%d, %d) = %d, %d, want %d, %d", tt.row, tt.col, rows, cols, tt.rows, tt.cols)
		}
	}
	for name, err := range map[string]error{
		"one cell":      tb.MergeCells(2, 2, 1, 1),
		"overlap":       tb.MergeCells(1, 4, 2, 1),
		"out of table":  tb.MergeCells(3, 3, 2, 3),
		"no rows":       tb.MergeCells(2, 2, 0, 2),
		"start outside": tb.MergeCells(0, 1, 2, 2),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	tb.UnmergeCells(3, 1) // a cell inside the range
	if rows, cols := tb.CellSpan(2, 1); rows != 1 || cols != 1 {
		t.Errorf("after UnmergeCells: %d, %d", rows, cols)
	}
}

// tablesDocument returns a document of every table D4 writes: merged
// cells across rows and columns, a fill, a double border, fixed widths
// without borders, and two tables that follow each other.
func tablesDocument(t *testing.T, format Format) *Document {
	t.Helper()

	doc, _ := NewDocument(format)
	a, _ := doc.AddTable(2, 3)
	check(t, a.MergeCells(1, 1, 2, 2))
	c, _ := a.Cell(1, 1)
	c.AddParagraph("merged")
	c.SetFillColor(RGB(0xDD, 0xEB, 0xF7))
	c3, _ := a.Cell(2, 3)
	check(t, c3.SetBorder(BorderBottom, BorderDouble, RGB(0xC0, 0, 0)))
	b, _ := doc.AddTable(1, 2)
	check(t, b.SetColumnWidths(Cm(3), Cm(2)))
	check(t, b.SetBorder(BorderAll, BorderNone, Color{}))
	return doc
}

func TestTablesWritten(t *testing.T) {
	t.Parallel()

	thin := func(side string) string {
		return `<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="000000"/>`
	}
	wants := map[Format]map[string][]string{
		Docx: {
			"word/document.xml": {
				// Word takes the margins of cells from a table style the
				// document lacks: each table gives them.
				`<w:body><w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid><w:gridCol w:w="3120"/><w:gridCol w:w="3120"/><w:gridCol w:w="3120"/></w:tblGrid>`,
				// The merged range: its first cell spans two columns and
				// starts the rows it spans, without the borders inside it.
				`<w:tr><w:tc><w:tcPr><w:tcW w:w="6240" w:type="dxa"/><w:gridSpan w:val="2"/><w:vMerge w:val="restart"/><w:tcBorders>` + thin("top") + thin("left") + thin("right") +
					`</w:tcBorders><w:shd w:val="clear" w:color="auto" w:fill="DDEBF7"/></w:tcPr><w:p><w:r><w:t>merged</w:t></w:r></w:p></w:tc>`,
				`<w:tr><w:tc><w:tcPr><w:tcW w:w="6240" w:type="dxa"/><w:gridSpan w:val="2"/><w:vMerge/><w:tcBorders>` + thin("left") + thin("bottom") + thin("right") + `</w:tcBorders>`,
				`<w:bottom w:val="double" w:sz="4" w:space="0" w:color="C00000"/>`,
				// Two tables apart, and a paragraph after the last.
				`</w:tbl><w:p/><w:tbl><w:tblPr><w:tblW w:w="2835" w:type="dxa"/><w:tblLayout w:type="fixed"/><w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid><w:gridCol w:w="1701"/><w:gridCol w:w="1134"/></w:tblGrid>` +
					`<w:tr><w:tc><w:tcPr><w:tcW w:w="1701" w:type="dxa"/></w:tcPr><w:p/></w:tc><w:tc><w:tcPr><w:tcW w:w="1134" w:type="dxa"/></w:tcPr><w:p/></w:tc></w:tr></w:tbl><w:p/><w:sectPr>`,
			},
		},
		Odt: {
			"content.xml": {
				`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"`,
				`<style:style style:name="Table1" style:family="table"><style:table-properties table:align="margins" table:border-model="collapsing"/></style:style>` +
					`<style:style style:name="Table1.A" style:family="table-column"><style:table-column-properties style:rel-column-width="1*"/></style:style>` +
					`<style:style style:name="Table2" style:family="table"><style:table-properties style:width="5cm" table:align="left" table:border-model="collapsing"/></style:style>` +
					`<style:style style:name="Table2.C1" style:family="table-column"><style:table-column-properties style:column-width="3cm"/></style:style>`,
				`<style:style style:name="Cell1" style:family="table-cell"><style:table-cell-properties fo:padding-top="0cm" fo:padding-bottom="0cm" fo:padding-left="0.1905cm" fo:padding-right="0.1905cm" fo:background-color="#DDEBF7" fo:border-top="0.5pt solid #000000"`,
				`fo:border-bottom="1.5pt double #C00000" style:border-line-width-bottom="0.5pt 0.5pt 0.5pt"`,
				`fo:border-top="none" fo:border-left="none" fo:border-bottom="none" fo:border-right="none"`,
				`<table:table table:name="Table1" table:style-name="Table1"><table:table-column table:style-name="Table1.A" table:number-columns-repeated="3"/>` +
					`<table:table-row><table:table-cell table:style-name="Cell1" table:number-columns-spanned="2" table:number-rows-spanned="2" office:value-type="string"><text:p>merged</text:p></table:table-cell><table:covered-table-cell/>` +
					`<table:table-cell table:style-name="Cell2" office:value-type="string"><text:p/></table:table-cell></table:table-row>` +
					`<table:table-row><table:covered-table-cell/><table:covered-table-cell/><table:table-cell table:style-name="Cell3" office:value-type="string"><text:p/></table:table-cell></table:table-row></table:table>` +
					`<text:p/><table:table table:name="Table2" table:style-name="Table2"><table:table-column table:style-name="Table2.C1"/><table:table-column table:style-name="Table2.C2"/>`,
			},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := tablesDocument(t, format).Write(&b); err != nil {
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

// TestTableParagraphs checks the links and the list items in cells: their
// relationships and numbering, and the lists of a cell continuing those of
// the body.
func TestTableParagraphs(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		l := doc.AddNumberedList()
		l.AddItem("before", 1)
		tb, _ := doc.AddTable(1, 1)
		c, _ := tb.Cell(1, 1)
		c.AddParagraph("").AddLink("site", "https://example.com/cell")
		check(t, c.AddParagraph("in the cell").SetList(l, 1))
		var b bytes.Buffer
		check(t, doc.Write(&b))
		got, _ := readZip(t, b.Bytes())
		all := ""
		for _, data := range got {
			all += string(data)
		}
		wants := []string{`https://example.com/cell`}
		if format == Docx {
			wants = append(wants, `<w:tc><w:tcPr><w:tcW w:w="9360" w:type="dxa"/>`,
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>in the cell</w:t>`)
		} else {
			wants = append(wants, `<text:a xlink:type="simple" xlink:href="https://example.com/cell">site</text:a>`,
				`<text:list xml:id="list2" text:style-name="L1" text:continue-list="list1"><text:list-item><text:p>in the cell</text:p>`)
		}
		for _, w := range wants {
			if !strings.Contains(all, w) {
				t.Errorf("%v: no %s", format, w)
			}
		}
	}
}
