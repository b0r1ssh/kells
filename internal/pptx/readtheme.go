package pptx

import (
	"encoding/xml"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// an and pn name the elements of DrawingML and of PresentationML.
func an(local string) xml.Name { return xml.Name{Space: opc.NSDrawing, Local: local} }
func pn(local string) xml.Name { return xml.Name{Space: nsP, Local: local} }

func attr(se xml.StartElement, local string) string {
	v, _ := xmlx.Attr(se, "", local)
	return strings.TrimSpace(v)
}

func number(se xml.StartElement, local string) (int64, bool) {
	v, err := strconv.ParseInt(attr(se, local), 10, 64)
	return v, err == nil
}

// look is what a page takes its colors and its fonts from, and gives the pages under
// it: the part of a theme, that of what overrides it, "" for none, and the map of its
// colors.
type look struct {
	theme, override string
	colors          dml.ColorMap
}

// key returns a string that looks alike have alike.
func (lk look) key() string {
	return strings.ToLower(lk.theme) + "\x00" + strings.ToLower(lk.override) + "\x00" + lk.colors.Key()
}

// read returns the theme of lk, whose parts part gives, with the pictures of its fills
// that pictures gives by the relationships of its part.
func (lk look) read(part func(name string) *model.OriginalPart, pictures func(rels map[string]opc.Rel) dml.Pictures) *dml.Theme {
	t := dml.NewTheme()
	for _, name := range []string{lk.theme, lk.override} {
		if part := part(name); part != nil {
			t.Pictures = pictures(linked(part))
			_ = readKept(part.Data, func(x *xmlx.Reader, root xml.StartElement) error {
				if root.Name == an("themeOverride") {
					return t.Override(x, lk.colors)
				}
				return t.Read(x, lk.colors)
			})
		}
	}
	return t
}

// colorMapOf returns the color map of master, the part of a master, that of PowerPoint
// when it has none.
func colorMapOf(master []byte) dml.ColorMap {
	if colors := readColorMap(master, pn("clrMap")); colors != nil {
		return colors
	}
	return dml.DefaultColorMap
}

// colorsOver returns the color map that page, the part of a layout, has in place of that
// of its master, nil for none.
func colorsOver(page []byte) dml.ColorMap { return readColorMap(page, an("overrideClrMapping")) }

// readColorMap returns the color map of the element name of part, or of a child of one,
// nil for none.
func readColorMap(part []byte, name xml.Name) (colors dml.ColorMap) {
	_ = readKept(part, func(x *xmlx.Reader, _ xml.StartElement) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == name {
				colors = dml.ReadColorMap(se)
			} else if se.Name == pn("clrMapOvr") {
				return x.Children(func(se xml.StartElement) error {
					if se.Name == name {
						colors = dml.ReadColorMap(se)
					}
					return nil
				})
			}
			return nil
		})
	})
	return colors
}
