package xlsx

import (
	"reflect"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestPictureLooks checks that the pictures of a sheet keep their fill and
// their outline, those of their own or of the style of the theme.
func TestPictureLooks(t *testing.T) {
	t.Parallel()

	var th *model.Theme
	const link = "https://example.com/a.png"
	look := model.Shape{Kind: model.PictureShape, PictureLink: link, HasLine: true, Line: 0x336699, LineWidth: 36000,
		Dash: model.LongDash, LineTransparency: 0.25, Filling: model.Filling{HasFill: true, Fill: 0xFFCC00, FillTransparency: 0.5}}
	plain := model.Shape{Kind: model.PictureShape, PictureLink: link}
	styled := model.Shape{Kind: model.PictureShape, PictureLink: link, HasLine: true, Line: th.At(model.Accent2), LineWidth: 6350,
		Filling: model.Filling{HasFill: true, Fill: th.At(model.Accent1)}}
	sheet := &model.Sheet{Name: "A"}
	for i, sh := range []model.Shape{look, plain, plain} {
		sh.Cells = model.CellAnchor{From: model.CellPoint{Row: 4 * i}, To: model.CellPoint{Col: 1, Row: 4*i + 2}}
		if i == 2 {
			sh.Alt = "styled"
		}
		sheet.Drawings = append(sheet.Drawings, &sh)
	}
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{sheet}})
	const drawing = "xl/drawings/drawing1.xml"
	at := strings.LastIndex(parts[drawing], "</xdr:pic>")
	parts[drawing] = parts[drawing][:at] + `<xdr:style><a:lnRef idx="1"><a:schemeClr val="accent2"/></a:lnRef><a:fillRef idx="1"><a:schemeClr val="accent1"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef><a:fontRef idx="minor"/></xdr:style>` + parts[drawing][at:]
	got := bookOf(t, parts).Sheets[0].Drawings
	if len(got) != 3 {
		t.Fatalf("%d drawings", len(got))
	}
	for i, want := range []model.Shape{look, plain, styled} {
		want.Cells, want.Frame, want.Alt = got[i].Cells, got[i].Frame, got[i].Alt
		if !reflect.DeepEqual(*got[i], want) {
			t.Errorf("a picture reads as\n%+v\nwant\n%+v", *got[i], want)
		}
	}
}
