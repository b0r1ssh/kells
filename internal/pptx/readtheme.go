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

// layoutOf returns the layout of the slide whose relationships are rels,
// and the master of that layout.
func (r *reader) layoutOf(rels map[string]opc.Rel) (layout, master string) {
	for _, rel := range rels {
		if rel.Type == relSlideLayout && !rel.External {
			layout = rel.Target
		}
	}
	if layout == "" {
		return "", ""
	}
	if m, ok := r.masters[layout]; ok {
		return layout, m
	}
	lrels, _ := opc.ReadRels(r.zr, layout)
	for _, rel := range lrels {
		if rel.Type == relSlideMaster && !rel.External {
			master = opc.Resolve(layout, rel.Target)
		}
	}
	r.masters[layout] = master
	return layout, master
}

// readTheme gives the presentation, whose main part has the relationships rels,
// the theme of its first master, that of the slides without any.
func (r *reader) readTheme(rels []opc.Rel) {
	r.first = dml.NewTheme()
	for _, rel := range rels {
		if rel.Type == relSlideMaster && !rel.External {
			r.first = r.themeOf(opc.Resolve(r.main, rel.Target))
			break
		}
	}
	r.p.SetTheme(r.first.Model())
}

// ownTheme returns the theme of a slide of theme t, nil for that of the
// presentation.
func (r *reader) ownTheme(t *dml.Theme) *model.Theme {
	if t.Model() == *r.p.Theme.OrDefault() {
		return nil
	}
	own := t.Model()
	return &own
}

// themeOf returns the theme of master, read once: the colors of its theme
// through its color map, the fonts and the widths of lines of its theme,
// and the default text style of the presentation in those colors.
func (r *reader) themeOf(master string) *dml.Theme {
	if t, ok := r.themes[master]; ok {
		return t
	}
	if master == "" || r.zr.File(master) == nil {
		return r.first
	}
	t := dml.NewTheme()
	r.themes[master] = t
	colorMap := dml.DefaultColorMap
	_ = opc.ReadXML(r.zr, master, func(x *xmlx.Reader) (err error) {
		colorMap, err = readColorMap(x)
		return err
	})
	mrels, _ := opc.ReadRels(r.zr, master)
	for _, rel := range mrels {
		if rel.Type == opc.RelTheme && !rel.External {
			if name := opc.Resolve(master, rel.Target); r.zr.File(name) != nil {
				// The pictures of its fills are those of its part.
				if trels, err := opc.ReadRels(r.zr, name); err == nil {
					t.Pictures = dml.Pictures{Zip: r.zr, Rels: resolveRels(name, trels)}
				}
				_ = opc.ReadXML(r.zr, name, func(x *xmlx.Reader) error { return t.Read(x, colorMap) })
			}
			break
		}
	}
	_ = opc.ReadXML(r.zr, r.main, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == pn("defaultTextStyle") {
				return dml.TextReader{Theme: t}.ReadListStyle(x, &t.Text)
			}
			return nil
		})
	})
	return t
}

// readColorMap reads the color map of the master x is in, that of PowerPoint
// when it has none.
func readColorMap(x *xmlx.Reader) (dml.ColorMap, error) {
	colorMap := dml.DefaultColorMap
	err := x.Children(func(se xml.StartElement) error {
		if se.Name == pn("clrMap") {
			colorMap = dml.ReadColorMap(se)
		}
		return nil
	})
	return colorMap, err
}
