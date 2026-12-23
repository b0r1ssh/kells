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

// styleIDs gives each style of d its w:styleId, by its name in lower case:
// those of the styles Word builds in, the name of the others without what
// is not a letter nor a digit, made unique.
func styleIDs(d *model.Document) map[string]string {
	ids := map[string]string{}
	taken := map[string]bool{strings.ToLower(defaultFont): true}
	for _, s := range d.Styles {
		id := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, s.Name)
		if id == "" {
			id = "Style"
		}
		base := id
		for n := 1; taken[strings.ToLower(id)]; n++ {
			id = base + strconv.Itoa(n)
		}
		taken[strings.ToLower(id)] = true
		ids[strings.ToLower(s.Name)] = id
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
// styles of d, Normal the default one.
func writeStyles(x *xmlx.Writer, d *model.Document, ids map[string]string) {
	kept := fragmentsOf(d)
	x.Start("w:styles")
	x.Attr("xmlns:w", nsW)
	x.RawAttrs(string(kept[stylesPrefix+opc.NamespacesKey]))
	x.Start("w:docDefaults")
	x.Start("w:rPrDefault")
	writeRunFormat(x, "", d.DefaultRun)
	x.End()
	x.Start("w:pPrDefault")
	writeParagraphFormat(x, "", d.DefaultParagraph, 0, numPr{})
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
		x.Attr("w:styleId", ids[strings.ToLower(s.Name)])
		val(x, "w:name", wordName(s))
		if id := ids[strings.ToLower(s.BasedOn)]; s.BasedOn != "" && id != "" {
			val(x, "w:basedOn", id)
		}
		if id := ids[strings.ToLower(s.Next)]; s.Next != "" && id != "" {
			val(x, "w:next", id)
		}
		x.Start("w:qFormat")
		x.End()
		if s.Kind == model.ParagraphStyle {
			writeParagraphFormat(x, "", s.Paragraph, s.Outline, numPr{})
		}
		writeRunFormat(x, "", s.Run)
		x.End()
	}
	x.End()
}
