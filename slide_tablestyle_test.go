package kells

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// slideTable adds a table of rows by columns cells to a slide of its own.
func slideTable(t testing.TB, pres *Presentation, rows, columns int) *Table {
	t.Helper()
	tb, err := pres.AddSlide().AddTable(Rect{X: Cm(1), Y: Cm(1), Width: Cm(float64(2 * columns)), Height: Cm(float64(rows))}, rows, columns)
	check(t, err)
	return tb
}

// slideTables returns the tables of the slides of pres, in order.
func slideTables(pres *Presentation) []*Table {
	var tables []*Table
	for _, s := range pres.Slides() {
		for _, sh := range s.Shapes() {
			if tb, ok := sh.Table(); ok {
				tables = append(tables, tb)
			}
		}
	}
	return tables
}

// shownLooks returns the looks a slide shows the cells of m with: those their
// style gives them, what they set themselves, and between two cells the one
// line of both that shows there.
func shownLooks(m *model.Table, styles model.TableStyles) [][]model.CellLook {
	of := styles.SlideIndex().Looks(m)
	looks := make([][]model.CellLook, len(m.Cells))
	for r, row := range m.Cells {
		looks[r] = make([]model.CellLook, len(row))
		for c, cell := range row {
			looks[r][c] = cell.Show(of.Cell(r, c)).In(m.Span(r, c), r, c)
			sides := &looks[r][c].Sides
			if r > 0 {
				above := &looks[r-1][c].Sides[model.BottomLine]
				line := model.LineBetween(*above, sides[model.TopLine])
				*above, sides[model.TopLine] = line, line
			}
			if c > 0 {
				left := &looks[r][c-1].Sides[model.RightLine]
				line := model.LineBetween(*left, sides[model.LeftLine])
				if m.Span(r, c).Before(m.Span(r, c-1)) {
					line = model.LineBetween(sides[model.LeftLine], *left)
				}
				*left, sides[model.LeftLine] = line, line
			}
		}
	}
	return looks
}

// shownCells returns how a slide shows the cells of tb: the fill of each, the
// line along each of its sides, and the formats of its first text; of those
// that others cover, the lines alone. Along a side of the table, a merged cell
// has the line of the first of its cells.
func shownCells(tb *Table) [][]model.CellLook {
	m := tb.model
	shown := shownLooks(m, tb.file.TableStyles)
	text := model.SlideTableText(tb.file.Theme)
	cells := make([][]model.CellLook, len(m.Cells))
	for r, row := range m.Cells {
		cells[r] = make([]model.CellLook, len(row))
		for c, cell := range row {
			look, got, s := shown[r][c], &cells[r][c], m.Span(r, c)
			got.Sides = look.Sides
			for side, ends := range [4]bool{r == 0, c == 0, r == len(m.Cells)-1, c == len(row)-1} {
				if ends && side%2 == 0 {
					got.Sides[side] = shown[r][s.Left].Sides[side]
				} else if ends {
					got.Sides[side] = shown[s.Top][c].Sides[side]
				}
			}
			if s.Top != r || s.Left != c {
				continue // covered by another
			}
			got.Fill = look.Fill
			if len(cell.Paragraphs) == 0 || len(cell.Paragraphs[0].Runs) == 0 {
				continue
			}
			p := cell.Paragraphs[0]
			got.Paragraph = text.Paragraph.Overlay(look.Paragraph).Overlay(p.Format)
			got.Run = text.Run.Overlay(look.Run).Overlay(p.Runs[0].Format)
			// What is off, or black, is as what is not set.
			for _, on := range []*model.Opt[bool]{&got.Run.Bold, &got.Run.Italic} {
				on.Set = on.Value
			}
			got.Run.Color.Set = got.Run.Color.Value != 0
			for _, font := range []*string{&got.Run.Font, &got.Run.EastAsianFont, &got.Run.ComplexFont} {
				*font = tb.theme().Font(*font) // odp has the names of the fonts of the theme
			}
		}
	}
	return cells
}

// keepsLine reports whether a file of format keeps the line along side of the
// cell at row and col of m, whose cells show the given looks. Between two
// merged cells, an odp has the lines of one of them, which must be alike, and a
// pptx one line all along the side they share, the first.
func keepsLine(m *model.Table, cells [][]model.CellLook, format Format, row, col, side int) bool {
	switch side {
	case model.TopLine:
		row--
	case model.LeftLine:
		col--
	}
	below := side%2 == 0 // the line is between two cells one below the other
	first, last := m.Span(row, col), m.Span(row, col+1)
	if below {
		last = m.Span(row+1, col)
	}
	// alike reports whether the lines from cell to cell of s, along the side
	// it has there, are one.
	line := func(row, col int) model.Border {
		if below {
			return cells[row][col].Sides[model.BottomLine]
		}
		return cells[row][col].Sides[model.RightLine]
	}
	alike := func(s model.CellRange) bool {
		one := true
		for c := s.Left; below && c <= s.Right; c++ {
			one = one && line(row, c) == line(row, s.Left)
		}
		for r := s.Top; !below && r <= s.Bottom; r++ {
			one = one && line(r, col) == line(s.Top, col)
		}
		return one
	}
	switch {
	case format == Odp:
		return alike(first) || alike(last)
	case below:
		return line(row, col) == line(row, max(first.Left, last.Left))
	}
	return line(row, col) == line(max(first.Top, last.Top), col)
}

// differences returns what differs of got and want, field by field, "" for
// nothing.
func differences(got, want reflect.Value) string {
	if got.Interface() == want.Interface() {
		return ""
	}
	s := ""
	switch got.Kind() {
	case reflect.Struct:
		for i := range got.NumField() {
			if d := differences(got.Field(i), want.Field(i)); d != "" {
				s += " " + got.Type().Field(i).Name + d
			}
		}
	case reflect.Array:
		for i := range got.Len() {
			if d := differences(got.Index(i), want.Index(i)); d != "" {
				s += " " + strconv.Itoa(i) + d
			}
		}
	default:
		return fmt.Sprintf(" %v, want %v;", got, want)
	}
	return s
}

// wantShown checks that the tables of pres show as those of want.
func wantShown(t *testing.T, name string, pres, want *Presentation) {
	t.Helper()

	got, wanted := slideTables(pres), slideTables(want)
	if len(got) != len(wanted) {
		t.Fatalf("%s: %d tables, want %d", name, len(got), len(wanted))
	}
	for i, tb := range got {
		if a, b := tb.model.Style != "", wanted[i].model.Style != ""; a != b || a && tb.model.Look != wanted[i].model.Look {
			t.Errorf("%s: table %d of style %q, %+v; want %q, %+v", name, i+1, tb.Style(), tb.model.Look, wanted[i].Style(), wanted[i].model.Look)
		}
		cells := shownCells(wanted[i])
		for r, row := range shownCells(tb) {
			for c, look := range row {
				for side, line := range cells[r][c].Sides {
					if look.Sides[side] != line && !keepsLine(wanted[i].model, cells, pres.format, r, c, side) {
						look.Sides[side] = line
					}
				}
				if diff := differences(reflect.ValueOf(look), reflect.ValueOf(cells[r][c])); diff != "" {
					t.Errorf("%s: table %d of style %q, cell %d, %d shows%s", name, i+1, tb.Style(), r+1, c+1, diff)
				}
			}
		}
	}
}

// randomTables returns a presentation of tables of all kinds: of styles of any
// format, based on each other, or of none, whose cells set theirs over them,
// merged or not. Some styles leave out parts, as those of files may.
func randomTables(t testing.TB, format Format, seed uint64, count int) *Presentation {
	t.Helper()

	rng := rand.New(rand.NewPCG(seed, 1))
	one := func(n int) bool { return rng.IntN(n) == 0 } // once in n times
	col := func() Color {
		if one(4) {
			return Color{} // black, and dark fills
		}
		return RGB(uint8(rng.IntN(256)), uint8(rng.IntN(256)), uint8(rng.IntN(256)))
	}
	line := func() BorderStyle { return BorderStyle(rng.IntN(int(BorderDouble) + 1)) }
	pres, err := NewPresentation(format)
	check(t, err)
	names := append(make([]StyleName, 0, 13), "", StyleTableGrid, StyleGridTable4Accent1, StyleMediumStyle2, StyleMediumStyle2Accent2)
	for i := range 8 {
		s, err := pres.AddTableStyle(StyleName(fmt.Sprintf("Style %d", i+1)))
		check(t, err)
		if i > 1 && one(3) {
			check(t, s.SetBasedOn(names[5+rng.IntN(i)]))
		}
		if one(3) {
			check(t, s.SetBandSizes(1+rng.IntN(3), 1+rng.IntN(3)))
		}
		names = append(names, s.Name())
		for part := TableWhole; part <= TableBottomRightCell; part++ {
			if part > TableWhole && one(3) {
				s.model.Undefined[part] = one(2)
				continue // it sets nothing
			}
			p, err := s.Part(part)
			check(t, err)
			for _, set := range []func(){
				func() { p.SetFillColor(col()) },
				func() {
					p.SetFillColor(col())
					check(t, p.SetFillTransparency(float64(rng.IntN(5))/4))
				},
				p.RemoveFill,
				func() { check(t, p.SetBorder(BorderOutline, line(), col())) },
				func() { check(t, p.SetBorder(BorderInsideHorizontal, line(), col())) },
				func() { check(t, p.SetBorder(BorderInsideVertical, line(), col())) },
				func() { check(t, p.SetBorder(BorderBottom, line(), col())) },
				func() { p.SetBold(one(2)) },
				func() { p.SetItalic(one(2)) },
				func() { p.SetColor(col()) },
				func() { p.SetFont([]string{"Arial", "Georgia"}[rng.IntN(2)]) },
				func() { check(t, p.SetSize(Pt(float64(8+rng.IntN(9))))) },
				func() { check(t, p.SetAlignment(Alignment(rng.IntN(3)))) },
			} {
				if one(4) {
					set()
				}
			}
		}
	}
	for range count {
		tb := slideTable(t, pres, 1+rng.IntN(6), 1+rng.IntN(5))
		check(t, tb.SetStyle(names[rng.IntN(len(names))]))
		for _, show := range []func(bool){tb.SetHeaderRow, tb.SetTotalRow, tb.SetFirstColumn, tb.SetLastColumn, tb.SetBandedRows, tb.SetBandedColumns} {
			if tb.Style() != "" {
				show(one(2))
			}
		}
		for range rng.IntN(3) {
			_ = tb.MergeCells(1+rng.IntN(tb.Rows()), 1+rng.IntN(tb.Columns()), 1+rng.IntN(3), 1+rng.IntN(3)) // or not, off the table
		}
		for r := range tb.Rows() {
			for c := range tb.Columns() {
				cell, err := tb.Cell(r+1, c+1)
				check(t, err)
				if !one(4) {
					run := cell.AddParagraph(fmt.Sprint(r+1, c+1)).Runs()[0]
					if one(5) {
						run.SetBold(one(2))
					}
					if one(5) {
						run.SetColor(col())
					}
				}
				if one(8) {
					cell.SetFillColor(col())
				} else if one(8) {
					cell.RemoveFill()
				}
				if one(8) {
					check(t, cell.SetBorder([]BorderSides{BorderAll, BorderTop, BorderRight}[rng.IntN(3)], line(), col()))
				}
			}
		}
	}
	return pres
}

// A table shows the same once written and read, whatever its style, and from
// one format to the other.
func TestSlideTablesShowTheSame(t *testing.T) {
	t.Parallel()

	for seed := range uint64(6) {
		pres := randomTables(t, Pptx, seed, 40)
		for _, formats := range [][]Format{{Pptx, Pptx}, {Odp, Odp}, {Pptx, Odp, Pptx}, {Odp, Pptx, Odp}} {
			name, read := fmt.Sprint("seed ", seed), pres
			for _, format := range formats {
				name += ", " + format.String()
				was := read.format
				read.format = format
				next := rereadPresentation(t, read)
				read.format = was
				wantShown(t, name, next, read)
				read = next
				if t.Failed() {
					return
				}
			}
		}
	}
}

// The styles of tables as PowerPoint and Impress define and name them, and
// cells that set but what these do not give them.
func TestSlideTableStylesWritten(t *testing.T) {
	t.Parallel()

	written := func(format Format) map[string][]byte {
		pres, _ := NewPresentation(format)
		tb := slideTable(t, pres, 3, 3)
		check(t, tb.SetStyle(StyleMediumStyle2Accent1))
		tb.SetFirstColumn(true)
		check(t, tb.MergeCells(2, 2, 2, 2))
		c, _ := tb.Cell(2, 1)
		check(t, c.SetFillTransparency(0.5))

		s, err := pres.AddTableStyle("House")
		check(t, err)
		whole, _ := s.Part(TableWhole)
		whole.SetFillColor(RGB(0, 0x20, 0x60))
		check(t, whole.SetFillTransparency(0.25))
		total, _ := s.Part(TableTotalRow)
		total.SetBold(true)
		check(t, total.SetBorder(BorderTop, BorderDouble, RGB(0xC0, 0, 0)))
		tb = slideTable(t, pres, 2, 1)
		check(t, tb.SetStyle("house"))
		tb.SetHeaderRow(false)
		tb.SetBandedRows(false)
		tb.SetTotalRow(true)
		c, _ = tb.Cell(1, 1)
		c.RemoveFill()
		return written(t, pres)
	}

	const (
		medium = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
		house  = "{6C462B91-8C94-8C2A-A903-45B341B840C8}" // from its name
		empty  = `<a:txBody><a:bodyPr/><a:lstStyle/><a:p/></a:txBody><a:tcPr/></a:tc>`
	)
	parts := written(Pptx)
	wantIn(t, parts, "ppt/slides/slide1.xml",
		`<a:tbl><a:tblPr firstRow="1" firstCol="1" bandRow="1"><a:tableStyleId>`+medium+`</a:tableStyleId></a:tblPr>`,
		`<a:tr h="360000"><a:tc>`+empty+`<a:tc>`+empty+`<a:tc>`+empty+`</a:tr>`,
		`<a:tcPr><a:solidFill><a:schemeClr val="accent1"><a:alpha val="50000"/></a:schemeClr></a:solidFill></a:tcPr></a:tc>`+
			`<a:tc rowSpan="2" gridSpan="2">`+empty+`<a:tc rowSpan="2" hMerge="1">`+empty+`</a:tr>`,
		`<a:tr h="360000"><a:tc>`+empty+`<a:tc gridSpan="2" vMerge="1">`+empty+`<a:tc hMerge="1" vMerge="1">`+empty+`</a:tr></a:tbl>`)
	wantIn(t, parts, "ppt/slides/slide2.xml", `<a:tbl><a:tblPr lastRow="1"><a:tableStyleId>`+house+`</a:tableStyleId></a:tblPr>`,
		`<a:p/></a:txBody><a:tcPr><a:noFill/></a:tcPr></a:tc></a:tr>`, `<a:tc>`+empty+`</a:tr></a:tbl>`)
	wantIn(t, parts, "ppt/tableStyles.xml", `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="`+medium+`">`,
		`<a:tblStyle styleId="`+medium+`" styleName="Medium Style 2 - Accent 1"><a:wholeTbl>`, `<a:schemeClr val="accent1"/>`, `</a:tblStyle>`,
		// The lines the style has not, which PowerPoint would draw.
		`<a:tblStyle styleId="`+house+`" styleName="House"><a:wholeTbl><a:tcStyle><a:tcBdr>`+noLine("left", "right", "top", "bottom", "insideH", "insideV")+`</a:tcBdr>`+
			`<a:fill><a:solidFill><a:srgbClr val="002060"><a:alpha val="75000"/></a:srgbClr></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>`+
			// The parts that the corners need, for PowerPoint to show these.
			noPart("lastCol")+noPart("firstCol")+
			`<a:lastRow><a:tcTxStyle b="on"><a:fontRef idx="minor"/></a:tcTxStyle><a:tcStyle><a:tcBdr><a:top>`+
			`<a:ln w="19050" cmpd="dbl"><a:solidFill><a:srgbClr val="C00000"/></a:solidFill></a:ln></a:top></a:tcBdr></a:tcStyle></a:lastRow>`+
			noPart("firstRow")+`</a:tblStyle></a:tblStyleLst>`)
	wantIn(t, parts, "ppt/_rels/presentation.xml.rels", `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/tableStyles" Target="tableStyles.xml"`)
	wantIn(t, parts, "[Content_Types].xml", `<Override PartName="/ppt/tableStyles.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"/>`)

	// Impress keeps in each cell half of the line between two.
	properties := func(name, attrs, links string) string {
		if links == "" {
			return `<` + name + `-properties ` + attrs + `/>`
		}
		return `<` + name + `-properties ` + attrs + `>` + links + `</` + name + `-properties>`
	}
	look := func(name, fill, fillLink, borders, borderLinks, text string) string {
		return `<style:style style:name="` + name + `" style:family="table-cell">` + properties("loext:graphic", `draw:fill="solid" draw:fill-color="`+fill+
			` draw:textarea-vertical-align="top" fo:padding-top="0.127cm" fo:padding-bottom="0.127cm" fo:padding-left="0.254cm" fo:padding-right="0.254cm"`, fillLink) +
			properties("style:paragraph", borders, borderLinks) + text + `</style:style>`
	}
	const (
		bold = `fo:font-weight="bold" style:font-weight-asian="bold" style:font-weight-complex="bold"`
		thin = `0.25pt solid #FFFFFF`
	)
	lines := ""
	for _, side := range []string{"top", "left", "bottom", "right"} {
		lines += odfLink("border-"+side, "light1")
	}
	parts = written(Odp)
	wantIn(t, parts, "styles.xml",
		look("table1.first-row", `#4472C4"`, odfLink("fill", "accent1"),
			`fo:border-top="`+thin+`" fo:border-left="`+thin+`" fo:border-bottom="1.125pt solid #FFFFFF" fo:border-right="`+thin+`"`, lines,
			properties("style:text", bold+` fo:color="#FFFFFF"`, odfLink("char", "light1"))),
		look("table1.odd-rows", `#CFD5EA"`, odfLink("fill", "accent1", "tint", "4000"),
			`fo:border-top="`+thin+`" fo:border-left="`+thin+`" fo:border-bottom="`+thin+`" fo:border-right="`+thin+`"`, lines,
			properties("style:text", `fo:color="#000000"`, odfLink("char", "dark1"))),
		`<table:table-template table:name="Medium Style 2 - Accent 1"><table:first-row table:style-name="table1.first-row"/><table:last-row table:style-name="table1.last-row"/>`+
			`<table:first-column table:style-name="table1.first-column"/><table:last-column table:style-name="table1.last-column"/><table:odd-rows table:style-name="table1.odd-rows"/>`+
			`<table:odd-columns table:style-name="table1.odd-columns"/><table:body table:style-name="table1.body"/></table:table-template>`,
		look("table2.last-row", `#002060" draw:opacity="75%"`, "",
			`fo:border-top="0.75pt double #C00000" fo:border-left="none" fo:border-bottom="none" fo:border-right="none"`, "", properties("style:text", bold, "")),
		look("table2.body", `#002060" draw:opacity="75%"`, "", `fo:border-top="none" fo:border-left="none" fo:border-bottom="none" fo:border-right="none"`, "", ""),
		`<table:table-template table:name="House"><table:last-row table:style-name="table2.last-row"/><table:body table:style-name="table2.body"/></table:table-template>`,
		`</office:styles>`)
	wantIn(t, parts, "content.xml",
		`<style:style style:name="ce1" style:family="table-cell">`+properties("loext:graphic", `draw:fill="solid" draw:fill-color="#4472C4" draw:opacity="50%"`, odfLink("fill", "accent1"))+`</style:style>`,
		`<style:style style:name="ce2" style:family="table-cell"><loext:graphic-properties draw:fill="none"/></style:style></office:automatic-styles>`,
		`<table:table table:template-name="Medium Style 2 - Accent 1" table:use-first-row-styles="true" table:use-first-column-styles="true" table:use-banding-rows-styles="true">`,
		`<table:table-row table:style-name="ro1"><table:table-cell/><table:table-cell/><table:table-cell/></table:table-row>`+
			`<table:table-row table:style-name="ro1"><table:table-cell table:style-name="ce1"/><table:table-cell table:number-columns-spanned="2" table:number-rows-spanned="2"/><table:covered-table-cell/></table:table-row>`,
		`<table:table table:template-name="House" table:use-last-row-styles="true">`, `<table:table-cell table:style-name="ce2"/>`, `<table:table-cell/>`)
}

// noPart returns the part name of a table style of a pptx, empty.
func noPart(name string) string {
	return `<a:` + name + `><a:tcStyle><a:tcBdr/></a:tcStyle></a:` + name + `>`
}

// noLine returns the lines names of a part of a table style of a pptx, none.
func noLine(names ...string) string {
	s := ""
	for _, name := range names {
		s += `<a:` + name + `><a:ln><a:noFill/></a:ln></a:` + name + `>`
	}
	return s
}

// themedPptx returns a pptx file of two slides, each of a master of its own,
// whose themes have for first accents the colors C00000 and 4472C4: styles are
// the definitions of its table styles, shapes the trees of its slides.
func themedPptx(t *testing.T, styles string, shapes ...string) []byte {
	t.Helper()

	const (
		main = `<?xml version="1.0"?>`
		rel  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
		ns   = ` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + rel + `" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">`
	)
	var files []string
	types := `<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`
	// add adds the part name, whose relationships links gives, a type then a
	// target for each.
	add := func(name, mediaType, content string, links ...string) {
		types += `<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-officedocument.` + mediaType + `+xml"/>`
		files = append(files, name, main+content)
		if len(links) == 0 {
			return
		}
		rels := main + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
		for i := 0; i < len(links); i += 2 {
			rels += `<Relationship Id="rId` + strconv.Itoa(i/2+1) + `" Type="` + rel + "/" + links[i] + `" Target="` + links[i+1] + `"/>`
		}
		i := strings.LastIndex(name, "/") + 1
		files = append(files, name[:i]+"_rels/"+name[i:]+".rels", rels+`</Relationships>`)
	}
	tree := func(shapes string) string {
		return `<p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` + shapes + `</p:spTree></p:cSld>`
	}
	add("ppt/presentation.xml", "presentationml.presentation.main", `<p:presentation`+ns+`<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/>`+
		`<p:sldMasterId id="2147483660" r:id="rId2"/></p:sldMasterIdLst><p:sldIdLst><p:sldId id="256" r:id="rId3"/><p:sldId id="257" r:id="rId4"/></p:sldIdLst>`+
		`<p:sldSz cx="9144000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`,
		"slideMaster", "slideMasters/slideMaster1.xml", "slideMaster", "slideMasters/slideMaster2.xml",
		"slide", "slides/slide1.xml", "slide", "slides/slide2.xml", "tableStyles", "tableStyles.xml")
	add("ppt/tableStyles.xml", "presentationml.tableStyles",
		`<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}">`+styles+`</a:tblStyleLst>`)
	for i, accent := range []string{"C00000", "4472C4"} {
		n := strconv.Itoa(i+1) + ".xml"
		add("ppt/slides/slide"+n, "presentationml.slide", `<p:sld`+ns+tree(shapes[i])+`</p:sld>`, "slideLayout", "../slideLayouts/slideLayout"+n)
		add("ppt/slideLayouts/slideLayout"+n, "presentationml.slideLayout", `<p:sldLayout`+ns+tree("")+`</p:sldLayout>`, "slideMaster", "../slideMasters/slideMaster"+n)
		add("ppt/slideMasters/slideMaster"+n, "presentationml.slideMaster", `<p:sldMaster`+ns+tree("")+
			`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`+
			`<p:sldLayoutIdLst><p:sldLayoutId id="`+strconv.FormatInt(2147483649+12*int64(i), 10)+`" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`,
			"slideLayout", "../slideLayouts/slideLayout"+n, "theme", "../theme/theme"+n)
		add("ppt/theme/theme"+n, "theme", `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="T"><a:themeElements><a:clrScheme name="T">`+
			`<a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:accent1><a:srgbClr val="`+accent+`"/></a:accent1>`+
			`<a:accent2><a:srgbClr val="ED7D31"/></a:accent2></a:clrScheme></a:themeElements></a:theme>`)
	}
	return buildZip(t, append([]string{
		"[Content_Types].xml", main + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + types + `</Types>`,
		"_rels/.rels", main + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + rel + `/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
	}, files...)...)
}

// Tables of slides of two themes, in styles of the file, of PowerPoint alone
// and of none, and what PowerPoint shows of their lines, thin and black where
// neither the cells nor the style say, of their size and of the fill behind
// them.
func TestReadSlideTableStyles(t *testing.T) {
	t.Parallel()

	const (
		house   = "{0A1B2C3D-0000-4000-8000-000000000001}"
		unused  = "{0A1B2C3D-0000-4000-8000-000000000002}"
		second  = "{0A1B2C3D-0000-4000-8000-000000000003}"
		accent1 = `<a:fill><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:fill>`
	)
	defined := `<a:tblStyle styleId="` + house + `" styleName="House"><a:wholeTbl><a:tcTxStyle><a:fontRef idx="minor"/><a:schemeClr val="lt1"/></a:tcTxStyle><a:tcStyle><a:tcBdr>` + noLine("left", "right", "top", "bottom") +
		`<a:insideH><a:ln w="12700"><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:ln></a:insideH>` + noLine("insideV") + `</a:tcBdr>` + accent1 + `</a:tcStyle></a:wholeTbl></a:tblStyle>` +
		`<a:tblStyle styleId="` + unused + `" styleName="Unused"><a:wholeTbl><a:tcStyle><a:tcBdr/>` + accent1 + `</a:tcStyle></a:wholeTbl></a:tblStyle>` +
		`<a:tblStyle styleId="` + second + `" styleName="Second"><a:wholeTbl><a:tcStyle><a:tcBdr/>` + accent1 + `</a:tcStyle></a:wholeTbl></a:tblStyle>`
	// table returns a table of two columns whose cells have the properties
	// cells, row by row.
	table := func(props string, cells ...string) string {
		rows := ""
		for i, c := range cells {
			if i%2 == 0 {
				rows += `<a:tr h="360000">`
			}
			rows += `<a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>x</a:t></a:r></a:p></a:txBody><a:tcPr>` + c + `</a:tcPr></a:tc>`
			if i%2 == 1 {
				rows += `</a:tr>`
			}
		}
		return `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="T"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="500000"/></p:xfrm>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr` + props + `</a:tblPr>` +
			`<a:tblGrid><a:gridCol w="720000"/><a:gridCol w="720000"/></a:tblGrid>` + rows + `</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`
	}
	solid := func(color string) string { return `<a:solidFill><a:srgbClr val="` + color + `"/></a:solidFill>` }
	line := func(name, width, color string) string {
		return `<a:` + name + ` w="` + width + `">` + solid(color) + `</a:` + name + `>`
	}
	styled := func(id string) string { return `<a:tableStyleId>` + id + `</a:tableStyleId>` }
	src := themedPptx(t, defined,
		table(`>`+styled(house), "", "", "", "")+
			// The line between two cells is that of the first of them.
			table(`>`, line("lnR", "19050", "0000FF")+line("lnB", "12700", "FF0000"), line("lnL", "38100", "00FF00"), line("lnT", "38100", "00FF00"), line("lnL", "12700", "00FF00")+line("lnB", "12700", "000000")),
		table(`>`+styled(strings.ToLower(house)), "", solid("00FF00"), "", "")+
			table(` firstRow="1">`+styled("{21E4AEA4-8DFA-4A89-87EB-49C32662AFE0}"), "", "", "", "")+
			table(` firstRow="1">`+solid("00FF00")+styled("{0A1B2C3D-0000-4000-8000-00000000000F}"), "", solid("0000FF"))+
			table(`>`+styled(second), "", ""))
	pres, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)

	got := ""
	for _, s := range pres.TableStyles() {
		whole, _ := s.Part(TableWhole)
		fill, _ := whole.FillColor()
		got += string(s.Name()) + " " + fill.Hex() + "\n"
	}
	// Each in the colors of the first slide that uses it, or of the first.
	if want := "House C00000\nUnused C00000\nSecond 4472C4\nMedium Style 2 - Accent 2 FCECE8\n"; got != want {
		t.Errorf("styles\n%swant\n%s", got, want)
	}
	tables := slideTables(pres)
	for i, want := range []struct {
		style StyleName
		looks []string
	}{
		{"House", []string{"C00000:0010 C00000:0010", "C00000:1000 C00000:1000"}},
		{"", []string{"-:12(0000FF)1(FF0000)1 -:1112(0000FF)", "-:1(FF0000)111 -:1111"}},
		{"House", []string{"4472C4:0010 00FF00:0010", "4472C4:1000 4472C4:1000"}},
		{"Medium Style 2 - Accent 2", []string{
			"ED7D31:1(FFFFFF)1(FFFFFF)3(FFFFFF)1(FFFFFF) ED7D31:1(FFFFFF)1(FFFFFF)3(FFFFFF)1(FFFFFF)",
			"FCECE8:3(FFFFFF)1(FFFFFF)1(FFFFFF)1(FFFFFF) FCECE8:3(FFFFFF)1(FFFFFF)1(FFFFFF)1(FFFFFF)",
		}},
		{"", []string{"00FF00:1111 0000FF:1111"}},
		{"Second", []string{"4472C4:1111 4472C4:1111"}},
	} {
		wantLooks(t, "table "+strconv.Itoa(i+1), tables[i], want.looks...)
		if s := tables[i].Style(); s != want.style {
			t.Errorf("table %d is of style %q, want %q", i+1, s, want.style)
		}
	}
	// A table is as wide as its columns, and as high as its rows at least.
	for i, tb := range tables {
		if f := tb.shape.Frame; f.Width != 1440000 || f.Height != max(500000, int64(360000*tb.Rows())) {
			t.Errorf("table %d is %d by %d", i+1, f.Width, f.Height)
		}
	}

	// Written again, the definitions stay as they are, the cells too: they
	// set nothing for the theme of their slide.
	parts := written(t, pres)
	wantIn(t, parts, "ppt/tableStyles.xml", defined, `<a:tblStyle styleId="{21E4AEA4-8DFA-4A89-87EB-49C32662AFE0}" styleName="Medium Style 2 - Accent 2">`)
	wantIn(t, parts, "ppt/slides/slide2.xml", `<a:tcPr/>`, `<a:tcPr>`+solid("00FF00")+`</a:tcPr>`, `<a:tcPr/>`, `<a:tcPr/>`)
	wantNone(t, parts, "ppt/slides/slide2.xml", "4472C4", "ED7D31")

	// Changed, a style keeps its ID.
	s, _ := pres.TableStyle("house")
	whole, _ := s.Part(TableWhole)
	whole.SetFillColor(RGB(0x12, 0x34, 0x56))
	parts = written(t, pres)
	wantIn(t, parts, "ppt/tableStyles.xml", `<a:tblStyle styleId="`+house+`" styleName="House"><a:wholeTbl>`, solid("123456"), `styleId="`+unused+`"`, accent1)
}

// The tables of an odp file: each cell takes one part of its template, under
// its own style, or that of its row or its column.
func TestReadSlideTemplates(t *testing.T) {
	t.Parallel()

	const (
		ns = ` xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"` +
			` xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:loext="urn:org:documentfoundation:names:experimental:office:xmlns:loext:1.0"` +
			` xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0">`
		noBorders = `<style:paragraph-properties fo:border-top="none"/>`
	)
	style := func(name, parent, fill, props string) string {
		return `<style:style style:name="` + name + `" style:family="table-cell" style:parent-style-name="` + parent + `"><loext:graphic-properties draw:fill="solid" ` + fill + `/>` + props + `</style:style>`
	}
	// table returns a table of template and flags, whose rows hold the
	// attributes of their cells, first those of the row.
	table := func(props, columns string, rows ...[]string) string {
		s := `<draw:frame svg:width="4cm" svg:height="3cm"><table:table ` + props + `>` + columns
		for _, r := range rows {
			s += `<table:table-row ` + r[0] + `>`
			for _, c := range r[1:] {
				s += `<table:table-cell ` + c + `><text:p>x</text:p></table:table-cell>`
			}
			s += `</table:table-row>`
		}
		return s + `</table:table></draw:frame>`
	}
	of := func(name string) string { return `table:style-name="` + name + `"` }
	src := buildZip(t, "mimetype", "application/vnd.oasis.opendocument.presentation",
		"styles.xml", `<office:document-styles`+ns+`<office:styles>`+
			style("t", "", `draw:fill-color="#EEEEEE"`, `<style:paragraph-properties fo:border="0.25pt solid #0000FF"/>`)+
			style("t.head", "t", `draw:fill-color="#202020"`, `<style:text-properties fo:font-weight="bold"/>`)+
			style("t.side", "t", `draw:fill-color="#00FF00" draw:opacity="150%"`, ``)+
			style("t.even", "t", `draw:fill-color="#FF0000" draw:opacity="25%"`, ``)+
			// LibreOffice before 7 named templates this way.
			`<table:table-template text:style-name="House"><table:first-row `+of("t.head")+`/><table:first-column `+of("t.side")+`/><table:even-rows `+of("t.even")+`/><table:body `+of("t")+`/></table:table-template>`+
			style("u", "", `draw:fill-color="#EEEEEE"`, `<style:paragraph-properties fo:border-top="1.125pt solid #FF0000" fo:border-bottom="0.25pt solid #0000FF"/>`)+
			style("u.end", "", `draw:fill-color="#EEEEEE"`, noBorders)+
			`<table:table-template table:name="Lines"><table:first-row `+of("u.end")+`/><table:last-row `+of("u.end")+`/><table:body `+of("u")+`/></table:table-template>`+
			`</office:styles></office:document-styles>`,
		"content.xml", `<office:document-content`+ns+`<office:automatic-styles>`+
			style("blue", "", `draw:fill-color="#0000FF"`, ``)+style("gray", "", `draw:fill-color="#808080"`, ``)+style("open", "", ``, noBorders)+
			`</office:automatic-styles><office:body><office:presentation><draw:page>`+
			table(`table:template-name="House" table:use-first-row-styles="true" table:use-first-column-styles="true" table:use-banding-rows-styles="true"`, "",
				[]string{"", "", "", ""}, []string{"", "", of("open"), ""}, []string{"", "", "", of("blue")})+
			table(`table:template-name="Missing" table:use-first-row-styles="true"`, `<table:table-column/><table:table-column table:default-cell-style-name="gray"/>`,
				[]string{"", "", "", of("blue")}, []string{`table:default-cell-style-name="blue"`, "", "", of("gray")})+
			table(`table:template-name="Lines" table:use-first-row-styles="true" table:use-last-row-styles="true"`, "", []string{"", ""}, []string{"", ""}, []string{"", ""}, []string{"", ""})+
			`</draw:page></office:presentation></office:body></office:document-content>`)
	pres, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)

	tables := slideTables(pres)
	if len(tables) != 3 || tables[0].Style() != "House" || tables[1].Style() != "" || len(pres.TableStyles()) != 2 {
		t.Fatalf("%d tables, %d styles", len(tables), len(pres.TableStyles()))
	}
	const blue = "1(0000FF)"
	const lines = blue + blue + blue + blue
	wantLooks(t, "a template", tables[0],
		// The crossing of the first row and the first column takes the first row.
		"202020:"+lines+" 202020:"+lines+" 202020:"+lines,
		// The cell without borders shows those of the cells beside it.
		"00FF00:"+lines+" EEEEEE:"+lines+" EEEEEE:"+lines,
		"00FF00:"+lines+" FF0000:"+lines+" 0000FF:"+lines)
	wantLooks(t, "no template", tables[1], "-:0000 808080:0000 0000FF:0000", "0000FF:0000 0000FF:0000 808080:0000")
	// The first row and the last one have the lines of the cells beside them in
	// the style too: none sets its own.
	const red = "3(FF0000)"
	wantLooks(t, "lines of the body", tables[2], "EEEEEE:00"+red+"0", "EEEEEE:"+red+"0"+red+"0", "EEEEEE:"+red+"0"+blue+"0", "EEEEEE:"+blue+"000")
	for r, row := range tables[2].model.Cells {
		if c := row[0]; c.Top.Set || c.Bottom.Set {
			t.Errorf("the cell of row %d sets its lines: %+v, %+v", r+1, c.Top, c.Bottom)
		}
	}
	for _, tt := range []struct {
		row, column  int
		transparency float64
		color        string // of the text, "" for automatic, black on light fills
		bold         bool
	}{{1, 1, 0, "FFFFFF", true}, {2, 1, 0, "", false}, {2, 2, 0, "", false}, {3, 2, 0.75, "", false}, {3, 3, 0.75, "", false}} {
		c, _ := tables[0].Cell(tt.row, tt.column)
		if got := c.FillTransparency(); !nearShare(got, tt.transparency) {
			t.Errorf("cell %d, %d has a fill of transparency %g, want %g", tt.row, tt.column, got, tt.transparency)
		}
		run := c.Paragraphs()[0].model.Runs[0].Format
		look := c.table.look(c.row, c.col).Run.Overlay(run)
		if got := look.Color; got.Set != (tt.color != "") && got.Value != 0 || got.Value != 0 && fmt.Sprintf("%06X", uint32(got.Value)) != tt.color || look.Bold.Value != tt.bold {
			t.Errorf("the text of cell %d, %d is %+v, want color %q, bold %v", tt.row, tt.column, look, tt.color, tt.bold)
		}
	}
	// The first row is over the first column in the style too, whose bands
	// come after it; it is as Impress shows it once written.
	parts := written(t, pres)
	wantIn(t, parts, "styles.xml", `<table:table-template table:name="House">`, `<table:first-row `, `<table:first-column `, `<table:even-rows `, `<table:body `)
	wantShown(t, "written again", rereadPresentation(t, pres), pres)
}

// The transparency of the fills of cells, and of the parts of a style.
func TestCellFillTransparency(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		tb := slideTable(t, pres, 2, 2)
		cell := func(tb *Table, row, column int) *TableCell {
			c, err := tb.Cell(row, column)
			check(t, err)
			return c
		}
		first := cell(tb, 1, 1)
		if first.SetFillTransparency(0.5) == nil {
			t.Error("a cell without fill takes a transparency")
		}
		first.SetFillColor(RGB(0xFF, 0, 0))
		for _, v := range []float64{-0.1, 1.1, math.NaN()} {
			if first.SetFillTransparency(v) == nil {
				t.Errorf("a fill takes the transparency %g", v)
			}
		}
		check(t, first.SetFillTransparency(0.25))
		first.SetFillColor(RGB(0, 0, 0xFF)) // of the same transparency

		s, _ := pres.AddTableStyle("Glass")
		whole, _ := s.Part(TableWhole)
		if whole.SetFillTransparency(0.5) == nil {
			t.Error("a part without fill takes a transparency")
		}
		whole.SetFillColor(RGB(0, 0xFF, 0))
		check(t, whole.SetFillTransparency(0.5))
		glass := slideTable(t, pres, 1, 2)
		check(t, glass.SetStyle("Glass"))
		check(t, cell(glass, 1, 2).SetFillTransparency(1)) // of the color of the style

		for _, p := range []*Presentation{pres, rereadPresentation(t, pres)} {
			tables := slideTables(p)
			for _, tt := range []struct {
				cell  *TableCell
				color string
				want  float64
			}{
				{cell(tables[0], 1, 1), "0000FF", 0.25}, {cell(tables[0], 2, 2), "", 0},
				{cell(tables[1], 1, 1), "00FF00", 0.5}, {cell(tables[1], 1, 2), "00FF00", 1},
			} {
				c, filled := tt.cell.FillColor()
				if got := tt.cell.FillTransparency(); !nearShare(got, tt.want) || filled != (tt.color != "") || filled && c.Hex() != tt.color {
					t.Errorf("%v: a fill %s of transparency %g, want %s, %g", format, c.Hex(), got, tt.color, tt.want)
				}
			}
			s, _ := p.TableStyle("Glass")
			whole, _ := s.Part(TableWhole)
			if got := whole.FillTransparency(); !nearShare(got, 0.5) {
				t.Errorf("%v: a part of transparency %g", format, got)
			}
			whole.RemoveFill()
			if whole.FillTransparency() != 0 || whole.SetFillTransparency(0.5) == nil {
				t.Errorf("%v: a part keeps the transparency of the fill it lost", format)
			}
		}
	}

	doc, _ := NewDocument(Docx)
	tb, _ := doc.AddTable(1, 1)
	check(t, tb.SetStyle(StyleGridTable4))
	c, _ := tb.Cell(1, 1)
	s, _ := doc.TableStyle(StyleGridTable4)
	header, _ := s.Part(TableHeaderRow)
	if c.SetFillTransparency(0.5) == nil || header.SetFillTransparency(0.5) == nil {
		t.Error("the cells of a document take a transparency")
	}
}

// The borders of merged cells are those all around them, set and read on the
// first of them, in every format.
func TestBordersOfMergedCells(t *testing.T) {
	t.Parallel()

	set := func(tb *Table) {
		check(t, tb.SetBorder(BorderAll, BorderNone, Color{}))
		check(t, tb.MergeCells(2, 2, 2, 2))
		c, _ := tb.Cell(2, 2)
		check(t, c.SetBorder(BorderTop|BorderLeft, BorderThick, RGB(0xFF, 0, 0)))
		check(t, c.SetBorder(BorderBottom|BorderRight, BorderDouble, RGB(0, 0, 0xFF)))
	}
	const red, blue = "3(FF0000)", "6(0000FF)"
	// top, right, bottom, left; covered cells have their share of the lines.
	want := []string{
		"-:0000 -:00" + red + "0 -:00" + red + "0 -:0000",
		"-:0" + red + "00 -:" + red + blue + blue + red + " -:" + red + blue + "00 -:000" + blue,
		"-:0" + red + "00 -:00" + blue + red + " -:0" + blue + blue + "0 -:000" + blue,
		"-:0000 -:" + blue + "000 -:" + blue + "000 -:0000",
	}
	for _, format := range []Format{Docx, Odt} {
		doc, _ := NewDocument(format)
		tb, _ := doc.AddTable(4, 4)
		set(tb)
		wantLooks(t, format.String(), tb, want...)
		wantLooks(t, format.String()+" read", reread(t, doc).Tables()[0], want...)
	}
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		tb := slideTable(t, pres, 4, 4)
		set(tb)
		wantLooks(t, format.String(), tb, want...)
		wantLooks(t, format.String()+" read", slideTables(rereadPresentation(t, pres))[0], want...)
	}

	// The lines of the cells across a merged one may differ, where the line of
	// its style is wider.
	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		tb := slideTable(t, pres, 2, 3)
		check(t, tb.SetStyle(StyleMediumStyle2Accent1))
		check(t, tb.MergeCells(1, 1, 1, 3))
		for i, line := range []Color{RGB(0xFF, 0, 0), RGB(0, 0, 0xFF)} {
			c, _ := tb.Cell(2, i+1)
			check(t, c.SetBorder(BorderTop, BorderThin, line))
		}
		const white = "1(FFFFFF)"
		want := []string{
			"4472C4:" + white + white + "1(FF0000)" + white + " -:" + white + "01(0000FF)0 -:" + white + white + "3(FFFFFF)0",
			"CFD5EA:1(FF0000)" + white + white + white + " CFD5EA:1(0000FF)" + white + white + white + " CFD5EA:3(FFFFFF)" + white + white + white,
		}
		wantLooks(t, format.String()+", lines across", tb, want...)
		wantLooks(t, format.String()+", lines across, read", slideTables(rereadPresentation(t, pres))[0], want...)
	}
}
