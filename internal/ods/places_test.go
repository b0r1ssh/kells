package ods

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// sheetOf returns the sheet A of the content table, whose automatic styles
// are auto.
func sheetOf(t *testing.T, auto, table string) *model.Sheet {
	t.Helper()

	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{{Name: "A"}}})
	parts["content.xml"] = `<office:document-content xmlns:office="` + odf.NSOffice + `" xmlns:style="` + odf.NSStyle + `" xmlns:text="` + odf.NSText +
		`" xmlns:table="` + odf.NSTable + `" xmlns:draw="` + odf.NSDraw + `" xmlns:svg="` + odf.NSSVG + `" xmlns:xlink="` + odf.NSXLink +
		`" xmlns:fo="` + odf.NSFO + `"><office:automatic-styles>` + auto + `</office:automatic-styles><office:body><office:spreadsheet><table:table table:name="A">` +
		table + `</table:table></office:spreadsheet></office:body></office:document-content>`
	return bookOf(t, parts).Sheets[0]
}

// placesOf returns the drawings of sh, one a line: their descriptions, the
// cells of their corners with the way in them, their sizes, in centimeters,
// how they move, their rotation in degrees and what a click opens.
func placesOf(sh *model.Sheet) string {
	cm := func(v int64) string {
		s := fmt.Sprintf("%.2f", float64(v)/model.Centimeter)
		return strings.TrimSuffix(strings.TrimSuffix(s, "0"), ".0")
	}
	corner := func(p model.CellPoint) string {
		return cellName(p.Row, p.Col) + "+" + cm(p.X) + "," + cm(p.Y)
	}
	var b strings.Builder
	for _, s := range sh.Drawings {
		fmt.Fprintf(&b, "%s %s to %s, %sx%s", s.Alt, corner(s.Cells.From), corner(s.Cells.To), cm(s.Frame.Width), cm(s.Frame.Height))
		switch s.Cells.Move {
		case model.MoveOnly:
			b.WriteString(", moves")
		case model.Fixed:
			b.WriteString(", fixed")
		}
		if s.Rotation != 0 {
			fmt.Fprintf(&b, ", turned %d", int(math.Round(float64(s.Rotation)/60000)))
		}
		if s.Action.Target != "" {
			b.WriteString(", opens " + s.Action.Target)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// TestReadPlaces checks where the drawings of a sheet are read: up to their
// end cell, or at their size when they are turned or have none, alone or in a
// link, whose click they take.
func TestReadPlaces(t *testing.T) {
	t.Parallel()

	const (
		at  = ` svg:x="0.2cm" svg:y="0.1cm"`
		end = ` table:end-cell-address="A.D4" table:end-x="0.3cm" table:end-y="0.2cm"`
	)
	// rect returns a rectangle of 2.5 by 1 cm described as name.
	rect := func(name, attrs string) string {
		return `<draw:rect svg:width="2.5cm" svg:height="1cm"` + attrs + "><svg:desc>" + name + "</svg:desc></draw:rect>"
	}
	link := func(drawings string) string {
		return `<draw:a xlink:href="https://example.com/">` + drawings + "</draw:a>"
	}
	// in returns the rows of a sheet whose cell B2 holds drawings.
	in := func(drawings string) string {
		return `<table:table-row/><table:table-row><table:table-cell/><table:table-cell>` + drawings + `</table:table-cell></table:table-row>`
	}
	for _, tt := range []struct{ name, table, want string }{
		{"up to a cell", in(rect("r", at+end)), "r B2+0.2,0.1 to D4+0.3,0.2, 3.49x1.16\n"},
		{"at its size", in(rect("r", at)), "r B2+0.2,0.1 to C4+1.01,0.04, 2.5x1, moves\n"},
		{"before its cell", in(rect("r", ` svg:x="-1cm" svg:y="-0.2cm"`)), "r A1+0.69,0.33 to B3+1.5,0.27, 2.5x1, moves\n"},
		// Turned a quarter turn about its center, at 2.6933, 1.5292.
		{"turned", in(rect("r", ` draw:transform="rotate (-1.5707963267948966) translate (1.5cm -0.25cm)"`+end)),
			"r A2+1.44,0.5 to C4+0.56,0.44, 2.5x1, turned 90\n"},
		{"turned at its size", in(rect("r", ` draw:transform="rotate (-1.5707963267948966) translate (1.5cm -0.25cm)"`)),
			"r A2+1.44,0.5 to C4+0.56,0.44, 2.5x1, moves, turned 90\n"},
		{"on the sheet", "<table:shapes>" + rect("r", ` svg:x="2cm" svg:y="1cm"`) + link(rect("s", ` svg:x="0cm" svg:y="0cm"`)) + "</table:shapes><table:table-row/>",
			"r B2+0.31,0.47 to C4+1.11,0.41, 2.5x1, fixed\ns A1+0,0 to B2+0.81,0.47, 2.5x1, fixed, opens https://example.com/\n"},
		{"in a link", in(rect("back", at+` draw:z-index="1"`) + link(rect("front", at+end+` draw:z-index="2"`)+rect("under", at+end+` draw:z-index="0"`))),
			"under B2+0.2,0.1 to D4+0.3,0.2, 3.49x1.16, opens https://example.com/\nback B2+0.2,0.1 to C4+1.01,0.04, 2.5x1, moves\n" +
				"front B2+0.2,0.1 to D4+0.3,0.2, 3.49x1.16, opens https://example.com/\n"},
		{"past the last column", `<table:table-row><table:table-cell table:number-columns-repeated="16384"/><table:table-cell>` + rect("r", at) + "</table:table-cell></table:table-row>", ""},
	} {
		if got := placesOf(sheetOf(t, "", tt.table)); got != tt.want {
			t.Errorf("%s: read as\n%swant\n%s", tt.name, got, tt.want)
		}
	}
}

// TestReadWidths checks that the columns of a sheet no one changed, those of
// the style of the last ones, take no width of their own when theirs is that
// of Excel, and only those that hold cells or drawings when it is that of
// LibreOffice, which the drawings are placed with.
func TestReadWidths(t *testing.T) {
	t.Parallel()

	style := func(name, width string) string {
		return `<style:style style:name="` + name + `" style:family="table-column"><style:table-column-properties style:column-width="` + width + `"/></style:style>`
	}
	columns := func(style string, n int) string {
		return fmt.Sprintf(`<table:table-column table:style-name="%s" table:number-columns-repeated="%d"/>`, style, n)
	}
	const rows = `<table:table-row><table:table-cell><draw:rect svg:x="4cm" svg:y="0cm" svg:width="1cm" svg:height="0.5cm"/></table:table-cell></table:table-row>`
	auto := style("excel", "1.693cm") + style("office", "2.258cm") + style("wide", "5cm")
	for _, tt := range []struct{ name, columns, want, places string }{
		{"of Excel", columns("excel", 1) + columns("wide", 1) + columns("excel", 16382), "B5", " B1+2.31,0 to B1+3.31,0.5, 1x0.5, moves\n"},
		{"of LibreOffice", columns("office", 1) + columns("wide", 1) + columns("office", 16382), "A2.258 B5", " B1+1.74,0 to B1+2.74,0.5, 1x0.5, moves\n"},
		{"of LibreOffice, to the drawing", columns("office", 16384), "A2.258 B2.258 C2.258", " B1+1.74,0 to C1+0.48,0.5, 1x0.5, moves\n"},
		{"of Excel, not to the end", columns("excel", 2), "A1.693 B1.693", " C1+0.61,0 to C1+1.61,0.5, 1x0.5, moves\n"},
		{"none", "", "", " C1+0.61,0 to C1+1.61,0.5, 1x0.5, moves\n"},
	} {
		sh := sheetOf(t, auto, tt.columns+rows)
		var got []string
		for _, c := range sh.Columns {
			got = append(got, strings.TrimSuffix(cellName(0, c.Index), "1")+fmt.Sprintf("%.4g", float64(c.Width)/model.Centimeter))
		}
		if w := strings.Join(got, " "); w != tt.want {
			t.Errorf("%s: columns %s, want %s", tt.name, w, tt.want)
		}
		if p := placesOf(sh); p != tt.places {
			t.Errorf("%s: read as\n%swant\n%s", tt.name, p, tt.places)
		}
	}
}

// TestWritePlaces checks that the drawings of a sheet are written where their
// cells place them: a group with its shapes at the size its cells give it, a
// turned shape up to the cell its size leads to from where its corner goes, as
// LibreOffice sizes it, one that starts before the sheet moved into it. All
// the columns and rows then say their sizes, which LibreOffice would else take
// of its own.
func TestWritePlaces(t *testing.T) {
	t.Parallel()

	const col, row = model.ExcelColumnWidth, model.ExcelRowHeight
	over := func(s *model.Shape, from, to model.CellPoint, move model.CellMove) *model.Shape {
		s.Cells = model.CellAnchor{From: from, To: to, Move: move}
		return s
	}
	member := func(alt string, x int64) *model.Shape {
		return &model.Shape{Alt: alt, Kind: model.DrawnShape, Frame: model.Rect{X: x, Width: 360000, Height: 360000}}
	}
	link := model.Action{Kind: model.LinkAction, Target: "https://example.com/"}
	second := member("n", 360000)
	second.Action = link
	group := over(&model.Shape{Kind: model.GroupShape, Alt: "g", Frame: model.Rect{Width: 720000, Height: 360000}, Shapes: []*model.Shape{member("m", 0), second}},
		model.CellPoint{Col: 1, Row: 1}, model.CellPoint{Col: 3, Row: 5}, model.MoveAndResize)
	sh := &model.Sheet{Name: "A", Drawings: []*model.Shape{
		group,
		over(&model.Shape{Alt: "turned", Kind: model.DrawnShape, Rotation: 5400000}, model.CellPoint{Col: 1, Row: 10}, model.CellPoint{Col: 4, Row: 12}, model.MoveAndResize),
		over(&model.Shape{Alt: "before", Kind: model.DrawnShape}, model.CellPoint{X: -360000, Y: -180000}, model.CellPoint{Col: 1}, model.MoveAndResize),
		over(&model.Shape{Alt: "fixed", Kind: model.DrawnShape}, model.CellPoint{Col: 2, Row: 2}, model.CellPoint{Col: 3, Row: 3}, model.Fixed),
		over(&model.Shape{Alt: "sized", Kind: model.DrawnShape, Frame: model.Rect{Width: 360000, Height: 360000}}, model.CellPoint{Col: 5, Row: 20}, model.CellPoint{Col: 5, Row: 20}, model.MoveOnly),
	}}
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{sh}})
	holds(t, parts, "content.xml",
		`<style:style style:name="co0" style:family="table-column"><style:table-column-properties style:column-width="1.6933cm"/></style:style>`,
		`<style:style style:name="ro0" style:family="table-row"><style:table-row-properties style:row-height="0.5292cm" style:use-optimal-row-height="true"/></style:style>`,
		`<table:table-column table:style-name="co0" table:number-columns-repeated="16384"/>`,
		`table:end-cell-address="A.B1" table:end-x="1cm" table:end-y="0.5cm" draw:z-index="2" svg:x="0cm" svg:y="0cm" svg:width="2.6933cm" svg:height="0.5cm"`,
		// The shapes of the group, of 2 columns by 4 rows.
		`table:end-cell-address="A.D6" table:end-x="0cm" table:end-y="0cm"`, `svg:width="1.6933cm" svg:height="2.1167cm"`, `svg:width="1.6933cm" svg:height="2.1167cm"`,
		// The corner of the turned one, of 5.08 by 1.0583 cm, goes to 4.7625,
		// 3.2808: its size leads from there to 9.8425, 4.3392.
		`table:end-cell-address="A.F9" table:end-x="1.3758cm" table:end-y="0.1058cm"`,
		`<table:table-row table:style-name="ro0" table:number-rows-repeated="1048555"`)
	got := bookOf(t, parts).Sheets[0]
	want := "g B2+0,0 to D6+0,0, 3.39x2.12\nturned B11+0,0 to E13+0,0, 5.08x1.06, turned 90\nbefore A1+0,0 to B1+1,0.5, 2.69x0.5\n" +
		"fixed C3+0,0 to D4+0,0, 1.69x0.53, fixed\nsized F21+0,0 to F22+1,0.47, 1x1, moves\n"
	if p := placesOf(got); p != want {
		t.Errorf("read as\n%swant\n%s", p, want)
	}
	if len(got.Columns) != 0 {
		t.Errorf("columns read as %+v", got.Columns)
	}
	g := got.Drawings[0]
	if len(g.Shapes) != 2 || g.Shapes[1].Action != link || g.Shapes[1].Frame.Width/1000 != col/1000 || g.Shapes[1].Frame.Height/1000 != 4*row/1000 {
		t.Errorf("a group reads as %+v", g)
	}
}

// TestRowsToTheEnd checks that the rows a sheet ends with give it no height,
// no format and nothing hidden, their last one written apart, as LibreOffice
// writes them, or not.
func TestRowsToTheEnd(t *testing.T) {
	t.Parallel()

	const auto = `<style:style style:name="ro1" style:family="table-row"><style:table-row-properties style:row-height="1cm" style:use-optimal-row-height="false"/></style:style>` +
		`<style:style style:name="ce1" style:family="table-cell"><style:table-cell-properties fo:background-color="#ff0000"/></style:style>`
	row := func(n int, attrs string) string {
		return fmt.Sprintf(`<table:table-row table:style-name="ro1" table:number-rows-repeated="%d"%s><table:table-cell table:style-name="ce1"/></table:table-row>`, n, attrs)
	}
	const hidden = ` table:visibility="collapse"`
	for _, tt := range []struct {
		name, rows string
		want       int
	}{
		{"with the last one apart", row(maxRows-3, hidden) + row(1, hidden), 2},
		{"with the last one apart, of 65536", row(1<<16-3, "") + row(1, ""), 3}, // which stands in the middle of the sheet of today
		{"in one run", row(maxRows-2, ""), 2},
		{"not up to the end", row(100, ""), 102},
		{"none", "", 2},
	} {
		sh := sheetOf(t, auto, row(2, "")+tt.rows)
		n := 0
		for _, r := range sh.Rows {
			if r.Hidden {
				t.Errorf("%s: row %d is hidden", tt.name, r.Index+1)
			}
			if r.Height == model.Centimeter && len(r.Cells) == 1 {
				n++
			}
		}
		if n != tt.want {
			t.Errorf("%s: %d rows of a height and a cell, want %d", tt.name, n, tt.want)
		}
	}
}
