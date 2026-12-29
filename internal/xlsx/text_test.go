package xlsx

import (
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

func TestEscape(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ s, text, name string }{
		{"", "", ""},
		{"a_b_x1", "a_b_x1", "a_b_x1"},
		{"two\nlines\tand a tab", "two\nlines\tand a tab", "two_x000a_lines_x0009_and a tab"},
		{"\r\x00\x1fé", "_x000D__x0000__x001F_é", "_x000d__x0000__x001f_é"},
		{"_x000D_", "_x005F_x000D_", "_x005f_x000D_"}, // these characters themselves
		{"__x00e9_ _x12_ _xZZZZ_ _x", "__x005F_x00e9_ _x12_ _xZZZZ_ _x", "__x005f_x00e9_ _x12_ _xZZZZ_ _x"},
		{"_x000D\x01 _x000D\n _x000D", "_x005F_x000D_x0001_ _x000D\n _x000D", "_x005f_x000D_x0001_ _x005f_x000D_x000a_ _x000D"},
	} {
		text, name := escape(tt.s, false), escape(tt.s, true)
		if text != tt.text || name != tt.name {
			t.Errorf("%q is written %q and %q, want %q and %q", tt.s, text, name, tt.text, tt.name)
		}
		if unescape(text) != tt.s || unescape(name) != tt.s {
			t.Errorf("%q is read %q and %q", tt.s, unescape(text), unescape(name))
		}
	}
	for s, want := range map[string]string{"_x00E9_t_x00e9_": "été", "_x_x0041_": "_xA", "_x005F_x0041_": "_x0041_", "_x0041": "_x0041", "_x+041_": "_x+041_"} {
		if got := unescape(s); got != want {
			t.Errorf("%q is read %q, want %q", s, got, want)
		}
	}
}

// The shapes of a group that take its fill have it, those of the groups in it too.
func TestGroupFills(t *testing.T) {
	t.Parallel()

	drawn := func(c model.Color) *model.Shape {
		return &model.Shape{Kind: model.DrawnShape, Frame: model.Rect{Width: 360000, Height: 360000}, Filling: model.Filling{HasFill: true, Fill: c}}
	}
	inner := &model.Shape{Kind: model.GroupShape, Frame: model.Rect{Width: 360000, Height: 360000}, Shapes: []*model.Shape{drawn(0x00C001)}}
	wb, sheet := themedBook(model.CellFormat{})
	sheet.Drawings = []*model.Shape{{Kind: model.GroupShape, Cells: model.CellAnchor{To: model.CellPoint{Col: 1, Row: 4}}, Shapes: []*model.Shape{inner, drawn(0x00C002), drawn(0x00C003)}}}
	parts := partsOf(t, wb)
	fill := func(c string) string { return `<a:solidFill><a:srgbClr val="` + c + `"/></a:solidFill>` }
	const properties = `</a:xfrm></xdr:grpSpPr><xdr:`
	change(t, parts, "xl/drawings/drawing1.xml", properties+`grpSp>`, `</a:xfrm>`+fill("C00000")+`</xdr:grpSpPr><xdr:grpSp>`,
		properties+`sp `, `</a:xfrm><a:grpFill/></xdr:grpSpPr><xdr:sp `,
		fill("00C001"), `<a:grpFill/>`, fill("00C002"), `<a:grpFill/>`)
	g := bookOf(t, parts).Sheets[0].Drawings[0]
	if got := [3]model.Color{g.Shapes[0].Shapes[0].Fill, g.Shapes[1].Fill, g.Shapes[2].Fill}; got != [3]model.Color{0xC00000, 0xC00000, 0x00C003} {
		t.Errorf("the shapes are filled with %x", got)
	}
}
