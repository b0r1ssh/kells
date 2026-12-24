package odf

import (
	"encoding/xml"
	"strconv"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Connections joins the connectors of a page or a sheet to the shapes they
// join, which their draw:start-shape and draw:end-shape name by the
// draw:id or the xml:id of the shapes: Resolve joins them once the shapes
// are read.
type Connections struct {
	ids  map[string]*model.Shape
	ends []connectionEnd
}

// connectionEnd is an end of a connector, which joins the shape of ID id at
// its glue point.
type connectionEnd struct {
	end  *model.Connection
	id   string
	glue int
}

// Read records the IDs of the shape sh, the element se, and the ends of a
// connector.
func (c *Connections) Read(se xml.StartElement, sh *model.Shape) {
	for _, id := range []string{attr(se, NSDraw, "id"), attr(se, NSXML, "id")} {
		if id != "" {
			if c.ids == nil {
				c.ids = map[string]*model.Shape{}
			}
			c.ids[id] = sh
		}
	}
	if se.Name.Local != "connector" {
		return
	}
	for _, e := range []struct {
		end        *model.Connection
		shape, pin string
	}{{&sh.Start, "start-shape", "start-glue-point"}, {&sh.End, "end-shape", "end-glue-point"}} {
		if id := attr(se, NSDraw, e.shape); id != "" {
			glue, _ := strconv.Atoi(attr(se, NSDraw, e.pin))
			c.ends = append(c.ends, connectionEnd{end: e.end, id: id, glue: glue})
		}
	}
}

// Resolve joins the ends of the connectors read to the shapes they name,
// those of no line nor group, and forgets them: an end that names none is
// free. A glue point every shape has, the middle of a side, is the site of
// the geometry of the shape nearest it; one the shape adds, from 4 on, is
// a site of its preset, in order, as LibreOffice numbers them.
func (c *Connections) Resolve() {
	for _, e := range c.ends {
		sh := c.ids[e.id]
		if sh == nil || sh.Kind == model.LineShape || sh.Kind == model.GroupShape {
			continue
		}
		site := geom.SiteAt(sh, e.glue)
		if e.glue >= 4 {
			site = 0
			if n := len(geom.Sites(sh.Geometry, 1, 1)); e.glue-4 < n {
				site = e.glue - 4
			}
		}
		*e.end = model.Connection{Shape: sh, Site: site}
	}
	*c = Connections{}
}

// ConnectionIDs gives the shapes the connectors of shapes join, and of
// their groups, the IDs connectors name them by: prefix and 1, 2...
func ConnectionIDs(shapes []*model.Shape, prefix string) map[*model.Shape]string {
	ids := map[*model.Shape]string{}
	for sh := range model.AllShapes(shapes) {
		for _, c := range []model.Connection{sh.Start, sh.End} {
			if c.Shape != nil && ids[c.Shape] == "" {
				ids[c.Shape] = prefix + strconv.Itoa(len(ids)+1)
			}
		}
	}
	return ids
}

// WriteID writes the draw:id and the xml:id of sh, by which connectors join
// it, when ids gives it one.
func WriteID(x *xmlx.Writer, sh *model.Shape, ids map[*model.Shape]string) {
	if id := ids[sh]; id != "" {
		x.Attr("draw:id", id)
		x.Attr("xml:id", id)
	}
}

// connectorTypes are the draw:type of the connectors of the presets of
// lines, which they draw alike.
var connectorTypes = map[string]string{"": "line", "bentConnector": "standard", "curvedConnector": "curve"}

// connectorType returns the draw:type of a connector of the preset geometry
// of the line sh.
func connectorType(sh *model.Shape) string {
	p := sh.Geometry.Preset
	if len(p) > 1 {
		p = p[:len(p)-1] // the preset of its bends
	}
	return connectorTypes[p]
}

// isConnector reports whether the line sh is written as a connector: one of
// a preset geometry, or that joins shapes.
func isConnector(sh *model.Shape) bool {
	return sh.Geometry.Preset != "" || sh.Start.Shape != nil || sh.End.Shape != nil
}
