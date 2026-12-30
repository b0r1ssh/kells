package docx

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// paragraph returns a paragraph of text.
func paragraph(text string) *model.Paragraph {
	return &model.Paragraph{Runs: []*model.Run{{Text: text}}}
}

// TestReadSections checks that the last section has the headers and the
// footers of the one before that it does not name, and that the first page
// and the even pages of their own have empty ones when the file has none.
func TestReadSections(t *testing.T) {
	t.Parallel()

	d := &model.Document{Body: []model.Block{paragraph("one"), paragraph("two")}}
	header := func(text string) *model.HeaderFooter {
		return &model.HeaderFooter{Body: []model.Block{paragraph(text)}}
	}
	d.Headers = [model.HeaderKinds]*model.HeaderFooter{model.AllPages: header("all"), model.FirstPage: header("first")}
	d.Footers[model.AllPages] = header("foot")
	of := func(d *model.Document) string {
		var out []string
		d.HeadersFooters(func(kind model.HeaderKind, footer bool, hf *model.HeaderFooter) {
			name := [...]string{model.AllPages: "all", model.FirstPage: "first", model.EvenPages: "even"}[kind]
			if footer {
				name += " foot"
			}
			text := ""
			for _, b := range hf.Body {
				text += b.(*model.Paragraph).Text()
			}
			out = append(out, name+"="+text)
		})
		return strings.Join(out, ", ")
	}

	const document, settings = "word/document.xml", "word/settings.xml"
	refs := func(parts map[string]string) string {
		_, after, _ := strings.Cut(parts[document], "<w:sectPr>")
		refs, _, ok := strings.Cut(after, "<w:pgSz")
		if !ok || strings.Count(refs, "Reference ") != 3 {
			t.Fatalf("section of %q", after)
		}
		return refs
	}
	// A section of the references of the first paragraph, before that of the document.
	section := func(refs string) string { return "<w:p><w:pPr><w:sectPr>" + refs + "</w:sectPr></w:pPr><w:r><w:t>one" }
	const one = "<w:p><w:r><w:t>one"
	first := func(refs string) string {
		i := strings.Index(refs, `w:type="first"`)
		start := strings.LastIndex(refs[:i], "<")
		return refs[start : i+strings.Index(refs[i:], "/>")+2]
	}
	for _, tt := range []struct {
		name   string
		change func(parts map[string]string)
		want   string
	}{
		{"as written", func(map[string]string) {}, "all=all, first=first, all foot=foot"},
		{"those of the section before", func(parts map[string]string) {
			r := refs(parts)
			change(t, parts, document, r, "", one, section(r))
		}, "all=all, first=first, all foot=foot"},
		{"one of the section before replaced", func(parts map[string]string) {
			r := refs(parts)
			change(t, parts, document, r, strings.Replace(first(r), `"first"`, `"default"`, 1), one, section(r))
		}, "all=first, first=first, all foot=foot"},
		{"a first page of its own, without a header", func(parts map[string]string) {
			change(t, parts, document, first(refs(parts)), "")
		}, "all=all, first=, all foot=foot"},
		{"no first page of its own", func(parts map[string]string) {
			change(t, parts, document, "<w:titlePg/>", "")
		}, "all=all, all foot=foot"},
		{"even pages of their own, without headers", func(parts map[string]string) {
			change(t, parts, settings, "</w:settings>", "<w:evenAndOddHeaders/></w:settings>")
		}, "all=all, first=first, even=, all foot=foot"},
		{"no header at all", func(parts map[string]string) {
			change(t, parts, document, refs(parts), "")
		}, ""},
	} {
		parts := partsOf(t, d)
		tt.change(parts)
		if got := of(documentOf(t, parts)); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}

// TestSectionBreaks checks what the sections start on: the first where the
// text does, the others where their type says, a new page for none.
func TestSectionBreaks(t *testing.T) {
	t.Parallel()

	para := func(text, properties string) string {
		return "<w:p><w:pPr>" + properties + "</w:pPr><w:r><w:t>" + text + "</w:t></w:r></w:p>"
	}
	end := func(typ string) string {
		if typ != "" {
			typ = `<w:type w:val="` + typ + `"/>`
		}
		return "<w:sectPr>" + typ + `<w:pgSz w:w="11906" w:h="16838"/></w:sectPr>`
	}
	const table = `<w:tbl><w:tblGrid><w:gridCol w:w="100"/></w:tblGrid><w:tr><w:tc><w:p><w:r><w:t>cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>`
	box := `<w:r><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" ` +
		`xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><mc:Choice Requires="wps"><w:drawing>` +
		`<wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wp:extent cx="9525" cy="9525"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData><wps:wsp><wps:txbx><w:txbxContent>` +
		para("box", "") + `</w:txbxContent></wps:txbx></wps:wsp></a:graphicData></a:graphic></wp:inline></w:drawing></mc:Choice></mc:AlternateContent></w:r>`
	body := para("one", "") + strings.Replace(para("end of 1", end("nextPage")), "</w:p>", box+"</w:p>", 1) +
		para("two", "") + para("end of 2", end("continuous")) +
		para("alone", end("")) +
		para("four", "") + para("end of 4", end("nextColumn")) +
		table + para("end of 5", end("evenPage")) +
		para("six", "")
	parts := partsOf(t, &model.Document{Body: []model.Block{paragraph("one")}})
	change(t, parts, "word/document.xml", "<w:pgSz", `<w:type w:val="oddPage"/><w:pgSz`, "<w:p><w:r><w:t>one</w:t></w:r></w:p>", body)
	var got []string
	starts := [...]string{model.NoBreak: "", model.PageBreak: "page:", model.ColumnBreak: "column:"}
	for _, b := range documentOf(t, parts).Body {
		switch b := b.(type) {
		case *model.Paragraph:
			got = append(got, starts[b.Format.BreakBefore.Value]+b.Text())
		case *model.Table:
			if b.StartsPage() {
				got = append(got, "page:table")
			} else {
				got = append(got, "table")
			}
		}
	}
	want := "one|end of 1|two|end of 2|page:alone|column:four|end of 4|page:table|end of 5|page:six"
	if got := strings.Join(got, "|"); got != want {
		t.Errorf("blocks %s\nwant   %s", got, want)
	}
}

// TestReadFields checks the text and the links of complex and simple
// fields: a HYPERLINK links its result, and a field of kells stands for its
// own.
func TestReadFields(t *testing.T) {
	t.Parallel()

	const (
		begin, separate = `<w:r><w:fldChar w:fldCharType="begin"/></w:r>`, `<w:r><w:fldChar w:fldCharType="separate"/></w:r>`
		end             = `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
	)
	run := func(content string) string { return "<w:r>" + content + "</w:r>" }
	text := func(s string) string { return run(`<w:t xml:space="preserve">` + s + `</w:t>`) }
	code := func(s string) string { return run(`<w:instrText xml:space="preserve">` + s + `</w:instrText>`) }
	for _, tt := range []struct {
		name, runs, want string
	}{
		{"a link", text("see ") + begin + code(` HYPERLINK "https://exam`) + code(`ple.com" `) + separate + text("this") + end + text("."),
			"see |this→https://example.com|."},
		{"a link inside the file", begin + code(`HYPERLINK  \l "part"`) + separate + text("part") + end, "part→#part"},
		{"one run", `<w:r><w:fldChar w:fldCharType="begin"/><w:instrText>HYPERLINK "a.docx"</w:instrText><w:fldChar w:fldCharType="separate"/>` +
			`<w:t>a</w:t><w:tab/><w:fldChar w:fldCharType="end"/><w:t>b</w:t></w:r>`, "a\t→a.docx|b"},
		{"an entry of a table of contents", begin + code(`TOC \o "1-3" \h`) + separate + begin + code(`HYPERLINK \l "_Toc1"`) + separate + text("Title") +
			run("<w:tab/>") + begin + code("PAGEREF _Toc1") + separate + text("7") + end + end + end,
			"Title→#_Toc1|\t→#_Toc1|7→#_Toc1"},
		{"a field of kells", text("page ") + begin + code(" PAGE ") + separate + text("3") + end, "page |<1>"},
		{"one without a result, in a link", begin + code(`HYPERLINK "b.docx"`) + separate + begin + code("NUMPAGES") + end + end, "<2>→b.docx"},
		{"one in an instruction", begin + code("IF ") + begin + code("PAGE") + separate + text("3") + end + code(` = 1 "a" "b"`) + separate + text("b") + end, "b"},
		{"simple fields", `<w:fldSimple w:instr=" HYPERLINK &quot;c.docx&quot; ">` + text("c") + `</w:fldSimple><w:fldSimple w:instr="PAGE">` + text("3") +
			`</w:fldSimple><w:fldSimple w:instr="DATE">` + text("today") + `</w:fldSimple>`, "c→c.docx|<1>|today"},
	} {
		parts := partsOf(t, &model.Document{Body: []model.Block{paragraph("one")}})
		change(t, parts, "word/document.xml", "<w:r><w:t>one</w:t></w:r>", tt.runs)
		var got []string
		for _, r := range documentOf(t, parts).Body[0].(*model.Paragraph).Runs {
			s := r.Text
			if r.Field != model.NoField {
				s = "<" + string(rune('0'+r.Field)) + ">"
			}
			if r.Link != "" {
				s += "→" + r.Link
			}
			got = append(got, s)
		}
		if got := strings.Join(got, "|"); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestReadLinkedDrawings checks that a drawing in a hyperlink opens it, unless
// a click on it opens something else.
func TestReadLinkedDrawings(t *testing.T) {
	t.Parallel()

	picture := func(alt, target string) *model.Run {
		sh := &model.Shape{Kind: model.PictureShape, Frame: model.Rect{Width: 9525, Height: 9525}, Picture: seedPicture(), Alt: alt}
		sh.LinkTo(target)
		return &model.Run{Shape: sh}
	}
	parts := partsOf(t, &model.Document{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{
		{Text: "one"}, picture("a", ""), picture("b", "https://example.com/own"), {Text: "two"},
	}}}})
	change(t, parts, "word/document.xml", "<w:r><w:t>one</w:t></w:r>", `<w:hyperlink w:anchor="there">`, "<w:r><w:t>two</w:t></w:r>", "</w:hyperlink>")
	runs := documentOf(t, parts).Body[0].(*model.Paragraph).Runs
	got := make([]string, 0, len(runs))
	for _, r := range runs {
		got = append(got, r.Shape.Alt+"→"+r.Shape.Action.Target)
	}
	if want := "a→#there, b→https://example.com/own"; strings.Join(got, ", ") != want {
		t.Errorf("pictures %v, want %s", got, want)
	}
}
