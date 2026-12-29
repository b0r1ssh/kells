package opc

import (
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// ReadXML reads the XML part called name of zr: fn gets the reader inside
// its root element.
func ReadXML(zr *zipx.Reader, name string, fn func(x *xmlx.Reader) error) error {
	return ReadXMLRoot(zr, name, func(x *xmlx.Reader, _ xml.StartElement) error { return fn(x) })
}

// ReadXMLRoot reads the XML part called name of zr: fn gets the reader
// inside its root element, and that element.
func ReadXMLRoot(zr *zipx.Reader, name string, fn func(x *xmlx.Reader, root xml.StartElement) error) error {
	return readXML(zr, name, xmlx.NewReader, fn)
}

// ReadRaw is ReadXMLRoot with a reader that gives elements back as the part
// writes them: see xmlx.Reader.Raw.
func ReadRaw(zr *zipx.Reader, name string, fn func(x *xmlx.Reader, root xml.StartElement) error) error {
	return readXML(zr, name, xmlx.NewRawReader, fn)
}

func readXML(zr *zipx.Reader, name string, newReader func(io.Reader) *xmlx.Reader, fn func(x *xmlx.Reader, root xml.StartElement) error) error {
	if zr.File(name) == nil {
		return fmt.Errorf("%w: %s is missing", errs.ErrCorrupt, name)
	}
	rc, err := zr.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := newReader(rc)
	root, err := x.Root()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := fn(x, root); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ReadRels reads the relationships of the part called name, "" standing
// for the package, those to targets out of the package marked External. A
// part without relationships has none.
func ReadRels(zr *zipx.Reader, name string) ([]Rel, error) {
	relsName := RelsName(name)
	if zr.File(relsName) == nil {
		return nil, nil
	}
	var rels []Rel
	err := ReadXML(zr, relsName, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != (xml.Name{Space: NSRelationships, Local: "Relationship"}) {
				return nil
			}
			var r Rel
			mode, _ := xmlx.Attr(se, "", "TargetMode")
			r.External = mode == "External"
			r.ID, _ = xmlx.Attr(se, "", "Id")
			r.Type, _ = xmlx.Attr(se, "", "Type")
			r.Target, _ = xmlx.Attr(se, "", "Target")
			r.Type = strings.TrimSpace(r.Type)
			if r.Target != "" {
				rels = append(rels, r)
			}
			return nil
		})
	})
	return rels, err
}

// relStrictOfficeDocument is the type of the relationship to the main part
// of a file of strict Office Open XML.
const relStrictOfficeDocument = "http://purl.oclc.org/ooxml/officeDocument/relationships/officeDocument"

// MainPart returns the name of the main part of the package, the target of
// its officeDocument relationship, and the content type that
// [Content_Types].xml gives it.
func MainPart(zr *zipx.Reader) (name, contentType string, err error) {
	rels, err := ReadRels(zr, "")
	if err != nil {
		return "", "", err
	}
	for _, r := range rels {
		if r.Type == RelOfficeDocument && !r.External {
			name = Resolve("", r.Target)
			break
		}
		if r.Type == relStrictOfficeDocument {
			return "", "", fmt.Errorf("strict Office Open XML: %w", errs.ErrUnsupported)
		}
	}
	if name == "" {
		return "", "", fmt.Errorf("%w: no main part", errs.ErrCorrupt)
	}
	contentType, err = ContentType(zr, name)
	return name, contentType, err
}

// ContentType returns the content type [Content_Types].xml gives the part
// called name: its override, or the default of its extension.
func ContentType(zr *zipx.Reader, name string) (string, error) {
	types, err := readContentTypes(zr)
	if err != nil {
		return "", err
	}
	return types(name), nil
}

// readContentTypes reads [Content_Types].xml, and returns the function
// that gives the content type of the part called name: its override, or
// the default of its extension.
func readContentTypes(zr *zipx.Reader) (func(name string) string, error) {
	overrides, defaults := map[string]string{}, map[string]string{}
	err := ReadXML(zr, "[Content_Types].xml", func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space != NSContentTypes {
				return nil
			}
			ct, _ := xmlx.Attr(se, "", "ContentType")
			ct = strings.TrimSpace(ct)
			switch se.Name.Local {
			case "Override":
				if pn, _ := xmlx.Attr(se, "", "PartName"); overrides[strings.ToLower(strings.TrimPrefix(pn, "/"))] == "" {
					overrides[strings.ToLower(strings.TrimPrefix(pn, "/"))] = ct
				}
			case "Default":
				if e, _ := xmlx.Attr(se, "", "Extension"); defaults[strings.ToLower(e)] == "" {
					defaults[strings.ToLower(e)] = ct
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return func(name string) string {
		name = strings.ToLower(strings.TrimPrefix(name, "/"))
		if ct := overrides[name]; ct != "" {
			return ct
		}
		return defaults[strings.TrimPrefix(path.Ext(name), ".")]
	}, nil
}
