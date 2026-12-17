package opc

import (
	"encoding/xml"
	"fmt"
	"path"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// readXML reads the XML part called name of zr: fn gets the reader inside
// its root element.
func readXML(zr *zipx.Reader, name string, fn func(x *xmlx.Reader) error) error {
	rc, err := zr.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if err := fn(x); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// ReadRels reads the relationships of the part called name, "" standing
// for the package. A part without relationships has none.
func ReadRels(zr *zipx.Reader, name string) ([]Rel, error) {
	relsName := RelsName(name)
	if zr.File(relsName) == nil {
		return nil, nil
	}
	var rels []Rel
	err := readXML(zr, relsName, func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name != (xml.Name{Space: NSRelationships, Local: "Relationship"}) {
				return nil
			}
			if mode, _ := xmlx.Attr(se, "", "TargetMode"); mode == "External" {
				return nil
			}
			var r Rel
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

// MainPart returns the name of the main part of the package, the target of
// its officeDocument relationship, and the content type that
// [Content_Types].xml gives it.
func MainPart(zr *zipx.Reader) (name, contentType string, err error) {
	rels, err := ReadRels(zr, "")
	if err != nil {
		return "", "", err
	}
	for _, r := range rels {
		if r.Type == RelOfficeDocument {
			name = resolve("", r.Target)
			break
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
	ext := strings.TrimPrefix(path.Ext(name), ".")
	var override, byExt string
	err := readXML(zr, "[Content_Types].xml", func(x *xmlx.Reader) error {
		return x.Children(func(se xml.StartElement) error {
			if se.Name.Space != NSContentTypes {
				return nil
			}
			ct, _ := xmlx.Attr(se, "", "ContentType")
			switch se.Name.Local {
			case "Override":
				if pn, _ := xmlx.Attr(se, "", "PartName"); strings.EqualFold(strings.TrimPrefix(pn, "/"), name) {
					override = ct
				}
			case "Default":
				if e, _ := xmlx.Attr(se, "", "Extension"); strings.EqualFold(e, ext) {
					byExt = ct
				}
			}
			return nil
		})
	})
	if err != nil {
		return "", err
	}
	if override != "" {
		return strings.TrimSpace(override), nil
	}
	return strings.TrimSpace(byExt), nil
}
