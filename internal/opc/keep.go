package opc

import (
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// Keep returns the parts of zr the writer of format copies when it writes
// again what it read: those that main, the main part, points to by the
// relationships of rels whose type kept keeps, and those they point to in
// turn, but main and the parts of a content type skip skips, which the
// writer writes again. A part that cannot be read, or that has no content
// type, is left out, with the relationships to it.
func Keep(zr *zipx.Reader, format, main string, rels []Rel, kept func(relType string) bool, skip func(contentType string) bool) *model.Original {
	types, err := readContentTypes(zr)
	if err != nil {
		return nil
	}
	o := &model.Original{Format: format, Main: main}
	queued := map[string]bool{strings.ToLower(main): true}
	type item struct{ name, relType string }
	var queue []item
	usable := func(name string) bool {
		return zr.File(name) != nil && types(name) != "" && (skip == nil || !skip(types(name)))
	}
	for _, rel := range rels {
		name := Resolve(main, rel.Target)
		if rel.External || !kept(rel.Type) || queued[strings.ToLower(name)] || !usable(name) {
			continue
		}
		queued[strings.ToLower(name)] = true
		queue = append(queue, item{name, rel.Type})
	}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		data, err := zr.ReadFile(it.name)
		if err != nil {
			continue
		}
		prs, err := ReadRels(zr, it.name)
		if err != nil {
			continue
		}
		part := model.OriginalPart{Name: zr.File(it.name).Name, Type: types(it.name), Data: data, RelType: it.relType}
		part.Name = strings.TrimPrefix(part.Name, "/")
		for _, pr := range prs {
			r := model.OriginalRel{ID: pr.ID, Type: pr.Type, Target: pr.Target, External: pr.External}
			if !pr.External {
				r.Target = Resolve(it.name, pr.Target)
				if !strings.EqualFold(r.Target, main) {
					if !usable(r.Target) {
						continue
					}
					if f := zr.File(r.Target); f != nil {
						r.Target = strings.TrimPrefix(f.Name, "/")
					}
					if !queued[strings.ToLower(r.Target)] {
						queued[strings.ToLower(r.Target)] = true
						queue = append(queue, item{name: r.Target})
					}
				} else {
					r.Target = main
				}
			}
			part.Rels = append(part.Rels, r)
		}
		o.Parts = append(o.Parts, part)
	}
	if len(o.Parts) == 0 {
		return nil
	}
	return o
}

// Kept returns the parts of o, kept from a file of format, for the writer
// of that format, which writes parts, main among them, the relationships
// main gets to them, and the names they take; nothing for o kept from
// another format. A part kept named as one of parts takes another name.
func Kept(o *model.Original, format, main string, parts []Part) ([]Part, []Rel, map[string]string) {
	if o == nil || o.Format != format {
		return nil, nil, nil
	}
	taken := map[string]bool{"[content_types].xml": true, strings.ToLower(RelsName(main)): true}
	for _, p := range parts {
		taken[strings.ToLower(p.Name)] = true
	}
	names := make(map[string]string, len(o.Parts))
	for i, p := range o.Parts {
		name := p.Name
		for n := 1; taken[strings.ToLower(name)] || taken[strings.ToLower(RelsName(name))]; n++ {
			dir, file := path.Split(p.Name)
			name = dir + "kept" + strconv.Itoa(i+1) + "-" + strconv.Itoa(n) + "-" + file
		}
		taken[strings.ToLower(name)] = true
		names[p.Name] = name
	}
	var kept []Part
	var mainRels []Rel
	for i, p := range o.Parts {
		name := names[p.Name]
		kept = append(kept, Part{Name: name, ContentType: p.Type, Write: Bytes(p.Data)})
		if len(p.Rels) > 0 {
			rels := make([]Rel, len(p.Rels))
			for j, r := range p.Rels {
				rels[j] = Rel{ID: r.ID, Type: r.Type, Target: r.Target, External: r.External}
				switch {
				case r.External:
				case r.Target == o.Main:
					rels[j].Target = RelTarget(name, main)
				default:
					rels[j].Target = RelTarget(name, names[r.Target])
				}
			}
			kept = append(kept, RelsPart(name, rels))
		}
		if p.RelType != "" {
			mainRels = append(mainRels, Rel{ID: "rIdKept" + strconv.Itoa(i+1), Type: p.RelType, Target: RelTarget(main, name)})
		}
	}
	return kept, mainRels, names
}

// RelTarget returns the target of a relationship of the part called from
// to the part called to: its name relative to the folder of from.
func RelTarget(from, to string) string {
	var fromDir []string
	if d := path.Dir(from); d != "." {
		fromDir = strings.Split(d, "/")
	}
	toParts := strings.Split(to, "/")
	i := 0
	for i < len(fromDir) && i < len(toParts)-1 && fromDir[i] == toParts[i] {
		i++
	}
	return strings.Repeat("../", len(fromDir)-i) + strings.Join(toParts[i:], "/")
}

// Bytes returns a function that writes b, the content of a part copied.
func Bytes(b []byte) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	}
}
