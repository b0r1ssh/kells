package odp

import (
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The names of the presentation page layouts of the layouts, as Impress
// names them, and of the presentation styles of the placeholders of the
// master Default, as Impress names them.
var (
	pageLayoutNames = [...]string{model.TitleLayout: "AL1T0", model.TitleContentLayout: "AL2T1"}
	classes         = [...]string{model.TitlePlaceholder: "title", model.SubtitlePlaceholder: "subtitle", model.ContentPlaceholder: "outline"}
	commonStyles    = [...]string{model.TitlePlaceholder: "Default-title", model.SubtitlePlaceholder: "Default-subtitle", model.ContentPlaceholder: "Default-outline1"}
	// The levels of the content, as PowerPoint makes them: their size,
	// the space before them, and the indent of their bullet.
	outlineSizes = [model.ListLevels]string{"28pt", "24pt", "20pt", "18pt", "18pt", "18pt", "18pt", "18pt", "18pt"}
)

const (
	// bulletsStyle is the list style of the content, which its lists name,
	// an automatic style of content.xml: Impress takes none from the
	// presentation styles or styles.xml.
	bulletsStyle = "Lcontent"
	// shapeStyle is the style that Impress gives the shapes and the tables
	// whose own has no parent.
	shapeStyle = "standard"
	// titleSlideSize is the size of the title of a slide of the title
	// layout, 60 points, in EMU.
	titleSlideSize = 762000
)

// fontFamily returns the CSS font family of name, quoted when it holds a
// space or a comma.
func fontFamily(name string) string {
	if strings.ContainsAny(name, " ,") {
		return "'" + name + "'"
	}
	return name
}

// writeText writes text properties of font name, size and color.
func writeText(x *xmlx.Writer, name, size string, color model.Color) {
	x.Start("style:text-properties")
	x.Attr("fo:font-family", fontFamily(name))
	x.Attr("style:font-family-asian", fontFamily(name))
	x.Attr("style:font-family-complex", fontFamily(name))
	x.Attr("fo:font-size", size)
	x.Attr("style:font-size-asian", size)
	x.Attr("style:font-size-complex", size)
	x.Attr("fo:color", odf.Color(color))
	odf.WriteLink(x, "char", color)
	x.End()
}

// writeThemeStyles writes, in office:styles, the default style of the
// shapes, their text in the body font and the text color of the theme, 18
// points as in PowerPoint, and the one Impress takes for it; and the
// presentation styles of the placeholders of the master: the title in the
// heading font, 44 points; the subtitle in the body font, 24 points, centered;
// the content in the body font with Arial bullets, 28 points at its first level
// down to 18, indented as PowerPoint indents it.
func writeThemeStyles(x *xmlx.Writer, p *model.Presentation) {
	heading, body := p.Theme.Font(model.HeadingFont.Name()), p.Theme.Font(model.BodyFont.Name())
	color := p.Theme.At(model.Text1)
	x.Start("style:default-style")
	x.Attr("style:family", "graphic")
	writeText(x, body, "18pt", color)
	x.End()
	x.Start("style:style")
	x.Attr("style:name", shapeStyle)
	x.Attr("style:family", "graphic")
	writeText(x, body, "18pt", color)
	x.End()

	x.Start("style:style")
	x.Attr("style:name", commonStyles[model.TitlePlaceholder])
	x.Attr("style:family", "presentation")
	x.Raw(`<style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="middle"/>` +
		`<style:paragraph-properties fo:line-height="90%" fo:text-align="start"/>`)
	writeText(x, heading, "44pt", color)
	x.End()

	x.Start("style:style")
	x.Attr("style:name", commonStyles[model.SubtitlePlaceholder])
	x.Attr("style:family", "presentation")
	x.Raw(`<style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/>` +
		`<style:paragraph-properties fo:line-height="90%" fo:margin-top="0.3528cm" fo:text-align="center"/>`)
	writeText(x, body, "24pt", color)
	x.End()

	for i, size := range outlineSizes {
		x.Start("style:style")
		x.Attr("style:name", "Default-outline"+strconv.Itoa(i+1))
		x.Attr("style:family", "presentation")
		if i == 0 {
			x.Raw(`<style:graphic-properties draw:stroke="none" draw:fill="none" draw:textarea-vertical-align="top"/>` +
				`<style:paragraph-properties fo:line-height="90%" fo:margin-top="0.3528cm" fo:margin-bottom="0cm" fo:text-align="start"/>`)
			writeText(x, body, size, color)
		} else { // the bullets are those of bulletsStyle
			x.Attr("style:parent-style-name", "Default-outline"+strconv.Itoa(i))
			x.Raw(`<style:paragraph-properties fo:margin-top="0.1764cm"/>`)
			x.Start("style:text-properties")
			x.Attr("fo:font-size", size)
			x.Attr("style:font-size-asian", size)
			x.Attr("style:font-size-complex", size)
			x.End()
		}
		x.End()
	}
}

// writeBullets writes the list style of the content: an Arial bullet of the
// color color at each level, its text 0.635 cm further, the levels 1.27 cm
// apart.
func writeBullets(x *xmlx.Writer, color model.Color) {
	x.Start("text:list-style")
	x.Attr("style:name", bulletsStyle)
	for i := range model.ListLevels {
		x.Start("text:list-level-style-bullet")
		x.Attr("text:level", strconv.Itoa(i+1))
		x.Attr("text:bullet-char", "•")
		x.Start("style:list-level-properties")
		x.Attr("text:space-before", odf.Length(int64(i)*model.Inch/2))
		x.Attr("text:min-label-width", "0.635cm")
		x.End()
		x.Raw(`<style:text-properties fo:font-family="Arial" fo:color="` + odf.Color(color) + `" fo:font-size="100%"/>`)
		x.End()
	}
	x.End()
}

// layoutsUsed returns the layouts of placeholders the slides of p use.
func layoutsUsed(p *model.Presentation) (title, content bool) {
	for _, s := range p.Slides {
		title = title || s.Layout == model.TitleLayout
		content = content || s.Layout == model.TitleContentLayout
	}
	return title, content
}

// writePageLayouts writes, in office:styles, the presentation page layouts
// the slides use: where their placeholders go.
func writePageLayouts(x *xmlx.Writer, p *model.Presentation) {
	title, content := layoutsUsed(p)
	for _, l := range []model.Layout{model.TitleLayout, model.TitleContentLayout} {
		if l == model.TitleLayout && !title || l == model.TitleContentLayout && !content {
			continue
		}
		x.Start("style:presentation-page-layout")
		x.Attr("style:name", pageLayoutNames[l])
		for _, ph := range l.Placeholders() {
			f := p.PlaceholderFrame(l, ph)
			x.Start("presentation:placeholder")
			x.Attr("presentation:object", classes[ph])
			x.Attr("svg:x", odf.Length(f.X))
			x.Attr("svg:y", odf.Length(f.Y))
			x.Attr("svg:width", odf.Length(f.Width))
			x.Attr("svg:height", odf.Length(f.Height))
			x.End()
		}
		x.End()
	}
}

// writeMasterPlaceholders writes the placeholders of the master, the
// title and the content, where the slides of the title and content layout
// have them.
func writeMasterPlaceholders(x *xmlx.Writer, p *model.Presentation) {
	for _, ph := range model.TitleContentLayout.Placeholders() {
		f := p.PlaceholderFrame(model.TitleContentLayout, ph)
		x.Start("draw:frame")
		x.Attr("presentation:style-name", commonStyles[ph])
		x.Attr("svg:x", odf.Length(f.X))
		x.Attr("svg:y", odf.Length(f.Y))
		x.Attr("svg:width", odf.Length(f.Width))
		x.Attr("svg:height", odf.Length(f.Height))
		x.Attr("presentation:class", classes[ph])
		x.Attr("presentation:placeholder", "true")
		x.Raw(`<draw:text-box/>`)
		x.End()
	}
}

// placeholderLook is what the presentation style of a placeholder sets
// over its common style: the title of a title slide, 60 points centered at
// the bottom of its frame; its fill and outline.
type placeholderLook struct {
	ph         model.Placeholder
	titleSlide bool
	paint      odf.Paint
	effects    model.Effects
}

// placeholderStyles names the automatic presentation styles of the
// placeholders that need one, pr1...
type placeholderStyles struct {
	names map[placeholderLook]string
	order []placeholderLook
}

func lookOfPlaceholder(sh *model.Shape, l model.Layout) placeholderLook {
	return placeholderLook{ph: sh.Placeholder, titleSlide: l == model.TitleLayout && sh.Placeholder == model.TitlePlaceholder,
		paint: odf.PaintOf(sh), effects: odf.EffectsOf(sh)}
}

func placeholderStylesOf(p *model.Presentation) *placeholderStyles {
	ps := &placeholderStyles{names: map[placeholderLook]string{}}
	for _, s := range p.Slides {
		for sh := range model.AllShapes(s.Shapes) {
			if sh.Placeholder == model.NoPlaceholder {
				continue
			}
			l := lookOfPlaceholder(sh, s.Layout)
			if l == (placeholderLook{ph: l.ph}) || ps.names[l] != "" {
				continue
			}
			ps.order = append(ps.order, l)
			ps.names[l] = "pr" + strconv.Itoa(len(ps.order))
		}
	}
	return ps
}

// name returns the presentation style of sh, on a slide of layout l.
func (ps *placeholderStyles) name(sh *model.Shape, l model.Layout) string {
	if name := ps.names[lookOfPlaceholder(sh, l)]; name != "" {
		return name
	}
	return commonStyles[sh.Placeholder]
}

// write writes the presentation styles, the paint of their placeholders
// that graphics kept.
func (ps *placeholderStyles) write(x *xmlx.Writer, graphics *odf.Graphics) {
	for _, l := range ps.order {
		x.Start("style:style")
		x.Attr("style:name", ps.names[l])
		x.Attr("style:family", "presentation")
		x.Attr("style:parent-style-name", commonStyles[l.ph])
		x.Start("style:graphic-properties")
		graphics.WritePaint(x, l.paint)
		odf.WriteEffects(x, l.effects)
		if l.titleSlide {
			x.Attr("draw:textarea-vertical-align", "bottom")
		}
		graphics.WriteLinks(x, l.paint)
		x.End()
		x.End()
	}
}

// placeholderParagraph returns p, a paragraph of the placeholder sh of a
// slide of layout l; that of the title of a slide of the title layout
// centered and 60 points, but where it sets its own, as PowerPoint lays it
// out: Impress takes the alignment and the size of no automatic
// presentation style nor text style, only of the paragraph and its runs.
func placeholderParagraph(sh *model.Shape, l model.Layout, p *model.Paragraph) *model.Paragraph {
	if l != model.TitleLayout || sh.Placeholder != model.TitlePlaceholder {
		return p
	}
	q := *p
	if !q.Format.Align.Set {
		q.Format.Align = model.Some(model.AlignCenter)
	}
	q.Runs = make([]model.Run, len(p.Runs))
	for i, r := range p.Runs {
		if !r.Format.Size.Set {
			r.Format.Size = model.Some[int64](titleSlideSize)
		}
		q.Runs[i] = r
	}
	return &q
}

// writePlaceholder writes the placeholder sh of a slide of layout l: a
// frame of its class, its presentation style, and its paragraphs, those of
// content each in lists as deep as its level; a placeholder without text
// as such, which Impress shows with a prompt.
func writePlaceholder(x *xmlx.Writer, sh *model.Shape, l model.Layout, styles *odf.Styles, ps *placeholderStyles, ids map[*model.Shape]string, events func()) {
	f := sh.Frame
	x.Start("draw:frame")
	x.Attr("presentation:style-name", ps.name(sh, l))
	odf.WriteID(x, sh, ids)
	odf.WritePosition(x, f, sh.Rotation)
	x.Attr("svg:width", odf.Length(f.Width))
	x.Attr("svg:height", odf.Length(f.Height))
	x.Attr("presentation:class", classes[sh.Placeholder])
	if len(sh.Paragraphs) == 0 {
		x.Attr("presentation:placeholder", "true")
	}
	x.Start("draw:text-box")
	for _, p := range sh.Paragraphs {
		depth := 0
		if sh.Placeholder == model.ContentPlaceholder {
			depth = p.ListLevel + 1
		}
		for i := range depth {
			if i > 0 {
				x.Start("text:list-item")
			}
			x.Start("text:list")
			if i == 0 {
				x.Attr("text:style-name", bulletsStyle)
			}
		}
		if depth > 0 {
			x.Start("text:list-item")
		}
		p = placeholderParagraph(sh, l, p)
		x.Start("text:p")
		if name := styles.Paragraph(p); name != "" {
			x.Attr("text:style-name", name)
		}
		styles.WriteRuns(x, p.Runs)
		x.End()
		for range 2 * depth { // the lists and their items
			x.End()
		}
	}
	x.End()
	events()
	x.End()
}
