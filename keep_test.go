package kells

import (
	"bytes"
	"encoding/xml"
	"path"
	"regexp"
	"strings"
	"testing"
)

func TestKeepDocxParts(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	_, err := doc.AddParagraph("text").AddPicture(Rect{}, testPNG(t, 2, 2))
	check(t, err)
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	edit(t, parts, "word/_rels/document.xml.rels", "</Relationships>",
		`<Relationship Id="rF" Type="`+rel+`fontTable" Target="fontTable.xml"/>`+
			`<Relationship Id="rC" Type="`+rel+`customXml" Target="../customXml/item1.xml"/>`+
			`<Relationship Id="rG" Type="`+rel+`glossaryDocument" Target="/word/glossary/document.xml"/>`+
			`<Relationship Id="rP" Type="http://schemas.microsoft.com/office/2011/relationships/people" Target="people.xml"/>`+
			`<Relationship Id="rM" Type="`+rel+`theme" Target="theme/missing.xml"/></Relationships>`)
	edit(t, parts, "[Content_Types].xml", "</Types>",
		`<Default Extension="png" ContentType="image/png"/>`+
			`<Override PartName="/word/fontTable.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.fontTable+xml"/>`+
			`<Override PartName="/customXml/itemProps1.xml" ContentType="application/vnd.openxmlformats-officedocument.customXmlProperties+xml"/>`+
			`<Override PartName="/word/glossary/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.glossary+xml"/>`+
			`<Override PartName="/word/people.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.people+xml"/></Types>`)
	edit(t, parts, "word/styles.xml", `<w:rFonts w:asciiTheme="minorHAnsi" w:hAnsiTheme="minorHAnsi" w:eastAsiaTheme="minorHAnsi" w:cstheme="minorHAnsi"/>`,
		`<w:rFonts w:ascii="Calibri" w:asciiTheme="minorHAnsi" w:hAnsiTheme="minorHAnsi" w:cstheme="minorBidi"/>`)
	edit(t, parts, "word/document.xml", "<w:t", `<w:rPr><w:rFonts w:asciiTheme="majorHAnsi" w:eastAsiaTheme="minorEastAsia"/></w:rPr><w:t`)
	parts["word/theme/theme1.xml"] = []byte(testTheme)
	src := rebuild(t, parts, names,
		"word/fontTable.xml", `<w:fonts xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`,
		"customXml/item1.xml", `<b:Sources xmlns:b="urn:b"/>`,
		"customXml/_rels/item1.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="rId1" Type="`+rel+`customXmlProps" Target="itemProps1.xml"/></Relationships>`,
		"customXml/itemProps1.xml", `<ds:datastoreItem xmlns:ds="urn:ds"/>`,
		"word/glossary/document.xml", `<w:glossaryDocument xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`,
		"word/glossary/_rels/document.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+
			`<Relationship Id="g1" Type="`+rel+`image" Target="../media/picture1.png"/>`+
			`<Relationship Id="g2" Type="`+rel+`officeDocument" Target="../document.xml"/>`+
			`<Relationship Id="g3" Type="`+rel+`hyperlink" Target="https://example.com/a b" TargetMode="External"/>`+
			`<Relationship Id="g4" Type="`+rel+`image" Target="../media/gone.png"/></Relationships>`,
		"word/people.xml", `<w15:people xmlns:w15="urn:w15"/>`,
	)

	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	if f := read.Paragraphs()[0].Runs()[0].Font(); f != "Aptos Display" {
		t.Errorf("run font %q, want that of the theme, Aptos Display", f)
	}
	if def, th := read.model.DefaultRun, read.model.Theme; th.Font(def.Font) != "Aptos" || th.Font(def.ComplexFont) != "Arial" || def.EastAsianFont != "" {
		t.Errorf("default fonts %+v", def)
	}
	var out bytes.Buffer
	check(t, read.Write(&out))
	got, gotNames := readZip(t, out.Bytes())
	for _, n := range []string{"word/theme/theme1.xml", "word/fontTable.xml", "customXml/item1.xml", "customXml/itemProps1.xml", "word/glossary/document.xml", "word/media/kept6-1-picture1.png"} {
		if len(got[n]) == 0 {
			t.Errorf("no %s in %q", n, gotNames)
		}
	}
	if !bytes.Equal(got["word/theme/theme1.xml"], []byte(testTheme)) {
		t.Error("the theme changed")
	}
	for _, n := range []string{"word/people.xml", "word/theme/missing.xml"} {
		if got[n] != nil {
			t.Errorf("%s kept", n)
		}
	}
	for name, wants := range map[string][]string{
		"word/_rels/document.xml.rels": {`Id="rIdKept1" Type="` + rel + `theme" Target="theme/theme1.xml"`,
			`Type="` + rel + `customXml" Target="../customXml/item1.xml"`, `Type="` + rel + `glossaryDocument" Target="glossary/document.xml"`},
		"customXml/_rels/item1.xml.rels": {`Id="rId1" Type="` + rel + `customXmlProps" Target="itemProps1.xml"`},
		"word/glossary/_rels/document.xml.rels": {`Id="g1" Type="` + rel + `image" Target="../media/kept6-1-picture1.png"`,
			`Id="g2" Type="` + rel + `officeDocument" Target="../document.xml"`, `Target="https://example.com/a b" TargetMode="External"`},
		"[Content_Types].xml": {`<Override PartName="/word/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`,
			`<Override PartName="/word/media/kept6-1-picture1.png" ContentType="image/png"/>`, `<Override PartName="/customXml/item1.xml" ContentType="application/xml"/>`},
	} {
		for _, want := range wants {
			if !strings.Contains(string(got[name]), want) {
				t.Errorf("%s: no %s in\n%s", name, want, got[name])
			}
		}
	}
	if strings.Contains(string(got["word/glossary/_rels/document.xml.rels"]), "gone.png") {
		t.Error("the relationship to a missing part was kept")
	}

	// Written again, what is read keeps the same parts.
	again, err := ReadDocument(bytes.NewReader(out.Bytes()), int64(out.Len()))
	check(t, err)
	var out2 bytes.Buffer
	check(t, again.Write(&out2))
	got2, names2 := readZip(t, out2.Bytes())
	if strings.Join(names2, " ") != strings.Join(gotNames, " ") {
		t.Errorf("parts written again %q, want %q", names2, gotNames)
	}
	for _, n := range gotNames {
		if !bytes.Equal(got[n], got2[n]) {
			t.Errorf("%s written again differs", n)
		}
	}

	// Converted, the document keeps none.
	var odt bytes.Buffer
	check(t, writeModel(&odt, read.model, Odt, documentFormats, ""))
	if _, names := readZip(t, odt.Bytes()); len(names) != 6 || names[4] != "Pictures/picture1.png" {
		t.Errorf("odt parts %q", names)
	}
}

// nsW is the namespace of WordprocessingML; docxCompat is the
// compatibility of a new docx, as Word 365 writes it, and compat14 that of
// a document of Word 2010. docxColors is how its text names the colors of its
// theme.
const (
	nsW        = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	docxCompat = `<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/>` +
		`<w:compatSetting w:name="overrideTableStyleFontSizeAndJustification" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="enableOpenTypeFeatures" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="doNotFlipMirrorIndents" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="differentiateMultirowTableHeaders" w:uri="http://schemas.microsoft.com/office/word" w:val="1"/>` +
		`<w:compatSetting w:name="useWord2013TrackBottomHyphenation" w:uri="http://schemas.microsoft.com/office/word" w:val="0"/></w:compat>`
	compat14   = `<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="14"/></w:compat>`
	docxColors = `<w:clrSchemeMapping w:bg1="light1" w:t1="dark1" w:bg2="light2" w:t2="dark2" w:accent1="accent1" w:accent2="accent2" ` +
		`w:accent3="accent3" w:accent4="accent4" w:accent5="accent5" w:accent6="accent6" w:hyperlink="hyperlink" w:followedHyperlink="followedHyperlink"/>`
)

// TestDocxCompatibility checks that a new docx has the settings of the
// compatibility of Word 2013 and later, without which Word opens it in
// compatibility mode, and that a docx read keeps its own.
func TestDocxCompatibility(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	doc.AddParagraph("text")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	wantIn(t, parts, "word/settings.xml", `<w:settings xmlns:w="`+nsW+`">`+docxCompat+docxColors+`</w:settings>`)
	wantIn(t, parts, "word/_rels/document.xml.rels",
		`Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"`)
	wantIn(t, parts, "[Content_Types].xml",
		`PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"`)
	checkPackage(t, b.Bytes())

	// Read and written again, it keeps them as they are.
	read, err := ReadDocument(bytes.NewReader(b.Bytes()), int64(b.Len()))
	check(t, err)
	if got := written(t, read); !bytes.Equal(got["word/settings.xml"], parts["word/settings.xml"]) {
		t.Errorf("settings written again:\n%s", got["word/settings.xml"])
	}

	// A document of Word 2010 stays one.
	edit(t, parts, "word/settings.xml", docxCompat, compat14)
	src := rebuild(t, parts, names)
	old, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	got := written(t, old)
	wantIn(t, got, "word/settings.xml", `<w:settings xmlns:w="`+nsW+`">`+compat14+docxColors+`</w:settings>`)
}

func TestKeepDocxSettings(t *testing.T) {
	t.Parallel()

	const (
		nsW14 = "http://schemas.microsoft.com/office/word/2010/wordml"
		nsM   = "http://schemas.openxmlformats.org/officeDocument/2006/math"
		decls = ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:m="` + nsM +
			`" xmlns:w14="` + nsW14 + `" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" mc:Ignorable="w14"`
	)
	doc, _ := NewDocument(Docx)
	doc.AddParagraph("text")
	setModify(t, doc, "secret")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	// Settings of the schema, its own compatibility, of Word 2010, of other
	// namespaces, one that points to a relationship, those kells leaves
	// out, and the latent styles.
	edit(t, parts, "word/settings.xml", `<w:settings xmlns:w="`+nsW+`"`, `<w:settings xmlns:w="`+nsW+`"`+decls)
	edit(t, parts, "word/settings.xml", docxCompat, "")
	edit(t, parts, "word/settings.xml", "</w:settings>", `<w:zoom w:percent="120"/><w:proofState w:spelling="clean"/>`+
		`<w:attachedTemplate r:id="rIdT"/><w:defaultTabStop w:val="708"/><w:footnotePr><w:footnote w:id="-1"/></w:footnotePr>`+
		compat14+
		`<w:rsids><w:rsidRoot w:val="00A1"/></w:rsids><m:mathPr><m:mathFont m:val="Cambria Math"/></m:mathPr>`+
		`<w:unknown/><w14:docId w14:val="1A2B3C4D"/></w:settings>`)
	edit(t, parts, "word/styles.xml", `<w:styles xmlns:w="`+nsW+`"`, `<w:styles xmlns:w="`+nsW+`"`+decls)
	edit(t, parts, "word/styles.xml", "</w:docDefaults>",
		`</w:docDefaults><w:latentStyles w:defLockedState="0" w:count="1"><w:lsdException w:name="Normal" w:uiPriority="0"/></w:latentStyles>`)
	src := rebuild(t, parts, names)

	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	read.AddParagraph("added")
	var out bytes.Buffer
	check(t, read.Write(&out))
	got, _ := readZip(t, out.Bytes())
	settings, styles := string(got["word/settings.xml"]), string(got["word/styles.xml"])
	at := -1
	for _, want := range []string{decls, `<w:writeProtection `, `<w:zoom w:percent="120"/>`, `<w:defaultTabStop w:val="708"/>`,
		compat14, `<w:rsids>`, `<m:mathPr><m:mathFont m:val="Cambria Math"/></m:mathPr>`, `<w14:docId w14:val="1A2B3C4D"/>`} {
		i := strings.Index(settings, want)
		if i <= at {
			t.Errorf("no %s after what comes before it in the settings:\n%s", want, settings)
		}
		at = max(at, i)
	}
	for _, gone := range []string{"proofState", "attachedTemplate", "footnotePr", "unknown", `w:val="15"`} {
		if strings.Contains(settings, gone) {
			t.Errorf("%s kept in the settings:\n%s", gone, settings)
		}
	}
	if !strings.Contains(styles, decls) || !strings.Contains(styles, `</w:docDefaults><w:latentStyles w:defLockedState="0" w:count="1">`) {
		t.Errorf("no latent styles after the defaults:\n%s", styles)
	}
	// The elements kept are of their namespace in the part written.
	names2 := map[xml.Name]bool{}
	d := xml.NewDecoder(strings.NewReader(settings))
	for tok, err := d.Token(); err == nil; tok, err = d.Token() {
		if se, ok := tok.(xml.StartElement); ok {
			names2[se.Name] = true
		}
	}
	for _, n := range []xml.Name{{Space: nsW14, Local: "docId"}, {Space: nsM, Local: "mathPr"}, {Space: nsW, Local: "compatSetting"}} {
		if !names2[n] {
			t.Errorf("no %v in the settings written", n)
		}
	}
	checkPackage(t, out.Bytes())

	// Written again, they stay as they are.
	again, err := ReadDocument(bytes.NewReader(out.Bytes()), int64(out.Len()))
	check(t, err)
	var twice bytes.Buffer
	check(t, again.Write(&twice))
	if got2, _ := readZip(t, twice.Bytes()); string(got2["word/settings.xml"]) != settings || string(got2["word/styles.xml"]) != styles {
		t.Error("the settings or styles changed when written again")
	}
}

func TestKeepOdtFiles(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Odt)
	doc.AddParagraph("text")
	var b bytes.Buffer
	check(t, doc.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "META-INF/manifest.xml", "</manifest:manifest>",
		`<manifest:file-entry manifest:full-path="settings.xml" manifest:media-type="text/xml"/>`+
			`<manifest:file-entry manifest:full-path="manifest.rdf" manifest:media-type="application/rdf+xml"/>`+
			`<manifest:file-entry manifest:full-path="Configurations2/" manifest:media-type="application/vnd.sun.xml.ui.configuration"/>`+
			`<manifest:file-entry manifest:full-path="Basic/Standard/Module1.xml" manifest:media-type="text/xml"/>`+
			`<manifest:file-entry manifest:full-path="Object 1/" manifest:media-type="application/vnd.oasis.opendocument.formula"/>`+
			`<manifest:file-entry manifest:full-path="Object 1/content.xml" manifest:media-type="text/xml"/>`+
			`<manifest:file-entry manifest:full-path="ObjectReplacements/Object 1" manifest:media-type="application/x-openoffice-gdimetafile"/>`+
			`<manifest:file-entry manifest:full-path="Thumbnails/thumbnail.png" manifest:media-type="image/png"/>`+
			`<manifest:file-entry manifest:full-path="layout-cache" manifest:media-type="application/binary"/>`+
			`</manifest:manifest>`)
	settings := `<office:document-settings xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"/>`
	src := rebuild(t, parts, names,
		"settings.xml", settings,
		"manifest.rdf", `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"/>`,
		"Configurations2/accelerator/current.xml", "",
		"Basic/Standard/Module1.xml", `<script:module xmlns:script="urn:s"/>`,
		"Object 1/content.xml", `<math/>`,
		"ObjectReplacements/Object 1", "svm",
		"Thumbnails/thumbnail.png", "png",
		"layout-cache", "cache",
		"META-INF/documentsignatures.xml", "<signatures/>",
	)
	read, err := ReadDocument(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	var out bytes.Buffer
	check(t, read.Write(&out))
	got, gotNames := readZip(t, out.Bytes())
	want := "mimetype content.xml styles.xml meta.xml settings.xml manifest.rdf Configurations2/accelerator/current.xml Basic/Standard/Module1.xml META-INF/manifest.xml"
	if strings.Join(gotNames, " ") != want {
		t.Errorf("files %q, want %q", strings.Join(gotNames, " "), want)
	}
	if string(got["settings.xml"]) != settings {
		t.Errorf("settings.xml %s", got["settings.xml"])
	}
	for _, entry := range []string{`manifest:full-path="settings.xml" manifest:media-type="text/xml"`,
		`manifest:full-path="manifest.rdf" manifest:media-type="application/rdf+xml"`,
		`manifest:full-path="Configurations2/" manifest:media-type="application/vnd.sun.xml.ui.configuration"`,
		`manifest:full-path="Configurations2/accelerator/current.xml" manifest:media-type="text/xml"`} {
		if !strings.Contains(string(got["META-INF/manifest.xml"]), entry) {
			t.Errorf("no %s in the manifest:\n%s", entry, got["META-INF/manifest.xml"])
		}
	}
	for _, gone := range []string{"Object 1", "Thumbnails", "layout-cache", "signatures"} {
		if strings.Contains(string(got["META-INF/manifest.xml"]), gone) {
			t.Errorf("%s still in the manifest", gone)
		}
	}

	// Converted, the document keeps none: it gets those of a new one.
	var docx bytes.Buffer
	check(t, writeModel(&docx, read.model, Docx, documentFormats, ""))
	parts, _ = readZip(t, docx.Bytes())
	wantIn(t, parts, "word/settings.xml", `<w:settings xmlns:w="`+nsW+`">`+docxCompat+docxColors+`</w:settings>`)
}

func TestKeepPptxMasters(t *testing.T) {
	t.Parallel()

	pres := layoutPresentation(t, Pptx)
	pres.Slides()[1].SetNotes("notes")
	var b bytes.Buffer
	check(t, pres.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "ppt/slideMasters/slideMaster1.xml", "</p:spTree>",
		`<p:sp><p:nvSpPr><p:cNvPr id="9" name="Mark"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>MASTER MARK</a:t></a:r></a:p></p:txBody></p:sp></p:spTree>`)
	// The default text style, of a namespace the writer does not declare
	// itself, declared on the root and on the element.
	edit(t, parts, "ppt/presentation.xml", "<p:presentation ", `<p:presentation xmlns:x="urn:other" `)
	edit(t, parts, "ppt/presentation.xml", "</p:presentation>",
		`<p:defaultTextStyle><a:lvl1pPr><a:defRPr sz="1234"/></a:lvl1pPr><x:ext/><y:ext xmlns:y="urn:y"/></p:defaultTextStyle></p:presentation>`)
	src := rebuild(t, parts, names)

	read, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	s, err := read.AddSlideWithLayout(TitleContentLayout)
	check(t, err)
	check(t, s.SetTitle("added"))
	var out bytes.Buffer
	check(t, read.Write(&out))
	got, gotNames := readZip(t, out.Bytes())
	masters := 0
	for _, n := range gotNames {
		if strings.HasPrefix(n, "ppt/slideMasters/") && strings.HasSuffix(n, ".xml") {
			masters++
			if !bytes.Contains(got[n], []byte("MASTER MARK")) {
				t.Errorf("%s is not the master of the file", n)
			}
		}
	}
	if masters != 1 {
		t.Errorf("%d masters in %q", masters, gotNames)
	}
	for name, wants := range map[string][]string{
		"ppt/presentation.xml": {` xmlns:x="urn:other"`, `<p:defaultTextStyle><a:lvl1pPr><a:defRPr sz="1234"/></a:lvl1pPr><x:ext/><y:ext xmlns:y="urn:y"/></p:defaultTextStyle>`,
			`<p:notesMasterIdLst><p:notesMasterId r:id="rId`},
		"ppt/slides/_rels/slide1.xml.rels": {`Target="../slideLayouts/slideLayout1.xml"`},
		"ppt/slides/_rels/slide3.xml.rels": {`Target="../slideLayouts/slideLayout2.xml"`}, // the title and content layout, by its type
		"ppt/theme/theme1.xml":             {`<a:majorFont><a:latin typeface="Georgia"/>`, `<a:minorFont><a:latin typeface="Verdana"/>`},
	} {
		for _, want := range wants {
			if !strings.Contains(string(got[name]), want) {
				t.Errorf("%s: no %s", name, want)
			}
		}
	}
	if strings.Count(string(got["[Content_Types].xml"]), `PartName="/ppt/viewProps.xml"`) != 1 {
		t.Error("view properties written twice")
	}

	checkPackage(t, out.Bytes())

	// Written again, the parts kept stay; the fonts set reach the theme.
	again, err := ReadPresentation(bytes.NewReader(out.Bytes()), int64(out.Len()))
	check(t, err)
	check(t, again.SetThemeFonts("Arial", "Tahoma"))
	var out2 bytes.Buffer
	check(t, again.Write(&out2))
	got2, _ := readZip(t, out2.Bytes())
	if !bytes.Equal(got2["ppt/slideMasters/slideMaster1.xml"], got["ppt/slideMasters/slideMaster1.xml"]) {
		t.Error("the master changed written again")
	}
	if theme := string(got2["ppt/theme/theme1.xml"]); !strings.Contains(theme, `<a:majorFont><a:latin typeface="Arial"/>`) || !strings.Contains(theme, `<a:minorFont><a:latin typeface="Tahoma"/>`) {
		t.Error("the fonts set did not reach the theme kept")
	}
	if h, b := again.ThemeFonts(); h != "Arial" || b != "Tahoma" {
		t.Errorf("fonts %q %q", h, b)
	}

	// Converted, the presentation has its master, which its slides show.
	var odp bytes.Buffer
	check(t, writeModel(&odp, read.model, Odp, presentationFormats, ""))
	if parts, _ := readZip(t, odp.Bytes()); !bytes.Contains(parts["styles.xml"], []byte("MASTER MARK")) || bytes.Contains(parts["content.xml"], []byte("MASTER MARK")) {
		t.Error("the shape of the master is not one of a master page of odp")
	}
}

func TestKeepOdpFiles(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Odp)
	pres.AddSlide()
	var b bytes.Buffer
	check(t, pres.Write(&b))
	parts, names := readZip(t, b.Bytes())
	edit(t, parts, "META-INF/manifest.xml", "</manifest:manifest>",
		`<manifest:file-entry manifest:full-path="settings.xml" manifest:media-type="text/xml"/></manifest:manifest>`)
	settings := `<office:document-settings xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"/>`
	src := rebuild(t, parts, names, "settings.xml", settings)
	read, err := ReadPresentation(bytes.NewReader(src), int64(len(src)))
	check(t, err)
	var out bytes.Buffer
	check(t, read.Write(&out))
	if got, _ := readZip(t, out.Bytes()); string(got["settings.xml"]) != settings || !bytes.Contains(got["META-INF/manifest.xml"], []byte(`"settings.xml"`)) {
		t.Errorf("settings.xml not kept: %s", got["META-INF/manifest.xml"])
	}
	var pptx bytes.Buffer
	check(t, writeModel(&pptx, read.model, Pptx, presentationFormats, ""))
	if got, _ := readZip(t, pptx.Bytes()); got["settings.xml"] != nil {
		t.Error("settings.xml went to pptx")
	}
}

// checkPackage checks that every relationship of the OOXML package data
// points to a part it holds, as PowerPoint and Word want.
func checkPackage(t *testing.T, data []byte) {
	t.Helper()

	parts, names := readZip(t, data)
	for _, n := range names {
		dir, file := path.Split(n)
		if path.Base(strings.TrimSuffix(dir, "/")) != "_rels" || !strings.HasSuffix(file, ".rels") {
			continue
		}
		source := path.Join(path.Dir(strings.TrimSuffix(dir, "/")), strings.TrimSuffix(file, ".rels"))
		for _, m := range relRE.FindAllStringSubmatch(string(parts[n]), -1) {
			target, external := m[1], strings.Contains(m[0], `TargetMode="External"`)
			if external || strings.HasPrefix(target, "#") {
				continue
			}
			name := strings.TrimPrefix(target, "/")
			if !strings.HasPrefix(target, "/") {
				name = path.Join(path.Dir(source), target)
			}
			if parts[name] == nil {
				t.Errorf("%s: a relationship to %s, which is missing", n, name)
			}
		}
	}
}

var relRE = regexp.MustCompile(`<Relationship [^>]*Target="([^"]*)"[^>]*/>`)
