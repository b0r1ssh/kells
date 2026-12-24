package odt

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// drawings names the frames of the drawings of the body, or of the headers
// and footers, of a document, and their styles, fr1... or Mfr1..., one per
// look; their pictures are named in shared.
type drawings struct {
	ids      map[*model.Shape]int
	styles   map[frameLook]string
	order    []frameLook
	pics     *odf.Pictures
	graphics *odf.Graphics // those of the shapes but pictures
}

// frameLook is what the style of a frame sets: its wrap and its outline.
type frameLook struct {
	wrap    model.Wrap
	hasLine bool
	line    model.Color
	width   int64
}

func lookOfFrame(sh *model.Shape) frameLook {
	l := frameLook{wrap: sh.Wrap, hasLine: sh.HasLine}
	if sh.HasLine {
		l.line, l.width = sh.Line, sh.LineWidth
	}
	return l
}

// drawingsOf names the drawings of blocks, with prefix before the names
// of their styles.
func drawingsOf(blocks []model.Block, prefix string, sh *shared) *drawings {
	dr := &drawings{ids: map[*model.Shape]int{}, styles: map[frameLook]string{}, pics: &sh.drawings, graphics: odf.NewGraphics(prefix, true)}
	model.Drawings(blocks, func(s *model.Shape) {
		sh.frames++
		dr.ids[s] = sh.frames
		if s.Kind != model.PictureShape {
			dr.graphics.Add(s)
			return
		}
		if l := lookOfFrame(s); dr.styles[l] == "" {
			dr.order = append(dr.order, l)
			dr.styles[l] = prefix + "fr" + strconv.Itoa(len(dr.order))
		}
		if s.Picture != nil {
			dr.pics.Name(s.Picture)
		}
	})
	return dr
}

// write writes the styles of the frames of pictures, then the graphic
// styles of the other shapes. A frame in the line of the text sits
// on its baseline; one anchored to its paragraph is placed from the left
// of the paragraph and its top, the text running around it as Word wraps
// it, an eighth of an inch away on either side of a square wrap.
func (dr *drawings) write(x *xmlx.Writer) {
	for _, l := range dr.order {
		x.Start("style:style")
		x.Attr("style:name", dr.styles[l])
		x.Attr("style:family", "graphic")
		// LibreOffice draws the border of a picture frame only in a style
		// based on Graphics, the one it gives pictures.
		x.Attr("style:parent-style-name", "Graphics")
		x.Start("style:graphic-properties")
		if l.wrap == model.WrapInline {
			x.Attr("style:vertical-pos", "top")
			x.Attr("style:vertical-rel", "baseline")
		} else {
			switch l.wrap {
			case model.WrapSquare:
				x.Attr("style:wrap", "parallel")
				x.Attr("style:number-wrapped-paragraphs", "no-limit")
				x.Attr("fo:margin-left", "0.3175cm")
				x.Attr("fo:margin-right", "0.3175cm")
			case model.WrapTopBottom:
				x.Attr("style:wrap", "none")
			case model.WrapInFront:
				x.Attr("style:wrap", "run-through")
				x.Attr("style:run-through", "foreground")
			case model.WrapBehind:
				x.Attr("style:wrap", "run-through")
				x.Attr("style:run-through", "background")
			}
			x.Attr("style:horizontal-pos", "from-left")
			x.Attr("style:horizontal-rel", "paragraph")
			x.Attr("style:vertical-pos", "from-top")
			x.Attr("style:vertical-rel", "paragraph")
		}
		if l.hasLine {
			x.Attr("fo:border", strconv.FormatFloat(float64(l.width)/model.Point, 'f', -1, 64)+"pt solid "+odf.Color(l.line))
		} else {
			x.Attr("fo:border", "none")
		}
		x.End()
		x.End()
	}
	dr.graphics.Write(x)
}

// writeDrawing writes the drawing sh in a paragraph: a frame holding its
// picture, as a character or anchored to the paragraph, with its
// description; another shape as odf.WriteShape writes it, as a character
// or anchored to its paragraph or its page, its paragraphs with text.
func (dr *drawings) writeDrawing(x *xmlx.Writer, sh *model.Shape, text func(p *model.Paragraph)) {
	if sh.Kind == model.TableShape {
		return
	}
	if sh.Kind != model.PictureShape {
		anchor := "paragraph"
		switch {
		case sh.Wrap == model.WrapInline:
			anchor = "as-char"
		case sh.Anchor == model.AnchorPage:
			anchor = "page"
		}
		odf.WriteShape(x, sh, dr.graphics.Name(sh), func() {
			x.Attr("text:anchor-type", anchor)
			x.AttrInt("draw:z-index", int64(dr.ids[sh]-1))
		}, anchor != "as-char", text)
		return
	}
	href := odf.Href(sh.PictureLink)
	if sh.Picture != nil {
		href = dr.pics.Name(sh.Picture)
	}
	if href == "" {
		return
	}
	f := sh.Frame
	x.Start("draw:frame")
	x.Attr("draw:style-name", dr.styles[lookOfFrame(sh)])
	x.Attr("draw:name", "Picture "+strconv.Itoa(dr.ids[sh]))
	if sh.Wrap == model.WrapInline {
		x.Attr("text:anchor-type", "as-char")
	} else {
		x.Attr("text:anchor-type", "paragraph")
		x.Attr("svg:x", odf.Length(f.X))
		x.Attr("svg:y", odf.Length(f.Y))
	}
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.AttrInt("draw:z-index", int64(dr.ids[sh]-1))
	x.Start("draw:image")
	x.Attr("xlink:href", href)
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:show", "embed")
	x.Attr("xlink:actuate", "onLoad")
	x.End()
	if sh.Alt != "" {
		x.Start("svg:desc")
		x.Text(sh.Alt)
		x.End()
	}
	x.End()
}
