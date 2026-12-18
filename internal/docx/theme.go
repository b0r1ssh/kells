package docx

import (
	"encoding/xml"

	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// relTheme is the type of the relationship of the main part to the theme,
// whose fonts the styles and the text may name.
const relTheme = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"

// readTheme reads the fonts of the theme part called name: by the value of
// the w:asciiTheme, w:hAnsiTheme, w:eastAsiaTheme and w:cstheme attributes
// of w:rFonts that name them.
func (r *reader) readTheme(name string) error {
	fonts := map[string]string{}
	err := opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != (xml.Name{Space: nsA, Local: "themeElements"}) {
				return nil
			}
			return x.Children(func(se xml.StartElement) error {
				if se.Name != (xml.Name{Space: nsA, Local: "fontScheme"}) {
					return nil
				}
				return x.Children(func(se xml.StartElement) error {
					var which string
					switch se.Name {
					case xml.Name{Space: nsA, Local: "majorFont"}:
						which = "major"
					case xml.Name{Space: nsA, Local: "minorFont"}:
						which = "minor"
					default:
						return nil
					}
					return x.Children(func(se xml.StartElement) error {
						face, _ := xmlx.Attr(se, "", "typeface")
						switch se.Name {
						case xml.Name{Space: nsA, Local: "latin"}:
							fonts[which+"Ascii"], fonts[which+"HAnsi"] = face, face
						case xml.Name{Space: nsA, Local: "ea"}:
							fonts[which+"EastAsia"] = face
						case xml.Name{Space: nsA, Local: "cs"}:
							fonts[which+"Bidi"] = face
						}
						return nil
					})
				})
			})
		})
	})
	r.theme = fonts
	return err
}

// themed returns the font that w:rFonts se gives by its attribute theme,
// the font of the theme it names, which Word takes first, or else by its
// attribute plain.
func (r *reader) themed(se xml.StartElement, theme, plain string) string {
	if t := attr(se, theme); t != "" {
		if f := r.theme[t]; f != "" {
			return f
		}
	}
	return attr(se, plain)
}
