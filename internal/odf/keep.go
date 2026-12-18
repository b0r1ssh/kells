package odf

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// ReadManifest reads the manifest of zr: the media type of each file and
// folder by its full path, which ends with a slash for a folder.
func ReadManifest(zr *zipx.Reader) (map[string]string, error) {
	rc, err := zr.Open("META-INF/manifest.xml")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	x := xmlx.NewReader(rc)
	if _, err := x.Root(); err != nil {
		return nil, fmt.Errorf("META-INF/manifest.xml: %w", err)
	}
	types := map[string]string{}
	err = x.Children(func(se xml.StartElement) error {
		if se.Name == (xml.Name{Space: NSManifest, Local: "file-entry"}) {
			if p := attr(se, NSManifest, "full-path"); p != "" {
				types[strings.TrimPrefix(p, "/")] = attr(se, NSManifest, "media-type")
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("META-INF/manifest.xml: %w", err)
	}
	return types, nil
}

// written are the files the writers write, and those of the folders the
// text points to, which they write again from what they read.
var written = map[string]bool{
	"mimetype": true, "content.xml": true, "styles.xml": true, "meta.xml": true, "META-INF/manifest.xml": true,
}

// dropped are the folders of files that no longer match the text once
// written again, or that the text points to: thumbnails, pictures, the
// pictures of objects and the layout cache, which LibreOffice makes again.
var dropped = []string{"Thumbnails/", "Pictures/", "ObjectReplacements/", "layout-cache"}

// isObject reports whether media is the media type of an object the text
// points to: a document inside the package, or an OLE object.
func isObject(media string) bool {
	return strings.HasPrefix(media, "application/vnd.oasis.opendocument.") ||
		strings.HasPrefix(media, "application/vnd.sun.xml.") && media != "application/vnd.sun.xml.ui.configuration" ||
		media == "application/vnd.sun.star.oleobject"
}

// Keep returns the files and folders of zr that the writer of format
// copies when it writes again what it read, such as settings.xml, the
// configuration of the user interface, macros and the RDF metadata, with
// their media types: all but the files the writer writes, those of the
// objects and pictures the text points to, thumbnails and signatures,
// which no longer match the content.
func Keep(zr *zipx.Reader, format string) *model.Original {
	types, err := ReadManifest(zr)
	if err != nil {
		return nil
	}
	var objects []string
	for name, media := range types {
		if name != "" && isObject(media) {
			objects = append(objects, name)
		}
	}
	skip := func(name string) bool {
		if written[name] || strings.HasPrefix(name, "META-INF/") && strings.Contains(name, "signatures") {
			return true
		}
		for _, prefix := range append(dropped, objects...) {
			if name == prefix || strings.HasSuffix(prefix, "/") && strings.HasPrefix(name, prefix) {
				return true
			}
		}
		return false
	}
	o := &model.Original{Format: format}
	listed := map[string]bool{}
	for _, f := range zr.Files() {
		name := strings.TrimPrefix(f.Name, "/")
		if skip(name) {
			continue
		}
		data, err := zr.ReadFile(f.Name)
		if err != nil {
			continue
		}
		listed[name] = true
		o.Parts = append(o.Parts, model.OriginalPart{Name: name, Type: types[name], Data: data})
	}
	var folders []string
	for name := range types {
		if strings.HasSuffix(name, "/") && name != "/" && !skip(name) && !listed[name] {
			folders = append(folders, name)
		}
	}
	sort.Strings(folders)
	for _, name := range folders {
		o.Parts = append(o.Parts, model.OriginalPart{Name: name, Type: types[name]})
	}
	if len(o.Parts) == 0 {
		return nil
	}
	return o
}

// Kept returns the parts of o, kept from a file of format, for the writer
// of that format, which writes parts; nothing for o kept from another
// format. A folder is listed in the manifest only.
func Kept(o *model.Original, format string, parts []Part) []Part {
	if o == nil || o.Format != format {
		return nil
	}
	taken := map[string]bool{}
	for _, p := range parts {
		taken[p.Name] = true
	}
	var kept []Part
	for _, p := range o.Parts {
		if taken[p.Name] || written[p.Name] {
			continue
		}
		data := p.Data
		kept = append(kept, Part{Name: p.Name, MediaType: p.Type, Write: func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}})
	}
	return kept
}
