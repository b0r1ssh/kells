package xlsx

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const typeDrawing = "application/vnd.openxmlformats-officedocument.drawing+xml"

// drawingNamespaces are those the writer declares on the root of a drawing
// part, by prefix.
var drawingNamespaces = map[string]string{"xdr": nsXDR, "a": opc.NSDrawing, "r": opc.NSRelationship}

// The names Excel gives the shapes it adds, before their number.
var shapeNames = [...]string{
	model.TextBoxShape: "TextBox", model.LineShape: "Straight Connector", model.PictureShape: "Picture",
	model.GroupShape: "Group",
}

// sheetDrawing is the drawing the writer writes for a sheet: its pictures
// and its shapes, after the anchors it keeps of the drawing of the file it
// was read from, which it then writes in place of that drawing.
type sheetDrawing struct {
	sh      *model.Sheet
	font    model.RunFormat     // that of the text of its shapes, of the workbook
	index   int                 // of the sheet, from 0
	part    string              // its name
	keptAs  string              // the name of the drawing of the file, "" for none
	kept    *model.OriginalPart // that drawing, nil for none
	modeled map[int]bool        // the anchors of kept read into the drawings of sh
	media   map[*model.Picture]string
}

// drawingOf returns the drawing the writer writes for sheet i, sh, nil for
// one it keeps as it is or for none: one of the drawings of sh, or of a
// drawing whose anchors were read into them. Its pictures take names of
// media, which it adds to written, as its own name when it is new.
func drawingOf(wb *model.Workbook, sh *model.Sheet, i int, media *mediaSet, written *[]opc.Part) *sheetDrawing {
	d := &sheetDrawing{sh: sh, font: wb.CellText(model.RunFormat{}), index: i, modeled: map[int]bool{}, media: map[*model.Picture]string{}}
	for f := range strings.FieldsSeq(fragment(sh, modeledKey)) {
		if n, err := strconv.Atoi(f); err == nil {
			d.modeled[n] = true
		}
	}
	if len(sh.Drawings) == 0 && len(d.modeled) == 0 {
		return nil
	}
	for _, l := range sheetRels(sh) {
		if l.Kind == relDrawing && l.ToPart() {
			d.keptAs = l.Target
		}
	}
	if d.keptAs == "" {
		d.part = "xl/drawings/drawing" + strconv.Itoa(i+1) + ".xml"
		*written = append(*written, opc.Part{Name: d.part}, opc.Part{Name: opc.RelsName(d.part)})
	}
	for s := range model.AllShapes(sh.Drawings) {
		for _, pic := range []*model.Picture{s.Picture, model.FilledPicture(s)} {
			if pic != nil {
				name, isNew := media.name(pic)
				d.media[pic] = name
				if isNew {
					*written = append(*written, opc.Part{Name: name})
				}
			}
		}
	}
	return d
}

// mediaSet names the pictures of the drawings of a workbook, each once:
// xl/media/picture1.png...
type mediaSet struct {
	pictures []*model.Picture
	names    []string
}

// name returns the name of the media part of pic, and whether it is new.
func (m *mediaSet) name(pic *model.Picture) (string, bool) {
	for i, p := range m.pictures {
		if p == pic || bytes.Equal(p.Data, pic.Data) {
			return m.names[i], false
		}
	}
	name := "xl/media/picture" + strconv.Itoa(len(m.pictures)+1) + "." + pic.Type.Extension()
	m.pictures, m.names = append(m.pictures, pic), append(m.names, name)
	return name, true
}

// parts returns the media parts of the pictures.
func (m *mediaSet) parts() []opc.Part {
	parts := make([]opc.Part, len(m.pictures))
	for i, p := range m.pictures {
		data := p.Data
		parts[i] = opc.Part{Name: m.names[i], ContentType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

// settle gives a drawing that takes the place of the drawing of the file
// the name that drawing has in the package, and the drawing itself, which
// it takes out of the parts kept.
func (d *sheetDrawing) settle(o *model.Original, k *kept) {
	if d.keptAs == "" {
		return
	}
	if k == nil || k.names[d.keptAs] == "" {
		// Its drawing left out of the parts kept: a drawing of its own.
		d.keptAs, d.part = "", "xl/drawings/kept-drawing"+strconv.Itoa(d.index+1)+".xml"
		return
	}
	d.part = k.names[d.keptAs]
	for i := range o.Parts {
		if o.Parts[i].Name == d.keptAs {
			d.kept = &o.Parts[i]
		}
	}
	parts := k.parts[:0]
	for _, p := range k.parts {
		if p.Name != d.part && p.Name != opc.RelsName(d.part) {
			parts = append(parts, p)
		}
	}
	k.parts = parts
}

// relAttrRE finds the references of the anchors kept to relationships.
var relAttrRE = regexp.MustCompile(`\s[\w.-]+:(?:id|embed|link|pict|dm|lo|qs|cs)\s*=\s*["']([^"']*)["']`)

// parts returns the drawing part and its relationships: those of the
// anchors it keeps, which keep their IDs, then those of its pictures and
// of the hyperlinks of the text of its shapes. names gives the names the
// parts kept take in the package.
func (d *sheetDrawing) parts(names map[string]string) []opc.Part {
	var anchors bytes.Buffer
	decls := ""
	var rels []opc.Rel
	if d.kept != nil {
		var ok bool
		if decls, ok = d.keptAnchors(&anchors); ok {
			used := map[string]bool{}
			for _, m := range relAttrRE.FindAllSubmatch(anchors.Bytes(), -1) {
				used[string(m[1])] = true
			}
			for _, l := range d.kept.Links {
				if !used[l.ID] {
					continue
				}
				rel := opc.Rel{ID: l.ID, Type: l.Kind, Target: l.Target, External: l.External}
				if l.ToPart() {
					rel.Target = opc.RelTarget(d.part, names[l.Target])
				}
				rels = append(rels, rel)
			}
		} else {
			anchors.Reset()
		}
	}
	prefix := idPrefix(func(yield func(string) bool) {
		for _, r := range rels {
			if !yield(r.ID) {
				return
			}
		}
	})
	pictures, links, clicks := map[string]string{}, map[string]string{}, map[*model.Shape]string{}
	clickRels := map[string]string{}
	for s := range model.AllShapes(d.sh.Drawings) {
		if a := s.Action; a.Kind == model.LinkAction {
			if clickRels[a.Target] == "" {
				clickRels[a.Target] = prefix + strconv.Itoa(len(rels)+1)
				rels = append(rels, dml.ClickRel(clickRels[a.Target], a))
			}
			clicks[s] = clickRels[a.Target]
		}
		for _, pic := range []*model.Picture{s.Picture, model.FilledPicture(s)} {
			if pic != nil && pictures[d.media[pic]] == "" {
				id := prefix + strconv.Itoa(len(rels)+1)
				pictures[d.media[pic]] = id
				rels = append(rels, opc.Rel{ID: id, Type: opc.RelImage, Target: opc.RelTarget(d.part, d.media[pic])})
			}
		}
		if s.Picture == nil && s.PictureLink != "" && links[s.PictureLink] == "" {
			id := prefix + strconv.Itoa(len(rels)+1)
			links[s.PictureLink] = id
			rels = append(rels, opc.Rel{ID: id, Type: opc.RelImage, Target: s.PictureLink, External: true})
		}
		for _, p := range s.Paragraphs {
			for _, r := range p.Runs {
				if r.Link != "" && links[r.Link] == "" {
					id := prefix + strconv.Itoa(len(rels)+1)
					links[r.Link] = id
					rels = append(rels, opc.Rel{ID: id, Type: opc.RelHyperlink, Target: r.Link, External: true})
				}
			}
		}
	}
	part := opc.Part{Name: d.part, ContentType: typeDrawing, Write: opc.XML(func(x *xmlx.Writer) {
		x.Start("xdr:wsDr")
		x.Attr("xmlns:xdr", nsXDR)
		x.Attr("xmlns:a", opc.NSDrawing)
		x.Attr("xmlns:r", opc.NSRelationship)
		x.RawAttrs(decls)
		x.Raw(anchors.String())
		w := &shapeWriter{x: x, id: maxShapeID(anchors.Bytes()), links: links, clicks: clicks, font: d.font, rel: func(s *model.Shape) string {
			if s.Picture != nil {
				return pictures[d.media[s.Picture]]
			}
			return links[s.PictureLink]
		}, fill: func(s *model.Shape) string {
			if pic := model.FilledPicture(s); pic != nil {
				return pictures[d.media[pic]]
			}
			return ""
		}}
		w.ids = map[*model.Shape]int{}
		shapeIDs(d.sh.Drawings, w.id, w.ids, 0)
		for _, s := range d.sh.Drawings {
			writeAnchor(w, d.sh, s)
		}
		x.End()
	})}
	if len(rels) == 0 {
		return []opc.Part{part}
	}
	return []opc.Part{part, opc.RelsPart(d.part, rels)}
}

// keptAnchors writes to w the anchors of the drawing of the file that
// were not read into the drawings of the sheet, and returns the
// declarations of the namespaces they use; false when the root of that
// drawing gives a prefix of the writer another namespace.
func (d *sheetDrawing) keptAnchors(w *bytes.Buffer) (string, bool) {
	x := xmlx.NewRawReader(bytes.NewReader(d.kept.Data))
	root, err := x.Root()
	if err != nil {
		return "", false
	}
	decls, ok := xmlx.Declarations(root, drawingNamespaces)
	if !ok {
		return "", false
	}
	i := -1
	err = x.Children(func(xml.StartElement) error {
		i++
		if d.modeled[i] {
			return x.Skip()
		}
		b, ok, err := x.Raw()
		if ok {
			w.Write(b)
		}
		return err
	})
	return decls, err == nil
}

// shapeIDRE finds the IDs of the shapes of the anchors kept.
var shapeIDRE = regexp.MustCompile(`<[\w.-]+:cNvPr\s[^>]*?\bid\s*=\s*["'](\d+)["']`)

// maxShapeID returns the largest ID of the shapes of anchors, 1 for none.
func maxShapeID(anchors []byte) int {
	n := 1
	for _, m := range shapeIDRE.FindAllSubmatch(anchors, -1) {
		if v, err := strconv.Atoi(string(m[1])); err == nil && v < 1<<30 {
			n = max(n, v)
		}
	}
	return n
}

// shapeWriter writes the shapes of a drawing, numbering them after id:
// rel gives the relationship of the picture of a shape, links those of
// the hyperlinks of their text, and font is the font their text takes
// where it sets none, that of the cells.
type shapeWriter struct {
	x      *xmlx.Writer
	id     int
	rel    func(s *model.Shape) string
	fill   func(s *model.Shape) string // the relationship of the picture of its fill
	links  map[string]string
	clicks map[*model.Shape]string // the relationship of the link a click opens
	font   model.RunFormat
	ids    map[*model.Shape]int // the IDs of the shapes, which connectors join them by
}

// writeAnchor writes the drawing s of the sheet sh in an
// xdr:twoCellAnchor: between its cells, or from its first cell at its own
// size, as Excel places them, its frame from them; between those of the box
// it covers when turned about a quarter turn, as Excel anchors it.
func writeAnchor(w *shapeWriter, sh *model.Sheet, s *model.Shape) {
	x := w.x
	c := s.Cells
	x0, y0 := sh.Place(c.From, model.ExcelColumnWidth, model.ExcelRowHeight)
	x1, y1 := sh.Place(c.To, model.ExcelColumnWidth, model.ExcelRowHeight)
	to := c.To
	if c.Move == model.MoveOnly {
		x1, y1 = x0+s.Frame.Width, y0+s.Frame.Height
		to = sh.PointAt(x1, y1, model.ExcelColumnWidth, model.ExcelRowHeight)
	}
	at := *s
	at.Frame = model.Rect{X: x0, Y: y0, Width: max(x1-x0, 0), Height: max(y1-y0, 0)}
	if rel, ok := w.clicks[s]; ok {
		w.clicks[&at] = rel // the shape written is this copy, at its frame
	}
	x.Start("xdr:twoCellAnchor")
	switch c.Move {
	case model.MoveOnly:
		x.Attr("editAs", "oneCell")
	case model.Fixed:
		x.Attr("editAs", "absolute")
	}
	from := c.From
	if model.TurnsBox(s.Rotation) {
		// Excel anchors a drawing turned about a quarter turn by the box
		// it covers.
		b := model.SwapBox(at.Frame)
		from = sh.PointAt(b.X, b.Y, model.ExcelColumnWidth, model.ExcelRowHeight)
		to = sh.PointAt(b.X+b.Width, b.Y+b.Height, model.ExcelColumnWidth, model.ExcelRowHeight)
	}
	writeCellPoint(x, "xdr:from", from)
	writeCellPoint(x, "xdr:to", to)
	w.writeShape(&at, 0)
	x.Raw(`<xdr:clientData/>`)
	x.End()
}

// shapeIDs gives each of shapes, and of the shapes of its groups, the ID
// writeShape gives it, numbering them from the ID after id; it returns the
// last ID.
func shapeIDs(shapes []*model.Shape, id int, ids map[*model.Shape]int, depth int) int {
	for _, s := range shapes {
		id++
		ids[s] = id
		if s.Kind == model.GroupShape && depth < model.MaxGroupDepth {
			id = shapeIDs(s.Shapes, id, ids, depth+1)
		}
	}
	return id
}

// writeShape writes s, at depth among groups, at its frame: a picture as
// xdr:pic, a line as xdr:cxnSp, which joins the shapes it joins by their
// IDs, a group as xdr:grpSp of its shapes, which
// are at their frames from its top left corner, the others as xdr:sp
// holding their text.
func (w *shapeWriter) writeShape(s *model.Shape, depth int) {
	x := w.x
	w.id++
	id := w.id
	name := dml.ShapeName(shapeNames[:], s) + " " + strconv.Itoa(id-1)
	nonVisual := func() {
		x.Start("xdr:cNvPr")
		x.AttrInt("id", int64(id))
		x.Attr("name", name)
		if s.Alt != "" {
			x.Attr("descr", s.Alt)
		}
		if rel := w.clicks[s]; rel != "" {
			dml.WriteClick(x, s.Action, rel)
		}
		x.End()
	}
	switch s.Kind {
	case model.GroupShape:
		x.Start("xdr:grpSp")
		x.Start("xdr:nvGrpSpPr")
		nonVisual()
		x.Raw(`<xdr:cNvGrpSpPr/>`)
		x.End()
		dml.WriteGroupProperties(x, "xdr:grpSpPr", s)
		if depth < model.MaxGroupDepth {
			for _, m := range s.Shapes {
				w.writeShape(m, depth+1)
			}
		}
		x.End()
	case model.PictureShape:
		x.Start("xdr:pic")
		x.Start("xdr:nvPicPr")
		nonVisual()
		x.Raw(`<xdr:cNvPicPr><a:picLocks noChangeAspect="1"/></xdr:cNvPicPr>`)
		x.End()
		x.Start("xdr:blipFill")
		x.Start("a:blip")
		if s.Picture != nil {
			x.Attr("r:embed", w.rel(s))
		} else {
			x.Attr("r:link", w.rel(s))
		}
		x.End()
		x.Raw(`<a:stretch><a:fillRect/></a:stretch>`)
		x.End()
		dml.WriteShapeProperties(x, "xdr:spPr", s, w.fill(s))
		x.End()
	case model.LineShape:
		x.Start("xdr:cxnSp")
		x.Attr("macro", "")
		x.Start("xdr:nvCxnSpPr")
		nonVisual()
		x.Start("xdr:cNvCxnSpPr")
		dml.WriteEnds(x, s, w.ids)
		x.End()
		x.End()
		dml.WriteShapeProperties(x, "xdr:spPr", s, w.fill(s))
		x.End()
	default:
		x.Start("xdr:sp")
		x.Attr("macro", "")
		x.Attr("textlink", "")
		x.Start("xdr:nvSpPr")
		nonVisual()
		if s.Kind == model.TextBoxShape {
			x.Raw(`<xdr:cNvSpPr txBox="1"/>`)
		} else {
			x.Raw(`<xdr:cNvSpPr/>`)
		}
		x.End()
		dml.WriteShapeProperties(x, "xdr:spPr", s, w.fill(s))
		x.Start("xdr:txBody")
		// The text is not clipped to the shape, which kells does not give
		// the margins of: a text that does not fit stays seen.
		dml.WriteBodyProperties(x, "a:bodyPr", s)
		x.Start("a:lstStyle")
		x.Start("a:lvl1pPr")
		dml.WriteRunFormat(x, "a:defRPr", model.RunFormat{Font: w.font.Font, Size: w.font.Size}, "")
		x.End()
		x.End()
		for _, p := range s.Paragraphs {
			dml.WriteParagraph(x, model.ShapeParagraph(s, p), w.links)
		}
		if len(s.Paragraphs) == 0 {
			x.Raw(`<a:p/>`) // a text body holds a paragraph at least
		}
		x.End()
		x.End()
	}
}

// writeCellPoint writes p, a corner of a drawing, as the element name:
// xdr:from or xdr:to.
func writeCellPoint(x *xmlx.Writer, name string, p model.CellPoint) {
	x.Start(name)
	x.Raw(`<xdr:col>` + strconv.Itoa(p.Col) + `</xdr:col><xdr:colOff>` + strconv.FormatInt(p.X, 10) + `</xdr:colOff>`)
	x.Raw(`<xdr:row>` + strconv.Itoa(p.Row) + `</xdr:row><xdr:rowOff>` + strconv.FormatInt(p.Y, 10) + `</xdr:rowOff>`)
	x.End()
}
