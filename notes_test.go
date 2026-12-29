package kells

import (
	"bytes"
	"strings"
	"testing"
)

func TestSlideNotesHiddenBackground(t *testing.T) {
	t.Parallel()

	pres, _ := NewPresentation(Pptx)
	s := pres.AddSlide()
	if s.Notes() != "" || len(s.NotesParagraphs()) != 0 || s.Hidden() {
		t.Error("a new slide has notes or is hidden")
	}
	s.SetNotes("one\r\ntwo")
	p := s.AddNotesParagraph("three ")
	p.AddText("bold").SetBold(true)
	if s.Notes() != "one\ntwo\nthree bold" || len(s.NotesParagraphs()) != 3 {
		t.Errorf("Notes() = %q", s.Notes())
	}
	if on, _ := s.NotesParagraphs()[2].Runs()[1].Bold(); !on {
		t.Error("the formatting of the notes was lost")
	}
	s.SetNotes("")
	if s.Notes() != "" || len(s.NotesParagraphs()) != 0 {
		t.Error("SetNotes(\"\") left notes")
	}

	s.SetHidden(true)
	if !s.Hidden() {
		t.Error("SetHidden(true) did not hide")
	}
	s.SetHidden(false)
	if s.Hidden() {
		t.Error("SetHidden(false) did not show")
	}

	if _, ok := s.BackgroundColor(); ok {
		t.Error("a new slide has a background color")
	}
	s.SetBackgroundColor(RGB(1, 2, 3))
	if c, ok := s.BackgroundColor(); !ok || c != RGB(1, 2, 3) {
		t.Errorf("BackgroundColor() = %v, %v", c, ok)
	}
	png := testPNG(t, 4, 2)
	check(t, s.SetBackgroundPicture(png, false))
	if data, _, ok := s.BackgroundPicture(); !ok || !bytes.Equal(data, png) {
		t.Error("BackgroundPicture() lost the picture")
	}
	if _, ok := s.BackgroundColor(); ok {
		t.Error("the picture kept the color")
	}
	s.SetBackgroundColor(RGB(1, 2, 3))
	if _, _, ok := s.BackgroundPicture(); ok {
		t.Error("the color kept the picture")
	}
	if s.SetBackgroundPicture([]byte("no"), false) == nil {
		t.Error("a background of data that is no picture")
	}
	s.RemoveBackground()
	_, color := s.BackgroundColor()
	_, _, picture := s.BackgroundPicture()
	if color || picture {
		t.Error("RemoveBackground left a background")
	}
}

// notesPresentation returns a presentation of all P5 writes: a slide of a
// background color with notes, one formatted and linked, and a hidden
// slide of a background picture.
func notesPresentation(t *testing.T, format Format) *Presentation {
	t.Helper()

	pres, _ := NewPresentation(format)
	s := pres.AddSlide()
	s.SetBackgroundColor(RGB(0xDD, 0xEB, 0xF7))
	s.SetNotes("one")
	s.AddNotesParagraph("").AddLink("link", "https://example.com/n")
	hidden := pres.AddSlide()
	hidden.SetHidden(true)
	check(t, hidden.SetBackgroundPicture(testPNG(t, 4, 2), false))
	return pres
}

func TestNotesWritten(t *testing.T) {
	t.Parallel()

	wants := map[Format]map[string][]string{
		Pptx: {
			"ppt/presentation.xml":            {`</p:sldMasterIdLst><p:notesMasterIdLst><p:notesMasterId r:id="rId6"/></p:notesMasterIdLst><p:sldIdLst>`},
			"ppt/_rels/presentation.xml.rels": {`<Relationship Id="rId6" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster" Target="notesMasters/notesMaster1.xml"/>`},
			"ppt/slides/slide1.xml":           {`<p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="DDEBF7"/></a:solidFill><a:effectLst/></p:bgPr></p:bg><p:spTree>`},
			"ppt/slides/slide2.xml": {
				`xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" show="0"><p:cSld><p:bg><p:bgPr><a:blipFill dpi="0" rotWithShape="1"><a:blip r:embed="rId2"/>` +
					`<a:srcRect/><a:stretch><a:fillRect/></a:stretch></a:blipFill><a:effectLst/></p:bgPr></p:bg>`,
			},
			"ppt/slides/_rels/slide1.xml.rels": {`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="../notesSlides/notesSlide1.xml"/>`},
			"ppt/slides/_rels/slide2.xml.rels": {`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"/>`},
			"ppt/notesSlides/notesSlide1.xml": {
				`<p:ph type="sldImg"/>`,
				`<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:defRPr sz="1200"/></a:lvl1pPr></a:lstStyle>` +
					`<a:p><a:r><a:t>one</a:t></a:r></a:p><a:p><a:r><a:rPr u="sng"><a:solidFill><a:schemeClr val="hlink"/></a:solidFill><a:hlinkClick r:id="rId3"/></a:rPr><a:t>link</a:t></a:r></a:p></p:txBody>`,
			},
			"ppt/notesSlides/_rels/notesSlide1.xml.rels": {
				`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesMaster" Target="../notesMasters/notesMaster1.xml"/>` +
					`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="../slides/slide1.xml"/>` +
					`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/n" TargetMode="External"/>`,
			},
			"ppt/notesMasters/_rels/notesMaster1.xml.rels": {`Target="../theme/theme2.xml"`},
			"ppt/notesMasters/notesMaster1.xml":            {`<p:ph type="body" sz="quarter" idx="3"/>`, `<a:lvl1pPr marL="0" algn="l"`, `<a:defRPr sz="1200" kern="1200">`},
			"[Content_Types].xml": {
				`<Override PartName="/ppt/notesSlides/notesSlide1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.notesSlide+xml"/>`,
				`<Override PartName="/ppt/notesMasters/notesMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.notesMaster+xml"/>`,
				`<Override PartName="/ppt/theme/theme2.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`,
			},
		},
		Odp: {
			"content.xml": {
				`<style:style style:name="dp1" style:family="drawing-page"><style:drawing-page-properties presentation:background-visible="true" presentation:background-objects-visible="true" draw:fill="solid" draw:fill-color="#DDEBF7"/></style:style>` +
					`<style:style style:name="dp2" style:family="drawing-page"><style:drawing-page-properties presentation:visibility="hidden" presentation:background-visible="true" presentation:background-objects-visible="true" ` +
					`draw:fill="bitmap" draw:fill-image-name="Bitmap_20_1" draw:fill-image-width="0cm" draw:fill-image-height="0cm" style:repeat="stretch"/></style:style>`,
				`<draw:page draw:name="page1" draw:style-name="dp1" draw:master-page-name="Kells" presentation:presentation-page-layout-name="AL6T20"><presentation:notes><draw:page-thumbnail draw:layer="layout" svg:width="15.24cm" svg:height="8.5725cm" svg:x="1.905cm" svg:y="3.175cm" ` +
					`draw:page-number="1" presentation:class="page"/><draw:frame presentation:style-name="Kells-notes" draw:layer="layout" svg:width="15.24cm" svg:height="10.0013cm" svg:x="1.905cm" svg:y="12.2238cm" presentation:class="notes">` +
					`<draw:text-box><text:p>one</text:p><text:p><text:span text:style-name="T1"><text:a xlink:type="simple" xlink:href="https://example.com/n">link</text:a></text:span></text:p></draw:text-box></draw:frame></presentation:notes></draw:page>` +
					`<draw:page draw:name="page2" draw:style-name="dp2" draw:master-page-name="Kells" presentation:presentation-page-layout-name="AL6T20"/>`,
			},
			"styles.xml": {
				`<office:styles><draw:fill-image draw:name="Bitmap_20_1" draw:display-name="Bitmap 1" xlink:href="Pictures/image1.png" xlink:type="simple" xlink:show="embed" xlink:actuate="onLoad"/><style:default-style`,
				`<style:style style:name="Kells-notes" style:family="presentation"><style:graphic-properties draw:stroke="none" draw:fill="none"/><style:text-properties style:use-window-font-color="true" fo:font-size="12pt" style:font-size-asian="12pt" style:font-size-complex="12pt"/></style:style>`,
				`<style:page-layout style:name="PM2"><style:page-layout-properties fo:margin-top="0cm" fo:margin-bottom="0cm" fo:margin-left="0cm" fo:margin-right="0cm" fo:page-width="19.05cm" fo:page-height="25.4cm" style:print-orientation="portrait"/></style:page-layout>`,
				`<style:master-page style:name="Kells" style:page-layout-name="PM1" draw:style-name="Mdp1"><loext:theme `,
				`<presentation:notes style:page-layout-name="PM2"><draw:page-thumbnail draw:layer="layout" svg:width="15.24cm" svg:height="8.5725cm" svg:x="1.905cm" svg:y="3.175cm" presentation:class="page"/>` +
					`<draw:frame presentation:style-name="Kells-notes" draw:layer="layout" svg:width="15.24cm" svg:height="10.0013cm" svg:x="1.905cm" svg:y="12.2238cm" presentation:class="notes" presentation:placeholder="true"><draw:text-box/></draw:frame></presentation:notes></style:master-page>`,
			},
			"META-INF/manifest.xml": {`<manifest:file-entry manifest:full-path="Pictures/image1.png" manifest:media-type="image/png"/>`},
		},
	}
	for format, parts := range wants {
		var b bytes.Buffer
		check(t, notesPresentation(t, format).Write(&b))
		got, _ := readZip(t, b.Bytes())
		for name, ws := range parts {
			for _, w := range ws {
				if !strings.Contains(string(got[name]), w) {
					t.Errorf("%v: %s lacks\n%s\nin\n%s", format, name, w, got[name])
				}
			}
		}
	}
}

// TestNotesOfOtherSlides checks that a presentation without notes has no
// notes master, and that the thumbnail of a 4:3 slide fits its box.
func TestNotesOfOtherSlides(t *testing.T) {
	t.Parallel()

	for _, format := range []Format{Pptx, Odp} {
		pres, _ := NewPresentation(format)
		pres.AddSlide()
		var b bytes.Buffer
		check(t, pres.Write(&b))
		got, names := readZip(t, b.Bytes())
		for _, n := range names {
			if strings.Contains(n, "notes") || strings.Contains(n, "theme2") {
				t.Errorf("%v: %s without notes", format, n)
			}
		}
		if strings.Contains(string(got["ppt/presentation.xml"]), "notesMasterIdLst") || strings.Contains(string(got["styles.xml"]), "presentation:notes") {
			t.Errorf("%v: a notes master without notes", format)
		}
	}
	pres, _ := NewPresentation(Odp)
	check(t, pres.SetSlideSize(Inch(10), Inch(7.5)))
	pres.AddSlide().SetNotes("4:3")
	var b bytes.Buffer
	check(t, pres.Write(&b))
	got, _ := readZip(t, b.Bytes())
	if w := `<draw:page-thumbnail draw:layer="layout" svg:width="11.43cm" svg:height="8.5725cm" svg:x="3.81cm" svg:y="3.175cm"`; !strings.Contains(string(got["content.xml"]), w) {
		t.Errorf("4:3 thumbnail: no %s in\n%s", w, got["content.xml"])
	}
}
