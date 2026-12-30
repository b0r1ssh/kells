package docx

import (
	"bytes"
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	numberingName = "word/numbering.xml"
	typeNumbering = "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"
	relNumbering  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering"

	nsV = "urn:schemas-microsoft-com:vml"
	nsO = "urn:schemas-microsoft-com:office:office"
)

// numbering gives the lists of a document their w:abstractNum, and their
// w:num: one per list, and one more per restart of its numbering, which
// the items after the restart keep.
type numbering struct {
	lists    []*model.List
	abstract map[*model.List]int
	nums     []num
	items    map[*model.Paragraph]int // the w:numId of each list item
	pictures []*model.Picture         // the picture bullets, each once
}

// num is a w:num: the w:abstractNum it numbers as, and the level it
// restarts at start, when start is not 0.
type num struct {
	abstract, level, start int
}

func numberingOf(d *model.Document) *numbering {
	n := &numbering{abstract: map[*model.List]int{}, items: map[*model.Paragraph]int{}}
	current := map[*model.List]int{}
	add := func(l *model.List) {
		if _, ok := n.abstract[l]; ok {
			return
		}
		n.abstract[l] = len(n.lists)
		n.lists = append(n.lists, l)
		n.nums = append(n.nums, num{abstract: len(n.lists) - 1})
		current[l] = len(n.nums)
	}
	for _, l := range d.Lists {
		add(l)
	}
	d.Paragraphs(func(p *model.Paragraph) {
		if p.List == nil {
			return
		}
		add(p.List)
		if p.Restart > 0 {
			n.nums = append(n.nums, num{abstract: n.abstract[p.List], level: p.ListLevel, start: p.Restart})
			current[p.List] = len(n.nums)
		}
		n.items[p] = current[p.List]
	})
	for _, l := range n.lists {
		for _, lv := range l.Levels {
			if lv.Picture != nil && n.picture(lv.Picture) < 0 {
				n.pictures = append(n.pictures, lv.Picture)
			}
		}
	}
	return n
}

// of returns the list p, a paragraph of the document, is an item of.
func (n *numbering) of(p *model.Paragraph) numPr {
	return numPr{id: n.items[p], level: p.ListLevel}
}

// picture returns the w:numPicBulletId of pic, -1 when it has none.
func (n *numbering) picture(pic *model.Picture) int {
	for i, p := range n.pictures {
		if p == pic || bytes.Equal(p.Data, pic.Data) {
			return i
		}
	}
	return -1
}

// parts returns the parts of the numbering, none when the document has no
// list: numbering.xml, its relationships and the pictures of the bullets.
func (n *numbering) parts() []opc.Part {
	if len(n.lists) == 0 {
		return nil
	}
	parts := []opc.Part{{Name: numberingName, ContentType: typeNumbering, Write: opc.XML(n.write)}}
	if len(n.pictures) == 0 {
		return parts
	}
	rels := make([]opc.Rel, len(n.pictures))
	for i, p := range n.pictures {
		name := "media/image" + strconv.Itoa(i+1) + "." + p.Type.Extension()
		rels[i] = opc.Rel{ID: "rId" + strconv.Itoa(i+1), Type: opc.RelImage, Target: name}
		data := p.Data
		parts = append(parts, opc.Part{Name: "word/" + name, ContentType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}})
	}
	return append(parts, opc.RelsPart(numberingName, rels))
}

var numFmts = [...]string{
	model.NumBullet: "bullet", model.NumDecimal: "decimal", model.NumLowerLetter: "lowerLetter",
	model.NumUpperLetter: "upperLetter", model.NumLowerRoman: "lowerRoman", model.NumUpperRoman: "upperRoman",
}

// shapeType is the VML shape type of pictures, which Word writes before
// the first picture bullet.
const shapeType = `<v:shapetype id="_x0000_t75" coordsize="21600,21600" o:spt="75" o:preferrelative="t"` +
	` path="m@4@5l@4@11@9@11@9@5xe" filled="f" stroked="f"><v:stroke joinstyle="miter"/><v:formulas>` +
	`<v:f eqn="if lineDrawn pixelLineWidth 0"/><v:f eqn="sum @0 1 0"/><v:f eqn="sum 0 0 @1"/>` +
	`<v:f eqn="prod @2 1 2"/><v:f eqn="prod @3 21600 pixelWidth"/><v:f eqn="prod @3 21600 pixelHeight"/>` +
	`<v:f eqn="sum @0 0 1"/><v:f eqn="prod @6 1 2"/><v:f eqn="prod @7 21600 pixelWidth"/>` +
	`<v:f eqn="sum @8 21600 0"/><v:f eqn="prod @7 21600 pixelHeight"/><v:f eqn="sum @10 21600 0"/></v:formulas>` +
	`<v:path o:extrusionok="f" gradientshapeok="t" o:connecttype="rect"/><o:lock v:ext="edit" aspectratio="t"/></v:shapetype>`

// write writes numbering.xml: the picture bullets, then a w:abstractNum
// per list, then the w:num.
func (n *numbering) write(x *xmlx.Writer) {
	x.Start("w:numbering")
	x.Attr("xmlns:w", nsW)
	if len(n.pictures) > 0 {
		x.Attr("xmlns:r", opc.NSRelationship)
		x.Attr("xmlns:v", nsV)
		x.Attr("xmlns:o", nsO)
	}
	for i, p := range n.pictures {
		x.Start("w:numPicBullet")
		x.Attr("w:numPicBulletId", strconv.Itoa(i))
		x.Start("w:pict")
		if i == 0 {
			x.Raw(shapeType)
		}
		x.Start("v:shape")
		x.Attr("id", "_x0000_i"+strconv.Itoa(1025+i))
		x.Attr("type", "#_x0000_t75")
		// A point a pixel, as Word writes it: Word sizes picture bullets from
		// the text, scaled by the ratio of that size to the pixels.
		x.Attr("style", "width:"+strconv.Itoa(p.PixelWidth)+"pt;height:"+strconv.Itoa(p.PixelHeight)+"pt")
		x.Attr("o:bullet", "t")
		x.Start("v:imagedata")
		x.Attr("r:id", "rId"+strconv.Itoa(i+1))
		x.Attr("o:title", "")
		x.End()
		x.End()
		x.End()
		x.End()
	}
	for i, l := range n.lists {
		x.Start("w:abstractNum")
		x.Attr("w:abstractNumId", strconv.Itoa(i))
		kind := "hybridMultilevel"
		for _, lv := range l.Levels {
			if lv.Style != model.NumBullet && strings.Count(lv.Text, "%") > 1 {
				kind = "multilevel"
			}
		}
		val(x, "w:multiLevelType", kind)
		for level, lv := range l.Levels {
			n.writeLevel(x, level, lv)
		}
		x.End()
	}
	for i, nm := range n.nums {
		x.Start("w:num")
		x.Attr("w:numId", strconv.Itoa(i+1))
		val(x, "w:abstractNumId", strconv.Itoa(nm.abstract))
		if nm.start > 0 {
			x.Start("w:lvlOverride")
			x.Attr("w:ilvl", strconv.Itoa(nm.level))
			val(x, "w:startOverride", strconv.Itoa(nm.start))
			x.End()
		}
		x.End()
	}
	x.End()
}

func (n *numbering) writeLevel(x *xmlx.Writer, level int, lv model.ListLevel) {
	x.Start("w:lvl")
	x.Attr("w:ilvl", strconv.Itoa(level))
	val(x, "w:start", strconv.Itoa(max(lv.Start, 1)))
	val(x, "w:numFmt", numFmts[lv.Style])
	val(x, "w:lvlText", lv.Text)
	if lv.Picture != nil {
		val(x, "w:lvlPicBulletId", strconv.Itoa(n.picture(lv.Picture)))
	}
	val(x, "w:lvlJc", "left")
	x.Start("w:pPr")
	x.Start("w:ind")
	x.Attr("w:left", twips(lv.Indent))
	x.Attr("w:hanging", twips(lv.Hanging))
	x.End()
	x.End()
	writeRunFormat(x, "", model.RunFormat{Font: lv.Font})
	x.End()
}
