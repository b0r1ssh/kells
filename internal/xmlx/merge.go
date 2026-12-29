package xmlx

import (
	"bytes"
	"slices"
	"strings"
)

// Order gives, by the local name of an element, those of the elements it holds, in
// the order its schema has them: those of which it holds one alone together, between
// bars.
type Order map[string][]string

// Merge returns raw, an element of a file, with what is changes of was: the elements
// that a writer writes for what it read of raw, and for what takes its place. What
// both have alike, and what the writer does not know, stays as raw has it. An element
// that order has not is taken whole from is when it changes, and so is one that holds
// an element that order does not name in it, when that one changes.
func Merge(raw, was, is []byte, order Order) []byte {
	if bytes.Equal(was, is) {
		return raw
	}
	before, rawTag, rawKids, ok := Split(raw)
	_, wasTag, wasKids, wasOK := Split(was)
	_, isTag, isKids, isOK := Split(is)
	name := localName(isTag)
	names, known := order[name]
	if !ok || !wasOK || !isOK || !known || localName(rawTag) != name || localName(wasTag) != name {
		return is
	}
	wasAttrs, isAttrs := attrsOf(wasTag), attrsOf(isTag)
	for _, a := range slices.Concat(wasAttrs, isAttrs) {
		if value := valueOf(isAttrs, a[0]); value != valueOf(wasAttrs, a[0]) {
			rawTag = setAttr(rawTag, a[0], value)
		}
	}
	of := func(pieces []Piece, rank int) (among []Piece) {
		for _, p := range pieces {
			if rankOf(names, p.Name) == rank {
				among = append(among, p)
			}
		}
		return among
	}
	if !slices.EqualFunc(of(wasKids, -1), of(isKids, -1), samePiece) {
		return is
	}
	for rank := range names {
		w, i, r := of(wasKids, rank), of(isKids, rank), of(rawKids, rank)
		if slices.EqualFunc(w, i, samePiece) {
			continue
		}
		if len(r) == len(w) {
			i = mergeAll(r, w, i, order)
		}
		// In the place of those it has, or before the first of those that follow.
		at := slices.IndexFunc(rawKids, func(p Piece) bool { return rankOf(names, p.Name) >= rank })
		if at < 0 {
			at = len(rawKids)
		}
		rest := slices.DeleteFunc(slices.Clone(rawKids[at:]), func(p Piece) bool { return rankOf(names, p.Name) == rank })
		rawKids = slices.Concat(rawKids[:at], i, rest)
	}
	return append(bytes.Clone(before), Join(rawTag, rawKids)...)
}

func samePiece(a, b Piece) bool { return bytes.Equal(a.Data, b.Data) }

// mergeAll does so with elements that follow each other, those of raw one for each of
// was: is with those of raw in place of its first ones and of its last ones that was
// has alike, and those between them merged when both have as many.
func mergeAll(raw, was, is []Piece, order Order) []Piece {
	merged := slices.Clone(is)
	first, last, n := 0, 0, min(len(was), len(is))
	for ; first < n && samePiece(was[first], is[first]); first++ {
		merged[first] = raw[first]
	}
	for ; last < n-first && samePiece(was[len(was)-1-last], is[len(is)-1-last]); last++ {
		merged[len(is)-1-last] = raw[len(raw)-1-last]
	}
	if len(was) == len(is) {
		for i := first; i < n-last; i++ {
			merged[i].Data = Merge(raw[i].Data, was[i].Data, is[i].Data, order)
		}
	}
	return merged
}

// rankOf returns the place in names, an element of an Order, of the element name, -1
// for none.
func rankOf(names []string, name string) int {
	return slices.IndexFunc(names, func(choice string) bool { return slices.Contains(strings.Split(choice, "|"), name) })
}

// localName returns the local name of the element of the start tag tag.
func localName(tag []byte) string {
	name := tag[1:]
	if i := bytes.IndexAny(name, " \t\r\n/>"); i >= 0 {
		name = name[:i]
	}
	return string(name[bytes.IndexByte(name, ':')+1:])
}

// attrsOf returns the names and the values of the attributes of the start tag tag, as
// it writes them, quotes included.
func attrsOf(tag []byte) (attrs [][2]string) {
	for _, m := range attrRE.FindAllSubmatch(tag, -1) {
		attrs = append(attrs, [2]string{string(m[1]), string(m[2])})
	}
	return attrs
}

// valueOf returns the value of the attribute name among attrs, "" for none.
func valueOf(attrs [][2]string, name string) string {
	for _, a := range attrs {
		if a[0] == name {
			return a[1]
		}
	}
	return ""
}
