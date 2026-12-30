package ods

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// partsOf returns the parts of the file wb is written in, by name.
func partsOf(t *testing.T, wb *model.Workbook) map[string]string {
	t.Helper()

	var b bytes.Buffer
	if err := (Codec{}).Write(&b, wb, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.Files() {
		data, err := zr.ReadFile(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(data)
	}
	return parts
}

// bookOf returns the workbook of the file of parts.
func bookOf(t *testing.T, parts map[string]string) *model.Workbook {
	t.Helper()

	var b bytes.Buffer
	w := zipx.NewWriter(&b)
	for name, data := range parts {
		if err := w.Stored(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return wb
}

// The items of the lists of a shape are paragraphs as the others: only the
// content of slides has levels.
func TestListOfShape(t *testing.T) {
	t.Parallel()

	box := &model.Shape{Kind: model.TextBoxShape, Frame: model.Rect{Width: 3600000, Height: 720000}, Paragraphs: []*model.Paragraph{{Runs: []*model.Run{{Text: "item"}}}}}
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{{Name: "Data", Drawings: []*model.Shape{box}}}})
	start := strings.Index(parts["content.xml"], "<text:p")
	end := strings.Index(parts["content.xml"], "item</text:p>") + len("item</text:p>")
	if start < 0 || end < start {
		t.Fatalf("no text in\n%s", parts["content.xml"])
	}
	item := parts["content.xml"][start:end]
	parts["content.xml"] = parts["content.xml"][:start] + "<text:list><text:list-item>" + item + "<text:list><text:list-item>" + item + "</text:list-item></text:list></text:list-item></text:list>" + parts["content.xml"][end:]
	got := bookOf(t, parts).Sheets[0].Drawings[0].Paragraphs
	if len(got) != 2 {
		t.Fatalf("%d paragraphs", len(got))
	}
	for i, p := range got {
		if p.ListLevel != 0 || len(p.Runs) != 1 || p.Runs[0].Text != "item" {
			t.Errorf("paragraph %d reads as %+v", i+1, p)
		}
	}
}

// TestPictureLooks checks that the pictures of a sheet keep their fill and
// their outline.
func TestPictureLooks(t *testing.T) {
	t.Parallel()

	look := model.Shape{Kind: model.PictureShape, PictureLink: "https://example.com/a.png", HasLine: true, Line: 0x336699, LineWidth: 36000,
		Dash: model.LongDash, LineTransparency: 0.25, Filling: model.Filling{HasFill: true, Fill: 0xFFCC00, FillTransparency: 0.5}}
	plain := model.Shape{Kind: model.PictureShape, PictureLink: "https://example.com/b.png"}
	sheet := &model.Sheet{Name: "A"}
	for i, sh := range []model.Shape{look, plain} {
		sh.Cells = model.CellAnchor{From: model.CellPoint{Row: 4 * i}, To: model.CellPoint{Col: 1, Row: 4*i + 2}}
		sheet.Drawings = append(sheet.Drawings, &sh)
	}
	got := bookOf(t, partsOf(t, &model.Workbook{Sheets: []*model.Sheet{sheet}})).Sheets[0].Drawings
	if len(got) != 2 {
		t.Fatalf("%d drawings", len(got))
	}
	for i, want := range []model.Shape{look, plain} {
		want.Cells, want.Frame = got[i].Cells, got[i].Frame
		if !reflect.DeepEqual(*got[i], want) {
			t.Errorf("a picture reads as\n%+v\nwant\n%+v", *got[i], want)
		}
	}
}
