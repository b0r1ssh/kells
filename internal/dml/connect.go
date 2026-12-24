package dml

import (
	"encoding/xml"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// Connections joins the connectors of a drawing to the shapes they join,
// which their a:stCxn and a:endCxn name by the IDs of the shapes: Resolve
// joins them once the shapes are read.
type Connections struct {
	ids  map[string]*model.Shape
	ends []connectionEnd
}

// connectionEnd is an end of a connector, which joins the shape of ID id at
// its site.
type connectionEnd struct {
	end  *model.Connection
	id   string
	site int
}

// Shape records the shape sh of the ID id, of its cNvPr.
func (c *Connections) Shape(id string, sh *model.Shape) {
	if id == "" {
		return
	}
	if c.ids == nil {
		c.ids = map[string]*model.Shape{}
	}
	c.ids[id] = sh
}

// ReadEnds reads the ends of the connector sh, the a:stCxn and a:endCxn of
// its cNvCxnSpPr.
func (c *Connections) ReadEnds(x *xmlx.Reader, sh *model.Shape) error {
	return x.Children(func(se xml.StartElement) error {
		end := &sh.Start
		switch se.Name {
		case an("stCxn"):
		case an("endCxn"):
			end = &sh.End
		default:
			return nil
		}
		site, _ := strconv.Atoi(attr(se, "idx"))
		c.ends = append(c.ends, connectionEnd{end: end, id: attr(se, "id"), site: max(site, 0)})
		return nil
	})
}

// Resolve joins the ends of the connectors read to the shapes they name,
// those of no line nor group, and forgets them: an end that names none is
// free.
func (c *Connections) Resolve() {
	for _, e := range c.ends {
		if sh := c.ids[e.id]; sh != nil && sh.Kind != model.LineShape && sh.Kind != model.GroupShape {
			*e.end = model.Connection{Shape: sh, Site: e.site}
		}
	}
	*c = Connections{}
}

// WriteEnds writes the a:stCxn and a:endCxn of the connector sh, the
// shapes it joins named by their IDs, ids, those of no ID left free.
func WriteEnds(x *xmlx.Writer, sh *model.Shape, ids map[*model.Shape]int) {
	for _, e := range []struct {
		name string
		c    model.Connection
	}{{"a:stCxn", sh.Start}, {"a:endCxn", sh.End}} {
		if id, ok := ids[e.c.Shape]; ok && e.c.Shape != nil {
			x.Start(e.name)
			x.AttrInt("id", int64(id))
			x.AttrInt("idx", int64(e.c.Site))
			x.End()
		}
	}
}
