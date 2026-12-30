package kells

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

// readZip returns the entries of the archive b, by name and in order.
func readZip(t *testing.T, b []byte) (map[string][]byte, []string) {
	t.Helper()

	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string][]byte{}
	names := make([]string, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		check(t, rc.Close())
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = data
		names = append(names, f.Name)
	}
	return parts, names
}

// wellFormed checks that b is a well-formed XML document of one root.
func wellFormed(t *testing.T, name string, b []byte) {
	t.Helper()

	d := xml.NewDecoder(bytes.NewReader(b))
	roots := 0
	depth := 0
	var declared []map[string]bool // the prefixes each open element declares
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		switch se := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			// encoding/xml leaves the prefix of a name whose namespace is
			// not declared in its Space: a namespace is a URI.
			names := []xml.Name{se.Name}
			for _, a := range se.Attr {
				if a.Name.Space != "xmlns" && a.Name.Space != "xml" {
					names = append(names, a.Name)
				}
			}
			for _, n := range names {
				if n.Space != "" && !strings.Contains(n.Space, ":") {
					t.Errorf("%s: prefix %s of %s not declared", name, n.Space, n.Local)
				}
			}
			// LibreOffice reads the prefix of some values as a namespace,
			// that of formulas, of:=, and of the set of view settings,
			// ooo:view-settings, and skips them when it is not declared.
			own := map[string]bool{}
			for _, a := range se.Attr {
				if a.Name.Space == "xmlns" {
					own[a.Name.Local] = true
				}
			}
			declared = append(declared, own)
			for _, a := range se.Attr {
				qname := a.Name.Local == "formula" && strings.HasSuffix(a.Name.Space, ":table:1.0") ||
					a.Name.Local == "name" && se.Name.Local == "config-item-set"
				prefix, _, ok := strings.Cut(a.Value, ":")
				if !qname || !ok {
					continue
				}
				found := false
				for _, m := range declared {
					found = found || m[prefix]
				}
				if !found {
					t.Errorf("%s: prefix %s of the value %q not declared", name, prefix, a.Value)
				}
			}
		case xml.EndElement:
			depth--
			declared = declared[:len(declared)-1]
		}
	}
	if roots != 1 {
		t.Errorf("%s: %d root elements", name, roots)
	}
}

// TestPackages checks the structure of each package kells writes: every
// XML part well formed, every part with a content type (OOXML) or listed
// in the manifest (ODF), every relationship to a part that exists, and the
// first entry where programs that identify files look for it.
func TestPackages(t *testing.T) {
	t.Parallel()

	for _, f := range files(t) {
		check(t, f.SetCustomProperty("Client", "ACME"))
		addContent(t, f)
		if pres, ok := f.(*Presentation); ok {
			s := pres.AddSlide()
			addParagraph(t, s.AddShape(Ellipse, Rect{Width: Cm(4), Height: Cm(2)}), "shape")
			check(t, s.AddLine(Point{Cm(5), Cm(5)}, Point{0, 0}).SetArrowheads(ArrowStealth, ArrowOpen))
			pic, err := s.AddPicture(Rect{}, testPNG(t, 8, 8))
			check(t, err)
			pic.SetAltText("picture")
			_, err = s.AddLinkedPicture(Rect{Width: Cm(2), Height: Cm(2)}, "linked.png")
			check(t, err)
			tb, err := s.AddTable(Rect{X: Cm(1), Y: Cm(1), Width: Cm(8), Height: Cm(3)}, 2, 2)
			check(t, err)
			check(t, tb.MergeCells(1, 1, 2, 1))
			cell, _ := tb.Cell(1, 2)
			cell.AddParagraph("").AddLink("table link", "https://example.com/table")
			s.SetNotes("notes")
			s.AddNotesParagraph("").AddLink("notes link", "https://example.com/notes")
			s.SetBackgroundColor(RGB(0xDD, 0xEB, 0xF7))
			hidden := pres.AddSlide()
			hidden.SetHidden(true)
			check(t, hidden.SetBackgroundPicture(testPNG(t, 8, 8), false))
			check(t, pres.SetThemeFonts("Georgia", "Trebuchet MS"))
			title, err := pres.AddSlideWithLayout(TitleLayout)
			check(t, err)
			check(t, title.SetTitle("title"))
			content, err := pres.AddSlideWithLayout(TitleContentLayout)
			check(t, err)
			check(t, content.SetTitle("content"))
			item, err := content.AddContentParagraph("item ", 2)
			check(t, err)
			item.AddLink("link", "https://example.com/item")
		}
		if doc, ok := f.(*Document); ok {
			tb, err := doc.AddTable(2, 2)
			check(t, err)
			check(t, tb.MergeCells(1, 1, 1, 2))
			cell, _ := tb.Cell(1, 1)
			cell.AddParagraph("").AddLink("cell link", "https://example.com")
			cell.SetFillColor(RGB(0xDD, 0xEB, 0xF7))
			pp := doc.AddParagraph("pictures ")
			inline, err := pp.AddPicture(Rect{}, testPNG(t, 4, 4))
			check(t, err)
			inline.SetAltText("picture")
			floating, err := pp.AddPicture(Rect{X: Cm(1), Width: Cm(2), Height: Cm(2)}, testPNG(t, 4, 4))
			check(t, err)
			check(t, floating.SetWrap(WrapSquare))
			_, err = pp.AddLinkedPicture(Rect{Width: Cm(1), Height: Cm(1)}, "linked.png")
			check(t, err)
			bullets := doc.AddBulletList()
			check(t, bullets.SetPictureBullet(1, testPNG(t, 4, 4)))
			bullets.AddItem("picture", 1)
			bullets.AddItem("bullet", 2)
			numbers := doc.AddNumberedList()
			numbers.AddItem("one", 1)
			check(t, numbers.AddItem("restarted", 1).SetNumberingRestart(4))
			check(t, doc.AddParagraph("next column").SetBreakBefore(ColumnBreak))
			check(t, doc.SetColumns(2, Cm(1)))
			check(t, doc.SetWatermark("DRAFT"))
			for _, kind := range []HeaderKind{AllPages, FirstPage, EvenPages} {
				h, err := doc.AddHeader(kind)
				check(t, err)
				h.AddParagraph("header ").AddLink("link", "https://example.com/header")
				_, err = h.AddParagraph("").AddPicture(Rect{}, testPNG(t, 4, 4))
				check(t, err)
				_, err = h.AddTable(1, 2)
				check(t, err)
				f, err := doc.AddFooter(kind)
				check(t, err)
				fp := f.AddParagraph("page ")
				_, err = fp.AddPageNumber()
				check(t, err)
				_, err = fp.AddPageCount()
				check(t, err)
				check(t, fp.SetList(numbers, 1))
			}
		}
		if book, ok := f.(*Workbook); ok {
			types, _ := book.AddSheet("Types")
			check(t, types.SetCellBool("A1", true))
			check(t, types.SetCellDate("B1", time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)))
			check(t, types.SetCellLink("C1", "site", "https://example.com"))
			styled, err := types.Range("A1:D2")
			check(t, err)
			styled.SetBold(true)
			styled.SetFillColor(RGB(0xDD, 0xEB, 0xF7))
			check(t, styled.SetBorder(BorderOutline, BorderMedium, RGB(0, 0, 0)))
			check(t, styled.SetNumberFormat("#,##0.00 €"))
			merged, _ := types.Range("E1:F2")
			check(t, merged.Merge())
			check(t, types.SetColumnWidth("A:B", Cm(3)))
			check(t, types.SetRowHidden(3, true))
			check(t, types.SetFrozenPanes(1, 1))
			types.SetTabColor(RGB(0xC0, 0, 0))
			check(t, book.SetActiveSheet(types))
			check(t, types.SetCellFormula("G1", `IF(SUM(A1:B2)>1,"big",CONCAT("a","b"))`))
			check(t, types.SetArrayFormula("H1:H2", "A1:A2*2"))
		}
		var b bytes.Buffer
		if err := f.Write(&b); err != nil {
			t.Fatal(err)
		}
		parts, names := readZip(t, b.Bytes())
		for name, data := range parts {
			if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
				wellFormed(t, f.Format().String()+": "+name, data)
			}
		}
		if isODF(f.Format()) {
			checkODF(t, f.Format(), parts, names)
		} else {
			checkOOXML(t, f.Format(), parts, names)
		}
	}
}

func checkODF(t *testing.T, f Format, parts map[string][]byte, names []string) {
	if names[0] != "mimetype" || string(parts["mimetype"]) != f.MediaType() {
		t.Errorf("%v: first entry %s", f, names[0])
	}
	var manifest struct {
		Entries []struct {
			Path string `xml:"full-path,attr"`
			Type string `xml:"media-type,attr"`
		} `xml:"file-entry"`
	}
	if err := xml.Unmarshal(parts["META-INF/manifest.xml"], &manifest); err != nil {
		t.Fatalf("%v: manifest: %v", f, err)
	}
	listed := map[string]bool{}
	for _, e := range manifest.Entries {
		listed[e.Path] = true
		if e.Path == "/" && e.Type != f.MediaType() {
			t.Errorf("%v: manifest gives the package the type %s", f, e.Type)
		}
		if e.Path != "/" && parts[e.Path] == nil {
			t.Errorf("%v: manifest lists %s, missing", f, e.Path)
		}
	}
	for _, name := range names {
		if name != "mimetype" && name != "META-INF/manifest.xml" && !listed[name] {
			t.Errorf("%v: %s not in the manifest", f, name)
		}
	}
	for _, need := range []string{"content.xml", "meta.xml"} {
		if parts[need] == nil {
			t.Errorf("%v: no %s", f, need)
		}
	}
}

func checkOOXML(t *testing.T, f Format, parts map[string][]byte, names []string) {
	if names[0] != "[Content_Types].xml" {
		t.Errorf("%v: first entry %s", f, names[0])
	}
	var types struct {
		Defaults []struct {
			Extension string `xml:",attr"`
		} `xml:"Default"`
		Overrides []struct {
			PartName string `xml:",attr"`
		} `xml:"Override"`
	}
	if err := xml.Unmarshal(parts["[Content_Types].xml"], &types); err != nil {
		t.Fatalf("%v: content types: %v", f, err)
	}
	exts := make([]string, 0, len(types.Defaults))
	overrides := make([]string, 0, len(types.Overrides))
	for _, d := range types.Defaults {
		exts = append(exts, d.Extension)
	}
	for _, o := range types.Overrides {
		name := strings.TrimPrefix(o.PartName, "/")
		overrides = append(overrides, name)
		if parts[name] == nil {
			t.Errorf("%v: content type of %s, missing", f, name)
		}
	}
	for _, name := range names {
		if name == "[Content_Types].xml" {
			continue
		}
		ext := strings.TrimPrefix(path.Ext(name), ".")
		if !slices.Contains(overrides, name) && !slices.Contains(exts, ext) {
			t.Errorf("%v: %s has no content type", f, name)
		}
		if strings.HasSuffix(name, ".rels") {
			checkRels(t, f, name, parts)
		}
	}
	for _, need := range []string{"_rels/.rels", "docProps/core.xml", "docProps/app.xml", "docProps/custom.xml"} {
		if parts[need] == nil {
			t.Errorf("%v: no %s", f, need)
		}
	}
}

// checkRels checks that the targets of the relationships part name exist,
// and that their IDs are unique.
func checkRels(t *testing.T, f Format, name string, parts map[string][]byte) {
	var rels struct {
		Rels []struct {
			ID         string `xml:"Id,attr"`
			Target     string `xml:",attr"`
			TargetMode string `xml:",attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(parts[name], &rels); err != nil {
		t.Fatalf("%v: %s: %v", f, name, err)
	}
	// _rels/.rels is of the package; word/_rels/document.xml.rels of
	// word/document.xml, whose folder its targets are relative to.
	source := path.Dir(path.Dir(name))
	ids := map[string]bool{}
	for _, r := range rels.Rels {
		target := path.Join(source, r.Target)
		if r.TargetMode != "External" && parts[target] == nil {
			t.Errorf("%v: %s targets %s, missing", f, name, target)
		}
		if ids[r.ID] {
			t.Errorf("%v: %s: ID %s twice", f, name, r.ID)
		}
		ids[r.ID] = true
	}
}

// TestNoCustomPart checks that a file without custom properties has no
// part for them.
func TestNoCustomPart(t *testing.T) {
	t.Parallel()

	doc, _ := NewDocument(Docx)
	var b bytes.Buffer
	if err := doc.Write(&b); err != nil {
		t.Fatal(err)
	}
	parts, _ := readZip(t, b.Bytes())
	if parts["docProps/custom.xml"] != nil {
		t.Error("custom.xml written without custom properties")
	}
}
