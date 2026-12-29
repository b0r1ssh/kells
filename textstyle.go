package kells

import (
	"fmt"

	"github.com/b0r1ssh/kells/internal/model"
)

// TextStyle is the formatting of the text of a placeholder of a master or of a layout
// at one of its levels: it has the setters and getters of paragraph formatting
// (SetAlignment, SetSpacing...), of text formatting (SetFont, SetBold...) and of its
// bullet or its number (SetBullet, SetNumbering...). The paragraphs of that level take
// what they do not set from the style of the placeholder of their layout, then from that
// of its master.
type TextStyle struct {
	paragraphFormatting
	runFormatting
	bulletFormatting
}

// TextStyle returns the style of the text of the placeholder at level, 1 to 9, to
// change it: that of the titles or of the content of the master, for one of a master,
// and for one of a layout what it sets in its place. It fails for a level out of 1 to 9,
// and for a shape that is not a placeholder of a layout or a master.
func (sh *Shape) TextStyle(level int) (*TextStyle, error) {
	levels := sh.textLevels()
	if levels == nil {
		return nil, fmt.Errorf("kells: a %v that is no placeholder of a layout or a master has no text style", sh.Kind())
	}
	if level < 1 || level > model.ListLevels {
		return nil, fmt.Errorf("kells: text level %d out of 1 to %d", level, model.ListLevels)
	}
	_, ofMaster := sh.page.(*model.Master)
	// at returns the level, added when the placeholder has none.
	at := func() *model.TextLevel {
		for len(*levels) < level {
			*levels = append(*levels, model.TextLevel{})
		}
		return &(*levels)[level-1]
	}
	paragraph := func() *model.ParagraphFormat { return &at().Paragraph }
	return &TextStyle{
		paragraphFormatting: paragraphFormatting{format: paragraph},
		runFormatting:       runFormatting{themed: sh.themed, format: func() *model.RunFormat { return &at().Run }},
		bulletFormatting: bulletFormatting{
			place: sh.themed, room: paragraph,
			level: func() int { return level },
			under: func(level int) model.TextLevel {
				if ofMaster {
					return model.TextLevel{}
				}
				return sh.pres.Under(sh.page, sh.model).At(level - 1)
			},
			get: func() (model.ListLevel, bool) { return at().Label.Value, at().Label.Set },
			set: func(l model.ListLevel) { at().Label = model.Some(l) },
		},
	}, nil
}

// textLevels returns the formats of the text of the shape by level, those of its master
// for a title or the content of a master; nil for a shape that is no placeholder of a
// layout or a master.
func (sh *Shape) textLevels() *model.TextLevels {
	if sh.model.Placeholder == model.NoPlaceholder {
		return nil
	}
	switch pg := sh.page.(type) {
	case *model.Layout:
		return &sh.model.Levels
	case *model.Master:
		var levels *model.TextLevels
		switch sh.model.Placeholder {
		case model.TitlePlaceholder:
			levels = &pg.Titles
		case model.ContentPlaceholder:
			levels = &pg.Content
		default:
			return &sh.model.Levels
		}
		*levels, sh.model.Levels = levels.Overlay(sh.model.Levels), nil // which it would hide
		return levels
	}
	return nil
}
