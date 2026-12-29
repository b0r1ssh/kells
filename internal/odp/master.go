package odp

import (
	"cmp"
	"reflect"
	"slices"
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// masterPage is a master page of odp, which has no layouts: that of a master, for the
// slides of its layouts that only place their placeholders, or that of a layout which
// draws or formats something of its own, with what its master draws.
type masterPage struct {
	page  model.Page // the master or the layout
	theme *model.Theme
	// name is its name, and style the one its style has, with which those of the styles
	// of its placeholders start.
	name, style string
	shapes      []*model.Shape // from back to front, its placeholders among them
	// text is the style that gives the text of its shapes the font and the color of its
	// theme, "" for that of the presentation, whose shapes need none.
	text string
	// By class of placeholders: the formats and the looks that the styles of the page
	// give them, and where Impress puts them on slides.
	levels [classCount]model.TextLevels
	looks  [classCount]look
	places [classCount]model.Place
	// subtitled is the layout whose subtitle has the style of those of the page of a
	// master.
	subtitled *model.Layout
}

// The classes of the placeholders, which each have styles of their own.
const (
	titleClass = iota
	subtitleClass
	outlineClass
	objectClass // the others: those of the footer
	classCount
)

// classStyles are what the names of the styles of each class end with, after the name of
// their page, and classRoles the placeholders whose formats they give, the first that a
// page has.
var (
	classStyles = [classCount]string{"-title", "-subtitle", "-outline1", "-backgroundobjects"}
	classRoles  = [classCount][]model.Placeholder{{model.TitlePlaceholder}, {model.SubtitlePlaceholder},
		{model.ContentPlaceholder, model.TextPlaceholder}, {model.FooterPlaceholder}}
)

// classOf returns the class of the placeholders of role ph.
func classOf(ph model.Placeholder) int {
	switch {
	case ph == model.TitlePlaceholder:
		return titleClass
	case ph == model.SubtitlePlaceholder:
		return subtitleClass
	case ph.Footer():
		return objectClass
	}
	return outlineClass
}

// layoutName is the name of a page layout, and the one that people know it by, which
// tells its master.
type layoutName struct{ name, display string }

// layoutMark is between the name of a master and that of one of its layouts in the
// names of the master pages and of the page layouts.
const layoutMark = ": "

// addPages adds the master pages of the masters of d and of their layouts, and names
// the page layouts of these.
func (d *deck) addPages() {
	for _, m := range d.Masters {
		page := d.addPage(m, cmp.Or(m.Name, "Default"))
		names := map[string]bool{}
		for _, l := range m.Layouts {
			d.layouts = append(d.layouts, l)
			name := layoutName{"AL" + strconv.Itoa(len(d.layouts)) + "T" + strconv.Itoa(d.autoLayout(l)),
				page.name + layoutMark + unique(l.Name, names)}
			d.layoutNames[l] = name
			if d.draws(l, page) {
				d.addPage(l, name.display)
			} else {
				d.on[l] = page
			}
		}
	}
}

// layoutOf returns the layout of s as it shows: in the colors of the theme of s when it
// has one of its own, which has a master page then.
func (d *deck) layoutOf(s *model.Slide) *model.Layout {
	th := d.ThemeOf(s).OrDefault()
	if *th == *d.ThemeOf(s.Layout).OrDefault() {
		return s.Layout
	}
	name := d.layoutNames[s.Layout].display + layoutMark
	for i := 2; ; i++ {
		of := name + strconv.Itoa(i)
		j := slices.IndexFunc(d.pages, func(pg *masterPage) bool { return pg.name == of })
		if j < 0 {
			l := d.InTheme(s.Layout, th)
			d.addPage(l, of)
			return l
		}
		if l, ok := d.pages[j].page.(*model.Layout); ok && *d.pages[j].theme == *th {
			return l
		}
	}
}

// addPage adds the master page of page, a master or a layout, called name.
func (d *deck) addPage(page model.Page, name string) *masterPage {
	pg := &masterPage{page: page, name: unique(name, d.taken), theme: d.ThemeOf(page).OrDefault()}
	if pg.style = odf.StyleName(pg.name); pg.style != pg.name {
		pg.style = unique(pg.style, d.taken)
	}
	own, _ := page.Drawn()
	pg.shapes = *own
	// What a placeholder that the page lacks takes after: those of its master.
	under, layout := page.(*model.Layout)
	if layout {
		d.on[under] = pg
		if behind := d.Behind(under); len(behind) > 0 {
			pg.shapes = slices.Concat(behind, *own)
		}
	} else {
		under = &model.Layout{Master: page.(*model.Master)}
	}
	if *pg.theme != *d.Theme.OrDefault() {
		pg.text = pg.style + textSuffix
		for _, other := range d.pages {
			if *other.theme == *pg.theme {
				pg.text = other.text // one for the pages of a theme
			}
		}
	}
	for class := range classCount {
		sh, on := pg.first(class), page
		if sh == nil {
			sh, on = &model.Shape{Placeholder: classRoles[class][0]}, under
			if ph := model.Followed(under, sh); ph != nil {
				pg.places[class] = ph.Place()
			}
		} else {
			pg.places[class] = sh.Place()
		}
		pg.looks[class] = d.lookOf(on, sh)
		d.styles.graphics.AddPaint(d.Shown(on, sh))
		switch pg.levels[class] = d.Levels(on, sh); class {
		case titleClass:
			pg.levels[class] = model.TextLevels{pg.levels[class].At(0)}
		case subtitleClass:
			level := pg.levels[class].At(0)
			if on != page {
				level.Label = model.Some(model.ListLevel{Style: model.NoLabel})
				level.Paragraph.Align = model.Some(model.AlignCenter)
			}
			pg.levels[class] = model.TextLevels{level}
		case objectClass:
			pg.levels[class], pg.looks[class] = nil, plainLook
		}
	}
	pg.places[subtitleClass] = pg.places[outlineClass]
	for _, l := range pg.levels[outlineClass] {
		if pic := l.Label.Value.Picture; pic != nil {
			d.pictures.Name(pic)
		}
	}
	d.pages = append(d.pages, pg)
	return pg
}

// textSuffix ends the name of the style of the text of the shapes of a page.
const textSuffix = "-text"

// first returns the first placeholder of pg that the styles of class are of, nil for
// none.
func (pg *masterPage) first(class int) *model.Shape {
	for _, role := range classRoles[class] {
		if i := slices.IndexFunc(pg.shapes, func(sh *model.Shape) bool { return sh.Placeholder == role }); i >= 0 {
			return pg.shapes[i]
		}
	}
	return nil
}

// hasFooters reports whether pg has placeholders of the footer.
func (pg *masterPage) hasFooters() bool {
	return slices.ContainsFunc(pg.shapes, func(sh *model.Shape) bool { return sh.Placeholder.Footer() })
}

// draws reports whether l draws or formats something that its slides do not get from
// page, the master page of its master. That one takes the format of the subtitles of the
// first layout that sets nothing else.
func (d *deck) draws(l *model.Layout, page *masterPage) bool {
	if *d.ThemeOf(l).OrDefault() != *page.theme || l.Background.HasFill || l.HideMasterShapes && len(d.Behind(&model.Layout{Master: l.Master})) > 0 {
		return true
	}
	var subtitle *model.Shape
	for _, sh := range l.Shapes {
		switch own := sh.Levels.Minus(d.Under(l, sh)); {
		case sh.Placeholder == model.NoPlaceholder || sh.Rotation != 0:
			return true
		case sh.Placeholder.Footer(): // which slides have not
		case sh.Placeholder == model.SubtitlePlaceholder && subtitle == nil && len(own) <= 1:
			subtitle = sh
		case len(own) > 0 || d.lookOf(l, sh) != d.lookOf(l, &model.Shape{Placeholder: sh.Placeholder}):
			return true
		}
	}
	if subtitle == nil {
		return false
	}
	levels, look := model.TextLevels{d.Levels(l, subtitle).At(0)}, d.lookOf(l, subtitle)
	if page.subtitled != nil {
		return look != page.looks[subtitleClass] || !reflect.DeepEqual(levels, page.levels[subtitleClass])
	}
	page.subtitled, page.levels[subtitleClass], page.looks[subtitleClass] = l, levels, look
	d.styles.graphics.AddPaint(d.Shown(l, subtitle))
	return false
}

// plain returns the format of the text of the theme of pg where nothing gives another:
// 18 points in the font of the body, as in PowerPoint.
func (pg *masterPage) plain() model.TextLevel {
	look := model.SlideTableText(pg.theme)
	look.Run.EastAsianFont, look.Run.ComplexFont = model.BodyEastAsianFont.Name(), model.BodyComplexFont.Name()
	look.Paragraph.RightToLeft = model.Opt[bool]{}
	return model.TextLevel{Paragraph: look.Paragraph, Run: look.Run, Label: model.Some(model.ListLevel{Style: model.NoLabel})}
}

// styled returns the format that the styles of class of pg give the paragraphs of level,
// from 0: without the indents that lists have, all but those of titles, which are of no
// list, and how far the first line of a paragraph without label hangs.
func (pg *masterPage) styled(class, level int) model.TextLevel {
	if class != outlineClass {
		level = 0
	}
	l := pg.plain().Overlay(pg.levels[class].At(level))
	if class != titleClass {
		l.Paragraph.IndentLeft = model.Some[int64](0)
		if l.Label.Value.Style != model.NoLabel || !l.Paragraph.FirstLine.Set {
			l.Paragraph.FirstLine = model.Some[int64](0)
		}
	}
	return l
}

// named returns f with the fonts of the theme of pg by their names: that of the text for
// the scripts it has none for.
func (pg *masterPage) named(f model.RunFormat) model.RunFormat {
	f.Font = pg.theme.Font(f.Font)
	f.EastAsianFont = cmp.Or(pg.theme.Font(f.EastAsianFont), f.Font)
	f.ComplexFont = cmp.Or(pg.theme.Font(f.ComplexFont), f.Font)
	return f
}

// writeName writes the attributes of the name of pg, or of one of its styles, which ends
// with suffix: the one of the file, and that by which people know it.
func (pg *masterPage) writeName(x *xmlx.Writer, suffix string) {
	x.Attr("style:name", pg.style+suffix)
	if pg.style != pg.name {
		x.Attr("style:display-name", pg.name+suffix)
	}
}

// shapeStyle is the style that Impress gives the shapes and the tables whose own has no
// parent.
const shapeStyle = "standard"

// writeTextStyles writes the styles of the text of shapes, in the body font and the text
// color of the theme, 18 points as in PowerPoint: the default one and the one Impress
// takes for it, then that of each other theme. The size of the text alone gives the height
// of the lines, as LibreOffice has those of PowerPoint, but in an odp file read that has
// them otherwise: it leaves out the space that the fonts of Office have between lines.
func (d *deck) writeTextStyles(x *xmlx.Writer) {
	write := func(pg *masterPage) {
		x.Attr("style:family", "graphic")
		if pg.text != "" {
			x.Attr("style:parent-style-name", shapeStyle)
		}
		odf.WriteTextProperties(x, d.Theme, pg.named(pg.plain().Run))
		x.End()
	}
	own := &masterPage{theme: d.Theme.OrDefault()}
	x.Start("style:default-style")
	x.Attr("style:family", "graphic")
	even := "true"
	if o := d.Original.Of(formatName); o != nil {
		even = cmp.Or(string(o.Fragments[evenLines]), even)
	}
	x.Start("style:paragraph-properties")
	x.Attr("style:"+evenLines, even)
	x.End()
	odf.WriteTextProperties(x, d.Theme, own.named(own.plain().Run))
	x.End()
	x.Start("style:style")
	x.Attr("style:name", shapeStyle)
	write(own)
	for _, pg := range d.pages {
		if pg.text == pg.style+textSuffix {
			x.Start("style:style")
			pg.writeName(x, textSuffix)
			write(pg)
		}
	}
}

// writePageStyles writes the styles of the placeholders of pg, by which Impress shows
// those of its slides: that of titles, that of subtitles, one for each level of the
// content, the first with the bullets of all, that of the footer and that of the notes.
func (d *deck) writePageStyles(x *xmlx.Writer, pg *masterPage) {
	start := func(class int) {
		x.Start("style:style")
		pg.writeName(x, classStyles[class])
		x.Attr("style:family", "presentation")
		x.Start("style:graphic-properties")
		pg.looks[class].write(x, d.styles.graphics, plainLook)
	}
	text := func(class int, l model.TextLevel) {
		if pg.looks[class].vertical() {
			l.Paragraph.RightToLeft = model.Opt[bool]{} // in its place
			odf.StartParagraphProperties(x, l.Paragraph, verticalMode...)
			x.End()
		} else {
			odf.WriteParagraphProperties(x, l.Paragraph)
		}
		odf.WriteTextProperties(x, d.Theme, pg.named(l.Run))
		x.End()
	}
	for _, class := range []int{titleClass, subtitleClass, outlineClass, objectClass} {
		if class == objectClass && !pg.hasFooters() {
			continue
		}
		start(class)
		if class == outlineClass {
			odf.WriteListStyle(x, pg.style+classStyles[class], odf.Labels(pg.theme, func(level int) model.TextLevel {
				return pg.plain().Overlay(pg.levels[class].At(level))
			}), d.pictures, false)
		}
		x.End()
		text(class, pg.styled(class, 0))
		if class != outlineClass {
			continue
		}
		for level := 1; level < model.ListLevels; level++ {
			above, l := pg.styled(class, level-1), pg.styled(class, level)
			x.Start("style:style")
			pg.writeName(x, outlineStyle+strconv.Itoa(level+1))
			x.Attr("style:family", "presentation")
			x.Attr("style:parent-style-name", pg.style+outlineStyle+strconv.Itoa(level))
			own := model.TextLevel{Paragraph: l.Paragraph.Minus(above.Paragraph), Run: pg.named(l.Run).Unlike(pg.named(above.Run))}
			if own.Paragraph != (model.ParagraphFormat{}) {
				odf.WriteParagraphProperties(x, own.Paragraph)
			}
			if own.Run != (model.RunFormat{}) {
				odf.WriteTextProperties(x, d.Theme, own.Run)
			}
			x.End()
		}
	}
	if d.HasNotes() {
		pg.writeNotesStyle(x)
	}
}

// outlineStyle is what the names of the styles of the levels of the content end with,
// before their number from 1.
const outlineStyle = "-outline"

// layoutObjects are the presentation:object of the placeholders in page layouts.
var layoutObjects = [...]string{
	model.TitlePlaceholder: "title", model.SubtitlePlaceholder: "subtitle", model.ContentPlaceholder: "outline",
	model.TextPlaceholder: "text", model.PicturePlaceholder: "graphic", model.TablePlaceholder: "table",
	model.ChartPlaceholder: "chart", model.DiagramPlaceholder: "orgchart", model.MediaPlaceholder: "object",
	model.DatePlaceholder: "date-time", model.FooterPlaceholder: "footer", model.NumberPlaceholder: "page-number",
}

// verticalMark starts the presentation:object of the placeholders of vertical text.
const verticalMark = "vertical_"

// autoLayout returns the number that Impress knows the arrangement of the placeholders of
// l by, the last of the name of its page layout: the one nearest it.
func (d *deck) autoLayout(l *model.Layout) int {
	var titles, subtitles, others int
	upright, vertical := false, false // the title, the content
	for _, sh := range l.Shapes {
		switch {
		case sh.Placeholder == model.NoPlaceholder || sh.Placeholder.Footer():
			continue
		case !d.lookOf(l, sh).vertical():
		case sh.Placeholder == model.TitlePlaceholder:
			upright = true
		default:
			vertical = true
		}
		switch sh.Placeholder {
		case model.TitlePlaceholder:
			titles++
		case model.SubtitlePlaceholder:
			subtitles++
		default:
			others++
		}
	}
	switch {
	case subtitles > 0:
		return 0
	case titles == 0:
		return 20
	case others == 1 && vertical && upright:
		return 28
	case others == 1 && vertical:
		return 29
	}
	return [...]int{19, 1, 3, 15, 18, 18, 34}[min(others, 6)]
}

// writePageLayouts writes the page layouts: where the layouts put their placeholders.
func (d *deck) writePageLayouts(x *xmlx.Writer) {
	for _, l := range d.layouts {
		name := d.layoutNames[l]
		x.Start("style:presentation-page-layout")
		x.Attr("style:name", name.name)
		x.Attr("style:display-name", name.display)
		for _, sh := range l.Shapes {
			if sh.Placeholder == model.NoPlaceholder {
				continue
			}
			object := layoutObjects[sh.Placeholder]
			if holdsText(sh) && d.lookOf(l, sh).vertical() {
				object = verticalMark + layoutObjects[classRoles[classOf(sh.Placeholder)][0]]
			}
			x.Start("presentation:placeholder")
			x.Attr("presentation:object", object)
			x.Attr("svg:x", odf.Length(sh.Frame.X))
			x.Attr("svg:y", odf.Length(sh.Frame.Y))
			x.Attr("svg:width", odf.Length(sh.Frame.Width))
			x.Attr("svg:height", odf.Length(sh.Frame.Height))
			x.End()
		}
		x.End()
	}
}
