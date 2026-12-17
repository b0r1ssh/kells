package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewLists(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	bullets, numbers := doc.AddBulletList(), doc.AddNumberedList()
	for level, want := range map[int]string{1: "•", 2: "◦", 3: "▪", 4: "•", 9: "▪"} {
		if b, ok := bullets.Bullet(level); !ok || b != want {
			t.Errorf("Bullet(%d) = %q, %v", level, b, ok)
		}
		if _, _, ok := bullets.Numbering(level); ok {
			t.Errorf("bullet level %d numbered", level)
		}
	}
	for level, want := range map[int]NumberStyle{1: NumberDecimal, 2: NumberLowerLetter, 3: NumberLowerRoman, 4: NumberDecimal} {
		style, template, ok := numbers.Numbering(level)
		if !ok || style != want || template != "%"+string(rune('0'+level))+"." {
			t.Errorf("Numbering(%d) = %v, %q, %v", level, style, template, ok)
		}
		if _, ok := numbers.Bullet(level); ok {
			t.Errorf("numbered level %d has a bullet", level)
		}
	}
	if indent, hanging := numbers.Indent(3); indent != Inch(1.5) || hanging != Inch(0.25) {
		t.Errorf("Indent(3) = %v, %v", indent, hanging)
	}
	if numbers.Start(1) != 1 || numbers.Start(0) != 0 || numbers.Start(10) != 0 {
		t.Error("starts")
	}
	if lists := doc.Lists(); len(lists) != 2 || lists[1].model != numbers.model {
		t.Errorf("Lists() = %v", lists)
	}
}

func TestListLevels(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	l := doc.AddBulletList()
	check(t, l.SetBullet(1, "–"))
	if b, _ := l.Bullet(1); b != "–" {
		t.Errorf("Bullet(1) = %q", b)
	}
	check(t, l.SetNumbering(2, NumberUpperRoman, "(%1.%2)"))
	if style, template, ok := l.Numbering(2); style != NumberUpperRoman || template != "(%1.%2)" || !ok {
		t.Errorf("Numbering(2) = %v, %q, %v", style, template, ok)
	}
	check(t, l.SetStart(2, 3))
	check(t, l.SetIndent(2, Cm(3), Cm(1)))
	if indent, hanging := l.Indent(2); indent != Cm(3) || hanging != Cm(1) || l.Start(2) != 3 {
		t.Errorf("level 2: %v %v %d", indent, hanging, l.Start(2))
	}

	pic := testPNG(t, 20, 10)
	check(t, l.SetPictureBullet(3, pic))
	if data, ok := l.PictureBullet(3); !ok || !bytes.Equal(data, pic) {
		t.Errorf("PictureBullet(3) = %d bytes, %v", len(data), ok)
	}
	if p := l.model.Levels[2].Picture; p.Width != int64(Pt(20)) || p.Height != int64(Pt(10)) {
		t.Errorf("picture of %d by %d EMU, want a point a pixel", p.Width, p.Height)
	}
	if _, ok := l.Bullet(3); ok {
		t.Error("a picture bullet reads as a bullet")
	}
	check(t, l.SetBullet(3, "*"))
	if _, ok := l.PictureBullet(3); ok {
		t.Error("SetBullet kept the picture")
	}

	for name, err := range map[string]error{
		"level 0":                 l.SetBullet(0, "•"),
		"level 10":                l.SetStart(10, 1),
		"two characters":          l.SetBullet(1, "->"),
		"no bullet":               l.SetBullet(1, ""),
		"control":                 l.SetBullet(1, "\t"),
		"style":                   l.SetNumbering(1, NumberStyle(9), "%1."),
		"no own number":           l.SetNumbering(2, NumberDecimal, "%1."),
		"number of a level below": l.SetNumbering(1, NumberDecimal, "%1.%2"),
		"lone %":                  l.SetNumbering(1, NumberDecimal, "%1%"),
		"start 0":                 l.SetStart(1, 0),
		"negative indent":         l.SetIndent(1, -1, 0),
		"wide indent":             l.SetIndent(1, Inch(23), 0),
		"not a picture":           l.SetPictureBullet(1, []byte("GIF8")),
		"picture level 0":         l.SetPictureBullet(0, pic),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestListItems(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	l := doc.AddNumberedList()
	for level, want := range map[int]int{-3: 1, 1: 1, 9: 9, 12: 9} {
		p := l.AddItem("item", level)
		if got, n, ok := p.List(); !ok || got.model != l.model || n != want {
			t.Errorf("AddItem at %d: level %d, %v", level, n, ok)
		}
	}
	p := doc.AddParagraph("plain")
	if _, _, ok := p.List(); ok {
		t.Error("a plain paragraph is a list item")
	}
	if p.SetNumberingRestart(2) == nil {
		t.Error("restart on a plain paragraph")
	}
	check(t, p.SetList(l, 2))
	check(t, p.SetNumberingRestart(2))
	if n, ok := p.NumberingRestart(); n != 2 || !ok {
		t.Errorf("NumberingRestart() = %d, %v", n, ok)
	}
	check(t, p.SetNumberingRestart(0))
	if _, ok := p.NumberingRestart(); ok {
		t.Error("0 kept the restart")
	}
	check(t, p.SetNumberingRestart(7))
	p.RemoveFromList()
	if _, _, ok := p.List(); ok {
		t.Error("RemoveFromList kept the list")
	}
	if _, ok := p.NumberingRestart(); ok {
		t.Error("RemoveFromList kept the restart")
	}

	other, _ := NewDocument(Docx)
	pres, _ := NewPresentation(Pptx)
	box := pres.AddSlide().AddTextBox(Rect{Width: Cm(5), Height: Cm(2)}, "box").Paragraphs()[0]
	for name, err := range map[string]error{
		"nil list":      p.SetList(nil, 1),
		"other list":    p.SetList(other.AddBulletList(), 1),
		"level 0":       p.SetList(l, 0),
		"level 10":      p.SetList(l, 10),
		"text box":      box.SetList(l, 1),
		"restart 32768": l.AddItem("x", 1).SetNumberingRestart(32768),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// listDocument returns a document whose lists take everything D3 writes.
func listDocument(t *testing.T, format Format) *Document {
	t.Helper()
	doc, _ := NewDocument(format)
	n := doc.AddNumberedList()
	check(t, n.SetNumbering(2, NumberUpperLetter, "(%1.%2)"))
	check(t, n.SetStart(1, 3))
	n.AddItem("one", 1)
	n.AddItem("sub", 2)
	doc.AddParagraph("cut")
	n.AddItem("two", 1)
	check(t, n.AddItem("three", 1).SetNumberingRestart(5))
	b := doc.AddBulletList()
	check(t, b.SetPictureBullet(1, testPNG(t, 16, 8)))
	check(t, b.SetPictureBullet(2, testPNG(t, 16, 8)))
	b.AddItem("deep", 3)
	b.AddItem("top", 1)
	return doc
}

func TestListsWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Docx: {
			"word/numbering.xml": {
				`<w:numPicBullet w:numPicBulletId="0"><w:pict><v:shapetype id="_x0000_t75"`,
				`<v:shape id="_x0000_i1025" type="#_x0000_t75" style="width:16pt;height:8pt" o:bullet="t"><v:imagedata r:id="rId1" o:title=""/></v:shape></w:pict></w:numPicBullet><w:abstractNum`,
				`<w:abstractNum w:abstractNumId="0"><w:multiLevelType w:val="multilevel"/><w:lvl w:ilvl="0"><w:start w:val="3"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="720" w:hanging="360"/></w:pPr></w:lvl>`,
				`<w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="upperLetter"/><w:lvlText w:val="(%1.%2)"/>`,
				`<w:abstractNum w:abstractNumId="1"><w:multiLevelType w:val="hybridMultilevel"/><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="•"/><w:lvlPicBulletId w:val="0"/>`,
				`<w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="bullet"/><w:lvlText w:val="◦"/><w:lvlPicBulletId w:val="0"/>`,
				`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num><w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num><w:num w:numId="3"><w:abstractNumId w:val="0"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="5"/></w:lvlOverride></w:num></w:numbering>`,
			},
			"word/_rels/numbering.xml.rels": {`Target="media/image1.png"`},
			"word/_rels/document.xml.rels":  {`Target="numbering.xml"`},
			"word/document.xml": {
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>sub</w:t>`,
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>two</w:t>`,
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="3"/></w:numPr></w:pPr><w:r><w:t>three</w:t>`,
				`<w:p><w:pPr><w:numPr><w:ilvl w:val="2"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>deep</w:t>`,
			},
			"[Content_Types].xml": {`<Override PartName="/word/media/image1.png" ContentType="image/png"/>`},
		},
		Odt: {
			"content.xml": {
				`<text:list-level-style-number text:level="1" style:num-suffix="." style:num-format="1" text:start-value="3" loext:num-list-format="%1%.">`,
				`<text:list-level-style-number text:level="2" style:num-prefix="(" style:num-suffix=")" style:num-format="A" text:display-levels="2" loext:num-list-format="(%1%.%2%)"><style:list-level-properties text:list-level-position-and-space-mode="label-alignment"><style:list-level-label-alignment text:label-followed-by="listtab" text:list-tab-stop-position="2.54cm" fo:text-indent="-0.635cm" fo:margin-left="2.54cm"/>`,
				`<text:list-level-style-image text:level="1" xlink:href="Pictures/image1.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"><style:list-level-properties text:list-level-position-and-space-mode="label-alignment" fo:width="0.558cm" fo:height="0.279cm" style:vertical-pos="middle" style:vertical-rel="line">`,
				`<text:list-level-style-image text:level="2" xlink:href="Pictures/image1.png"`,
				`<text:list-level-style-bullet text:level="3" text:bullet-char="▪">`,
				`<office:text><text:list xml:id="list1" text:style-name="L1"><text:list-item><text:p>one</text:p><text:list><text:list-item><text:p>sub</text:p></text:list-item></text:list></text:list-item></text:list><text:p>cut</text:p>` +
					`<text:list xml:id="list2" text:style-name="L1" text:continue-list="list1"><text:list-item><text:p>two</text:p></text:list-item><text:list-item text:start-value="5"><text:p>three</text:p></text:list-item></text:list>` +
					`<text:list xml:id="list3" text:style-name="L2"><text:list-item><text:list><text:list-item><text:list><text:list-item><text:p>deep</text:p></text:list-item></text:list></text:list-item></text:list></text:list-item><text:list-item><text:p>top</text:p></text:list-item></text:list></office:text>`,
			},
			"META-INF/manifest.xml": {`<manifest:file-entry manifest:full-path="Pictures/image1.png" manifest:media-type="image/png"/>`},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		if err := listDocument(t, format).Write(&b); err != nil {
			t.Fatal(err)
		}
		got, names := readZip(t, b.Bytes())
		pictures := 0
		for _, name := range names {
			if strings.Contains(name, "image") && !strings.HasSuffix(name, ".rels") {
				pictures++
			}
		}
		if pictures != 1 {
			t.Errorf("%v: %d pictures, want the same one once", format, pictures)
		}
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
	// A document without lists has no numbering.
	doc, _ := NewDocument(Docx)
	doc.AddParagraph("plain")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	if got, _ := readZip(t, b.Bytes()); got["word/numbering.xml"] != nil || bytes.Contains(got["word/_rels/document.xml.rels"], []byte("numbering")) {
		t.Error("a document without lists has a numbering part")
	}
}
