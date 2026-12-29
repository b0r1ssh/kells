package model

import (
	"reflect"
	"testing"
)

// para returns a paragraph of text, in a list when l is not nil.
func para(text string, l *List) *Paragraph {
	return &Paragraph{Style: "Body", Runs: []*Run{{Text: text, Format: RunFormat{Bold: Some(true)}}}, List: l, ListLevel: 1}
}

// table returns a table of two rows of two cells, with widths and a merge.
func table() *Table {
	return &Table{
		Cells: [][]TableCell{
			{{Paragraphs: []*Paragraph{para("a1", nil)}, Fill: fill(0xFF0000)}, {Paragraphs: []*Paragraph{para("b1", nil)}}},
			{{Paragraphs: []*Paragraph{para("a2", nil)}, Top: Some(Border{Style: 1, Color: 0x00FF00})}, {}},
		},
		ColumnWidths: []int64{100, 200},
		Merges:       []CellRange{{Top: 1, Left: 1, Bottom: 1, Right: 2}},
		Style:        "Table Grid", Look: TableLook{HeaderRow: true}, HeaderRows: 1,
	}
}

// titleLayout is the layout of slide.
var titleLayout = &Layout{Kind: TitleLayout}

// slide returns a slide of every kind of shape, with notes and a background
// picture.
func slide() *Slide {
	pic := &Picture{Data: []byte("png"), Type: PNG, PixelWidth: 1, PixelHeight: 1}
	return &Slide{
		Layout: titleLayout,
		Shapes: []*Shape{
			{Kind: TextBoxShape, Paragraphs: []*Paragraph{para("title", nil)}, Placeholder: TitlePlaceholder, Index: 1,
				Levels: TextLevels{{Run: RunFormat{Bold: Some(true)}}}},
			{Kind: PictureShape, Picture: pic, Alt: "a picture"},
			{Kind: TableShape, Table: table()},
		},
		Notes:      []*Paragraph{para("a note", nil)},
		Hidden:     true,
		Background: Filling{HasFill: true, FillPicture: &PictureFill{Picture: pic, Tiled: true}},
	}
}

// A paragraph cloned has runs of its own, and drawings of its own, which
// change apart from those of the paragraph; it shares its list.
func TestParagraphClone(t *testing.T) {
	t.Parallel()
	l := &List{}
	p := para("text", l)
	p.Runs = append(p.Runs, &Run{Shape: &Shape{Kind: TextBoxShape, Paragraphs: []*Paragraph{para("in the box", nil)}}})
	c := p.Clone()
	if !reflect.DeepEqual(c, p) {
		t.Fatalf("the clone differs:\n%+v\n%+v", c, p)
	}
	if c.List != p.List {
		t.Error("the clone has a list of its own")
	}
	p.Label = &ListLevel{Text: "•"}
	if own := p.Clone().Label; own == p.Label || *own != *p.Label {
		t.Errorf("the clone has the label %+v", own)
	}
	if c.Runs[1].Shape == p.Runs[1].Shape {
		t.Error("the clone shares the drawing of a run")
	}
	c.Runs[0].Text, c.Runs[0].Format.Bold = "changed", Some(false)
	c.Runs[1].Shape.Paragraphs[0].Runs[0].Text = "changed"
	c.Runs = append(c.Runs, &Run{Text: "more"})
	if p.Runs[0].Text != "text" || !p.Runs[0].Format.Bold.Value || len(p.Runs) != 2 ||
		p.Runs[1].Shape.Paragraphs[0].Runs[0].Text != "in the box" {
		t.Errorf("changing the clone changed the paragraph: %+v", p)
	}
}

// A paragraph copied has formats, a label and runs of its own, and shares its
// drawings and its list.
func TestParagraphCopy(t *testing.T) {
	t.Parallel()
	l, sh := &List{}, &Shape{Kind: PictureShape}
	build := func() *Paragraph {
		p := para("text", l)
		p.Runs, p.Label = append(p.Runs, &Run{Shape: sh}), &ListLevel{Style: NumBullet, Text: "•"}
		return p
	}
	p := build()
	c := p.Copy()
	if !reflect.DeepEqual(c, p) || c.List != l || c.Runs[1].Shape != sh {
		t.Fatalf("the copy differs:\n%+v\n%+v", c, p)
	}
	c.Format.Align = Some(AlignCenter)
	c.Runs[0].Text, c.Runs[0].Format.Bold = "changed", Some(false)
	c.Runs[1].Shape, c.Label.Text = nil, "-"
	c.Runs = append(c.Runs, &Run{Text: "more"})
	if want := build(); !reflect.DeepEqual(p, want) {
		t.Errorf("changing the copy changed the paragraph:\n%+v\nwant\n%+v", p, want)
	}

	// A paragraph without runs stays without.
	if c := (&Paragraph{}).Copy(); c.Runs != nil {
		t.Errorf("an empty paragraph copied: %+v", c)
	}
}

// A shape cloned has paragraphs and a table of its own; it shares its
// picture, which nothing changes.
func TestShapeClone(t *testing.T) {
	t.Parallel()
	pic := &Picture{Data: []byte("png")}
	sh := &Shape{Kind: TableShape, Paragraphs: []*Paragraph{para("text", nil)}, Table: table(), Picture: pic}
	c := sh.Clone()
	if !reflect.DeepEqual(c, sh) {
		t.Fatalf("the clone differs:\n%+v\n%+v", c, sh)
	}
	if c.Picture != pic {
		t.Error("the clone has a picture of its own")
	}
	if c.Table == sh.Table || c.Paragraphs[0] == sh.Paragraphs[0] {
		t.Error("the clone shares the table or a paragraph")
	}
	c.Paragraphs[0].Runs[0].Text = "changed"
	c.Paragraphs = append(c.Paragraphs, para("more", nil))
	c.Table.Cells[0][0].Paragraphs[0].Runs[0].Text = "changed"
	if sh.Paragraphs[0].Runs[0].Text != "text" || len(sh.Paragraphs) != 1 || sh.Table.Cells[0][0].Paragraphs[0].Runs[0].Text != "a1" {
		t.Errorf("changing the clone changed the shape: %+v", sh)
	}

	// A shape without a table or paragraphs stays without.
	if c := (&Shape{Kind: PictureShape, Picture: pic}).Clone(); c.Table != nil || c.Paragraphs != nil {
		t.Errorf("a picture cloned: %+v", c)
	}
}

// A table cloned has cells, paragraphs, widths and merges of its own.
func TestTableClone(t *testing.T) {
	t.Parallel()
	tb := table()
	c := tb.Clone()
	if !reflect.DeepEqual(c, tb) {
		t.Fatalf("the clone differs:\n%+v\n%+v", c, tb)
	}
	c.Cells[0][0].Paragraphs[0].Runs[0].Text = "changed"
	c.Cells[0][1].Fill = fill(0x0000FF)
	c.Cells[1][0].Top.Value.Style = 2
	c.Cells[1] = append(c.Cells[1], TableCell{})
	c.Cells = append(c.Cells, []TableCell{{}})
	c.ColumnWidths[0] = 999
	c.Merges[0].Right = 9
	want := table()
	if !reflect.DeepEqual(tb, want) {
		t.Errorf("changing the clone changed the table:\n%+v\nwant\n%+v", tb, want)
	}

	// Columns spread over the text, nil widths, stay so.
	if c := (&Table{Cells: [][]TableCell{{{}}}}).Clone(); c.ColumnWidths != nil || c.Merges != nil {
		t.Errorf("a table without widths or merges cloned: %+v", c)
	}
}

// A slide cloned has shapes and notes of its own; it shares its pictures
// and what its file keeps, which nothing changes.
func TestSlideClone(t *testing.T) {
	t.Parallel()
	s := slide()
	c := s.Clone()
	if !reflect.DeepEqual(c, s) {
		t.Fatalf("the clone differs:\n%+v\n%+v", c, s)
	}
	if c.Background.FilledPicture() != s.Background.FilledPicture() || c.Shapes[1].Picture != s.Shapes[1].Picture || c.Layout != s.Layout {
		t.Error("the clone has pictures, a layout, or what its file keeps, of its own")
	}
	for i := range s.Shapes {
		if c.Shapes[i] == s.Shapes[i] {
			t.Errorf("the clone shares shape %d", i)
		}
	}
	c.Shapes[0].Paragraphs[0].Runs[0].Text = "changed"
	c.Shapes[0].Levels[0].Run.Bold = Some(false)
	c.Shapes[2].Table.Cells[0][0].Paragraphs[0].Runs[0].Text = "changed"
	c.Shapes = append(c.Shapes[:1], &Shape{Kind: TextBoxShape})
	c.Notes[0].Runs[0].Text = "changed"
	c.Notes = append(c.Notes, para("more", nil))
	c.Hidden, c.Layout = false, &Layout{}
	c.Background.FillPicture.Tiled = false
	if !reflect.DeepEqual(s, slide()) {
		t.Errorf("changing the clone changed the slide: %+v", s)
	}

	// A slide without notes stays without; its notes are not made empty.
	if c := (&Slide{}).Clone(); c.Notes != nil || len(c.Shapes) != 0 {
		t.Errorf("an empty slide cloned: %+v", c)
	}
}
