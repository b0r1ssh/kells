package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestColumnsAndRows(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	s, _ := book.AddSheet("Data")
	check(t, s.SetColumnWidth("b", Cm(3)))
	check(t, s.SetColumnWidth("F:D", Cm(2)))
	for col, want := range map[string]Length{"B": Cm(3), "D": Cm(2), "E": Cm(2), "F": Cm(2)} {
		if w, ok := s.ColumnWidth(col); !ok || w != want {
			t.Errorf("ColumnWidth(%s) = %v, %v", col, w, ok)
		}
	}
	for _, col := range []string{"A", "C", "G", "A1", ""} {
		if _, ok := s.ColumnWidth(col); ok {
			t.Errorf("ColumnWidth(%q) set", col)
		}
	}
	check(t, s.SetColumnHidden("C:D", true))
	if !s.ColumnHidden("C") || !s.ColumnHidden("D") || s.ColumnHidden("E") {
		t.Error("hidden columns")
	}
	check(t, s.SetColumnHidden("D", false))
	if s.ColumnHidden("D") {
		t.Error("D still hidden")
	}
	if w, ok := s.ColumnWidth("D"); !ok || w != Cm(2) {
		t.Error("showing D lost its width")
	}
	check(t, s.SetColumnHidden("Z", false)) // showing a column shown adds nothing
	if len(s.model.Columns) != 5 {
		t.Errorf("%d column entries, want 5", len(s.model.Columns))
	}

	check(t, s.SetRowHeight(2, Pt(30)))
	if h, ok := s.RowHeight(2); !ok || h != Pt(30) {
		t.Errorf("RowHeight(2) = %v, %v", h, ok)
	}
	if _, ok := s.RowHeight(3); ok {
		t.Error("RowHeight(3) set")
	}
	check(t, s.SetRowHidden(5, true))
	if !s.RowHidden(5) || s.RowHidden(2) || s.RowHidden(0) {
		t.Error("hidden rows")
	}
	check(t, s.SetCellText("B5", "kept")) // a value keeps the row hidden
	if !s.RowHidden(5) {
		t.Error("a value showed row 5")
	}
	if text, _ := s.CellText("B5"); text != "kept" {
		t.Errorf("B5 holds %q", text)
	}
	check(t, s.SetRowHidden(5, false))
	check(t, s.SetRowHidden(9, false))
	if s.RowHidden(5) || s.model.Row(8) != nil {
		t.Error("showing rows")
	}

	for name, err := range map[string]error{
		"cell for column":   s.SetColumnWidth("A1", Cm(1)),
		"no column":         s.SetColumnWidth("", Cm(1)),
		"past XFD":          s.SetColumnWidth("XFE", Cm(1)),
		"four letters":      s.SetColumnHidden("AAAA", true),
		"bad span":          s.SetColumnHidden("A:", true),
		"zero width":        s.SetColumnWidth("A", 0),
		"too wide":          s.SetColumnWidth("A", maxColumnWidth+1),
		"row 0":             s.SetRowHeight(0, Pt(10)),
		"row past the last": s.SetRowHidden(maxRows+1, true),
		"zero height":       s.SetRowHeight(1, 0),
		"too high":          s.SetRowHeight(1, Pt(410)),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSheetView(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Ods)
	if book.ActiveSheet() != nil {
		t.Error("a workbook without sheets has an active one")
	}
	a, _ := book.AddSheet("A")
	b, _ := book.AddSheet("B")
	c, _ := book.AddSheet("C")
	if book.ActiveSheet().Name() != "A" {
		t.Error("the first sheet is not active")
	}

	check(t, a.SetFrozenPanes(1, 2))
	if rows, cols := a.FrozenPanes(); rows != 1 || cols != 2 {
		t.Errorf("FrozenPanes() = %d, %d", rows, cols)
	}
	check(t, a.SetFrozenPanes(0, 0))
	if rows, cols := a.FrozenPanes(); rows != 0 || cols != 0 {
		t.Error("unfreezing")
	}

	a.SetTabColor(RGB(0xC0, 0, 0))
	if col, ok := a.TabColor(); !ok || col != RGB(0xC0, 0, 0) {
		t.Errorf("TabColor() = %v, %v", col, ok)
	}
	a.RemoveTabColor()
	if _, ok := a.TabColor(); ok {
		t.Error("RemoveTabColor kept the color")
	}

	check(t, book.SetActiveSheet(b))
	check(t, b.SetHidden(true)) // hiding the active sheet activates the first shown
	if !b.Hidden() || book.ActiveSheet().Name() != "A" {
		t.Errorf("hidden %v, active %s", b.Hidden(), book.ActiveSheet().Name())
	}
	check(t, a.SetHidden(true))
	if book.ActiveSheet().Name() != "C" {
		t.Errorf("active %s, want C", book.ActiveSheet().Name())
	}
	other, _ := NewWorkbook(Ods)
	o, _ := other.AddSheet("O")
	for name, err := range map[string]error{
		"last sheet shown": c.SetHidden(true),
		"hidden sheet":     book.SetActiveSheet(a),
		"other workbook":   book.SetActiveSheet(o),
		"nil sheet":        book.SetActiveSheet(nil),
		"negative rows":    c.SetFrozenPanes(-1, 0),
		"all the columns":  c.SetFrozenPanes(0, maxCols),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	check(t, a.SetHidden(false))
	check(t, book.SetActiveSheet(a))
}

func TestMerges(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	s, _ := book.AddSheet("Data")
	for _, ref := range []string{"C3:D4", "A1:B1", "E1:E2"} {
		r, _ := s.Range(ref)
		check(t, r.Merge())
	}
	if got := strings.Join(s.MergedCells(), " "); got != "A1:B1 E1:E2 C3:D4" {
		t.Errorf("MergedCells() = %s", got)
	}
	for _, ref := range []string{"B1", "A1:C1", "D4:F6", "A2:A1", "E2"} {
		r, _ := s.Range(ref)
		if r.Merge() == nil {
			t.Errorf("merging %s: no error", ref)
		}
	}
	r, _ := s.Range("B1:E1")
	r.Unmerge()
	if got := strings.Join(s.MergedCells(), " "); got != "C3:D4" {
		t.Errorf("after Unmerge: %s", got)
	}
}

// layoutWorkbook returns a workbook of every layout S3 writes.
func layoutWorkbook(t *testing.T, format Format) *Workbook {
	t.Helper()

	book, _ := NewWorkbook(format)
	s, _ := book.AddSheet("Data")
	check(t, s.SetCellText("A1", "title"))
	check(t, s.SetCellText("B3", "b3"))
	check(t, s.SetCellNumber("C3", 3)) // covered by B3:C4, kept
	for _, ref := range []string{"A1:C1", "B3:C4", "E2:E3"} {
		r, _ := s.Range(ref)
		check(t, r.Merge())
	}
	check(t, s.SetColumnWidth("A", Cm(4)))
	check(t, s.SetColumnWidth("B:C", Cm(2)))
	check(t, s.SetColumnHidden("D", true))
	check(t, s.SetRowHeight(1, Pt(30)))
	check(t, s.SetRowHidden(6, true))
	check(t, s.SetFrozenPanes(1, 2))
	s.SetTabColor(RGB(0xC0, 0, 0))
	h, _ := book.AddSheet("Hidden")
	check(t, h.SetHidden(true))
	o, _ := book.AddSheet("Other")
	check(t, o.SetFrozenPanes(3, 0))
	check(t, book.SetActiveSheet(o))
	return book
}

func TestLayoutWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Xlsx: {
			"xl/workbook.xml": {
				`<bookViews><workbookView activeTab="2"/></bookViews>`,
				`<sheet name="Hidden" sheetId="2" state="hidden" r:id="rId2"/>`,
			},
			"xl/worksheets/sheet1.xml": {
				`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetPr><tabColor rgb="FFC00000"/></sheetPr>` +
					`<sheetViews><sheetView workbookViewId="0"><pane xSplit="2" ySplit="1" topLeftCell="C2" activePane="bottomRight" state="frozen"/><selection pane="bottomRight"/></sheetView></sheetViews>` +
					// 4 cm, 151.18 pixels, in characters of 7 pixels, to the 256th
					`<cols><col min="1" max="1" width="21.59375" customWidth="1"/><col min="2" max="3" width="10.796875" customWidth="1"/><col min="4" max="4" hidden="1"/></cols>`,
				`<row r="1" ht="30" customHeight="1">`,
				`<row r="3"><c r="B3" t="s"><v>1</v></c><c r="C3"><v>3</v></c></row><row r="6" hidden="1"/></sheetData>`,
				`<mergeCells count="3"><mergeCell ref="A1:C1"/><mergeCell ref="E2:E3"/><mergeCell ref="B3:C4"/></mergeCells></worksheet>`,
			},
			"xl/worksheets/sheet3.xml": {
				`<sheetViews><sheetView tabSelected="1" workbookViewId="0"><pane ySplit="3" topLeftCell="A4" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft"/></sheetView></sheetViews>`,
			},
		},
		Ods: {
			"content.xml": {
				`xmlns:tableooo="http://openoffice.org/2009/table"`,
				`<style:style style:name="ta1" style:family="table"><style:table-properties table:display="true" tableooo:tab-color="#C00000"/></style:style>` +
					`<style:style style:name="ta2" style:family="table"><style:table-properties table:display="false"/></style:style>` +
					// 64 pixels, the width of the columns that state none
					`<style:style style:name="co0" style:family="table-column"><style:table-column-properties style:column-width="1.6933cm"/></style:style>` +
					`<style:style style:name="co1" style:family="table-column"><style:table-column-properties style:column-width="4cm"/></style:style>` +
					`<style:style style:name="co2" style:family="table-column"><style:table-column-properties style:column-width="2cm"/></style:style>` +
					`<style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="1.0583cm" style:use-optimal-row-height="false"/></style:style>`,
				`<table:table table:name="Data" table:style-name="ta1"><table:table-column table:style-name="co1"/><table:table-column table:style-name="co2" table:number-columns-repeated="2"/>` +
					`<table:table-column table:style-name="co0" table:visibility="collapse"/><table:table-column table:style-name="co0" table:number-columns-repeated="16380"/>` +
					`<table:table-row table:style-name="ro1"><table:table-cell table:number-columns-spanned="3" table:number-rows-spanned="1" office:value-type="string"><text:p>title</text:p></table:table-cell><table:covered-table-cell table:number-columns-repeated="2"/></table:table-row>` +
					`<table:table-row><table:table-cell table:number-columns-repeated="4"/><table:table-cell table:number-columns-spanned="1" table:number-rows-spanned="2"/></table:table-row>` +
					`<table:table-row><table:table-cell/><table:table-cell table:number-columns-spanned="2" table:number-rows-spanned="2" office:value-type="string"><text:p>b3</text:p></table:table-cell>` +
					`<table:covered-table-cell office:value-type="float" office:value="3"><text:p>3</text:p></table:covered-table-cell><table:table-cell/><table:covered-table-cell/></table:table-row>` +
					`<table:table-row><table:table-cell/><table:covered-table-cell table:number-columns-repeated="2"/></table:table-row>` +
					`<table:table-row><table:table-cell/></table:table-row><table:table-row table:visibility="collapse"><table:table-cell/></table:table-row></table:table>`,
				`<table:table table:name="Hidden" table:style-name="ta2">`,
			},
			"settings.xml": {
				// LibreOffice skips the view settings without ooo declared
				`xmlns:ooo="http://openoffice.org/2004/office"`,
				`<config:config-item-set config:name="ooo:view-settings">`,
				`<config:config-item-map-entry config:name="Data"><config:config-item config:name="HorizontalSplitMode" config:type="short">2</config:config-item>` +
					`<config:config-item config:name="HorizontalSplitPosition" config:type="int">2</config:config-item><config:config-item config:name="PositionRight" config:type="int">2</config:config-item>` +
					`<config:config-item config:name="VerticalSplitMode" config:type="short">2</config:config-item><config:config-item config:name="VerticalSplitPosition" config:type="int">1</config:config-item>` +
					`<config:config-item config:name="PositionBottom" config:type="int">1</config:config-item><config:config-item config:name="ActiveSplitRange" config:type="short">3</config:config-item></config:config-item-map-entry>`,
				`<config:config-item config:name="ActiveSplitRange" config:type="short">2</config:config-item>`,
				`<config:config-item config:name="ActiveTable" config:type="string">Other</config:config-item>`,
			},
			"META-INF/manifest.xml": {`manifest:full-path="settings.xml"`},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := layoutWorkbook(t, format).Write(&b); err != nil {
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

	// A workbook of plain sheets writes no view, nor ODF settings.
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		for _, name := range []string{"A", "B"} {
			_, err := book.AddSheet(name)
			check(t, err)
		}
		var b bytes.Buffer
		check(t, book.Write(&b))
		got, _ := readZip(t, b.Bytes())
		if got["settings.xml"] != nil || bytes.Contains(got["xl/worksheets/sheet2.xml"], []byte("sheetView")) ||
			bytes.Contains(got["xl/workbook.xml"], []byte("activeTab")) {
			t.Errorf("%v: a view for plain sheets", format)
		}
	}
}
