package docx

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	stylesName = "word/styles.xml"
	typeStyles = "application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"

	// defaultFont is the default character style Word expects, which sets
	// nothing.
	defaultFont = "DefaultParagraphFont"
)

// styleIDs are the w:styleId of the styles of a document by their names in
// lower case: those of its paragraph and character styles, and those of
// its table styles.
type styleIDs struct{ text, tables map[string]string }

// idsOf gives each style of d its w:styleId: those of the styles Word builds
// in, the name of the others without what is not a letter nor a digit, made
// unique.
func idsOf(d *model.Document) styleIDs {
	taken := map[string]bool{strings.ToLower(defaultFont): true, strings.ToLower(normalTableID): true}
	add := func(ids map[string]string, name string) {
		id := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, name)
		if id == "" {
			id = "Style"
		}
		base := id
		for n := 1; taken[strings.ToLower(id)]; n++ {
			id = base + strconv.Itoa(n)
		}
		taken[strings.ToLower(id)] = true
		ids[strings.ToLower(name)] = id
	}
	ids := styleIDs{text: map[string]string{}, tables: map[string]string{}}
	for _, s := range d.Styles {
		add(ids.text, s.Name)
	}
	for _, s := range d.TableStyles {
		add(ids.tables, s.Name)
	}
	return ids
}

// wordName returns the name Word gives the style called name: Word knows
// its built-in headings by "heading 1" to "heading 9".
func wordName(s *model.Style) string {
	for level := 1; level <= 9; level++ {
		if s.Name == model.HeadingStyle(level) {
			return "heading " + strconv.Itoa(level)
		}
	}
	return s.Name
}

// writeStyles writes styles.xml: the defaults of d, the latent styles kept
// of those read, the default character style Word expects, then the
// styles of d, Normal the default one, and those of its tables after the
// one Word bases them on.
func writeStyles(x *xmlx.Writer, d *model.Document, ids styleIDs) {
	kept := fragmentsOf(d)
	x.Start("w:styles")
	x.Attr("xmlns:w", nsW)
	x.RawAttrs(string(kept[stylesPrefix+opc.NamespacesKey]))
	x.Start("w:docDefaults")
	x.Start("w:rPrDefault")
	writeRunFormat(x, "", d.DefaultRun)
	x.End()
	x.Start("w:pPrDefault")
	writeParagraphFormat(x, paragraphFormat{format: d.DefaultParagraph})
	x.End()
	x.End()
	x.Raw(string(kept[stylesPrefix+"latentStyles"]))
	x.Raw(`<w:style w:type="character" w:default="1" w:styleId="` + defaultFont + `"><w:name w:val="Default Paragraph Font"/>` +
		`<w:uiPriority w:val="1"/><w:semiHidden/><w:unhideWhenUsed/></w:style>`)
	for _, s := range d.Styles {
		x.Start("w:style")
		if s.Kind == model.CharacterStyle {
			x.Attr("w:type", "character")
		} else {
			x.Attr("w:type", "paragraph")
		}
		if s.Name == model.NormalStyle {
			x.Attr("w:default", "1")
		}
		x.Attr("w:styleId", ids.text[strings.ToLower(s.Name)])
		val(x, "w:name", wordName(s))
		if id := ids.text[strings.ToLower(s.BasedOn)]; s.BasedOn != "" && id != "" {
			val(x, "w:basedOn", id)
		}
		if id := ids.text[strings.ToLower(s.Next)]; s.Next != "" && id != "" {
			val(x, "w:next", id)
		}
		x.Start("w:qFormat")
		x.End()
		if s.Kind == model.ParagraphStyle {
			writeParagraphFormat(x, paragraphFormat{format: s.Paragraph, outline: s.Outline})
		}
		writeRunFormat(x, "", s.Run)
		x.End()
	}
	if len(d.TableStyles) > 0 {
		x.Raw(normalTable)
	}
	for _, s := range d.TableStyles {
		writeTableStyle(x, s, ids)
	}
	x.End()
}
