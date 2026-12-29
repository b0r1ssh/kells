package pptx

import (
	"bytes"
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
)

// linker gives a part its links to what it refers to, each once, by their IDs.
type linker struct {
	links []model.OriginalLink
	ids   map[model.OriginalLink]string // by link, without its ID
	next  int                           // the number of the next one
}

// newLinker returns a linker that adds to links, those the part has.
func newLinker(links []model.OriginalLink) *linker {
	l := &linker{links: links, ids: map[model.OriginalLink]string{}, next: 1}
	for _, link := range links {
		if n, err := strconv.Atoi(strings.TrimPrefix(link.ID, "rId")); err == nil {
			l.next = max(l.next, n+1)
		}
		id := link.ID
		link.ID = ""
		l.ids[link] = id
	}
	return l
}

// to returns the ID of the link of kind to target, which it adds when there is none.
func (l *linker) to(kind, target string, external bool) string {
	link := model.OriginalLink{Kind: kind, Target: target, External: external}
	if id := l.ids[link]; id != "" {
		return id
	}
	id := "rId" + strconv.Itoa(l.next)
	l.next++
	l.ids[link] = id
	link.ID = id
	l.links = append(slices.Clip(l.links), link)
	return id
}

// only links to target alone with links of kind, to none for "".
func (l *linker) only(kind, target string) {
	l.links = slices.DeleteFunc(slices.Clone(l.links), func(link model.OriginalLink) bool { return link.Kind == kind && link.Target != target })
	if target != "" {
		l.to(kind, target, false)
	}
}

// sweep leaves out the links to pictures, to slides and out of the package that data,
// the part they are of, does not name.
func (l *linker) sweep(data []byte) {
	l.links = slices.DeleteFunc(slices.Clone(l.links), func(link model.OriginalLink) bool {
		switch link.Kind {
		case opc.RelImage, opc.RelHyperlink, relSlide:
			return !bytes.Contains(data, []byte(`"`+link.ID+`"`)) && !bytes.Contains(data, []byte(`'`+link.ID+`'`))
		}
		return false
	})
}

// rels returns the relationships of the links of the part called name, to the parts
// kept under the names that names gives them.
func (l *linker) rels(name string, names map[string]string) []opc.Rel {
	rels := make([]opc.Rel, len(l.links))
	for i, link := range l.links {
		rels[i] = opc.Rel{ID: link.ID, Type: link.Kind, Target: link.Target, External: link.External}
		if link.ToPart() {
			rels[i].Target = opc.RelTarget(name, cmp.Or(names[link.Target], link.Target))
		}
	}
	return rels
}

// pageLinks are what the shapes of a page refer to, by the IDs of its links: the
// hyperlinks of their text, by target, the pictures of its bullets, their pictures and
// those of their fills, and what a click on them does, by shape; a jump of the slide
// show, which needs none, has "".
type pageLinks struct {
	page       model.Page
	text       dml.TextLinks
	pictures   map[*model.Shape]string
	fills      map[*model.Shape]string
	clicks     map[*model.Shape]string
	background string                // the picture of its background
	ids        map[*model.Shape]int  // the numbers of the shapes, which connectors join them by
	placed     map[*model.Shape]bool // the placeholders the page gives their place
	tables     tableStyles           // the styles of its tables
	centered   bool                  // for a slide whose layout has a centered title
}

// linksOf returns what page refers to, linked with l: its pictures in the parts that
// image names, those out of the presentation from the folder dir, and the slides that
// a click goes to in those that slides gives. For nil, a click to a slide has a link
// that no part has.
func linksOf(page model.Page, l *linker, image func(*model.Picture) string, dir string, slides map[*model.Slide]int) *pageLinks {
	pl := &pageLinks{page: page, text: dml.TextLinks{Text: map[string]string{}, Bullets: map[*model.Picture]string{}},
		pictures: map[*model.Shape]string{}, fills: map[*model.Shape]string{}, clicks: map[*model.Shape]string{},
		ids: map[*model.Shape]int{}, placed: map[*model.Shape]bool{}}
	shapes, background := page.Drawn()
	picture := func(pic *model.Picture) string { return l.to(opc.RelImage, image(pic), false) }
	bullet := func(label *model.ListLevel) {
		if label != nil && label.Picture != nil {
			pl.text.Bullets[label.Picture] = picture(label.Picture)
		}
	}
	bullets := func(ls model.TextLevels) {
		for i := range ls {
			bullet(&ls[i].Label.Value)
		}
	}
	for sh := range model.AllShapes(*shapes) {
		for _, p := range shapeParagraphs(sh) {
			for _, r := range p.Runs {
				if r.Link != "" {
					pl.text.Text[r.Link] = l.to(opc.RelHyperlink, r.Link, true)
				}
			}
		}
	}
	for sh := range model.AllShapes(*shapes) {
		if pic := sh.FilledPicture(); pic != nil {
			pl.fills[sh] = picture(pic)
		}
		if sh.Kind == model.PictureShape {
			if sh.Picture != nil {
				pl.pictures[sh] = picture(sh.Picture)
			} else if target := opc.LinkTarget(sh.PictureLink, dir); target != "" {
				pl.pictures[sh] = l.to(opc.RelImage, target, true)
			}
		}
		for _, p := range shapeParagraphs(sh) {
			bullet(p.Label)
		}
		bullets(sh.Levels)
	}
	if m, ok := page.(*model.Master); ok {
		bullets(m.Titles)
		bullets(m.Content)
	}
	for sh := range model.AllShapes(*shapes) {
		switch a := sh.Action; a.Kind {
		case model.NoAction:
		case model.LinkAction, model.ProgramAction:
			rel := dml.ClickRel("", a)
			pl.clicks[sh] = l.to(rel.Type, rel.Target, rel.External)
		case model.SlideAction:
			if i, ok := slides[a.Slide]; ok { // a slide still in the presentation
				pl.clicks[sh] = l.to(relSlide, slideName(i), false)
			} else if slides == nil {
				pl.clicks[sh] = "slide"
			}
		default:
			pl.clicks[sh] = "" // a jump of the slide show
		}
	}
	if pic := background.FilledPicture(); pic != nil {
		pl.background = picture(pic)
	}
	for _, sh := range *shapes {
		if sh.Placeholder != model.NoPlaceholder {
			of := model.Followed(page, sh)
			pl.placed[sh] = of == nil || of.Place() != sh.Place()
		}
	}
	return pl
}

// number gives the shapes that have none a number, from the one after last.
func (pl *pageLinks) number(last int) {
	shapes, _ := pl.page.Drawn()
	for sh := range model.AllShapes(*shapes) {
		if pl.ids[sh] == 0 {
			last++
			pl.ids[sh] = last
		}
	}
}
