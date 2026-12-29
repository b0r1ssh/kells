package model

// TextLevels are the formats of a text by the level of its paragraphs, from 0:
// what those of a placeholder take where they set none. A level past the last
// sets nothing.
type TextLevels []TextLevel

// TextLevel is the format of the paragraphs of a level.
type TextLevel struct {
	Paragraph ParagraphFormat
	Run       RunFormat
	// Label is the bullet or the number before them, NoLabel for none, the
	// indents of Paragraph in place of its own.
	Label Opt[ListLevel]
}

// At returns level i of ls, one that sets nothing past the last.
func (ls TextLevels) At(i int) TextLevel {
	if i < len(ls) {
		return ls[i]
	}
	return TextLevel{}
}

// Overlay returns l with what top sets in place of what l sets.
func (l TextLevel) Overlay(top TextLevel) TextLevel {
	return TextLevel{Paragraph: l.Paragraph.Overlay(top.Paragraph), Run: l.Run.Overlay(top.Run), Label: over(l.Label, top.Label)}
}

// Minus returns l without what base sets alike.
func (l TextLevel) Minus(base TextLevel) TextLevel {
	return TextLevel{Paragraph: l.Paragraph.Minus(base.Paragraph), Run: l.Run.Minus(base.Run), Label: minus(l.Label, base.Label)}
}

// plainText is the format of text that nothing gives another, but for its font, its size and
// its color.
var plainText = TextLevel{
	Label: Some(ListLevel{Style: NoLabel}),
	Paragraph: ParagraphFormat{
		Align: Some(AlignLeft), IndentLeft: Some[int64](0), IndentRight: Some[int64](0), FirstLine: Some[int64](0),
		SpaceBefore: Some[int64](0), SpaceAfter: Some[int64](0), LineSpacing: Some(LineSpacing{Multiple: 1}), RightToLeft: Some(false),
	},
	Run: RunFormat{
		Bold: Some(false), Italic: Some(false), Strike: Some(false), Caps: Some(false), SmallCaps: Some(false),
		Underline: Some(UnderlineNone), VertAlign: Some(Baseline), LetterSpacing: Some[int64](0),
	},
}

// Whole returns l with what text shows where l sets nothing: but for its font, its size and
// its color.
func (l TextLevel) Whole() TextLevel { return plainText.Overlay(l) }

// Beyond returns what text of format l shows that text of format under does not, to set it.
func (l TextLevel) Beyond(under TextLevel) TextLevel { return l.Whole().Minus(under.Whole()) }

// Overlay returns ls with what top sets in place of what ls sets.
func (ls TextLevels) Overlay(top TextLevels) TextLevels {
	if len(top) == 0 {
		return ls
	}
	all := make(TextLevels, max(len(ls), len(top)))
	for i := range all {
		all[i] = ls.At(i).Overlay(top.At(i))
	}
	return all
}

// Minus returns ls without what base sets alike, the last levels that set
// nothing left out: nil when none sets anything.
func (ls TextLevels) Minus(base TextLevels) TextLevels {
	own := make(TextLevels, len(ls))
	for i := range own {
		own[i] = ls[i].Minus(base.At(i))
	}
	return own.Trim()
}

// Trim returns ls without its last levels that set nothing, nil when none sets
// anything.
func (ls TextLevels) Trim() TextLevels {
	for len(ls) > 0 && ls[len(ls)-1] == (TextLevel{}) {
		ls = ls[:len(ls)-1]
	}
	if len(ls) == 0 {
		return nil
	}
	return ls
}
