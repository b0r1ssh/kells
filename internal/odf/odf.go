// Package odf writes and reads the package of the OpenDocument formats
// (odt, odp, ods): its mimetype, its manifest and its meta.xml.
package odf

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Version is the version of ODF kells writes.
const Version = "1.3"

// Namespaces of ODF.
const (
	NSOffice       = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	NSMeta         = "urn:oasis:names:tc:opendocument:xmlns:meta:1.0"
	NSManifest     = "urn:oasis:names:tc:opendocument:xmlns:manifest:1.0"
	NSText         = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	NSTable        = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	NSStyle        = "urn:oasis:names:tc:opendocument:xmlns:style:1.0"
	NSDraw         = "urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
	NSPresentation = "urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
	NSDC           = "http://purl.org/dc/elements/1.1/"
	NSXLink        = "http://www.w3.org/1999/xlink"
)

// Media types of the three kinds of file.
const (
	MediaText         = "application/vnd.oasis.opendocument.text"
	MediaPresentation = "application/vnd.oasis.opendocument.presentation"
	MediaSpreadsheet  = "application/vnd.oasis.opendocument.spreadsheet"
)

// ODF has no category, company nor manager: LibreOffice keeps those of
// OOXML files as user-defined properties of these names, and gives them
// back to OOXML.
const (
	userCategory = "OOXMLCorePropertyCategory"
	userCompany  = "Company"
	userManager  = "Manager"
)

// Part is a file of a package to write, other than its mimetype and its
// manifest: its name and the function that writes its content.
type Part struct {
	Name  string
	Write func(w io.Writer) error
}

// Write writes a package of media type mime to w: the mimetype first, as
// ODF wants it, then the parts in their order, then the manifest, which
// lists them.
func Write(w io.Writer, mime string, parts []Part) error {
	zw := zipx.NewWriter(w)
	if err := zw.Stored("mimetype", []byte(mime)); err != nil {
		return err
	}
	listed := parts
	parts = append(parts[:len(parts):len(parts)], Part{Name: "META-INF/manifest.xml", Write: XML(func(x *xmlx.Writer) { writeManifest(x, mime, listed) })})
	for _, p := range parts {
		fw, err := zw.Create(p.Name)
		if err != nil {
			return err
		}
		if err := p.Write(fw); err != nil {
			return err
		}
	}
	return zw.Close()
}

// XML returns a function that writes an XML part: the declaration, then
// what fn writes.
func XML(fn func(x *xmlx.Writer)) func(io.Writer) error {
	return func(w io.Writer) error { return xmlx.WriteDocument(w, fn) }
}

func writeManifest(x *xmlx.Writer, mime string, parts []Part) {
	x.Start("manifest:manifest")
	x.Attr("xmlns:manifest", NSManifest)
	x.Attr("manifest:version", Version)
	x.Start("manifest:file-entry")
	x.Attr("manifest:full-path", "/")
	x.Attr("manifest:version", Version)
	x.Attr("manifest:media-type", mime)
	x.End()
	for _, p := range parts {
		x.Start("manifest:file-entry")
		x.Attr("manifest:full-path", p.Name)
		if strings.HasSuffix(p.Name, ".xml") {
			x.Attr("manifest:media-type", "text/xml")
		} else {
			x.Attr("manifest:media-type", "")
		}
		x.End()
	}
	x.End()
}

// Count is a count of the content stated by meta:document-statistic: the
// name of its attribute, such as "meta:word-count", and its value.
type Count struct {
	Attr string
	N    int
}

// MetaPart returns meta.xml for the properties of m, stating counts.
func MetaPart(m *model.Meta, counts []Count) Part {
	return Part{Name: "meta.xml", Write: XML(func(x *xmlx.Writer) { writeMeta(x, m, counts) })}
}

func leaf(x *xmlx.Writer, name, value string) {
	if value != "" {
		x.Leaf(name, value)
	}
}

// writeMeta writes meta.xml. The author is the initial creator, and the
// last author dc:creator, which LibreOffice updates on each save.
func writeMeta(x *xmlx.Writer, m *model.Meta, counts []Count) {
	x.Start("office:document-meta")
	x.Attr("xmlns:office", NSOffice)
	x.Attr("xmlns:meta", NSMeta)
	x.Attr("xmlns:dc", NSDC)
	x.Attr("xmlns:xlink", NSXLink)
	x.Attr("office:version", Version)
	x.Start("office:meta")
	leaf(x, "meta:generator", m.Application)
	leaf(x, "dc:title", m.Title)
	leaf(x, "dc:subject", m.Subject)
	leaf(x, "meta:initial-creator", m.Author)
	for _, k := range m.Keywords {
		x.Leaf("meta:keyword", k)
	}
	leaf(x, "dc:description", m.Description)
	leaf(x, "dc:language", m.Language)
	leaf(x, "dc:creator", m.LastModifiedBy)
	leaf(x, "meta:creation-date", xmlx.FormatDateTime(m.Created))
	leaf(x, "dc:date", xmlx.FormatDateTime(m.Modified))
	if m.Revision > 0 {
		x.Leaf("meta:editing-cycles", strconv.Itoa(m.Revision))
	}
	leaf(x, "meta:editing-duration", xmlx.FormatDuration(m.EditingTime))
	if len(counts) > 0 {
		x.Start("meta:document-statistic")
		for _, c := range counts {
			x.AttrInt(c.Attr, int64(c.N))
		}
		x.End()
	}
	named := map[string]bool{}
	for _, f := range []struct{ name, value string }{{userCategory, m.Category}, {userCompany, m.Company}, {userManager, m.Manager}} {
		if f.value != "" {
			userDefined(x, f.name, "string", f.value)
			named[f.name] = true
		}
	}
	for _, p := range m.Custom {
		if named[p.Name] {
			continue // the field wins over a custom property of its name
		}
		switch v := p.Value.(type) {
		case string:
			userDefined(x, p.Name, "string", v)
		case int64:
			userDefined(x, p.Name, "float", strconv.FormatInt(v, 10))
		case float64:
			userDefined(x, p.Name, "float", strconv.FormatFloat(v, 'g', -1, 64))
		case bool:
			userDefined(x, p.Name, "boolean", strconv.FormatBool(v))
		case time.Time:
			userDefined(x, p.Name, "date", xmlx.FormatDateTime(v))
		}
	}
	x.End()
	x.End()
}

func userDefined(x *xmlx.Writer, name, typ, value string) {
	x.Start("meta:user-defined")
	x.Attr("meta:name", name)
	x.Attr("meta:value-type", typ)
	x.Text(value)
	x.End()
}

// Mimetype returns the media type the package states in its mimetype
// file, "" when it has none.
func Mimetype(zr *zipx.Reader) (string, error) {
	if zr.File("mimetype") == nil {
		return "", nil
	}
	rc, err := zr.Open("mimetype")
	if err != nil {
		return "", err
	}
	defer rc.Close()
	// A media type is short: what follows its first 256 bytes is no part
	// of one.
	b, err := io.ReadAll(io.LimitReader(rc, 256))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// ReadMeta reads meta.xml, the properties of a package of media type mime.
// A package without meta.xml has none.
func ReadMeta(zr *zipx.Reader, mime string) (model.Meta, error) {
	var m model.Meta
	if zr.File("meta.xml") == nil {
		return m, nil
	}
	rc, err := zr.Open("meta.xml")
	if err != nil {
		return m, err
	}
	defer rc.Close()
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return m, fmt.Errorf("meta.xml: %w", err)
	}
	err = x.Children(func(se xml.StartElement) error {
		if se.Name != (xml.Name{Space: NSOffice, Local: "meta"}) {
			return nil
		}
		return x.Children(func(se xml.StartElement) error { return readMetaField(x, se, &m, mime) })
	})
	if err != nil {
		return m, fmt.Errorf("meta.xml: %w", err)
	}
	if m.Author == "" {
		m.Author = m.LastModifiedBy // files without meta:initial-creator
	}
	return m, nil
}

// readMetaField reads the child se of office:meta into m.
func readMetaField(x *xmlx.Reader, se xml.StartElement, m *model.Meta, mime string) error {
	if se.Name == (xml.Name{Space: NSMeta, Local: "document-statistic"}) {
		readStatistic(se, &m.Stats, mime)
		return nil
	}
	text, err := x.Text()
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(text)
	switch se.Name {
	case xml.Name{Space: NSMeta, Local: "generator"}:
		m.Application = trimmed
	case xml.Name{Space: NSDC, Local: "title"}:
		m.Title = trimmed
	case xml.Name{Space: NSDC, Local: "subject"}:
		m.Subject = trimmed
	case xml.Name{Space: NSMeta, Local: "initial-creator"}:
		m.Author = trimmed
	case xml.Name{Space: NSMeta, Local: "keyword"}:
		if trimmed != "" {
			m.Keywords = append(m.Keywords, trimmed)
		}
	case xml.Name{Space: NSDC, Local: "description"}:
		m.Description = trimmed
	case xml.Name{Space: NSDC, Local: "language"}:
		m.Language = trimmed
	case xml.Name{Space: NSDC, Local: "creator"}:
		m.LastModifiedBy = trimmed
	case xml.Name{Space: NSMeta, Local: "creation-date"}:
		m.Created = xmlx.ParseDateTime(trimmed)
	case xml.Name{Space: NSDC, Local: "date"}:
		m.Modified = xmlx.ParseDateTime(trimmed)
	case xml.Name{Space: NSMeta, Local: "editing-cycles"}:
		if n, err := strconv.Atoi(trimmed); err == nil && n > 0 {
			m.Revision = n
		}
	case xml.Name{Space: NSMeta, Local: "editing-duration"}:
		m.EditingTime = xmlx.ParseDuration(trimmed)
	case xml.Name{Space: NSMeta, Local: "user-defined"}:
		name, _ := xmlx.Attr(se, NSMeta, "name")
		typ, _ := xmlx.Attr(se, NSMeta, "value-type")
		readUserDefined(m, name, typ, text)
	}
	return nil
}

// readUserDefined reads the user-defined property name of type typ: the
// category, company and manager as LibreOffice keeps them, or a custom
// property.
func readUserDefined(m *model.Meta, name, typ, text string) {
	s := strings.TrimSpace(text)
	switch name {
	case "":
		return
	case userCategory:
		m.Category = s
		return
	case userCompany:
		m.Company = s
		return
	case userManager:
		m.Manager = s
		return
	}
	var v any = text
	switch typ {
	case "float", "percentage", "currency":
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			v = n // an integer, as kells writes them
			break
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return
		}
		v = f
	case "boolean":
		v = s == "true"
	case "date":
		t := xmlx.ParseDateTime(s)
		if t.IsZero() {
			return
		}
		v = t
	}
	m.Custom = append(m.Custom, model.Property{Name: name, Value: v})
}

// readStatistic reads the counts of meta:document-statistic, which count
// pages, tables and objects as fits the kind of file.
func readStatistic(se xml.StartElement, s *model.Stats, mime string) {
	for _, a := range se.Attr {
		if a.Name.Space != NSMeta {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(a.Value))
		if err != nil || n < 0 {
			continue
		}
		switch a.Name.Local {
		case "page-count":
			if mime == MediaPresentation {
				s.Slides = n
			} else {
				s.Pages = n
			}
		case "table-count":
			if mime == MediaSpreadsheet {
				s.Sheets = n
			} else {
				s.Tables = n
			}
		case "image-count":
			s.Images = n
		case "object-count":
			s.Objects = n
		case "paragraph-count":
			s.Paragraphs = n
		case "row-count":
			s.Lines = n
		case "word-count":
			s.Words = n
		case "character-count":
			s.CharactersWithSpaces = n
		case "non-whitespace-character-count":
			s.Characters = n
		case "cell-count":
			s.Cells = n
		}
	}
}
