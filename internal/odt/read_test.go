package odt

import (
	"archive/zip"
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// readContent reads the odt file of a content.xml alone, of the automatic
// styles styles and of the text body.
func readContent(t *testing.T, styles, body string) *model.Document {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range [][2]string{
		{"mimetype", "application/vnd.oasis.opendocument.text"},
		{"content.xml", `<office:document-content xmlns:office="` + odf.NSOffice + `" xmlns:style="` + odf.NSStyle + `" xmlns:text="` + odf.NSText +
			`" xmlns:table="` + odf.NSTable + `" xmlns:fo="` + odf.NSFO + `"><office:automatic-styles>` + styles +
			`</office:automatic-styles><office:body><office:text>` + body + `</office:text></office:body></office:document-content>`},
	} {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := Codec{}.Read(&codec.Source{Zip: zr})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestDeepLists checks that lists nested deeper than the levels of the
// model stay at its last level, which the writer then writes.
func TestDeepLists(t *testing.T) {
	t.Parallel()

	d := readContent(t, "", strings.Repeat(`<text:list><text:list-item>`, 12)+`<text:p>deep</text:p>`+strings.Repeat(`</text:list-item></text:list>`, 12))
	if p, ok := d.Body[0].(*model.Paragraph); !ok || p.List == nil || p.ListLevel != model.ListLevels-1 {
		t.Fatalf("the paragraph is %+v, not at the last level of a list", d.Body[0])
	}
	var out bytes.Buffer
	if err := (Codec{}).Write(&out, d, codec.Options{}); err != nil {
		t.Fatal(err)
	}
	read, err := zipx.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()), zipx.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	again, err := Codec{}.Read(&codec.Source{Zip: read})
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := again.Body[0].(*model.Paragraph); !ok || p.Text() != "deep" || p.ListLevel != model.ListLevels-1 {
		t.Errorf("read again: %+v", again.Body[0])
	}
}

// TestFillsBehindCells checks that a cell shows its fill, else that of its
// row, else that of its table.
func TestFillsBehindCells(t *testing.T) {
	t.Parallel()

	const styles = `<style:style style:name="T" style:family="table"><style:table-properties fo:background-color="#010000"/></style:style>` +
		`<style:style style:name="T" style:family="table-row"><style:table-row-properties fo:background-color="#020000"/></style:style>` +
		`<style:style style:name="None" style:family="table-row"><style:table-row-properties fo:background-color="transparent"/></style:style>` +
		`<style:style style:name="T" style:family="table-cell"><style:table-cell-properties fo:background-color="#000000"/></style:style>` +
		`<style:style style:name="None" style:family="table-cell"><style:table-cell-properties fo:background-color="transparent"/></style:style>`
	const cells = `<table:table-cell table:style-name="T"/><table:table-cell table:style-name="None"/><table:table-cell/></table:table-row>`
	d := readContent(t, styles, `<table:table table:style-name="T"><table:table-row table:style-name="T">`+cells+
		`<table:table-row table:style-name="None">`+cells+`<table:table-row>`+cells+`</table:table>`+
		`<text:p/><table:table><table:table-row>`+cells+`</table:table>`)

	fill := func(c model.Color) model.Opt[model.CellFill] { return model.FillOf(model.Some(c)) }
	black, table, row, none := fill(0), fill(0x010000), fill(0x020000), model.Opt[model.CellFill]{}
	var got [][3]model.Opt[model.CellFill]
	for _, b := range d.Body {
		if tb, ok := b.(*model.Table); ok {
			for _, r := range tb.Cells {
				got = append(got, [3]model.Opt[model.CellFill]{r[0].Fill, r[1].Fill, r[2].Fill})
			}
		}
	}
	want := [][3]model.Opt[model.CellFill]{{black, row, row}, {black, table, table}, {black, table, table}, {black, none, none}}
	if !slices.Equal(got, want) {
		t.Errorf("fills\n%+v\nwant\n%+v", got, want)
	}
}

// The bullets of lists that are pictures keep them, but not a size; one whose file is missing
// is a plain bullet.
func TestPictureBullets(t *testing.T) {
	t.Parallel()

	l := &model.List{}
	for i := range l.Levels {
		l.Levels[i] = model.ListLevel{Style: model.NumBullet, Text: "•", Start: 1, Indent: 720 * model.Twip, Hanging: 360 * model.Twip}
	}
	l.Levels[0].Picture = seedPicture()
	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{List: l, Runs: []*model.Run{{Text: "item"}}}}})
	level := func(t *testing.T) model.ListLevel {
		t.Helper()
		p, ok := documentOf(t, parts).Body[0].(*model.Paragraph)
		if !ok || p.List == nil {
			t.Fatalf("the document starts with %+v", p)
		}
		return p.List.Levels[0]
	}
	if got := level(t); got.Picture == nil || got.Picture.PixelWidth != l.Levels[0].Picture.PixelWidth || got.Size != 0 || got.Style != model.NumBullet {
		t.Errorf("the bullet reads as %+v", got)
	}
	n := 0
	for name := range parts {
		if strings.HasPrefix(name, "Pictures/") {
			delete(parts, name)
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d pictures are written", n)
	}
	if got := level(t); got.Picture != nil || got.Style != model.NumBullet || got.Text == "" {
		t.Errorf("a bullet without its picture reads as %+v", got)
	}
}
