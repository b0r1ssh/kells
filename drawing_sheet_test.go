package kells

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestSheetDrawings(t *testing.T) {
	t.Parallel()

	near := func(a, b Length) bool { return a-b < 360 && b-a < 360 } // a hundredth of a millimetre
	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sh, _ := book.AddSheet("Drawings")
		check(t, sh.SetCellText("A1", "drawings"))
		check(t, sh.SetColumnWidth("C", Cm(4)))
		pic, err := sh.AddPicture("B3", testPNG(t, 120, 80))
		check(t, err)
		pic.SetAltText("a gradient")
		rect, err := sh.AddShape(Rectangle, "E3:D6") // the corners in any order
		check(t, err)
		addParagraph(t, rect, "rectangle")
		oval, err := sh.AddShape(Ellipse, "G3:H6")
		check(t, err)
		check(t, oval.SetFillColor(RGB(0xC0, 0x50, 0x4D)))
		box, err := sh.AddTextBox("B9:D11", "one\ntwo")
		check(t, err)
		line, err := sh.AddLine("H12", "F9")
		check(t, err)
		check(t, line.SetArrowheads(ArrowNone, ArrowTriangle))
		moved, err := sh.AddShape(Rectangle, "A20")
		check(t, err)
		check(t, moved.SetCells("J2:K3"))
		link, err := sh.AddLinkedPicture("B13:C15", "photo.png")
		check(t, err)
		gone, err := sh.AddShape(Ellipse, "A30")
		check(t, err)
		check(t, sh.RemoveShape(gone))

		var b bytes.Buffer
		check(t, book.Write(&b))
		read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
		check(t, err)
		got := read.Sheets()[0].Shapes()
		want := []struct {
			shape    *Shape
			from, to string
		}{
			{pic, "B3", "C7"}, {rect, "D3", "F7"}, {oval, "G3", "I7"}, {box, "B9", "E12"}, {line, "F9", "H12"}, {moved, "J2", "L4"}, {link, "B13", "D16"},
		}
		if len(got) != len(want) {
			t.Fatalf("%v: %d drawings, want %d", format, len(got), len(want))
		}
		for i, w := range want {
			g := got[i]
			wFrom, wTo := w.shape.Cells()
			gFrom, gTo := g.Cells()
			if wFrom != w.from || wTo != w.to {
				t.Errorf("%v drawing %d: added over %s-%s, want %s-%s", format, i, wFrom, wTo, w.from, w.to)
			}
			if g.Kind() != w.shape.Kind() || gFrom != w.from || gTo != w.to || g.Text() != w.shape.Text() {
				t.Errorf("%v drawing %d: %v %s-%s %q, want %v %s-%s %q", format, i,
					g.Kind(), gFrom, gTo, g.Text(), w.shape.Kind(), w.from, w.to, w.shape.Text())
			}
			wc, wFill := w.shape.FillColor()
			gc, gFill := g.FillColor()
			wl, ww, wLine := w.shape.Outline()
			gl, gw, gLine := g.Outline()
			if gFill != wFill || wFill && gc != wc || gLine != wLine || gl != wl || !near(gw, ww) {
				t.Errorf("%v drawing %d: fill %v %v, outline %v %v %v; want %v %v, %v %v %v", format, i, gc, gFill, gl, gw, gLine, wc, wFill, wl, ww, wLine)
			}
		}
		if p, _ := got[0].Picture(); len(p) == 0 || got[0].AltText() != "a gradient" {
			t.Errorf("%v: picture of %d bytes, alternative text %q", format, len(p), got[0].AltText())
		}
		if f := got[0].Frame(); !near(f.Width, 120*9525) || !near(f.Height, 80*9525) {
			t.Errorf("%v: picture %v by %v, want 120 by 80 pixels", format, f.Width, f.Height)
		}
		if target, _ := got[6].PictureLink(); target != "photo.png" {
			t.Errorf("%v: picture linked to %q", format, target)
		}
		if s, e := got[4].Endpoints(); s.X <= e.X || s.Y <= e.Y {
			t.Errorf("%v: line from %v to %v, want from the bottom right", format, s, e)
		}
		if _, end := got[4].Arrowheads(); end != ArrowTriangle {
			t.Errorf("%v: line ends in %v", format, end)
		}
	}
}

// The text of the shapes of a sheet keeps its formats and its links.
func TestSheetShapeText(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Xlsx, Ods} {
		book, _ := NewWorkbook(format)
		sh, _ := book.AddSheet("Sheet1")
		rect, err := sh.AddShape(Rectangle, "B2:D6")
		check(t, err)
		p := addParagraph(t, rect, "plain ")
		check(t, p.SetAlignment(AlignRight))
		r := p.AddText("formatted")
		r.SetFont("Georgia")
		check(t, r.SetSize(Pt(20)))
		r.SetBold(true)
		r.SetColor(RGB(0xC0, 0, 0))
		p.AddLink("link", "https://example.com/")

		p = resaved(t, book).Sheets()[0].Shapes()[0].Paragraphs()[0]
		runs := p.Runs()
		if len(runs) != 3 || runs[0].Text() != "plain " || runs[1].Text() != "formatted" || runs[2].Text() != "link" {
			t.Fatalf("%v: runs %+v", format, p.model.Runs)
		}
		if a, _ := p.Alignment(); a != AlignRight {
			t.Errorf("%v: aligned %v", format, a)
		}
		size, _ := runs[1].Size()
		bold, _ := runs[1].Bold()
		if c, _ := runs[1].Color(); runs[1].Font() != "Georgia" || size != Pt(20) || !bold || c != RGB(0xC0, 0, 0) {
			t.Errorf("%v: a text in %s of %v, bold %v, of color %v", format, runs[1].Font(), size, bold, c)
		}
		if bold, set := runs[0].Bold(); bold || set || runs[0].Link() != "" || runs[1].Link() != "" || runs[2].Link() != "https://example.com/" {
			t.Errorf("%v: the text around is bold %v, %v, with the links %q, %q and %q", format, bold, set, runs[0].Link(), runs[1].Link(), runs[2].Link())
		}
	}
}

// TestSheetDrawingFrame moves a drawing of a sheet by its frame, which its
// cells give.
func TestSheetDrawingFrame(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	sh, _ := book.AddSheet("Sheet1")
	check(t, sh.SetColumnWidth("B", Cm(3)))
	rect, err := sh.AddShape(Rectangle, "B2")
	check(t, err)
	col, row := Length(64*9525), Length(15*12700)
	if f := rect.Frame(); f != (Rect{X: col, Y: row, Width: Cm(3), Height: row}) {
		t.Errorf("frame %+v", f)
	}
	rect.SetFrame(Rect{X: col + Cm(3), Y: 2 * row, Width: 2 * col, Height: 2 * row})
	if from, to := rect.Cells(); from != "C3" || to != "E5" {
		t.Errorf("framed over %s-%s", from, to)
	}
	line, err := sh.AddLine("A1", "C3")
	check(t, err)
	check(t, line.SetEndpoints(Point{X: 0, Y: row}, Point{X: col, Y: 0}))
	if from, to := line.Cells(); from != "A1" || to != "B2" {
		t.Errorf("line over %s-%s", from, to)
	}
}

func TestSheetDrawingErrors(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	sh, _ := book.AddSheet("Sheet1")
	other, _ := book.AddSheet("Other")
	if _, err := sh.AddPicture("B2", []byte("not a picture")); err == nil {
		t.Error("a picture of no format")
	}
	if _, err := sh.AddPicture("2B", testPNG(t, 2, 2)); err == nil {
		t.Error("a picture at no cell")
	}
	if _, err := sh.AddLinkedPicture("A1:B2", " "); err == nil {
		t.Error("a picture linked to nothing")
	}
	if _, err := sh.AddLinkedPicture("A1:B", "a.png"); err == nil {
		t.Error("a linked picture over no range")
	}
	if _, err := sh.AddShape(Rectangle, "A1:B"); err == nil {
		t.Error("a shape over no range")
	}
	if _, err := sh.AddTextBox("", "text"); err == nil {
		t.Error("a text box over no range")
	}
	if _, err := sh.AddLine("A1", "ZZZZ1"); err == nil {
		t.Error("a line to no cell")
	}
	rect, err := sh.AddShape(Rectangle, "B2")
	check(t, err)
	if err := rect.SetCells("B"); err == nil {
		t.Error("cells of no range")
	}
	if err := other.RemoveShape(rect); err == nil {
		t.Error("the shape of another sheet removed")
	}
	if err := sh.RemoveShape(nil); err == nil {
		t.Error("no shape removed")
	}
	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(2), Height: Cm(1)}, "slide")
	if from, to := box.Cells(); from != "" || to != "" {
		t.Errorf("cells of a slide shape %q %q", from, to)
	}
	if err := box.SetCells("A1"); err == nil {
		t.Error("cells for a slide shape")
	}
}

// TestSheetDrawingsKept edits the drawings of a sheet whose drawing holds
// a chart, which kells keeps as it is, and a rectangle of a link, placed as
// POI places pictures, of a frame of no size.
func TestSheetDrawingsKept(t *testing.T) {
	t.Parallel()

	const (
		office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
		main   = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + office + `"`
		ct     = "application/vnd.openxmlformats-officedocument."
		cell   = `<xdr:col>%d</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>%d</xdr:row><xdr:rowOff>0</xdr:rowOff>`
	)
	corners := func(c0, r0, c1, r1 int) string {
		return `<xdr:from>` + fmt.Sprintf(cell, c0, r0) + `</xdr:from><xdr:to>` + fmt.Sprintf(cell, c1, r1) + `</xdr:to>`
	}
	src := buildZip(t,
		"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/>`+
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`+
			`<Override PartName="/xl/workbook.xml" ContentType="`+ct+`spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="`+ct+`spreadsheetml.worksheet+xml"/>`+
			`<Override PartName="/xl/drawings/drawing1.xml" ContentType="`+ct+`drawing+xml"/><Override PartName="/xl/charts/chart1.xml" ContentType="`+ct+`drawingml.chart+xml"/></Types>`,
		"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r" Type="`+office+`/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml", `<workbook `+main+`><sheets><sheet name="Data" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="`+office+`/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml", `<worksheet `+main+`><sheetData><row r="1"><c r="A1"><v>1</v></c></row></sheetData><drawing r:id="rId1"/></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="`+office+`/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml", `<xdr:wsDr xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="`+office+`">`+
			`<xdr:twoCellAnchor>`+corners(1, 1, 5, 10)+`<xdr:graphicFrame macro=""><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Chart 1"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr>`+
			`<xdr:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></xdr:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart">`+
			`<c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:twoCellAnchor>`+
			`<xdr:twoCellAnchor editAs="oneCell">`+corners(6, 1, 8, 4)+`<xdr:sp macro="" textlink=""><xdr:nvSpPr><xdr:cNvPr id="3" name="Rectangle 2"/><xdr:cNvSpPr/></xdr:nvSpPr>`+
			`<xdr:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></xdr:spPr>`+
			`<xdr:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:hlinkClick r:id="rId2"/></a:rPr><a:t>link</a:t></a:r></a:p></xdr:txBody></xdr:sp><xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>`,
		"xl/drawings/_rels/drawing1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="`+office+`/chart" Target="../charts/chart1.xml"/>`+
			`<Relationship Id="rId2" Type="`+office+`/hyperlink" Target="https://example.com/" TargetMode="External"/></Relationships>`,
		"xl/charts/chart1.xml", `<c:chartSpace xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"/>`)

	wb := openBook(t, src)
	sh, _ := wb.Sheet("Data")
	shapes := sh.Shapes()
	if len(shapes) != 1 {
		t.Fatalf("%d drawings, want the rectangle alone", len(shapes))
	}
	if from, to := shapes[0].Cells(); from != "G2" || to != "I5" || shapes[0].Text() != "link" || shapes[0].Frame().Width != 2*64*9525 {
		t.Errorf("rectangle over %s-%s, %v wide, of %q", from, to, shapes[0].Frame().Width, shapes[0].Text())
	}
	_, err := sh.AddTextBox("B12:C13", "added")
	check(t, err)
	got := written(t, wb)
	wantIn(t, got, "xl/drawings/drawing1.xml", `<xdr:graphicFrame macro="">`, `<c:chart `, `</xdr:graphicFrame>`,
		`<xdr:twoCellAnchor editAs="oneCell"><xdr:from><xdr:col>6</xdr:col>`, `<xdr:to><xdr:col>8</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>4</xdr:row>`,
		`<a:hlinkClick r:id="`, `>link</a:t>`, `txBox="1"`, `>added</a:t>`)
	drawing := string(got["xl/drawings/drawing1.xml"])
	rels := string(got["xl/drawings/_rels/drawing1.xml.rels"])
	chart := regexp.MustCompile(`<c:chart [^>]*r:id="([^"]+)"`).FindStringSubmatch(drawing)
	if chart == nil || !strings.Contains(rels, `Id="`+chart[1]+`" Type="`+office+`/chart" Target="../charts/chart1.xml"`) {
		t.Errorf("the chart lost its part:\n%s\n%s", drawing, rels)
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`<xdr:cNvPr id="(\d+)"`).FindAllStringSubmatch(drawing, -1) {
		if ids[m[1]] {
			t.Errorf("shape ID %s twice", m[1])
		}
		ids[m[1]] = true
	}
	if len(ids) != 3 || got["xl/charts/chart1.xml"] == nil {
		t.Errorf("%d shapes, chart part %v", len(ids), got["xl/charts/chart1.xml"] != nil)
	}
	wantIn(t, got, "[Content_Types].xml", `/xl/drawings/drawing1.xml`)

	// Read and saved again, the drawing stays the same.
	again := written(t, resaved(t, wb))
	for _, n := range []string{"xl/drawings/drawing1.xml", "xl/drawings/_rels/drawing1.xml.rels"} {
		if !bytes.Equal(again[n], got[n]) {
			t.Errorf("%s changes once saved again:\n%s\nwas\n%s", n, again[n], got[n])
		}
	}
}

// TestTurnedAnchors writes a shape of a sheet turned a quarter turn, which
// Excel anchors by the box it covers, and reads it back.
func TestTurnedAnchors(t *testing.T) {
	t.Parallel()

	book, _ := NewWorkbook(Xlsx)
	sheet, _ := book.AddSheet("Turned")
	sh, err := sheet.AddShape(Rectangle, "A1")
	check(t, err)
	frame := Rect{X: Cm(4), Y: Cm(4), Width: Cm(6), Height: Cm(2)}
	sh.SetFrame(frame)
	check(t, sh.SetRotation(90))
	var b bytes.Buffer
	check(t, book.Write(&b))
	parts, _ := readZip(t, b.Bytes())
	drawing := string(parts["xl/drawings/drawing1.xml"])
	// The box it covers: 2 cm wide from 6 cm, 6 cm high from 2 cm.
	from, to := sheet.model.PointAt(int64(Cm(6)), int64(Cm(2)), model.ExcelColumnWidth, model.ExcelRowHeight), sheet.model.PointAt(int64(Cm(8)), int64(Cm(8)), model.ExcelColumnWidth, model.ExcelRowHeight)
	want := "<xdr:from><xdr:col>" + strconv.Itoa(from.Col) + "</xdr:col><xdr:colOff>" + strconv.FormatInt(from.X, 10) + "</xdr:colOff><xdr:row>" + strconv.Itoa(from.Row)
	if !strings.Contains(drawing, want) || to.Col <= from.Col {
		t.Errorf("anchor of a turned shape, want %s in\n%s", want, drawing)
	}
	read, err := ReadWorkbook(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	got := read.Sheets()[0].Shapes()[0]
	if !nearFrame(got.Frame(), frame) || got.Rotation() != 90 {
		t.Errorf("turned shape read at %+v, turned %v°", got.Frame(), got.Rotation())
	}
}
