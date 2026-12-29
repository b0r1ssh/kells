package kells

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// cellLook returns how c shows: its fill, or "-", then its sides, top, right,
// bottom and left, each by its style, or 0, and its color when it is not black.
func cellLook(c interface {
	FillColor() (Color, bool)
	Border(side BorderSides) (BorderStyle, Color)
}) string {
	look := "-:"
	if fill, ok := c.FillColor(); ok {
		look = fill.Hex() + ":"
	}
	for _, side := range []BorderSides{BorderTop, BorderRight, BorderBottom, BorderLeft} {
		style, col := c.Border(side)
		look += string(rune('0' + style))
		if col.Hex() != "000000" {
			look += "(" + col.Hex() + ")"
		}
	}
	return look
}

// cellLooks returns how the cells of tb show, row by row.
func cellLooks(t *testing.T, tb *Table) []string {
	t.Helper()

	rows := make([]string, tb.Rows())
	for r := range rows {
		cells := make([]string, tb.Columns())
		for c := range cells {
			cell, err := tb.Cell(r+1, c+1)
			check(t, err)
			cells[c] = cellLook(cell)
		}
		rows[r] = strings.Join(cells, " ")
	}
	return rows
}

func wantLooks(t *testing.T, name string, tb *Table, want ...string) {
	t.Helper()
	if got := cellLooks(t, tb); !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSetTableStyle(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(3, 2)
	c, _ := tb.Cell(2, 1)
	c.SetFillColor(RGB(1, 2, 3))
	c.AddParagraph("kept")
	if tb.Style() != "" || tb.HeaderRow() || tb.BandedRows() || len(doc.TableStyles()) != 0 {
		t.Fatalf("a new table has the style %q, of %d", tb.Style(), len(doc.TableStyles()))
	}

	// A ready-made style comes into the document with the first table that
	// takes it, and hides nothing: the fills and borders of the cells go.
	check(t, tb.SetStyle("grid table 4 accent 1"))
	if tb.Style() != StyleGridTable4Accent1 || c.Text() != "kept" || !tb.HeaderRow() || !tb.BandedRows() || tb.TotalRow() || tb.FirstColumn() {
		t.Errorf("style %q, header row %v, banded rows %v", tb.Style(), tb.HeaderRow(), tb.BandedRows())
	}
	const line, blue = "1(8FAADC)", "1(4472C4)"
	header, whole := "4472C4:"+blue+"0"+blue+blue+" 4472C4:"+blue+blue+blue+"0", ":"+line+line+line+line
	wantLooks(t, "a header row and banded rows", tb, header, "DAE3F3"+whole+" DAE3F3"+whole, "-"+whole+" -"+whole)

	// The parts that show change, not what they look like.
	tb.SetHeaderRow(false)
	tb.SetBandedRows(false)
	tb.SetBandedColumns(true)
	tb.SetLastColumn(true)
	tb.SetTotalRow(true)
	wantLooks(t, "banded columns, a last column and a total row", tb,
		"DAE3F3"+whole+" -"+whole, "DAE3F3"+whole+" -"+whole,
		"DAE3F3:6(4472C4)"+line+line+line+" -:6(4472C4)"+line+line+line)
	if !tb.BandedColumns() || !tb.LastColumn() || !tb.TotalRow() || tb.HeaderRow() || tb.BandedRows() {
		t.Error("the getters of the parts that show do not follow the setters")
	}

	// Another style keeps the parts that show; none takes it off.
	check(t, tb.SetStyle(StyleTableGrid))
	if !tb.BandedColumns() || tb.HeaderRow() || len(doc.TableStyles()) != 2 {
		t.Errorf("a table of another style shows a header row: %v; %d styles", tb.HeaderRow(), len(doc.TableStyles()))
	}
	wantLooks(t, "a plain grid", tb, "-:1111 -:1111", "-:1111 -:1111", "-:1111 -:1111")
	check(t, tb.SetStyle(""))
	if tb.Style() != "" || tb.BandedColumns() {
		t.Errorf("the style %q taken off, banded columns %v", tb.Style(), tb.BandedColumns())
	}
	wantLooks(t, "no style", tb, "-:0000 -:0000", "-:0000 -:0000", "-:0000 -:0000")

	if err := tb.SetStyle("No such style"); err == nil || tb.Style() != "" {
		t.Errorf("a style the document has not: %v, %q", err, tb.Style())
	}
	pres, _ := NewPresentation(Pptx)
	onSlide, _ := pres.AddSlide().AddTable(Rect{Width: Cm(3), Height: Cm(3)}, 1, 1)
	if onSlide.SetRepeatedHeaderRows(1) == nil {
		t.Error("the table of a slide repeats rows")
	}
}

// What a cell sets goes over the style of its table, no line and no fill
// included; so do the borders set for the whole table.
func TestCellsOverTableStyle(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(3, 3)
	check(t, tb.SetStyle(StyleGridTable4))
	tb.SetHeaderRow(false)
	mid, _ := tb.Cell(2, 2)
	mid.SetFillColor(RGB(0xFF, 0, 0))
	check(t, mid.SetBorder(BorderAll, BorderNone, Color{}))
	first, _ := tb.Cell(1, 1)
	first.RemoveFill()
	const line = "1(666666)"
	want := []string{
		"-:" + line + line + line + line + " CCCCCC:" + line + line + "0" + line + " CCCCCC:" + line + line + line + line,
		"-:" + line + "0" + line + line + " FF0000:0000 -:" + line + line + line + "0",
		"CCCCCC:" + line + line + line + line + " CCCCCC:0" + line + line + line + " CCCCCC:" + line + line + line + line,
	}
	wantLooks(t, "cells of their own look", tb, want...)

	// A docx file keeps the style and the cells apart, an odt file the look.
	for _, format := range []Format{Docx, Odt} {
		doc.format = format
		read := reread(t, doc).Tables()[0]
		wantLooks(t, "read from "+format.String(), read, want...)
		style := StyleName("")
		if format == Docx {
			style = StyleGridTable4
		}
		if read.Style() != style {
			t.Errorf("%s: style %q, want %q", format, read.Style(), style)
		}
	}

	check(t, tb.SetBorder(BorderInsideHorizontal, BorderNone, Color{}))
	check(t, tb.SetBorder(BorderOutline, BorderThick, RGB(0xFF, 0, 0)))
	const red = "3(FF0000)"
	wantLooks(t, "lines of the table", tb,
		"-:"+red+line+"0"+red+" CCCCCC:"+red+line+"0"+line+" CCCCCC:"+red+red+"0"+line,
		"-:00"+"0"+red+" FF0000:0000 -:0"+red+"00",
		"CCCCCC:0"+line+red+red+" CCCCCC:0"+line+red+line+" CCCCCC:0"+red+red+line)

	// Without a style, a border taken off and a fill taken off are none.
	check(t, tb.SetStyle(""))
	check(t, tb.SetBorder(BorderInsideVertical, BorderThin, Color{}))
	first.RemoveFill()
	if m := tb.model.Cells[0][0]; m.Fill.Set || m.Top.Set || m.Left.Set || !m.Right.Set {
		t.Errorf("a cell without style sets %+v", m)
	}
}

func TestAddTableStyle(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	base, err := doc.AddTableStyle("Base")
	check(t, err)
	style, err := doc.AddTableStyle("Invoice")
	check(t, err)
	check(t, style.SetBasedOn("base"))
	part := func(s *TableStyle, p TablePart) *TableStylePart {
		sp, err := s.Part(p)
		check(t, err)
		return sp
	}
	whole, header, odd := part(base, TableWhole), part(style, TableHeaderRow), part(style, TableOddRows)
	check(t, whole.SetSpacing(0, Pt(2)))
	whole.SetFont("Arial")
	check(t, whole.SetBorder(BorderAll, BorderThin, RGB(1, 1, 1)))
	check(t, header.SetBorder(BorderOutline, BorderMedium, RGB(2, 2, 2)))
	check(t, header.SetBorder(BorderInsideVertical, BorderNone, Color{}))
	header.SetBold(true)
	header.SetFillColor(RGB(3, 3, 3))
	odd.SetFillColor(RGB(4, 4, 4))
	check(t, style.SetBandSizes(2, 1))
	part(style, TableLastColumn).RemoveFill()

	want := func(s *TableStyle, name string) {
		t.Helper()
		h := part(s, TableHeaderRow)
		if s.Name() != "Invoice" || s.BasedOn() != "Base" {
			t.Errorf("%s: style %q based on %q", name, s.Name(), s.BasedOn())
		}
		if bold, set := h.Bold(); !bold || !set {
			t.Errorf("%s: the header row is not bold", name)
		}
		if c, ok := h.FillColor(); !ok || c != RGB(3, 3, 3) {
			t.Errorf("%s: header row filled with %v, %v", name, c, ok)
		}
		if b, c, set := h.Border(BorderLeft); b != BorderMedium || c != RGB(2, 2, 2) || !set {
			t.Errorf("%s: left of the header row %v, %v, %v", name, b, c, set)
		}
		if b, _, set := h.Border(BorderInsideVertical); b != BorderNone || !set {
			t.Errorf("%s: between the columns of the header row %v, %v", name, b, set)
		}
		if _, _, set := h.Border(BorderInsideHorizontal); set {
			t.Errorf("%s: the header row sets the lines between its rows", name)
		}
		if rows, columns := s.BandSizes(); rows != 2 || columns != 1 {
			t.Errorf("%s: bands of %d rows, of %d columns", name, rows, columns)
		}
		if _, ok := part(s, TableLastColumn).FillColor(); ok || !s.model.Parts[model.LastColumn].Fill.Set {
			t.Errorf("%s: the last column is filled", name)
		}
	}
	want(style, "made")
	if _, _, set := header.Border(BorderOutline); set {
		t.Error("Border() gives a line for four sides")
	}

	tb, _ := doc.AddTable(4, 2)
	check(t, tb.SetStyle("Invoice"))
	tb.SetLastColumn(true)
	check(t, tb.SetRepeatedHeaderRows(1))
	const thin, medium = "1(010101)", "2(020202)"
	looks := []string{
		"030303:" + medium + "0" + medium + medium + " 030303:" + medium + medium + medium + "0",
		"040404:" + thin + thin + thin + thin + " -:" + thin + thin + thin + thin,
		"040404:" + thin + thin + thin + thin + " -:" + thin + thin + thin + thin,
		"-:" + thin + thin + thin + thin + " -:" + thin + thin + thin + thin,
	}
	wantLooks(t, "a style on another", tb, looks...)

	read := reread(t, doc)
	s, ok := read.TableStyle("INVOICE")
	if !ok || len(read.TableStyles()) != 2 || read.TableStyles()[1].Name() != "Invoice" {
		t.Fatalf("%d styles read", len(read.TableStyles()))
	}
	want(s, "read")
	wantLooks(t, "read", read.Tables()[0], looks...)
	for i, s := range read.model.TableStyles {
		if want := doc.model.TableStyles[i]; !reflect.DeepEqual(s, want) {
			t.Errorf("style read\n%+v\nwant\n%+v", s, want)
		}
	}
	if a, b := read.Tables()[0].model, tb.model; a.Look != b.Look || a.HeaderRows != 1 || read.Tables()[0].RepeatedHeaderRows() != 1 {
		t.Errorf("look read %+v, %d rows repeat, want %+v", a.Look, a.HeaderRows, b.Look)
	}
	check(t, style.SetBasedOn(""))
	if style.BasedOn() != "" {
		t.Errorf("based on %q still", style.BasedOn())
	}
}

// The bands of a style have as many rows as it sets, or as those of the one
// it is based on.
func TestTableStyleBands(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	add := func(name, base StyleName, rows int, fill Color) {
		s, err := doc.AddTableStyle(name)
		check(t, err)
		check(t, s.SetBasedOn(base))
		if rows > 0 {
			check(t, s.SetBandSizes(rows, 1))
		}
		odd, err := s.Part(TableOddRows)
		check(t, err)
		odd.SetFillColor(fill)
	}
	add("Twos", "", 2, RGB(2, 2, 2))
	add("Inherits", "Twos", 0, RGB(0, 0, 0))
	add("Ones", "Inherits", 1, RGB(1, 1, 1))
	add("Plain", "", 0, RGB(3, 3, 3))
	wants := []string{"020202 020202 - - 020202", "000000 000000 - - 000000", "010101 - 010101 - 010101", "030303 - 030303 - 030303"}
	for _, s := range doc.TableStyles() {
		tb, _ := doc.AddTable(5, 1)
		check(t, tb.SetStyle(s.Name()))
		tb.SetHeaderRow(false)
	}
	for _, d := range []*Document{doc, reread(t, doc)} {
		for i, tb := range d.Tables() {
			fills := strings.Join(cellLooks(t, tb), " ")
			if got := strings.ReplaceAll(fills, ":0000", ""); got != wants[i] {
				t.Errorf("%s: %s, want %s", tb.Style(), got, wants[i])
			}
		}
		for i, want := range []int{2, 0, 1, 0} {
			if rows, _ := d.TableStyles()[i].BandSizes(); rows != want {
				t.Errorf("%s: bands of %d rows, want %d", d.TableStyles()[i].Name(), rows, want)
			}
		}
	}
}

func TestTableStyleErrors(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	a, _ := doc.AddTableStyle("A")
	b, _ := doc.AddTableStyle("B")
	check(t, b.SetBasedOn("A"))
	_, err := doc.AddParagraphStyle("Table Grid")
	check(t, err)
	tb, _ := doc.AddTable(2, 1)
	add := func(name StyleName) error { _, err := doc.AddTableStyle(name); return err }
	whole, _ := a.Part(TableWhole)
	_, unknown := a.Part(TableBottomRightCell + 1)
	_, paragraph := doc.AddParagraphStyle("b")
	for name, err := range map[string]error{
		"an empty name":                                  add(" "),
		"a control character":                            add("a\x01"),
		"the name of a table style":                      add("a"),
		"the name of a paragraph style":                  add("normal"),
		"a paragraph style of the name of a table style": paragraph,
		"a ready-made style whose name is taken":         tb.SetStyle(StyleTableGrid),
		"a base that is not there":                       a.SetBasedOn("C"),
		"a base that is a paragraph style":               a.SetBasedOn(StyleNormal),
		"a loop of bases":                                a.SetBasedOn("B"),
		"a style based on itself":                        a.SetBasedOn("A"),
		"an unknown part":                                unknown,
		"bands of no row":                                a.SetBandSizes(0, 1),
		"bands of too many columns":                      a.SetBandSizes(1, 10),
		"an unknown border":                              whole.SetBorder(BorderAll, 9, Color{}),
		"unknown sides":                                  whole.SetBorder(BorderInsideVertical<<1, BorderThin, Color{}),
		"too many rows to repeat":                        tb.SetRepeatedHeaderRows(3),
		"less than no row to repeat":                     tb.SetRepeatedHeaderRows(-1),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, ok := doc.TableStyle("C"); ok {
		t.Error("a table style the document has not is there")
	}
	if got := TableHeaderRow.String() + ", " + TablePart(99).String(); got != "header row, TablePart(99)" {
		t.Errorf("parts called %q", got)
	}
}

// Rows inserted among the header rows repeat like them, and rows removed no
// longer do.
func TestEditRepeatedRows(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(4, 1)
	check(t, tb.SetStyle(StyleGridTable4))
	check(t, tb.SetRepeatedHeaderRows(2))
	c, _ := tb.Cell(3, 1)
	c.RemoveFill()
	for _, tt := range []struct {
		do   func(row int) error
		row  int
		want int
	}{{tb.InsertRow, 2, 3}, {tb.InsertRow, 4, 3}, {tb.InsertRow, 1, 4}, {tb.RemoveRow, 6, 4}, {tb.RemoveRow, 4, 3}, {tb.RemoveRow, 1, 2}} {
		check(t, tt.do(tt.row))
		if got := tb.RepeatedHeaderRows(); got != tt.want {
			t.Errorf("row %d: %d rows repeat, want %d", tt.row, got, tt.want)
		}
	}
	check(t, tb.SetRepeatedHeaderRows(0))
	if tb.RepeatedHeaderRows() != 0 {
		t.Error("rows still repeat")
	}
	// The row after one without fill has none either.
	last := tb.Rows()
	c, _ = tb.Cell(last, 1)
	c.RemoveFill()
	check(t, tb.InsertRow(last+1))
	if m := tb.model.Cells[last][0]; m.Fill != model.Some(model.CellFill{}) {
		t.Errorf("the row inserted sets %+v", m)
	}
}

// wordTable returns w:tbl of a table of rows of two cells, with properties
// props, each cell with the properties cell gives it.
func wordTable(props string, rows int, cell func(row, col int) string) string {
	s := `<w:tbl><w:tblPr>` + props + `</w:tblPr><w:tblGrid><w:gridCol w:w="100"/><w:gridCol w:w="100"/></w:tblGrid>`
	for r := range rows {
		s += `<w:tr>`
		for c := range 2 {
			tcPr := ""
			if cell != nil {
				tcPr = cell(r, c)
			}
			s += `<w:tc><w:tcPr>` + tcPr + `</w:tcPr><w:p/></w:tc>`
		}
		s += `</w:tr>`
	}
	return s + `</w:tbl><w:p/>`
}

func TestReadTableStyles(t *testing.T) {
	t.Parallel()

	const (
		line  = `<w:%s w:val="single" w:sz="4" w:color="%s"/>`
		bands = `<w:tblStyleRowBandSize w:val="1"/><w:tblStyleColBandSize w:val="2"/>`
	)
	side := func(name, color string) string {
		return strings.Replace(strings.Replace(line, "%s", name, 1), "%s", color, 1)
	}
	styles := `<w:style w:type="table" w:default="1" w:styleId="T"><w:name w:val="Normal Table"/></w:style>` +
		// Based on one that comes later, by the ID of Word in another language.
		`<w:style w:type="table" w:styleId="Facture"><w:name w:val="Invoice"/><w:basedOn w:val="Grille"/>` +
		`<w:tblStylePr w:type="firstRow"><w:pPr><w:jc w:val="center"/></w:pPr><w:rPr><w:b/><w:color w:val="auto"/></w:rPr>` +
		`<w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="000080"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="wholeTable"><w:tcPr><w:shd w:val="clear" w:fill="FF00FF"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="band1Horz"><w:tcPr><w:shd w:val="pct50" w:color="FF0000" w:fill="0000FF"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="band2Horz"><w:tcPr><w:shd w:val="solid" w:color="00FF00" w:fill="0000FF"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="swCell"><w:tcPr><w:shd w:val="thinHorzCross" w:color="auto" w:fill="auto"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="seCell"><w:tcPr><w:shd w:val="noSuchPattern" w:color="00FF00" w:fill="0000FF"/></w:tcPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="band1Vert"><w:rPr><w:i/></w:rPr></w:tblStylePr>` +
		`<w:tblStylePr w:type="lastCol"><w:tcPr><w:tcBorders><w:start w:val="nil"/></w:tcBorders><w:shd w:val="clear" w:fill="auto"/></w:tcPr></w:tblStylePr></w:style>` +
		`<w:style w:type="table" w:styleId="Grille"><w:name w:val="Table Grid"/><w:basedOn w:val="T"/>` +
		`<w:tblPr>` + bands + `<w:tblBorders>` + side("top", "111111") + side("insideV", "222222") + `</w:tblBorders></w:tblPr></w:style>` +
		// Its bands, without a size, do not show.
		`<w:style w:type="table" w:styleId="NoBands"><w:name w:val="No bands"/>` +
		`<w:tblStylePr w:type="band1Horz"><w:tcPr><w:shd w:val="clear" w:fill="FF0000"/></w:tcPr></w:tblStylePr></w:style>` +
		// The name of another, a loop, and no name.
		`<w:style w:type="table" w:styleId="Again"><w:name w:val="invoice"/></w:style>` +
		`<w:style w:type="table" w:styleId="Loop"><w:basedOn w:val="Loop"/></w:style>` +
		`<w:style w:type="table"/>`
	const invoice = `<w:tblStyle w:val="Facture"/>`
	body := wordTable(invoice+`<w:tblLook w:val="0000" w:firstRow="1" w:lastColumn="true" w:noHBand="0" w:noVBand="1"/>`, 3, nil) +
		wordTable(invoice+`<w:tblLook w:val="0620"/>`, 1, nil) +
		wordTable(invoice, 1, nil) +
		wordTable(invoice+`<w:tblBorders>`+side("top", "333333")+side("insideH", "444444")+`<w:insideV w:val="nil"/></w:tblBorders>`+
			`<w:shd w:val="clear" w:fill="555555"/><w:tblLook w:val="0620"/>`, 2, func(row, _ int) string {
			if row == 0 {
				return ""
			}
			return `<w:tcBorders><w:bottom w:val="single" w:sz="4" w:color="666666"/><w:top w:val="nil"/></w:tcBorders><w:shd w:val="nil"/>`
		}) +
		wordTable(`<w:tblStyle w:val="Again"/><w:tblLook w:val="0600"/>`, 1, nil) +
		wordTable(`<w:tblStyle w:val="Unknown"/><w:shd w:val="pct25" w:color="auto" w:fill="auto"/>`, 1, nil)
	src := minimalDocx(t, body, styles, "")
	doc, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)

	names := make([]StyleName, 0, 4)
	for _, s := range doc.TableStyles() {
		names = append(names, s.Name()+"<"+s.BasedOn())
	}
	if want := []StyleName{"Invoice<Table Grid", "Table Grid<", "No bands<", "Loop<"}; !reflect.DeepEqual(names, want) {
		t.Errorf("styles %q, want %q", names, want)
	}
	style, _ := doc.TableStyle("Invoice")
	m := style.model
	if c := m.Parts[model.HeaderRow].Run.Color; c != model.Some(model.Color(0xFFFFFF)) {
		t.Errorf("the automatic color on dark blue is %+v", c)
	}
	if b := m.Parts[model.OddColumns]; b.Band != 0 || b.Run.Italic != model.Some(true) {
		t.Errorf("odd columns %+v", b)
	}
	// Lines that cross, black over white, and a pattern that is none.
	if a, b := m.Parts[model.BottomLeftCell].Fill, m.Parts[model.BottomRightCell].Fill; a != model.FillOf(model.Some(model.Color(0x8F8F8F))) || b != model.FillOf(model.Some(model.Color(0x0000FF))) {
		t.Errorf("corners filled with %+v and %+v", a, b)
	}
	grid, _ := doc.TableStyle("Table Grid")
	if n := grid.model.Parts[model.OddColumns].Band; n != 2 || m.Parts[model.WholeTable] != (model.PartFormat{}) {
		t.Errorf("bands of %d columns, the whole table of the style %+v", n, m.Parts[model.WholeTable])
	}
	if s, _ := doc.TableStyle("No bands"); s.model.Parts[model.OddRows] != (model.PartFormat{}) {
		t.Errorf("bands without a size: %+v", s.model.Parts[model.OddRows])
	}

	const top, between = "1(111111)", "1(222222)"
	tables := doc.Tables()
	header := "000080:" + top + between + "00 000080:" + top + "000"
	wantLooks(t, "a look of attributes", tables[0], header, "800080:0"+between+"00 -:0000", "00FF00:0"+between+"00 -:0000")
	if tb := tables[0]; !tb.HeaderRow() || !tb.LastColumn() || !tb.BandedRows() || tb.BandedColumns() || tb.FirstColumn() || tb.TotalRow() {
		t.Errorf("look of attributes %+v", tb.model.Look)
	}
	wantLooks(t, "a look of bits", tables[1], "000080:"+top+between+"00 000080:"+top+"00"+between)
	if look := tables[2].model.Look; look != (model.TableLook{HeaderRow: true, FirstColumn: true, BandedRows: true}) {
		t.Errorf("look of a table without one %+v", look)
	}
	// What the table sets goes over what its style gives the whole table,
	// not over its header row.
	wantLooks(t, "a table of its own look", tables[3], "000080:1(333333)01(444444)0 000080:1(333333)01(444444)0", "555555:001(666666)0 555555:001(666666)0")
	if tables[4].Style() != "Invoice" || tables[5].Style() != "" {
		t.Errorf("styles %q and %q", tables[4].Style(), tables[5].Style())
	}
	wantLooks(t, "the fill of a table without style", tables[5], "BFBFBF:0000 BFBFBF:0000")

	// Written and read again, nothing changes.
	again := reread(t, doc)
	for i, s := range again.model.TableStyles {
		if want := doc.model.TableStyles[i]; !reflect.DeepEqual(s, want) {
			t.Errorf("style read again\n%+v\nwant\n%+v", s, want)
		}
	}
	for i, tb := range again.Tables() {
		wantLooks(t, "read again", tb, cellLooks(t, tables[i])...)
		if tb.Style() != tables[i].Style() || tb.model.Look != tables[i].model.Look {
			t.Errorf("table %d read again: %q, %+v", i, tb.Style(), tb.model.Look)
		}
	}
}

func TestTableStylesWritten(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(2, 1)
	parts := written(t, doc)
	wantNone(t, parts, "word/styles.xml", `w:type="table"`)
	wantNone(t, parts, "word/document.xml", "w:tblStyle", "w:tblLook", "w:trPr")

	check(t, tb.SetStyle(StyleGridTable4Accent2))
	check(t, tb.SetRepeatedHeaderRows(1))
	head, _ := doc.AddHeader(AllPages)
	inHeader, _ := head.AddTable(1, 1)
	check(t, inHeader.SetStyle(StyleTableGrid))
	parts = written(t, doc)
	wantIn(t, parts, "word/document.xml",
		`<w:tblPr><w:tblStyle w:val="GridTable4Accent2"/><w:tblW `,
		`</w:tblCellMar><w:tblLook w:val="0420" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr>`,
		`<w:tr><w:trPr><w:tblHeader/></w:trPr><w:tc>`)
	wantNone(t, parts, "word/document.xml", "w:tcBorders", "w:shd")
	wantIn(t, parts, "word/header1.xml", `<w:tblStyle w:val="TableGrid"/>`)
	wantIn(t, parts, "word/styles.xml",
		`<w:style w:type="table" w:default="1" w:styleId="TableNormal">`,
		`<w:style w:type="table" w:styleId="GridTable4Accent2"><w:name w:val="Grid Table 4 Accent 2"/><w:basedOn w:val="TableNormal"/>`+
			`<w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr>`+
			`<w:tblPr><w:tblStyleRowBandSize w:val="1"/><w:tblStyleColBandSize w:val="1"/><w:tblBorders><w:top w:val="single" w:sz="4" w:space="0" w:color="F4B183" w:themeColor="accent2" w:themeTint="99"/>`,
		`<w:tblStylePr w:type="firstRow"><w:rPr><w:b/><w:bCs/><w:color w:val="FFFFFF" w:themeColor="background1"/></w:rPr><w:tblPr/><w:tcPr><w:tcBorders><w:top `,
		`<w:insideH w:val="nil"/><w:insideV w:val="nil"/></w:tcBorders><w:shd w:val="clear" w:color="auto" w:fill="ED7D31" w:themeFill="accent2"/></w:tcPr></w:tblStylePr>`)

	// In odt, the cells have the look of the style, and its text too.
	c, _ := tb.Cell(1, 1)
	c.AddParagraph("Header")
	doc.format = Odt
	parts = written(t, doc)
	wantIn(t, parts, "content.xml", `fo:font-weight="bold"`, `fo:background-color="#ED7D31"`, `fo:background-color="#FBE5D6"`,
		`<table:table-header-rows><table:table-row>`, `</table:table-row></table:table-header-rows><table:table-row>`)
	wantNone(t, parts, "content.xml", "template")
	read := reread(t, doc)
	if n := read.Tables()[0].RepeatedHeaderRows(); n != 1 {
		t.Errorf("%d rows repeat in odt", n)
	}
	c, _ = read.Tables()[0].Cell(1, 1)
	r := c.Paragraphs()[0].Runs()[0]
	if bold, _ := r.Bold(); !bold {
		t.Error("the header row is not bold in odt")
	}
	if col, _ := r.Color(); col != read.ThemeColor(Background1) {
		t.Errorf("the text of the header row is %v in odt", col)
	}
	if doc.Tables()[0].Style() != StyleGridTable4Accent2 || len(c.Paragraphs()) != 1 {
		t.Error("writing the document changed it")
	}
}
