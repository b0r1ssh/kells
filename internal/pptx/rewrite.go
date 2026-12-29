package pptx

import (
	"bytes"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The elements of a fill, and those that may be in a list of shapes, one of which
// takes the place of another.
const (
	fillElements  = "noFill|solidFill|gradFill|blipFill|pattFill|grpFill"
	shapeElements = "sp|grpSp|graphicFrame|cxnSp|pic|contentPart|AlternateContent"
)

// sheetOrder is the order of the elements of a master, of a layout and of their
// placeholders, those that hold others written again only where they change. Those of
// other shapes that have a text get the whole of it: that of a placeholder shows with
// the formats of the page, that of another as kells makes shapes.
var sheetOrder, shapeOrder = func() (sheets, shapes xmlx.Order) {
	level := []string{"lnSpc", "spcBef", "spcAft", "buClrTx|buClr", "buSzTx|buSzPct|buSzPts", "buFontTx|buFont",
		"buNone|buAutoNum|buChar|buBlip", "tabLst", "defRPr", "extLst"}
	levels := append(make([]string, 0, model.ListLevels+1), "defPPr")
	run := []string{"ln", fillElements, "effectLst|effectDag", "highlight", "uLnTx|uLn", "uFillTx|uFill",
		"latin", "ea", "cs", "sym", "hlinkClick", "hlinkMouseOver", "rtl", "extLst"}
	shapes = xmlx.Order{
		"sp":               {"nvSpPr", "spPr", "style", "txBody", "extLst"},
		"nvSpPr":           {"cNvPr", "cNvSpPr", "nvPr"},
		"cNvPr":            {"hlinkClick", "hlinkHover", "extLst"},
		"hlinkClick":       {"snd", "extLst"},
		"cNvSpPr":          {"spLocks", "extLst"},
		"nvPr":             {"ph", "audioCd|wavAudioFile|audioFile|videoFile|quickTimeFile", "custDataLst", "extLst"},
		"ph":               {"extLst"},
		"spPr":             {"xfrm", "custGeom|prstGeom", fillElements, "ln", "effectLst|effectDag", "scene3d", "sp3d", "extLst"},
		"xfrm":             {"off", "ext", "chOff", "chExt"},
		"off":              {},
		"ext":              {},
		"ln":               {"noFill|solidFill|gradFill|pattFill", "prstDash|custDash", "round|bevel|miter", "headEnd", "tailEnd", "extLst"},
		"pic":              {"nvPicPr", "blipFill", "spPr", "style", "extLst"},
		"nvPicPr":          {"cNvPr", "cNvPicPr", "nvPr"},
		"blipFill":         {"blip", "srcRect", "tile|stretch"},
		"cxnSp":            {"nvCxnSpPr", "spPr", "style", "extLst"},
		"nvCxnSpPr":        {"cNvPr", "cNvCxnSpPr", "nvPr"},
		"cNvCxnSpPr":       {"cxnSpLocks", "stCxn", "endCxn", "extLst"},
		"graphicFrame":     {"nvGraphicFramePr", "xfrm"},
		"nvGraphicFramePr": {"cNvPr", "cNvGraphicFramePr", "nvPr"},
		"grpSp":            {"nvGrpSpPr", "grpSpPr"},
		"nvGrpSpPr":        {"cNvPr", "cNvGrpSpPr", "nvPr"},
		"grpSpPr":          {"xfrm", fillElements, "effectLst|effectDag", "scene3d", "extLst"},
	}
	sheets = xmlx.Order{
		"sldMaster":   {"cSld", "clrMap", "sldLayoutIdLst", "transition", "timing", "hf", "txStyles", "extLst"},
		"sldLayout":   {"cSld", "clrMapOvr", "transition", "timing", "hf", "extLst"},
		"cSld":        {"bg", "spTree", "custDataLst", "controls", "extLst"},
		"txStyles":    {"titleStyle", "bodyStyle", "otherStyle", "extLst"},
		"txBody":      {"bodyPr", "lstStyle", "p"},
		"bodyPr":      {"prstTxWarp", "noAutofit|normAutofit|spAutoFit", "scene3d", "sp3d|flatTx", "extLst"},
		"p":           {"pPr", "r|br|fld", "endParaRPr"},
		"pPr":         level,
		"r":           {"rPr", "t"},
		"fld":         {"rPr", "pPr", "t"},
		"rPr":         run,
		"defRPr":      run,
		"normAutofit": {},
	}
	for i := range model.ListLevels {
		name := "lvl" + strconv.Itoa(i+1) + "pPr"
		levels = append(levels, name)
		sheets[name] = level
	}
	for _, name := range []string{"titleStyle", "bodyStyle", "lstStyle"} {
		sheets[name] = append(slices.Clip(levels), "extLst")
	}
	maps.Copy(sheets, shapes)
	return sheets, shapes
}()

// idRE finds the numbers of the shapes of a part.
var idRE = regexp.MustCompile(`<(?:[\w.-]+:)?cNvPr\s(?:[^>"']|"[^"]*"|'[^']*')*?\bid\s*=\s*["'](\d+)`)

// rewrite returns data, the part of a master or of a layout that o tells of, with what
// changed of its page: that of was, with wasRest, is that of is, with isRest. The rest
// stays as it is, byte for byte. It returns nil for a part it cannot change so.
func rewrite(data []byte, o *model.Original, was, is *pageLinks, wasRest, isRest sheetRest) []byte {
	last := 1
	for _, m := range idRE.FindAllSubmatch(data, -1) {
		if id, err := strconv.ParseInt(string(m[1]), 10, 32); err == nil {
			last = max(last, int(id))
		}
	}
	clear(was.placed)
	for sh, of := range o.Shapes {
		was.ids[of.Was], is.ids[sh] = of.ID, of.ID
		was.placed[of.Was], is.placed[sh] = of.Placed, is.placed[sh] || of.Placed
	}
	is.number(last)
	data, ok := xmlx.Declare(data, ownNamespaces)
	if !ok {
		return nil
	}
	// The page but its shapes, then these in it.
	bare := func(pl *pageLinks, rest sheetRest) []byte {
		b := *pl
		switch page := pl.page.(type) {
		case *model.Master:
			m := *page
			m.Shapes = nil
			b.page = &m
		case *model.Layout:
			l := *page
			l.Shapes = nil
			b.page = &l
		}
		return fragment(func(x *xmlx.Writer) { writeSheet(x, &b, rest) })
	}
	data = xmlx.Merge(data, bare(was, wasRest), bare(is, isRest), sheetOrder)
	return replace(data, []string{"cSld", "spTree"}, func(tree []byte) []byte { return rewriteTree(tree, o, was, is) })
}

// replace returns data, an element, with that of the path in it as with returns it, nil
// when it has none, or with returns nil.
func replace(data []byte, path []string, with func([]byte) []byte) []byte {
	if len(path) == 0 {
		return with(data)
	}
	before, tag, children, ok := xmlx.Split(data)
	if !ok {
		return nil
	}
	for i := range children {
		if c := &children[i]; c.Name == path[0] {
			if c.Data = replace(c.Data, path[1:], with); c.Data == nil {
				return nil
			}
			return append(bytes.Clone(before), xmlx.Join(tag, children)...)
		}
	}
	return nil
}

// rewriteTree returns tree, the shape tree of a part that o tells of, with the shapes of
// is: those it had as it has them, with what changed since was, the others new ones. What
// it has that the model does not stays after the shape it follows.
func rewriteTree(tree []byte, o *model.Original, was, is *pageLinks) []byte {
	_, tag, elements, ok := xmlx.Split(tree)
	if !ok {
		return nil
	}
	shapes, _ := is.page.Drawn()
	// The shapes that each element was read as, and those of them that the page has.
	read, left := make([]int, len(elements)), make([][]*model.Shape, len(elements))
	for _, of := range o.Shapes {
		if of.Element >= 0 && of.Element < len(elements) {
			read[of.Element]++
		}
	}
	place := func(sh *model.Shape) int {
		if of, ok := o.Shapes[sh]; ok && of.Element < len(elements) {
			return of.Element
		}
		return -1
	}
	for _, sh := range *shapes {
		if i := place(sh); i >= 0 {
			left[i] = append(left[i], sh)
		}
	}
	var end []xmlx.Piece // the last element, after every shape
	if n := len(elements); n > 0 && elements[n-1].Name == "extLst" {
		elements, end = elements[:n-1], elements[n-1:]
	}
	after, last := map[int][]xmlx.Piece{}, -1
	for i, e := range elements {
		if len(left[i]) > 0 {
			last = i
		} else if read[i] == 0 {
			after[last] = append(after[last], e)
		}
	}
	xml := func(pl *pageLinks, sh *model.Shape) []byte {
		return fragment(func(x *xmlx.Writer) { writeShapes(x, []*model.Shape{sh}, pl, 0) })
	}
	out := after[-1]
	for _, sh := range *shapes {
		i, now := place(sh), xml(is, sh)
		switch {
		case i < 0:
		case read[i] == 1:
			now = rewriteShape(elements[i].Data, o.Shapes[sh].Was, sh, xml(was, o.Shapes[sh].Was), now)
		case len(left[i]) == read[i] && left[i][0] == sh && !changed(left[i], o):
			now = elements[i].Data // an element of several shapes
		case len(left[i]) == read[i] && !changed(left[i], o):
			now = nil // which it holds too
		}
		out = append(out, xmlx.Piece{Data: now})
		if i >= 0 && left[i][len(left[i])-1] == sh {
			out = append(out, after[i]...)
		}
	}
	return xmlx.Join(tag, append(out, end...))
}

// changed reports whether one of shapes is not as its file has it.
func changed(shapes []*model.Shape, o *model.Original) bool {
	for _, sh := range shapes {
		if !reflect.DeepEqual(o.Shapes[sh].Was, sh) {
			return true
		}
	}
	return false
}

// rewriteShape returns raw, the element of the shape was, with what changes of it is,
// that kells writes as wasXML and isXML.
func rewriteShape(raw []byte, was, is *model.Shape, wasXML, isXML []byte) []byte {
	if is.Kind == model.GroupShape && (was.Frame.Width != is.Frame.Width || was.Frame.Height != is.Frame.Height) {
		return isXML // its shapes are of another scale in the file
	}
	if is.Placeholder != model.NoPlaceholder {
		return xmlx.Merge(raw, wasXML, isXML, sheetOrder)
	}
	return xmlx.Merge(raw, wasXML, isXML, shapeOrder)
}

// fragment returns the XML that write writes.
func fragment(write func(x *xmlx.Writer)) []byte {
	var b bytes.Buffer
	x := xmlx.NewWriter(&b)
	write(x)
	_ = x.Flush() // a bytes.Buffer fails no write
	return b.Bytes()
}
