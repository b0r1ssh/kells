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
	stack    map[*model.Shape]int // the place of each floating drawing, back to front
	styles   map[frameLook]string
	order    []frameLook
	pics     *odf.Pictures
	graphics *odf.Graphics // those of the shapes but pictures
}

// frameLook is what the style of a frame sets: its wrap, its placement,
// its outline and its mirroring.
type frameLook struct {
	wrap         model.Wrap
	across, down model.Placement
	hasLine      bool
	line         model.Color
	width        int64
	join         model.LineJoin
	cap          model.LineCap
	flipH, flipV bool
	picture      odf.PictureLook
}

func lookOfFrame(sh *model.Shape) frameLook {
	l := frameLook{wrap: sh.Wrap, hasLine: sh.HasLine, flipH: sh.FlipH, flipV: sh.FlipV, picture: odf.PictureLookOf(sh)}
	if sh.Wrap != model.WrapInline {
		l.across, l.down = sh.Across, sh.Down
	}
	if sh.HasLine {
		l.line, l.width, l.join, l.cap = sh.Line, sh.LineWidth, sh.Join, sh.Cap
	}
	return l
}

// drawingsOf names the drawings of blocks, with prefix before the names
// of their styles: the shapes of a group take its wrap and its anchor.
func drawingsOf(blocks []model.Block, prefix string, sh *shared) *drawings {
	dr := &drawings{ids: map[*model.Shape]int{}, styles: map[frameLook]string{}, pics: &sh.drawings, graphics: odf.NewGraphics(sh.theme, prefix, true, &sh.drawings),
		stack: sh.stack}
	var add func(s *model.Shape, top *model.Shape, depth int)
	add = func(s, top *model.Shape, depth int) {
		sh.frames++
		dr.ids[s] = sh.frames
		at := placedLike(s, top)
		switch s.Kind {
		case model.GroupShape:
			dr.graphics.Add(at)
			if depth < model.MaxGroupDepth {
				for _, m := range s.Shapes {
					add(m, top, depth+1)
				}
			}
			return
		case model.PictureShape:
			if drawnPicture(s) {
				// LibreOffice turns a frame of a graphic style alone, as a
				// shape, and draws its effects: one based on Graphics it
				// does not move.
				dr.graphics.Add(at)
				if s.Picture != nil {
					dr.pics.Name(s.Picture)
				}
				return
			}
		default:
			dr.graphics.Add(at)
			return
		}
		if l := lookOfFrame(at); dr.styles[l] == "" {
			dr.order = append(dr.order, l)
			dr.styles[l] = prefix + "fr" + strconv.Itoa(len(dr.order))
		}
		if s.Picture != nil {
			dr.pics.Name(s.Picture)
		}
	}
	model.BlockParagraphs(blocks, func(p *model.Paragraph) {
		for _, r := range p.Runs {
			if r.Shape != nil {
				add(r.Shape, r.Shape, 0)
			}
		}
	})
	return dr
}

// drawnPicture reports whether LibreOffice draws the picture s as a shape,
// of a graphic style: turned, filled, of an effect it draws or of an
// outline that the border of a frame is not.
func drawnPicture(s *model.Shape) bool {
	return s.Rotation != 0 || s.HasFill || s.Dash != model.SolidLine || s.LineTransparency > 0 ||
		s.Shadow.Kind == model.OuterShadow || s.Glow.Radius > 0 || s.SoftEdges > 0
}

// placedLike returns s placed as the drawing top of the text, whose group
// it is a shape of: with its wrap and its anchor.
func placedLike(s, top *model.Shape) *model.Shape {
	if s == top {
		return s
	}
	at := *s
	at.Wrap, at.Across, at.Down = top.Wrap, top.Across, top.Down
	return &at
}

// write writes the styles of the frames of pictures, then the graphic
// styles of the other shapes, placed as odf.WritePlace places them.
func (dr *drawings) write(x *xmlx.Writer) {
	for _, l := range dr.order {
		x.Start("style:style")
		x.Attr("style:name", dr.styles[l])
		x.Attr("style:family", "graphic")
		// LibreOffice draws the border of a picture frame only in a style
		// based on Graphics, the one it gives pictures.
		x.Attr("style:parent-style-name", "Graphics")
		x.Start("style:graphic-properties")
		odf.WritePlace(x, l.wrap, l.across, l.down)
		if l.hasLine {
			x.Attr("fo:border", odf.Border(l.width, "solid", l.line))
			odf.WriteEnds(x, l.join, l.cap)
		} else {
			x.Attr("fo:border", "none")
		}
		if m := odf.Mirror(l.flipH, l.flipV); m != "" {
			x.Attr("style:mirror", m)
		}
		l.picture.Write(x)
		if l.hasLine {
			b := model.Border{Style: model.BorderThin, Color: l.line}
			odf.WriteBorderLinks(x, [4]model.Border{b, b, b, b})
		}
		x.End()
		x.End()
	}
	dr.graphics.Write(x)
}

// inHiddenText reports whether the drawing sh is hidden by the text it is in,
// as LibreOffice hides those in the line of their text, and pictures nowhere
// else: a hidden one leaves the place where it floats. The others hide
// themselves: see odf.WriteHidden.
func inHiddenText(sh *model.Shape) bool {
	return sh.Hidden && (sh.Wrap == model.WrapInline || sh.Kind == model.PictureShape)
}

// writeDrawing writes the drawing sh in a paragraph: a frame holding its
// picture, as a character or anchored to the paragraph, with its
// description; a group as a draw:g of its shapes; another shape as
// odf.WriteShape writes it, as a character or anchored to its paragraph or
// its page, its paragraphs with text, which takes whether the shape is hidden.
func (dr *drawings) writeDrawing(x *xmlx.Writer, sh *model.Shape, text func(sh *model.Shape, hidden bool)) {
	anchor := odf.AnchorType(sh)
	if inHiddenText(sh) {
		anchor = "as-char"
	}
	place := func() {
		x.Attr("text:anchor-type", anchor)
		x.AttrInt("draw:z-index", int64(dr.stack[sh]))
	}
	var origin model.Rect
	if anchor != "as-char" {
		origin = sh.Frame
	}
	dr.writeShape(x, sh, sh, origin.X-sh.Frame.X, origin.Y-sh.Frame.Y, place, anchor != "as-char", text, 0)
}

// writeShape writes s, a drawing of the text or a shape of its group top,
// moved by dx and dy, place writing the attributes that place a drawing of
// the text, at telling whether it stands at its position.
func (dr *drawings) writeShape(x *xmlx.Writer, s, top *model.Shape, dx, dy int64, place func(), at bool, text func(sh *model.Shape, hidden bool), depth int) {
	if odf.StartLink(x, s) {
		defer x.End()
	}
	if write := text; s.Hidden { // with its shapes
		text = func(sh *model.Shape, _ bool) { write(sh, true) }
	}
	moved := *placedLike(s, top)
	moved.Frame.X += dx
	moved.Frame.Y += dy
	if s == top && inHiddenText(s) {
		moved.Hidden = false
	}
	switch s.Kind {
	case model.TableShape:
	case model.GroupShape:
		if depth > model.MaxGroupDepth {
			return
		}
		x.Start("draw:g")
		x.Attr("draw:style-name", dr.graphics.Name(&moved))
		odf.WriteHidden(x, &moved)
		if place != nil {
			place()
		}
		odf.WriteDesc(x, s)
		for _, m := range s.Shapes {
			dr.writeShape(x, m, top, moved.Frame.X, moved.Frame.Y, nil, true, text, depth+1)
		}
		x.End()
	case model.PictureShape:
		dr.writePicture(x, s, &moved, place, at)
	default:
		odf.WriteShape(x, &moved, dr.graphics.Name(&moved), place, nil, at, odf.TextUnit, nil, func() { text(s, false) })
	}
}

// writePicture writes the picture s, placed as at, in a frame, with its
// description.
func (dr *drawings) writePicture(x *xmlx.Writer, s, at *model.Shape, place func(), positioned bool) {
	href := odf.Href(s.PictureLink)
	if s.Picture != nil {
		href = dr.pics.Name(s.Picture)
	}
	if href == "" {
		return
	}
	f := at.Frame
	style := dr.styles[lookOfFrame(at)]
	if drawnPicture(s) {
		style = dr.graphics.Name(at)
	}
	x.Start("draw:frame")
	x.Attr("draw:style-name", style)
	odf.WriteHidden(x, at)
	x.Attr("draw:name", "Picture "+strconv.Itoa(dr.ids[s]))
	if place != nil {
		place()
	}
	if positioned || s.Rotation != 0 {
		odf.WritePosition(x, f, s.Rotation)
	}
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Start("draw:image")
	x.Attr("xlink:href", href)
	x.Attr("xlink:type", "simple")
	x.Attr("xlink:show", "embed")
	x.Attr("xlink:actuate", "onLoad")
	x.End()
	if s.Alt != "" {
		x.Start("svg:desc")
		x.Text(s.Alt)
		x.End()
	}
	x.End()
}
