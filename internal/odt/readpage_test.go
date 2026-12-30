package odt

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// fileOf returns the document of an odt file of the named styles styles, the
// master pages masters, of the page layouts A4 and A5, the automatic styles
// auto and the text body.
func fileOf(t *testing.T, styles, masters, auto, body string) *model.Document {
	t.Helper()
	ns := ` xmlns:office="` + odf.NSOffice + `" xmlns:style="` + odf.NSStyle + `" xmlns:text="` + odf.NSText + `" xmlns:table="` + odf.NSTable +
		`" xmlns:fo="` + odf.NSFO + `" xmlns:draw="` + odf.NSDraw + `" xmlns:svg="` + odf.NSSVG + `" xmlns:xlink="` + odf.NSXLink + `">`
	layout := func(name, width, color string) string {
		return `<style:page-layout style:name="` + name + `"><style:page-layout-properties fo:page-width="` + width + `" fo:background-color="` + color + `"/></style:page-layout>`
	}
	return documentOf(t, map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.text",
		"styles.xml": "<office:document-styles" + ns + "<office:styles>" + styles + "</office:styles><office:automatic-styles>" +
			layout("A4", "21cm", "transparent") + layout("A5", "14.8cm", "#000000") + "</office:automatic-styles><office:master-styles>" + masters +
			"</office:master-styles></office:document-styles>",
		"content.xml": "<office:document-content" + ns + "<office:automatic-styles>" + auto + "</office:automatic-styles><office:body><office:text>" + body +
			"</office:text></office:body></office:document-content>",
	})
}

// outline returns the blocks of d, one a line: the paragraphs with what they
// start on, their lists, their indents and the kinds of their drawings.
func outline(d *model.Document) string {
	var b strings.Builder
	for _, block := range d.Body {
		p, ok := block.(*model.Paragraph)
		if !ok {
			if block.(*model.Table).StartsPage() {
				b.WriteString("page: ")
			}
			b.WriteString("table\n")
			continue
		}
		if p.Format.BreakBefore.Value == model.PageBreak {
			b.WriteString("page: ")
		}
		if p.List != nil {
			fmt.Fprintf(&b, "%s%d ", strings.Repeat("- ", p.ListLevel+1), p.Restart)
		} else if p.Format.IndentLeft.Set {
			fmt.Fprintf(&b, "%d mm, %d: ", p.Format.IndentLeft.Value/model.Millimeter, p.Format.FirstLine.Value)
		}
		for _, r := range p.Runs {
			if r.Shape != nil {
				b.WriteString("[" + r.Shape.Alt + "]")
			}
		}
		b.WriteString(p.Text() + "\n")
	}
	return b.String()
}

// TestReadMasterPages checks the page of a document: that of the last master
// page its text starts, with the headers of the first page and of the even
// ones that follow from the page after each.
func TestReadMasterPages(t *testing.T) {
	t.Parallel()

	page := func(name, layout, next, content string) string {
		if next != "" {
			next = ` style:next-style-name="` + next + `"`
		}
		return `<style:master-page style:name="` + name + `" style:page-layout-name="` + layout + `"` + next + `>` + content + `</style:master-page>`
	}
	header := func(text string) string {
		return `<style:header><text:list><text:list-item><text:p>` + text + `</text:p></text:list-item></text:list></style:header>`
	}
	masters := page("Other", "A5", "", header("other")) +
		page("Standard", "A4", "", header("standard")+`<style:footer><text:p>foot</text:p></style:footer>`) +
		page("First", "A5", "Standard", header("first")) +
		page("Cover", "A5", "Standard", "") +
		page("Right", "A4", "Left", header("right")) +
		page("Left", "A4", "Right", header("left"))
	starts := func(style, master string) string {
		return `<style:style style:name="` + style + `" style:family="paragraph" style:parent-style-name="Standard" style:master-page-name="` + master + `"/>`
	}
	p := func(style, text string) string {
		return `<text:p text:style-name="` + style + `">` + text + `</text:p>`
	}
	for _, tt := range []struct {
		name, masters, auto, body, want, outline string
	}{
		{"none named", masters, "", p("P0", "a"), "210 mm: all=standard, all foot=foot", "a\n"},
		{"no Standard", page("Other", "A5", "", header("other")), "", p("P0", "a"), "148 mm: all=other", "a\n"},
		{"no master page", "", starts("P1", "Gone"), p("P1", "a"), "0 mm: ", "a\n"},
		{"first page", masters, starts("P1", "First"), p("P1", "a") + p("P0", "b"), "210 mm: all=standard, first=first, all foot=foot", "a\nb\n"},
		{"first page without headers", masters, starts("P1", "Cover"), p("P1", "a"), "210 mm: all=standard, first=, all foot=foot", "a\n"},
		{"odd and even pages", masters, starts("P1", "Right"), p("P1", "a"), "210 mm: all=right, even=left", "a\n"},
		{"the last one", masters, starts("P1", "First") + starts("P2", "Other"), p("P1", "a") + p("P2", "b"), "148 mm: all=other", "a\npage: b\n"},
		{"of a parent style", masters, starts("Chapter", "Other") + `<style:style style:name="P1" style:family="paragraph" style:parent-style-name="Chapter"/>` +
			`<style:style style:name="P2" style:family="paragraph" style:parent-style-name="Chapter" style:master-page-name=""/>`,
			p("P2", "a") + p("P1", "b") + p("P2", "c"), "148 mm: all=other", "a\npage: b\nc\n"},
		{"of a table", masters, `<style:style style:name="T1" style:family="table" style:master-page-name="Other"/>`,
			p("P0", "a") + `<table:table table:style-name="T1"><table:table-column/><table:table-row><table:table-cell>` + p("P0", "cell") +
				`</table:table-cell></table:table-row></table:table>`, "148 mm: all=other", "a\npage: table\n"},
		{"of a cell, which starts no page", masters, starts("P1", "Other"),
			`<table:table><table:table-column/><table:table-row><table:table-cell>` + p("P1", "cell") + `</table:table-cell></table:table-row></table:table>`,
			"210 mm: all=standard, all foot=foot", "table\n"},
	} {
		d := fileOf(t, "", tt.masters, tt.auto, tt.body)
		var got []string
		d.HeadersFooters(func(kind model.HeaderKind, footer bool, hf *model.HeaderFooter) {
			name := [...]string{model.AllPages: "all", model.FirstPage: "first", model.EvenPages: "even"}[kind]
			if footer {
				name += " foot"
			}
			text := ""
			for _, b := range hf.Body {
				text += b.(*model.Paragraph).Text()
			}
			got = append(got, name+"="+text)
		})
		if got := fmt.Sprintf("%d mm: %s", (d.Page.Width+model.Millimeter/2)/model.Millimeter, strings.Join(got, ", ")); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
		if got := outline(d); got != tt.outline {
			t.Errorf("%s: blocks\n%swant\n%s", tt.name, got, tt.outline)
		}
		lists := 0
		d.HeadersFooters(func(_ model.HeaderKind, footer bool, hf *model.HeaderFooter) {
			if !footer && len(hf.Body) > 0 {
				lists++
			}
		})
		if len(d.Lists) != lists {
			t.Errorf("%s: %d lists, want the %d of its headers", tt.name, len(d.Lists), lists)
		}
	}
}

// TestReadPageDrawings checks that the drawings anchored to pages, which are
// out of the paragraphs, go to those of their pages, and those of a text box
// to its own.
func TestReadPageDrawings(t *testing.T) {
	t.Parallel()

	frame := func(alt, page, content string) string {
		return `<draw:frame text:anchor-type="page"` + page + ` svg:x="1cm" svg:y="2cm" svg:width="3cm" svg:height="1cm"><draw:text-box>` + content +
			`</draw:text-box><svg:desc>` + alt + `</svg:desc></draw:frame>`
	}
	on := func(n string) string { return ` text:anchor-page-number="` + n + `"` }
	const (
		breaks = `<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:break-before="page"/></style:style>`
		table  = `<table:table><table:table-column/><table:table-row><table:table-cell><text:p>cell</text:p></table:table-cell></table:table-row></table:table>`
		two    = `<text:p>one</text:p><text:p>two</text:p><text:p text:style-name="P1">three</text:p>`
	)
	for _, tt := range []struct{ name, body, want string }{
		{"first page", frame("a", on("1"), "") + frame("b", "", "") + two, "[a][b]one\ntwo\npage: three\n"},
		{"second page", frame("a", on("2"), "") + two, "one\ntwo\npage: [a]three\n"},
		{"a page no break starts", frame("a", on("9"), "") + two, "one\ntwo\npage: [a]three\n"},
		{"after a table", frame("a", on("1"), "") + table + two, "table\n[a]one\ntwo\npage: three\n"},
		{"no paragraph", frame("a", on("1"), "") + table, "table\n[a]\n"},
		{"in a link", `<draw:a xlink:href="https://example.com">` + frame("a", on("1"), "") + `</draw:a>` + two, "[a]one\ntwo\npage: three\n"},
	} {
		if got := outline(fileOf(t, "", "", breaks, tt.body)); got != tt.want {
			t.Errorf("%s:\n%swant\n%s", tt.name, got, tt.want)
		}
	}

	d := fileOf(t, "", "", "", frame("a", on("1"), frame("b", "", "")+`<text:p>in the box</text:p>`)+two)
	a := d.Body[0].(*model.Paragraph).Runs[0].Shape
	if a.Across.From != model.FromPage || a.Down.From != model.FromPage || a.Frame.X != 10*model.Millimeter || a.Frame.Y != 20*model.Millimeter {
		t.Errorf("the box stands at %+v, from %+v and %+v", a.Frame, a.Across, a.Down)
	}
	if len(a.Paragraphs) != 1 || len(a.Paragraphs[0].Runs) != 2 || a.Paragraphs[0].Runs[0].Shape == nil || a.Paragraphs[0].Runs[0].Shape.Alt != "b" {
		t.Errorf("the box holds %+v", a.Paragraphs)
	}
}

// TestReadGrowingFrames checks the text boxes that state the least height they
// take, as Writer does those that grow with their text.
func TestReadGrowingFrames(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		frame, box string
		height     int64
		fit        model.AutoFit
	}{
		{"", ` fo:min-height="2cm"`, 20, model.GrowShape},
		{` svg:height="1cm"`, ` fo:min-height="2cm"`, 10, model.NoAutoFit},
		{"", ` fo:min-height="20%"`, 0, model.NoAutoFit},
	} {
		d := fileOf(t, "", "", "", `<text:p><draw:frame svg:width="3cm"`+tt.frame+`><draw:text-box`+tt.box+`><text:p>text</text:p></draw:text-box></draw:frame></text:p>`)
		sh := d.Body[0].(*model.Paragraph).Runs[0].Shape
		if sh.Frame.Height != tt.height*model.Millimeter || sh.Text.AutoFit != tt.fit {
			t.Errorf("%s of%s: %d high, fit %d", tt.frame, tt.box, sh.Frame.Height, sh.Text.AutoFit)
		}
	}
}

// TestReadListItems checks that the first paragraph of an item alone has its
// label, those after it standing at its indent, and that a list header has none.
func TestReadListItems(t *testing.T) {
	t.Parallel()

	const (
		level = `<text:list-level-style-number text:level="%d" style:num-format="1"><style:list-level-properties><style:list-level-label-alignment fo:margin-left="%dcm" fo:text-indent="-1cm"/></style:list-level-properties></text:list-level-style-number>`
		auto  = `<style:style style:name="P1" style:family="paragraph"><style:paragraph-properties fo:margin-left="5cm" fo:text-indent="0cm"/></style:style>`
		p     = `<text:p>%s</text:p>`
	)
	style := `<text:list-style style:name="L1">` + fmt.Sprintf(level, 1, 1) + fmt.Sprintf(level, 2, 2) + `</text:list-style>`
	body := `<text:list text:style-name="L1"><text:list-header><text:p>header</text:p></text:list-header>` +
		`<text:list-item text:start-value="4"><text:p>one</text:p><text:p>more</text:p><text:p text:style-name="P1">own indent</text:p>` +
		`<text:list><text:list-item><text:p>deeper</text:p><text:p>more</text:p></text:list-item></text:list><text:p>after</text:p></text:list-item>` +
		`<text:list-item><text:list><text:list-item><text:p>deeper alone</text:p></text:list-item></text:list><text:p>no label</text:p></text:list-item>` +
		`<text:list-item><text:p>last</text:p></text:list-item></text:list>`
	want := "10 mm, 0: header\n- 4 one\n10 mm, 0: more\n50 mm, 0: own indent\n- - 0 deeper\n20 mm, 0: more\n10 mm, 0: after\n- - 0 deeper alone\n10 mm, 0: no label\n- 0 last\n"
	d := fileOf(t, "", "", auto+style, body)
	if got := outline(d); got != want {
		t.Errorf("items\n%swant\n%s", got, want)
	}
	if len(d.Lists) != 1 {
		t.Errorf("%d lists", len(d.Lists))
	}
}

// TestReadHeadingNumbers checks the numbers the outline of a file gives its
// headings, on the levels that have one.
func TestReadHeadingNumbers(t *testing.T) {
	t.Parallel()

	const styles = `<text:outline-style style:name="Outline"><text:outline-level-style text:level="1" style:num-format="I" style:num-suffix="."/>` +
		`<text:outline-level-style text:level="2" style:num-format="1" text:display-levels="2" text:start-value="3"/><text:outline-level-style text:level="3" style:num-format=""/></text:outline-style>`
	body := `<text:h text:outline-level="1">one</text:h><text:h text:outline-level="2">two</text:h><text:h text:outline-level="3">three</text:h>` +
		`<text:h text:outline-level="1" text:is-list-header="true">four</text:h><text:h>five</text:h><text:p>text</text:p>` +
		`<text:h text:outline-level="2" text:restart-numbering="true">six</text:h><text:h text:outline-level="1" text:restart-numbering="true" text:start-value="7">seven</text:h>` +
		`<text:h text:outline-level="12">eight</text:h>`
	d := fileOf(t, styles, "", "", body)
	if got, want := outline(d), "- 0 one\n- - 0 two\nthree\nfour\n- 0 five\ntext\n- - 3 six\n- 7 seven\neight\n"; got != want {
		t.Errorf("headings\n%swant\n%s", got, want)
	}
	if len(d.Lists) != 1 || d.Lists[0].Levels[0].Style != model.NumUpperRoman || d.Lists[0].Levels[0].Text != "%1." || d.Lists[0].Levels[1].Text != "%1.%2" {
		t.Errorf("lists %+v", d.Lists)
	}
	if d := fileOf(t, "", "", "", body); len(d.Lists) != 0 {
		t.Errorf("%d lists without an outline", len(d.Lists))
	}
}

// TestReadNestedStyles checks the format of text in elements of a character
// style, one inside another, as a link holds some: the inner style wins, and
// what the outer ones alone set is that of the text itself.
func TestReadNestedStyles(t *testing.T) {
	t.Parallel()

	const styles = `<style:style style:name="Base" style:family="text"><style:text-properties fo:color="#0000ff" fo:font-style="italic"/></style:style>` +
		`<style:style style:name="Internet_20_link" style:display-name="Internet link" style:family="text" style:parent-style-name="Base"><style:text-properties style:text-underline-style="solid"/></style:style>` +
		`<style:style style:name="Red" style:family="text"><style:text-properties fo:color="#ff0000" fo:font-size="10pt"/></style:style>`
	const auto = `<style:style style:name="P1" style:family="paragraph"><style:text-properties fo:font-size="20pt" fo:font-weight="bold"/></style:style>` +
		`<style:style style:name="T1" style:family="text" style:parent-style-name="Red"><style:text-properties fo:font-weight="normal"/></style:style>` +
		`<style:style style:name="T2" style:family="text"><style:text-properties fo:font-size="8pt"/></style:style>`
	d := fileOf(t, styles, "", auto, `<text:p text:style-name="P1">a<text:a xlink:href="https://example.com" text:style-name="Internet_20_link">b`+
		`<text:span text:style-name="T1">c</text:span><text:span text:style-name="T2">d</text:span></text:a><text:span text:style-name="Red">e</text:span></text:p>`)
	size := func(points int64) model.Opt[int64] { return model.Some(points * model.Point) }
	yes, no := model.Some(true), model.Some(false)
	want := []model.Run{
		{Text: "a", Format: model.RunFormat{Size: size(20), Bold: yes}},
		{Text: "b", Style: "Internet link", Link: "https://example.com", Format: model.RunFormat{Size: size(20), Bold: yes}},
		{Text: "c", Style: "Red", Link: "https://example.com", Format: model.RunFormat{Bold: no, Italic: yes, Underline: model.Some(model.UnderlineSingle)}},
		{Text: "d", Style: "Internet link", Link: "https://example.com", Format: model.RunFormat{Size: size(8), Bold: yes}},
		{Text: "e", Style: "Red", Format: model.RunFormat{Bold: yes}},
	}
	runs := d.Body[0].(*model.Paragraph).Runs
	if len(runs) != len(want) {
		t.Fatalf("%d runs", len(runs))
	}
	for i, r := range runs {
		if *r != want[i] {
			t.Errorf("run\n%+v\nwant\n%+v", *r, want[i])
		}
	}
}

// TestTableOnNewPage checks that a table starts on a new page by its style,
// which has the break of its first cell when written, and gives it to that
// cell when read: that of the cell alone does nothing in LibreOffice.
func TestTableOnNewPage(t *testing.T) {
	t.Parallel()

	const (
		styles = `<style:style style:name="Table1" style:family="table"><style:table-properties fo:break-before="page"/></style:style>`
		table  = `<table:table table:style-name="Table1"><table:table-column/><table:table-row><table:table-cell>%s</table:table-cell></table:table-row></table:table>`
		frame  = `<draw:frame text:anchor-type="page" text:anchor-page-number="2" svg:width="3cm" svg:height="1cm"><draw:text-box/><svg:desc>a</svg:desc></draw:frame>`
	)
	d := fileOf(t, "", "", styles, frame+`<text:p>one</text:p>`+fmt.Sprintf(table, "<text:p/>")+`<text:p>two</text:p><text:p>three</text:p>`)
	if got, want := outline(d), "one\npage: table\n[a]two\nthree\n"; got != want {
		t.Errorf("read as\n%swant\n%s", got, want)
	}
	d = fileOf(t, "", "", strings.Replace(styles, `"page"`, `"column"`, 1), `<text:p>one</text:p>`+fmt.Sprintf(table, "<text:p/>"))
	if p, ok := d.Body[1].(*model.Paragraph); !ok || p.Format.BreakBefore.Value != model.ColumnBreak || len(d.Body) != 3 || d.Body[2].(*model.Table).StartsPage() {
		t.Errorf("a table in a new column read as %+v", d.Body[1:])
	}
	inBox := fileOf(t, "", "", styles, `<text:p><draw:frame svg:width="3cm" svg:height="1cm"><draw:text-box>`+fmt.Sprintf(table, "<text:p>cell</text:p>")+`</draw:text-box></draw:frame></text:p>`)
	if p := inBox.Body[0].(*model.Paragraph).Runs[0].Shape.Paragraphs[0]; p.Text() != "cell" || p.Format.BreakBefore.Set {
		t.Errorf("a table in a text box starts %+v", p)
	}

	paragraph := func(text string, b model.Break) *model.Paragraph {
		return &model.Paragraph{Format: model.ParagraphFormat{BreakBefore: model.Some(b)}, Runs: []*model.Run{{Text: text}}}
	}
	of := func(cells ...*model.Paragraph) *model.Table {
		tb := &model.Table{}
		for _, p := range cells {
			tb.Cells = append(tb.Cells, []model.TableCell{{Paragraphs: []*model.Paragraph{p}}})
		}
		return tb
	}
	d = &model.Document{Body: []model.Block{of(paragraph("page", model.PageBreak)), of(paragraph("none", model.NoBreak), paragraph("second row", model.PageBreak))}}
	parts := partsOf(t, d)
	back := documentOf(t, parts).Body
	for i, want := range []bool{true, false} {
		_, style, _ := strings.Cut(parts["content.xml"], fmt.Sprintf(`<style:style style:name="Table%d" style:family="table"><style:table-properties `, i+1))
		style, _, _ = strings.Cut(style, "/>")
		if strings.Contains(style, ` fo:break-before="page"`) != want {
			t.Errorf("table %d of %s", i+1, style)
		}
		if got := back[i].(*model.Table).StartsPage(); got != want {
			t.Errorf("table %d read back starts a page: %t", i+1, got)
		}
	}
}

// TestReadColumnWidths checks the widths of the columns of the tables of a
// text 16 cm wide: the lengths they state, but on the margins, or their shares
// of the table; none for columns alike over the whole text.
func TestReadColumnWidths(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		table   string
		columns [2]string
		want    []int64 // in centimeters
	}{
		{`table:align="margins"`, [2]string{`style:rel-column-width="1*"`, `style:rel-column-width="1*"`}, nil},
		{`table:align="margins"`, [2]string{`style:rel-column-width="16384*"`, `style:rel-column-width="49152*"`}, []int64{4, 12}},
		{`table:align="margins" style:width="8cm"`, [2]string{`style:column-width="1cm" style:rel-column-width="1*"`, `style:column-width="1cm" style:rel-column-width="3*"`}, []int64{4, 12}},
		{`table:align="margins"`, [2]string{`style:column-width="1cm"`, `style:column-width="3cm"`}, []int64{4, 12}},
		{`table:align="left" style:rel-width="50%"`, [2]string{`style:rel-column-width="1*"`, `style:rel-column-width="1*"`}, []int64{4, 4}},
		{`table:align="right" style:rel-width="75%"`, [2]string{`style:rel-column-width="1*"`, `style:rel-column-width="2*"`}, []int64{4, 8}},
		{`table:align="left" style:rel-width="103%"`, [2]string{`style:rel-column-width="1*"`, `style:rel-column-width="3*"`}, []int64{4, 12}},
		{`table:align="center" style:width="6cm" style:rel-width="75%"`, [2]string{`style:rel-column-width="1*"`, `style:rel-column-width="2*"`}, []int64{2, 4}},
		{`table:align="left" style:width="6cm"`, [2]string{`style:column-width="1cm" style:rel-column-width="1*"`, `style:column-width="2cm" style:rel-column-width="1*"`}, []int64{1, 2}},
		{`table:align="left" style:width="16cm"`, [2]string{`style:column-width="8cm"`, `style:column-width="8cm"`}, []int64{8, 8}},
		{`table:align="margins"`, [2]string{`style:rel-column-width="1*"`, `style:column-width="1cm"`}, nil},
		{`table:align="margins"`, [2]string{`style:rel-column-width="1"`, `style:rel-column-width="x*"`}, nil},
	} {
		styles := `<style:style style:name="T" style:family="table"><style:table-properties ` + tt.table + `/></style:style>`
		table := `<table:table table:style-name="T">`
		for i, c := range tt.columns {
			styles += fmt.Sprintf(`<style:style style:name="T.%d" style:family="table-column"><style:table-column-properties %s/></style:style>`, i, c)
			table += fmt.Sprintf(`<table:table-column table:style-name="T.%d"/>`, i)
		}
		// The cell repeated gives the table paragraphs of its own.
		table += `<table:table-row><table:table-cell table:number-columns-repeated="2"><text:p>a</text:p></table:table-cell></table:table-row></table:table>`
		want := slices.Clone(tt.want)
		for i := range want {
			want[i] *= 10 * model.Millimeter
		}
		if got := readContent(t, styles, table).Body[0].(*model.Table).ColumnWidths; !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%s, columns of %s: widths %v, want %v", tt.table, strings.Join(tt.columns[:], " and "), got, want)
		}
	}
}

// TestReadHeaderColumnWidths checks that a table of a header, read before the
// page of the document is known, has the widths of its columns too.
func TestReadHeaderColumnWidths(t *testing.T) {
	t.Parallel()

	const cm = 10 * model.Millimeter
	want := []int64{4 * cm, 12 * cm}
	d := &model.Document{}
	d.Headers[model.AllPages] = &model.HeaderFooter{Body: []model.Block{&model.Table{Cells: [][]model.TableCell{{{}, {}}}, ColumnWidths: want}}}
	parts := partsOf(t, d)
	change(t, parts, "styles.xml", `style:width="16cm" table:align="left"`, `table:align="margins"`,
		`style:column-width="4cm"`, `style:rel-column-width="1*"`, `style:column-width="12cm"`, `style:rel-column-width="3*"`)
	if got := documentOf(t, parts).Headers[model.AllPages].Body[0].(*model.Table).ColumnWidths; !slices.Equal(got, want) {
		t.Errorf("widths %v, want %v", got, want)
	}
}

// TestRepeatedCells checks that the cells and the rows a table repeats hold
// paragraphs of their own, as many as the document may hold.
func TestRepeatedCells(t *testing.T) {
	t.Parallel()

	const table = `<table:table><table:table-column table:number-columns-repeated="3"/><table:table-row table:number-rows-repeated="%d">` +
		`<table:table-cell table:number-columns-repeated="2">%s</table:table-cell><table:table-cell/></table:table-row></table:table>`
	cells := fileOf(t, "", "", "", fmt.Sprintf(table, 2, "<text:p>cell</text:p>")).Body[0].(*model.Table).Cells
	if len(cells) != 2 {
		t.Fatalf("%d rows, want 2", len(cells))
	}
	cells[1][0].Paragraphs[0].Runs[0].Text = "changed"
	var got []string
	for _, row := range cells {
		for _, c := range row {
			for _, p := range c.Paragraphs {
				got = append(got, p.Text())
			}
		}
	}
	if want := []string{"cell", "cell", "changed", "cell"}; !slices.Equal(got, want) {
		t.Errorf("cells of %q after a change, want %q", got, want)
	}

	// 2 cells of 800 paragraphs, of a run each, repeated 1000 times.
	held := 0
	for _, row := range fileOf(t, "", "", "", fmt.Sprintf(table, 1000, strings.Repeat("<text:p>a</text:p>", 800))).Body[0].(*model.Table).Cells {
		for _, c := range row {
			held += len(c.Paragraphs)
		}
	}
	if held < 100<<10 || held > 200<<10 {
		t.Errorf("%d paragraphs read of cells repeated", held)
	}
}
