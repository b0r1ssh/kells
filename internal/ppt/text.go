package ppt

import (
	"sort"
	"strconv"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/lcid"
	"github.com/b0r1ssh/kells/internal/model"
)

// textGroup is the text of a shape: the records that follow a
// TextHeaderAtom, up to the next one.
type textGroup struct {
	typ  uint16 // of the TextHeaderAtom: title, body, notes…
	recs []record
}

// textGroups splits the records recs into text groups.
func textGroups(recs []record) []textGroup {
	var out []textGroup
	for _, r := range recs {
		switch {
		case r.Type == rtTextHeaderAtom:
			out = append(out, textGroup{typ: binx.U16(r.Data, 0)})
		case len(out) > 0:
			g := &out[len(out)-1]
			g.recs = append(g.recs, r)
		}
	}
	return out
}

// chars returns the characters of the group as UTF-16 code units, which
// the offsets of its runs, links and fields count.
func (g *textGroup) chars() []uint16 {
	for _, r := range g.recs {
		switch r.Type {
		case rtTextCharsAtom:
			return binx.Units(r.Data)
		case rtTextBytesAtom: // the low bytes of UTF-16 code units
			u := make([]uint16, len(r.Data))
			for i, c := range r.Data {
				u[i] = uint16(c)
			}
			return u
		}
	}
	return nil
}

// The masks of a TextPFException.
const (
	pfBulletFlags = 0x000F // the masks for which bulletFlags is stored
	pfBulletFont  = 1 << 4
	pfBulletColor = 1 << 5
	pfBulletSize  = 1 << 6
	pfBulletChar  = 1 << 7
	pfLeftMargin  = 1 << 8
	pfIndent      = 1 << 10
	pfAlign       = 1 << 11
	pfLineSpacing = 1 << 12
	pfSpaceBefore = 1 << 13
	pfSpaceAfter  = 1 << 14
	pfDefaultTab  = 1 << 15
	pfFontAlign   = 1 << 16
	pfWrapFlags   = 0x000E0000 // charWrap, wordWrap and overflow
	pfTabStops    = 1 << 20
	pfTextDir     = 1 << 21
)

// The masks of a TextCFException; the bits of style are also those of
// its CFStyle.
const (
	cfBold      = 1 << 0
	cfItalic    = 1 << 1
	cfUnderline = 1 << 2
	// cfStyle are the masks for which fontStyle is stored. The
	// specification names some bits unused; Apache POI and LibreOffice
	// count all 16, and so does kells.
	cfStyle    = 0xFFFF
	cfTypeface = 1 << 16
	cfSize     = 1 << 17
	cfColor    = 1 << 18
	cfPosition = 1 << 19
	cfPP10Ext  = 1 << 20
	cfOldEA    = 1 << 21
	cfANSI     = 1 << 22
	cfSymbol   = 1 << 23
	cfNewEA    = 1 << 24
	cfCS       = 1 << 25
	cfPP11Ext  = 1 << 26
)

// pfRun is a run of paragraphs of a StyleTextPropAtom.
type pfRun struct {
	count     int
	level     uint16
	mask      uint32
	align     uint16
	lineSpace int16 // lineSpacing, spaceBefore and spaceAfter: a percentage, or minus master units
	before    int16
	after     int16
	margin    int16 // leftMargin: where the text starts, in master units
	indent    int16 // where the first line and its bullet start
	dir       uint16
}

// cfRun is a run of characters of a StyleTextPropAtom.
type cfRun struct {
	count int
	mask  uint32
	style uint16
	font  uint16
	size  int16
	color [4]byte // a ColorIndexStruct
	pos   int16   // a percentage of the size of the font above the line
	ea    uint16  // newEAFontRef, else oldEAFontRef
	cs    uint16  // csFontRef
}

// siRun is a run of a TextSpecialInfoAtom: the language of its text.
type siRun struct {
	count int
	lang  uint16 // an LCID, 0 when not stated
}

// readSI reads the runs of a TextSpecialInfoAtom, at most limit. It stops
// at a field whose size it does not know.
func readSI(b []byte, limit int) []siRun {
	var out []siRun
	for off := 0; off+8 <= len(b) && len(out) < limit; {
		r := siRun{count: int(min(binx.U32(b, off), uint32(limit)))}
		m := binx.U32(b, off+4)
		off += 8
		if m&0x1 != 0 { // spellInfo
			off += 2
		}
		if m&0x2 != 0 {
			r.lang = binx.U16(b, off)
			off += 2
		}
		for _, f := range []struct {
			mask uint32
			size int
		}{{0x4, 2}, {0x40, 2}, {0x20, 4}} { // altLang, bidi, pp10ext
			if m&f.mask != 0 {
				off += f.size
			}
		}
		if m&0x200 != 0 { // smart tags: a count, then their indexes
			off += 4 + 4*int(min(binx.U32(b, off), uint32(len(b))))
		}
		if off > len(b) {
			break
		}
		out = append(out, r)
		if m&^0x267 != 0 {
			break
		}
	}
	return out
}

// readPF reads the TextPFException at off of b into r, and returns where
// it ends.
func readPF(b []byte, off int, r *pfRun) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
	r.mask = m
	skip := func(mask uint32, n int) {
		if m&mask != 0 {
			off += n
		}
	}
	read := func(mask uint32, dst *uint16) {
		if m&mask != 0 {
			*dst = binx.U16(b, off)
			off += 2
		}
	}
	signed := func(mask uint32, dst *int16) {
		if m&mask != 0 {
			*dst = binx.I16(b, off)
			off += 2
		}
	}
	skip(pfBulletFlags, 2)
	skip(pfBulletChar, 2)
	skip(pfBulletFont, 2)
	skip(pfBulletSize, 2)
	skip(pfBulletColor, 4)
	read(pfAlign, &r.align)
	signed(pfLineSpacing, &r.lineSpace)
	signed(pfSpaceBefore, &r.before)
	signed(pfSpaceAfter, &r.after)
	signed(pfLeftMargin, &r.margin)
	signed(pfIndent, &r.indent)
	skip(pfDefaultTab, 2)
	if m&pfTabStops != 0 {
		off += 2 + 4*int(binx.U16(b, off))
	}
	skip(pfFontAlign, 2)
	skip(pfWrapFlags, 2)
	read(pfTextDir, &r.dir)
	return off, off <= len(b)
}

// readCF reads the TextCFException at off of b into r, and returns where
// it ends.
func readCF(b []byte, off int, r *cfRun) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
	r.mask = m
	read := func(mask uint32, dst *uint16) {
		if m&mask != 0 {
			*dst = binx.U16(b, off)
			off += 2
		}
	}
	read(cfStyle, &r.style)
	read(cfTypeface, &r.font)
	read(cfOldEA, &r.ea)
	read(cfANSI, new(uint16))
	read(cfSymbol, new(uint16))
	if m&cfSize != 0 {
		r.size = binx.I16(b, off)
		off += 2
	}
	if m&cfColor != 0 {
		if off <= len(b)-4 {
			copy(r.color[:], b[off:off+4])
		}
		off += 4
	}
	if m&cfPosition != 0 {
		r.pos = binx.I16(b, off)
		off += 2
	}
	if m&cfPP10Ext != 0 {
		off += 4
	}
	read(cfNewEA, &r.ea)
	read(cfCS, &r.cs)
	if m&cfPP11Ext != 0 {
		off += 4
	}
	return off, off <= len(b)
}

// parseStyles reads the StyleTextPropAtom b of a text of n characters.
// Its runs cover n characters, or n + 1 with the mark that ends the text,
// as PowerPoint writes them. Both are tried: the reading where both kinds
// of runs cover the text and that ends with the atom wins.
func parseStyles(b []byte, n int) ([]pfRun, []cfRun) {
	var best struct {
		pfs   []pfRun
		cfs   []cfRun
		score int
	}
	for _, want := range []int{n + 1, max(n, 1)} {
		pfs, cfs, covered, end := parseRuns(b, want)
		score := 0
		if covered {
			score = 1
			if end == len(b) {
				score = 2
			}
		}
		if best.pfs == nil || score > best.score {
			best.pfs, best.cfs, best.score = pfs, cfs, score
		}
	}
	return best.pfs, best.cfs
}

// parseRuns reads the runs of b that cover want characters. It reports
// whether both kinds of runs cover them, and where it ended.
func parseRuns(b []byte, want int) (pfs []pfRun, cfs []cfRun, covered bool, end int) {
	off, pfTotal, cfTotal := 0, 0, 0
	for pfTotal < want && off+6 <= len(b) {
		r := pfRun{count: int(binx.U32(b, off)), level: binx.U16(b, off+4)}
		next, ok := readPF(b, off+6, &r)
		if !ok {
			return pfs, cfs, false, off
		}
		pfs = append(pfs, r)
		pfTotal += min(r.count, want)
		off = next
	}
	for cfTotal < want && off+4 <= len(b) {
		r := cfRun{count: int(binx.U32(b, off))}
		next, ok := readCF(b, off+4, &r)
		if !ok {
			return pfs, cfs, false, off
		}
		cfs = append(cfs, r)
		cfTotal += min(r.count, want)
		off = next
	}
	return pfs, cfs, pfTotal >= want && cfTotal >= want, off
}

// ends returns where each run of counts ends.
func ends(counts []int) []int {
	out := make([]int, len(counts))
	total := 0
	for i, c := range counts {
		total += c
		out[i] = total
	}
	return out
}

// runAt returns the index of the run of ends that covers character i, -1
// for none: past the runs, the last one goes on.
func runAt(ends []int, i int) int {
	k := sort.Search(len(ends), func(k int) bool { return ends[k] > i })
	if k == len(ends) {
		k = len(ends) - 1
	}
	return k
}

// ruler is a TextRulerAtom: where the text and the bullets of each of the
// first five levels start, in master units.
type ruler struct {
	margin, indent       [5]int16
	hasMargin, hasIndent [5]bool
}

// rulerOf reads the TextRulerAtom of the text group g, if it has one.
func rulerOf(g *textGroup) ruler {
	var r ruler
	for _, rec := range g.recs {
		if rec.Type != rtTextRulerAtom {
			continue
		}
		b := rec.Data
		m := binx.U32(b, 0)
		off := 4
		if m&0x1 != 0 { // defaultTabSize
			off += 2
		}
		if m&0x2 != 0 { // cLevels
			off += 2
		}
		if m&0x4 != 0 { // tabs: a count, then the position and type of each
			off += 2 + 4*int(binx.U16(b, off))
		}
		for i := range 5 {
			if m&(0x8<<i) != 0 {
				r.margin[i], r.hasMargin[i] = binx.I16(b, off), off+2 <= len(b)
				off += 2
			}
			if m&(0x100<<i) != 0 {
				r.indent[i], r.hasIndent[i] = binx.I16(b, off), off+2 <= len(b)
				off += 2
			}
		}
		break
	}
	return r
}

// The actions of an InteractiveInfoAtom read.
const actionHyperlink = 4

// span is a hyperlink of the characters [begin, end) of a text.
type span struct {
	begin, end int
	link       string
}

// textWriter turns the characters of a text group into paragraphs.
type textWriter struct {
	sc             *scope
	text           []uint16
	pfs            []pfRun
	cfs            []cfRun
	sis            []siRun
	pfEnds, cfEnds []int
	siEnds         []int
	links          []span
	fields         map[int]uint16 // the type of the record of each field, by its character
	ruler          ruler
}

// paragraphs returns the paragraphs of the text group g, nil for one
// empty paragraph.
func (sc *scope) paragraphs(g *textGroup) []*model.Paragraph {
	w := &textWriter{sc: sc, text: g.chars(), fields: map[int]uint16{}, ruler: rulerOf(g)}
	link := ""
	for _, r := range g.recs {
		switch r.Type {
		case rtStyleTextPropAtom:
			w.pfs, w.cfs = parseStyles(r.Data, len(w.text))
		case rtTextSpecialInfoAtom:
			w.sis = readSI(r.Data, len(w.text)+1)
		case rtInteractiveInfo:
			link = ""
			if a, ok := r.Child(rtInteractiveInfoAtom); ok && r.Instance == 0 && binx.U8(a.Data, 8) == actionHyperlink {
				link = sc.rd.links[binx.U32(a.Data, 4)]
			}
		case rtTextInteractiveInfoAtom:
			if r.Instance == 0 && link != "" {
				w.links = append(w.links, span{int(binx.I32(r.Data, 0)), int(binx.I32(r.Data, 4)), link})
			}
			link = ""
		case rtSlideNumberMetaCharAtom, rtDateTimeMetaCharAtom, rtGenericDateMetaCharAtom,
			rtHeaderMetaCharAtom, rtFooterMetaCharAtom, rtRTFDateTimeMetaCharAtom:
			w.fields[int(binx.I32(r.Data, 0))] = r.Type
		}
	}
	counts := func(n int, count func(int) int) []int {
		out := make([]int, n)
		for i := range out {
			out[i] = count(i)
		}
		return ends(out)
	}
	w.pfEnds = counts(len(w.pfs), func(i int) int { return w.pfs[i].count })
	w.cfEnds = counts(len(w.cfs), func(i int) int { return w.cfs[i].count })
	w.siEnds = counts(len(w.sis), func(i int) int { return w.sis[i].count })
	var out []*model.Paragraph
	start := 0
	for i := 0; i <= len(w.text); i++ {
		if i == len(w.text) || w.text[i] == 0x0D {
			out = append(out, w.paragraph(start, i))
			start = i + 1
		}
	}
	if len(out) == 1 && len(out[0].Runs) == 0 {
		return nil
	}
	return out
}

// paragraph returns the paragraph of the characters [start, end): its
// format and level, then its runs, adjacent runs of the same format and
// link merged.
func (w *textWriter) paragraph(start, end int) *model.Paragraph {
	p := &model.Paragraph{}
	if k := runAt(w.pfEnds, start); k >= 0 {
		p.Format = w.paragraphFormat(w.pfs[k])
		p.ListLevel = min(int(w.pfs[k].level), 8)
	}
	add := func(text string, i int) {
		if text == "" {
			return
		}
		f, link := w.runFormat(i), w.linkAt(i)
		if n := len(p.Runs); n > 0 && p.Runs[n-1].Format == f && p.Runs[n-1].Link == link {
			p.Runs[n-1].Text += text
			return
		}
		p.Runs = append(p.Runs, &model.Run{Text: text, Format: f, Link: link})
	}
	// The characters of buf, from the character from, share their runs of
	// characters and of languages, and their hyperlink: what their format
	// and link come from.
	type source struct {
		cf, si int
		link   string
	}
	sourceAt := func(i int) source { return source{runAt(w.cfEnds, i), runAt(w.siEnds, i), w.linkAt(i)} }
	var buf []uint16
	var from int
	var cur source
	flush := func() {
		if len(buf) > 0 {
			add(string(utf16.Decode(buf)), from)
			buf = buf[:0]
		}
	}
	for i := start; i < end; i++ {
		c := w.text[i]
		if typ, ok := w.fields[i]; ok {
			flush()
			add(w.fieldText(typ), i)
			continue
		}
		switch {
		case c == 0x0B: // a vertical tab: a line break
			c = '\n'
		case c < 0x20 && c != '\t':
			continue
		}
		if src := sourceAt(i); len(buf) == 0 || src != cur {
			flush()
			from, cur = i, src
		}
		buf = append(buf, c)
	}
	flush()
	return p
}

// linkAt returns the target of the hyperlink of character i, "" for none.
func (w *textWriter) linkAt(i int) string {
	for _, l := range w.links {
		if i >= l.begin && i < l.end {
			return l.link
		}
	}
	return ""
}

// fieldText returns the text the field of the record of type typ shows:
// the number of the slide, the header or the footer, the fixed date; the
// date of the day, which the file does not keep, shows nothing.
func (w *textWriter) fieldText(typ uint16) string {
	switch typ {
	case rtSlideNumberMetaCharAtom:
		return strconv.Itoa(w.sc.number)
	case rtHeaderMetaCharAtom:
		return w.sc.hf.header
	case rtFooterMetaCharAtom:
		return w.sc.hf.footer
	case rtGenericDateMetaCharAtom:
		return w.sc.hf.fixedDate()
	}
	return ""
}

// aligns are the alignments of paragraphs, by their TextAlignmentEnum:
// the distributed ones are justified.
var aligns = []model.Align{model.AlignLeft, model.AlignCenter, model.AlignRight,
	model.AlignJustify, model.AlignJustify, model.AlignJustify, model.AlignJustify}

// paragraphFormat returns the format the run of paragraphs r states, the
// indents of its level on the ruler of the text in place of its own, as
// LibreOffice reads them. Spaces given as a percentage of the size of the
// text, which kells does not know here, are left out, as in pptx.
func (w *textWriter) paragraphFormat(r pfRun) model.ParagraphFormat {
	if lvl := int(r.level); lvl < 5 {
		if w.ruler.hasMargin[lvl] {
			r.margin, r.mask = w.ruler.margin[lvl], r.mask|pfLeftMargin
		}
		if w.ruler.hasIndent[lvl] {
			r.indent, r.mask = w.ruler.indent[lvl], r.mask|pfIndent
		}
	}
	var f model.ParagraphFormat
	if r.mask&pfAlign != 0 && int(r.align) < len(aligns) {
		f.Align = model.Some(aligns[r.align])
	}
	if r.mask&pfLineSpacing != 0 {
		if r.lineSpace >= 0 {
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: float64(r.lineSpace) / 100})
		} else {
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: masterToEMU(-int64(r.lineSpace))})
		}
	}
	if r.mask&pfSpaceBefore != 0 && r.before < 0 {
		f.SpaceBefore = model.Some(masterToEMU(-int64(r.before)))
	}
	if r.mask&pfSpaceAfter != 0 && r.after < 0 {
		f.SpaceAfter = model.Some(masterToEMU(-int64(r.after)))
	}
	if r.mask&pfLeftMargin != 0 {
		f.IndentLeft = model.Some(masterToEMU(int64(r.margin)))
		if r.mask&pfIndent != 0 {
			f.FirstLine = model.Some(masterToEMU(int64(r.indent)) - masterToEMU(int64(r.margin)))
		}
	}
	if r.mask&pfTextDir != 0 {
		f.RightToLeft = model.Some(r.dir == 1)
	}
	return f
}

// runFormat returns the format of character i: what its run of
// characters states, the rest left to the master, as in PowerPoint, and
// its language.
func (w *textWriter) runFormat(i int) model.RunFormat {
	var f model.RunFormat
	if k := runAt(w.siEnds, i); k >= 0 && w.sis[k].lang != 0 {
		f.Language = lcid.Tag(w.sis[k].lang)
	}
	k := runAt(w.cfEnds, i)
	if k < 0 {
		return f
	}
	r := w.cfs[k]
	if r.mask&cfBold != 0 {
		f.Bold = model.Some(r.style&cfBold != 0)
	}
	if r.mask&cfItalic != 0 {
		f.Italic = model.Some(r.style&cfItalic != 0)
	}
	if r.mask&cfUnderline != 0 {
		u := model.UnderlineNone
		if r.style&cfUnderline != 0 {
			u = model.UnderlineSingle
		}
		f.Underline = model.Some(u)
	}
	fonts := w.sc.rd.fonts
	font := func(set bool, i uint16) string {
		if set && int(i) < len(fonts) {
			return fonts[i]
		}
		return ""
	}
	f.Font = font(r.mask&cfTypeface != 0, r.font)
	f.EastAsianFont = font(r.mask&(cfOldEA|cfNewEA) != 0, r.ea)
	f.ComplexFont = font(r.mask&cfCS != 0, r.cs)
	if r.mask&cfSize != 0 && r.size > 0 {
		f.Size = model.Some(int64(r.size) * model.Point)
	}
	if r.mask&cfColor != 0 {
		if c, ok := w.sc.color(r.color); ok {
			f.Color = model.Some(c)
		}
	}
	if r.mask&cfPosition != 0 {
		switch {
		case r.pos > 0:
			f.VertAlign = model.Some(model.Superscript)
		case r.pos < 0:
			f.VertAlign = model.Some(model.Subscript)
		default:
			f.VertAlign = model.Some(model.Baseline)
		}
	}
	return f
}

// color returns the color of the ColorIndexStruct c: an RGB value, or an
// index in the color scheme of the slide.
func (sc *scope) color(c [4]byte) (model.Color, bool) {
	switch idx := int(c[3]); {
	case idx == 0xFE:
		return model.Color(c[0])<<16 | model.Color(c[1])<<8 | model.Color(c[2]), true
	case idx < len(sc.scheme):
		return sc.scheme[idx], true
	}
	return 0, false
}
