package dml

import (
	"encoding/xml"
	"math"
	"strconv"

	"github.com/b0r1ssh/kells/internal/geom"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// readCustomGeometry reads an a:custGeom: its adjust values and guides,
// its text rectangle and its paths, those past geom.MaxGuides and
// geom.MaxCommands left out ([ECMA-376] 20.1.9.8).
func readCustomGeometry(x *xmlx.Reader) (*geom.Def, error) {
	d := &geom.Def{}
	guides := func(list *[]geom.Guide) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name == an("gd") && len(d.Av)+len(d.Gd) < geom.MaxGuides {
				*list = append(*list, geom.ParseGuide(attr(se, "name"), attr(se, "fmla")))
			}
			return nil
		})
	}
	commands := 0
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case an("avLst"):
			return guides(&d.Av)
		case an("gdLst"):
			return guides(&d.Gd)
		case an("rect"):
			d.Rect = [4]string{attr(se, "l"), attr(se, "t"), attr(se, "r"), attr(se, "b")}
		case an("pathLst"):
			return x.Children(func(se xml.StartElement) error {
				if se.Name != an("path") {
					return nil
				}
				pd := geom.PathDef{Fill: pathFills[attr(se, "fill")], NoStroke: !onDefault(attr(se, "stroke"), true)}
				pd.W, _ = strconv.ParseFloat(attr(se, "w"), 64)
				pd.H, _ = strconv.ParseFloat(attr(se, "h"), 64)
				err := x.Children(func(se xml.StartElement) error {
					if se.Name.Space != opc.NSDrawing || commands >= geom.MaxCommands {
						return nil
					}
					commands++
					c := geom.Cmd{Op: se.Name.Local}
					if c.Op == "arcTo" {
						c.Args = []string{attr(se, "wR"), attr(se, "hR"), attr(se, "stAng"), attr(se, "swAng")}
					}
					err := x.Children(func(se xml.StartElement) error {
						if se.Name == an("pt") {
							c.Args = append(c.Args, attr(se, "x"), attr(se, "y"))
						}
						return nil
					})
					pd.Cmds = append(pd.Cmds, c)
					return err
				})
				d.Paths = append(d.Paths, pd)
				return err
			})
		}
		return nil
	})
	return d, err
}

// pathFills are the fills of the fill attribute of a:path, and their
// names.
var (
	pathFills = map[string]model.PathFill{
		"none": model.NoPathFill, "lighten": model.Lighten, "lightenLess": model.LightenLess,
		"darken": model.Darken, "darkenLess": model.DarkenLess,
	}
	pathFillNames = func() map[model.PathFill]string {
		m := map[model.PathFill]string{}
		for n, f := range pathFills {
			m[f] = n
		}
		return m
	}()
)

// onDefault returns whether the boolean attribute value v is true, def
// when it is not set.
func onDefault(v string, def bool) bool {
	if v == "" {
		return def
	}
	return on(v)
}

// writeCustomGeometry writes the a:custGeom of p: its paths in whole
// numbers of a space up to a million wide or high, and its text area,
// which guides in proportion to the frame keep in place as it changes.
func writeCustomGeometry(x *xmlx.Writer, p *model.Path) {
	x.Start("a:custGeom")
	x.Raw(`<a:avLst/>`)
	text := p.TextArea != [4]float64{} && p.Width > 0 && p.Height > 0
	if text {
		x.Start("a:gdLst")
		for i, v := range p.TextArea {
			size, dim := p.Width, "w"
			if i%2 == 1 {
				size, dim = p.Height, "h"
			}
			x.Start("a:gd")
			x.Attr("name", textGuides[i])
			x.Attr("fmla", "*/ "+dim+" "+strconv.FormatInt(int64(math.Round(v/size*100000)), 10)+" 100000")
			x.End()
		}
		x.End()
	} else {
		x.Raw(`<a:gdLst/>`)
	}
	x.Raw(`<a:ahLst/><a:cxnLst/>`)
	x.Start("a:rect")
	for i, side := range []string{"l", "t", "r", "b"} {
		if text {
			x.Attr(side, textGuides[i])
		} else {
			x.Attr(side, side)
		}
	}
	x.End()
	k := 1.0
	if m := max(p.Width, p.Height); m > 0 {
		k = 1e6 / m
	}
	n := func(v float64) string { return strconv.FormatInt(int64(math.Round(v*k)), 10) }
	x.Start("a:pathLst")
	for _, sp := range p.SubPaths {
		x.Start("a:path")
		x.Attr("w", n(p.Width))
		x.Attr("h", n(p.Height))
		if f := pathFillNames[sp.Fill]; f != "" {
			x.Attr("fill", f)
		}
		if sp.NoStroke {
			x.Attr("stroke", "0")
		}
		for _, c := range sp.Commands {
			var pts []model.PathPoint
			switch c.Op {
			case model.MoveTo:
				x.Start("a:moveTo")
				pts = c.Pts[:1]
			case model.LineTo:
				x.Start("a:lnTo")
				pts = c.Pts[:1]
			case model.CubicTo:
				x.Start("a:cubicBezTo")
				pts = c.Pts[:]
			case model.ClosePath:
				x.Start("a:close")
			default:
				continue
			}
			for _, pt := range pts {
				x.Start("a:pt")
				x.Attr("x", n(pt.X))
				x.Attr("y", n(pt.Y))
				x.End()
			}
			x.End()
		}
		x.End()
	}
	x.End()
	x.End()
}

// textGuides name the guides of the text area of a custom geometry.
var textGuides = [4]string{"txL", "txT", "txR", "txB"}
