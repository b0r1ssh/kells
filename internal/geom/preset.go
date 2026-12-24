package geom

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/xml"
	"io"
	"slices"
	"strconv"
	"sync"

	"github.com/b0r1ssh/kells/internal/model"
)

// presetData is presetShapeDefinitions.xml of ECMA-376 Part 1, compressed:
// see NOTICE.
//
//go:embed presetShapeDefinitions.xml.gz
var presetData []byte

var (
	presetsOnce sync.Once
	presets     map[string]*Def
	presetNames []string
)

// Preset returns the definition of the preset geometry of DrawingML called
// name ("rect", "rightArrow"...), nil for a name it does not define.
func Preset(name string) *Def {
	presetsOnce.Do(loadPresets)
	return presets[name]
}

// Names returns the names of the preset geometries, sorted.
func Names() []string {
	presetsOnce.Do(loadPresets)
	return slices.Clone(presetNames)
}

// loadPresets reads the definitions the package embeds, which it cannot do
// without: it panics on data the build broke.
func loadPresets() {
	zr, err := gzip.NewReader(bytes.NewReader(presetData))
	if err != nil {
		panic("geom: " + err.Error())
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		panic("geom: " + err.Error())
	}
	var root struct {
		Shapes []struct {
			XMLName xml.Name
			xmlDef
		} `xml:",any"`
	}
	if err := xml.Unmarshal(b, &root); err != nil {
		panic("geom: " + err.Error())
	}
	presets = make(map[string]*Def, len(root.Shapes))
	for _, s := range root.Shapes {
		presets[s.XMLName.Local] = s.def()
		presetNames = append(presetNames, s.XMLName.Local)
	}
	slices.Sort(presetNames)
}

// xmlDef is the XML of a preset geometry, as the definitions file gives it.
type xmlDef struct {
	Av   []xmlGuide `xml:"avLst>gd"`
	Gd   []xmlGuide `xml:"gdLst>gd"`
	Rect *struct {
		L string `xml:"l,attr"`
		T string `xml:"t,attr"`
		R string `xml:"r,attr"`
		B string `xml:"b,attr"`
	} `xml:"rect"`
	Sites []struct {
		Ang string `xml:"ang,attr"`
		Pos struct {
			X string `xml:"x,attr"`
			Y string `xml:"y,attr"`
		} `xml:"pos"`
	} `xml:"cxnLst>cxn"`
	Paths []struct {
		W      string `xml:"w,attr"`
		H      string `xml:"h,attr"`
		Fill   string `xml:"fill,attr"`
		Stroke string `xml:"stroke,attr"`
		Cmds   []struct {
			XMLName xml.Name
			WR      string `xml:"wR,attr"`
			HR      string `xml:"hR,attr"`
			StAng   string `xml:"stAng,attr"`
			SwAng   string `xml:"swAng,attr"`
			Pts     []struct {
				X string `xml:"x,attr"`
				Y string `xml:"y,attr"`
			} `xml:"pt"`
		} `xml:",any"`
	} `xml:"pathLst>path"`
}

type xmlGuide struct {
	Name string `xml:"name,attr"`
	Fmla string `xml:"fmla,attr"`
}

func (x *xmlDef) def() *Def {
	d := &Def{}
	for _, g := range x.Av {
		d.Av = append(d.Av, ParseGuide(g.Name, g.Fmla))
	}
	for _, g := range x.Gd {
		d.Gd = append(d.Gd, ParseGuide(g.Name, g.Fmla))
	}
	if x.Rect != nil {
		d.Rect = [4]string{x.Rect.L, x.Rect.T, x.Rect.R, x.Rect.B}
	}
	for _, c := range x.Sites {
		d.Sites = append(d.Sites, [3]string{c.Ang, c.Pos.X, c.Pos.Y})
	}
	for _, p := range x.Paths {
		pd := PathDef{Fill: fills[p.Fill], NoStroke: p.Stroke == "0" || p.Stroke == "false"}
		pd.W, _ = strconv.ParseFloat(p.W, 64)
		pd.H, _ = strconv.ParseFloat(p.H, 64)
		for _, c := range p.Cmds {
			cmd := Cmd{Op: c.XMLName.Local}
			if cmd.Op == "arcTo" {
				cmd.Args = []string{c.WR, c.HR, c.StAng, c.SwAng}
			}
			for _, pt := range c.Pts {
				cmd.Args = append(cmd.Args, pt.X, pt.Y)
			}
			pd.Cmds = append(pd.Cmds, cmd)
		}
		d.Paths = append(d.Paths, pd)
	}
	return d
}

// fills are the fills of the fill attribute of the paths of DrawingML.
var fills = map[string]model.PathFill{
	"none": model.NoPathFill, "lighten": model.Lighten, "lightenLess": model.LightenLess, "darken": model.Darken, "darkenLess": model.DarkenLess,
}

// Outline draws the geometry g on a frame of w × h: its path stretched
// over the frame, or its preset, one it does not define as a rectangle.
func Outline(g model.Geometry, w, h float64) model.Path {
	if g.Path != nil {
		return Stretch(*g.Path, w, h)
	}
	d := Preset(g.Preset)
	if d == nil {
		d = Preset("rect")
	}
	return d.Eval(w, h, g.Adjust)
}

// Adjusts returns the names of the adjust values of the preset geometry
// name, in order, and their defaults; none for a name it does not define.
func Adjusts(name string) (names []string, defaults []int64) {
	if d := Preset(name); d != nil {
		return d.Adjusts()
	}
	return nil, nil
}

// Stretch returns p stretched over a space of w × h.
func Stretch(p model.Path, w, h float64) model.Path {
	sx, sy := 1.0, 1.0
	if p.Width > 0 {
		sx = w / p.Width
	}
	if p.Height > 0 {
		sy = h / p.Height
	}
	out := model.Path{Width: w, Height: h, SubPaths: make([]model.SubPath, len(p.SubPaths))}
	for i, v := range p.TextArea {
		out.TextArea[i] = v * []float64{sx, sy}[i%2]
	}
	for i, sp := range p.SubPaths {
		n := model.SubPath{Fill: sp.Fill, NoStroke: sp.NoStroke, Commands: make([]model.PathCommand, len(sp.Commands))}
		for j, c := range sp.Commands {
			for k := range c.Pts {
				c.Pts[k].X *= sx
				c.Pts[k].Y *= sy
			}
			n.Commands[j] = c
		}
		out.SubPaths[i] = n
	}
	return out
}
