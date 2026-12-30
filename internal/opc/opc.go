// Package opc writes and reads the package of the OOXML formats (docx,
// pptx, xlsx): its content types, its relationships and its property parts
// (docProps).
package opc

import (
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Namespaces of the package parts.
const (
	NSContentTypes  = "http://schemas.openxmlformats.org/package/2006/content-types"
	NSRelationships = "http://schemas.openxmlformats.org/package/2006/relationships"
	NSRelationship  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships" // r:id
	NSCore          = "http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
	NSExtended      = "http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"
	NSCustom        = "http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"
	NSVTypes        = "http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"
	NSDC            = "http://purl.org/dc/elements/1.1/"
	NSDCTerms       = "http://purl.org/dc/terms/"
	NSDCMIType      = "http://purl.org/dc/dcmitype/"
	NSXSI           = "http://www.w3.org/2001/XMLSchema-instance"
)

// NSDrawing is the namespace of DrawingML, which the three formats share.
const NSDrawing = "http://schemas.openxmlformats.org/drawingml/2006/main"

// Relationship types of the package.
const (
	RelOfficeDocument = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	RelCore           = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
	// RelCoreOld is the type some producers give the core properties.
	RelCoreOld  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/metadata/core-properties"
	RelExtended = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties"
	RelCustom   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/custom-properties"
)

// Relationship types that several formats share.
const (
	RelStyles    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	RelTheme     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"
	RelImage     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	RelHyperlink = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	RelCustomXML = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/customXml"
)

// Content types of the package parts.
const (
	TypeRelationships = "application/vnd.openxmlformats-package.relationships+xml"
	TypeCore          = "application/vnd.openxmlformats-package.core-properties+xml"
	TypeExtended      = "application/vnd.openxmlformats-officedocument.extended-properties+xml"
	TypeCustom        = "application/vnd.openxmlformats-officedocument.custom-properties+xml"
	TypeTheme         = "application/vnd.openxmlformats-officedocument.theme+xml"
)

// Part is a part of a package to write: its name, without a leading slash,
// its content type, and the function that writes its content.
type Part struct {
	Name        string
	ContentType string
	Write       func(w io.Writer) error
}

// Rel is a relationship of a part, or of the package, to a target. Its
// Target is relative to the folder of the part, or to the root of the
// package for a relationship of the package.
type Rel struct {
	ID       string
	Type     string
	Target   string
	External bool // a target outside the package, such as a URL
}

// Write writes a package of parts to w: [Content_Types].xml first, where
// programs that identify files look for it, then the parts in their order.
func Write(w io.Writer, parts []Part) error {
	zw := zipx.NewWriter(w)
	if err := writePart(zw, "[Content_Types].xml", contentTypes(parts)); err != nil {
		return err
	}
	for _, p := range parts {
		if err := writePart(zw, p.Name, p.Write); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writePart(zw *zipx.Writer, name string, write func(io.Writer) error) error {
	fw, err := zw.Create(name)
	if err != nil {
		return err
	}
	return write(fw)
}

// contentTypes writes [Content_Types].xml for parts: the relationship
// parts and the plain XML ones by their extension, the others by name.
func contentTypes(parts []Part) func(io.Writer) error {
	return XML(func(x *xmlx.Writer) {
		x.Start("Types")
		x.Attr("xmlns", NSContentTypes)
		for _, d := range [][2]string{{"rels", TypeRelationships}, {"xml", "application/xml"}} {
			x.Start("Default")
			x.Attr("Extension", d[0])
			x.Attr("ContentType", d[1])
			x.End()
		}
		for _, p := range parts {
			if p.ContentType == "" || p.ContentType == TypeRelationships {
				continue
			}
			x.Start("Override")
			x.Attr("PartName", "/"+p.Name)
			x.Attr("ContentType", p.ContentType)
			x.End()
		}
		x.End()
	})
}

// XML returns a function that writes an XML part: the declaration, then
// what fn writes.
func XML(fn func(x *xmlx.Writer)) func(io.Writer) error {
	return func(w io.Writer) error { return xmlx.WriteDocument(w, fn) }
}

// Static returns a function that writes s, a part that never changes.
func Static(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

// RelsName returns the name of the relationships part of the part called
// name, "" standing for the package: "word/document.xml" gives
// "word/_rels/document.xml.rels", and "" gives "_rels/.rels".
func RelsName(name string) string {
	dir, file := path.Split(name)
	return dir + "_rels/" + file + ".rels"
}

// RelsPart returns the relationships part of the part called name, ""
// standing for the package. A relationship without an ID gets "rId" and
// its rank, from 1.
func RelsPart(name string, rels []Rel) Part {
	return Part{Name: RelsName(name), ContentType: TypeRelationships, Write: XML(func(x *xmlx.Writer) {
		x.Start("Relationships")
		x.Attr("xmlns", NSRelationships)
		for i, r := range rels {
			id := r.ID
			if id == "" {
				id = "rId" + strconv.Itoa(i+1)
			}
			x.Start("Relationship")
			x.Attr("Id", id)
			x.Attr("Type", r.Type)
			x.Attr("Target", r.Target)
			if r.External {
				x.Attr("TargetMode", "External")
			}
			x.End()
		}
		x.End()
	})}
}

// Resolve returns the name of the part that target, a relationship target
// of the part called source ("" for the package), points to.
func Resolve(source, target string) string {
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(path.Clean(target), "/")
	}
	return strings.TrimPrefix(path.Join(path.Dir("/"+source), target), "/")
}
