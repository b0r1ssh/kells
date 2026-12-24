package docx

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/opc"
)

// readTheme reads the theme part called name: its colors, which shapes
// take, and its fonts, which the w:*Theme attributes of w:rFonts name.
func (r *reader) readTheme(name string) error {
	t := dml.NewTheme()
	err := opc.ReadXML(r.zr, name, t.Read)
	t.MapColors(dml.DefaultColorMap)
	r.theme = t
	return err
}

// themeFonts gives the font of the theme each value of the w:*Theme
// attributes names.
var themeFonts = map[string]string{
	"majorAscii": "+mj-lt", "majorHAnsi": "+mj-lt", "majorEastAsia": "+mj-ea", "majorBidi": "+mj-cs",
	"minorAscii": "+mn-lt", "minorHAnsi": "+mn-lt", "minorEastAsia": "+mn-ea", "minorBidi": "+mn-cs",
}

// themed returns the font that w:rFonts se gives by its attribute theme,
// the font of the theme it names, which Word takes first, or else by its
// attribute plain.
func (r *reader) themed(se xml.StartElement, theme, plain string) string {
	if token, ok := themeFonts[attr(se, theme)]; ok {
		if f := r.theme.Font(token); f != "" && f != token {
			return f
		}
	}
	return attr(se, plain)
}
