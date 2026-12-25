package msbin

import "github.com/b0r1ssh/kells/internal/model"

// The properties of the text of WordArt ([MS-ODRAW] 2.3.22): its font,
// and its booleans, bold and italic among them.
const (
	PropGTextFont  = 0x00C5
	PropGTextBools = 0x00FF
	gtextItalic    = 1 << 4
	gtextBold      = 1 << 5
)

// WordArt makes sh, the text box of the WordArt of shape type typ of
// props, painted, what it draws: its text warped to the preset of its
// type, of the adjustments of props, its letters of the font, bold and
// italic of props and of the fill of the shape, in a box of no fill nor
// outline.
func WordArt(sh *model.Shape, typ int, props map[uint16]Prop) {
	preset := model.WarpOfShapeType(typ)
	if preset != "" {
		var values []float64
		for i := range model.WarpAdjusts(preset) {
			p, ok := props[PropAdjust+uint16(i)]
			if !ok || p.Complex != nil {
				break
			}
			values = append(values, float64(int32(p.Value)))
		}
		if values != nil {
			sh.Text.Warp = model.WarpFromOfficeAdjusts(preset, values)
		} else {
			sh.Text.Warp = model.TextWarp{Preset: preset}
		}
	}
	font := props[PropGTextFont].Text()
	bold, _ := props[PropGTextBools].Bool(gtextBold)
	italic, _ := props[PropGTextBools].Bool(gtextItalic)
	for _, p := range sh.Paragraphs {
		for i := range p.Runs {
			f := &p.Runs[i].Format
			if font != "" {
				f.Font = font
			}
			if bold {
				f.Bold = model.Some(true)
			}
			if italic {
				f.Italic = model.Some(true)
			}
			if sh.HasFill {
				f.Color = model.Some(sh.Fill)
			}
		}
	}
	sh.Filling, sh.HasLine, sh.Line, sh.LineWidth = model.Filling{}, false, 0, 0
	model.SettleOutline(sh)
}
