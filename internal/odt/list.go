package odt

import (
	"strconv"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// lists names the list styles of the lists of the body, or of the headers
// and footers, of a document, L1, L2... or ML1...; the pictures of their
// bullets are named in shared.
type lists struct {
	order []*model.List
	names map[*model.List]string
	pics  *odf.Pictures
}

// listsOf names the lists of the paragraphs of blocks, and with all those
// of d, used or not, with prefix before their names.
func listsOf(d *model.Document, blocks []model.Block, all bool, prefix string, sh *shared) *lists {
	ls := &lists{names: map[*model.List]string{}, pics: &sh.bullets}
	add := func(l *model.List) {
		if ls.names[l] != "" {
			return
		}
		ls.order = append(ls.order, l)
		ls.names[l] = prefix + "L" + strconv.Itoa(len(ls.order))
		for _, lv := range l.Levels {
			if lv.Picture != nil {
				ls.pics.Name(lv.Picture)
			}
		}
	}
	if all {
		for _, l := range d.Lists {
			add(l)
		}
	}
	model.BlockParagraphs(blocks, func(p *model.Paragraph) {
		if p.List != nil {
			add(p.List)
		}
	})
	return ls
}

// name returns the name of the list style of l.
func (ls *lists) name(l *model.List) string { return ls.names[l] }

// write writes the list styles.
func (ls *lists) write(x *xmlx.Writer) {
	for _, l := range ls.order {
		odf.WriteListStyle(x, ls.names[l], l, ls.pics, true)
	}
}
