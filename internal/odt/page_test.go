package odt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
)

// TestEmptyHeaders checks that a header or a footer that holds nothing is
// written with an empty paragraph, without which LibreOffice shows those of no
// page, and that the texts of the others are read back.
func TestEmptyHeaders(t *testing.T) {
	t.Parallel()

	type kinds = [model.HeaderKinds]*model.HeaderFooter
	empty, holding := &model.HeaderFooter{}, func(text string) *model.HeaderFooter {
		return &model.HeaderFooter{Body: []model.Block{&model.Paragraph{Runs: []*model.Run{{Text: text}}}}}
	}
	texts := func(d *model.Document) string {
		var b strings.Builder
		d.HeadersFooters(func(kind model.HeaderKind, footer bool, hf *model.HeaderFooter) {
			model.BlockParagraphs(hf.Body, func(p *model.Paragraph) { fmt.Fprintf(&b, "%d %t %s;", kind, footer, p.Text()) })
		})
		return b.String()
	}
	for name, tt := range map[string]struct {
		headers, footers kinds
		want             string
	}{
		"none": {},
		"a first page without a footer": {
			footers: kinds{model.AllPages: holding("all"), model.FirstPage: empty},
			want:    `<style:footer><text:p text:style-name="Standard">all</text:p></style:footer><style:footer-first><text:p text:style-name="Standard"/></style:footer-first>`,
		},
		"even pages without a header": {
			headers: kinds{model.AllPages: holding("all"), model.EvenPages: empty},
			want:    `<style:header><text:p text:style-name="Standard">all</text:p></style:header><style:header-left><text:p text:style-name="Standard"/></style:header-left>`,
		},
		"a header on the first page alone": {
			headers: kinds{model.FirstPage: holding("first")},
			want:    `<style:header><text:p text:style-name="Standard"/></style:header><style:header-first><text:p text:style-name="Standard">first</text:p></style:header-first>`,
		},
	} {
		d := &model.Document{Headers: tt.headers, Footers: tt.footers}
		parts := partsOf(t, d)
		_, got, _ := strings.Cut(parts["styles.xml"], `<style:master-page style:name="Standard" style:page-layout-name="Mpm1">`)
		got, _, _ = strings.Cut(got, "</style:master-page>")
		if got != tt.want {
			t.Errorf("%s: written as\n%s\nwant\n%s", name, got, tt.want)
		}
		if back := texts(documentOf(t, parts)); back != texts(d) {
			t.Errorf("%s: read back as %q, want %q", name, back, texts(d))
		}
	}

	parts := partsOf(t, &model.Document{Watermark: "DRAFT", Footers: kinds{model.FirstPage: empty}})
	if _, master, _ := strings.Cut(parts["styles.xml"], "<office:master-styles>"); strings.Count(master, `<text:p text:style-name="Standard"/>`) != 2 || strings.Count(master, "DRAFT") != 2 {
		t.Errorf("a watermark and a first page of its own written as\n%s", master)
	}
}
