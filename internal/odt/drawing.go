package odt

import (
	"bytes"
	"io"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// drawings names the frames of the drawings of a document, their styles,
// fr1..., one per look, and their pictures, Pictures/picture1.png..., each
// once.
type drawings struct {
	ids      map[*model.Shape]int
	styles   map[frameLook]string
	order    []frameLook
	pictures []*model.Picture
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

func drawingsOf(d *model.Document) *drawings {
	dr := &drawings{ids: map[*model.Shape]int{}, styles: map[frameLook]string{}}
	d.Drawings(func(sh *model.Shape) {
		dr.ids[sh] = len(dr.ids) + 1
		if l := lookOfFrame(sh); dr.styles[l] == "" {
			dr.order = append(dr.order, l)
			dr.styles[l] = "fr" + strconv.Itoa(len(dr.order))
		}
		if sh.Picture != nil {
			dr.picture(sh.Picture)
		}
	})
	return dr
}

// picture returns the path of pic in the package, adding it the first
// time.
func (dr *drawings) picture(pic *model.Picture) string {
	i := 0
	for ; i < len(dr.pictures); i++ {
		if p := dr.pictures[i]; p == pic || bytes.Equal(p.Data, pic.Data) {
			break
		}
	}
	if i == len(dr.pictures) {
		dr.pictures = append(dr.pictures, pic)
	}
	return "Pictures/picture" + strconv.Itoa(i+1) + "." + dr.pictures[i].Type.Extension()
}

// parts returns the files of the pictures.
func (dr *drawings) parts() []odf.Part {
	parts := make([]odf.Part, len(dr.pictures))
	for i, p := range dr.pictures {
		data := p.Data
		parts[i] = odf.Part{Name: dr.picture(p), MediaType: p.Type.MediaType(), Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}}
	}
	return parts
}

// write writes the styles of the frames: one in the line of the text sits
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
			x.Attr("fo:border", strconv.FormatFloat(float64(l.width)/12700, 'f', -1, 64)+"pt solid "+hexColor(l.line))
		} else {
			x.Attr("fo:border", "none")
		}
		x.End()
		x.End()
	}
}

// writeDrawing writes the drawing sh in a paragraph: a frame holding its
// picture, as a character or anchored to the paragraph, with its
// description.
func (dr *drawings) writeDrawing(x *xmlx.Writer, sh *model.Shape) {
	href := odf.Href(sh.PictureLink)
	if sh.Picture != nil {
		href = dr.picture(sh.Picture)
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
