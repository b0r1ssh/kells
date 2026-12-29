package opc

import (
	"cmp"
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
	k := NewKeeper(zr, format, main, skip)
	if k == nil {
		return nil
	}
	k.Add(main, rels, kept)
	if len(k.o.Parts) == 0 {
		return nil
	}
	return k.o
}

// Keeper gathers the parts of a file its writer copies, as Keep does, from
// several parts the writer writes again.
type Keeper struct {
	zr    *zipx.Reader
	types func(name string) string
	skip  func(contentType string) bool
	o     *model.Original
	kept  map[string]string // the name of each part kept, or tried, "" for one left out
}

// NewKeeper returns a Keeper of the parts of zr, as Keep takes them; nil
// when the file has no content types.
func NewKeeper(zr *zipx.Reader, format, main string, skip func(contentType string) bool) *Keeper {
	types, err := readContentTypes(zr)
	if err != nil {
		return nil
	}
	return &Keeper{zr: zr, types: types, skip: skip, o: &model.Original{Format: format, Main: main}, kept: map[string]string{strings.ToLower(main): main}}
}

// Original returns the parts gathered, none when there are none.
func (k *Keeper) Original() *model.Original { return k.o }

// Add gathers the parts that source, a part the writer writes again, points
// to by the relationships of rels whose type kept keeps, and those they
// point to in turn. It returns these relationships, the external ones
// included, their targets given by name. Those of the main part mark its
// parts with their type and the ID of the relationship.
func (k *Keeper) Add(source string, rels []Rel, kept func(relType string) bool) []model.OriginalLink {
	var out []model.OriginalLink
	from := len(k.o.Parts)
	for _, rel := range rels {
		if !kept(rel.Type) {
			continue
		}
		r := model.OriginalLink{ID: rel.ID, Kind: rel.Type, Target: rel.Target, External: rel.External}
		if r.ToPart() {
			n := len(k.o.Parts)
			if r.Target = k.part(Resolve(source, rel.Target)); r.Target == "" || r.Target == k.o.Main {
				continue
			}
			if source == k.o.Main && len(k.o.Parts) > n {
				k.o.Links = append(k.o.Links, r)
			}
		}
		out = append(out, r)
	}
	// The parts those point to, and so on.
	for i := from; i < len(k.o.Parts); i++ {
		var follow []model.OriginalLink
		for _, r := range k.o.Parts[i].Links {
			if r.ToPart() {
				if r.Target = k.part(r.Target); r.Target == "" {
					continue
				}
			}
			follow = append(follow, r)
		}
		k.o.Parts[i].Links = follow
	}
	return out
}

// part keeps the part called name, unless it is already, and returns its
// name in the package, "" for a part left out.
func (k *Keeper) part(name string) string {
	if _, ok := k.kept[strings.ToLower(name)]; !ok {
		k.read(name)
	}
	return k.kept[strings.ToLower(name)]
}

// read reads the part called name and its relationships, their targets by
// name, not followed yet.
func (k *Keeper) read(name string) {
	key := strings.ToLower(name)
	k.kept[key] = ""
	f, typ := k.zr.File(name), k.types(name)
	if f == nil || typ == "" || k.skip != nil && k.skip(typ) {
		return
	}
	part, ok := ReadPart(k.zr, name)
	if !ok {
		return
	}
	part.MediaType = typ
	k.kept[key] = part.Name
	k.o.Parts = append(k.o.Parts, *part)
}

// ReadPart reads the part called name of zr, which has it, and its relationships,
// their targets by name; false when it cannot be read.
func ReadPart(zr *zipx.Reader, name string) (*model.OriginalPart, bool) {
	data, err := zr.ReadFile(name)
	if err != nil {
		return nil, false
	}
	rels, err := ReadRels(zr, name)
	if err != nil {
		return nil, false
	}
	part := &model.OriginalPart{Name: strings.TrimPrefix(zr.File(name).Name, "/"), Data: data}
	for _, pr := range rels {
		r := model.OriginalLink{ID: pr.ID, Kind: pr.Type, Target: pr.Target, External: pr.External}
		if r.ToPart() {
			r.Target = Resolve(name, pr.Target)
		}
		part.Links = append(part.Links, r)
	}
	return part, true
}

// Kept returns the parts of o, kept from a file of format, for the writer
// of that format, which writes parts, main among them, the relationships
// main gets to them, and the names they take; nothing for o kept from
// another format. A part kept named as one of parts takes another name.
func Kept(o *model.Original, format, main string, parts []Part) ([]Part, []Rel, map[string]string) {
	if o = o.Of(format); o == nil {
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
		kept = append(kept, Part{Name: name, ContentType: p.MediaType, Write: Bytes(p.Data)})
		if len(p.Links) > 0 {
			rels := make([]Rel, len(p.Links))
			for j, r := range p.Links {
				rels[j] = Rel{ID: r.ID, Type: r.Kind, Target: r.Target, External: r.External}
				switch {
				case !r.ToPart():
				case r.Target == o.Main:
					rels[j].Target = RelTarget(name, main)
				default: // to a part kept, or else to one of those written
					rels[j].Target = RelTarget(name, cmp.Or(names[r.Target], r.Target))
				}
			}
			kept = append(kept, RelsPart(name, rels))
		}
		if l, ok := o.Link(p.Name); ok {
			mainRels = append(mainRels, Rel{ID: "rIdKept" + strconv.Itoa(i+1), Type: l.Kind, Target: RelTarget(main, name)})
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
