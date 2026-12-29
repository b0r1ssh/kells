package ppt

import (
	"sort"
	"strconv"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/lcid"
	"github.com/b0r1ssh/kells/internal/model"
)

// textGroup is the text of a shape: the records that follow a
// TextHeaderAtom, up to the next one.
type textGroup struct {
	typ   uint16 // of the TextHeaderAtom: title, body, notes…
	recs  []record
	prop9 []byte // its StyleTextProp9Atom: see readPF9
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

// The masks of a TextPFException; the bits of bulletFlags are also those of its flags.
const (
	pfHasBullet      = 1 << 0
	pfBulletHasFont  = 1 << 1 // else its bullet has the font of the text
	pfBulletHasColor = 1 << 2
	pfBulletHasSize  = 1 << 3
	pfBulletFlags    = 0x000F // the masks for which bulletFlags is stored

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

// pfRun is a run of paragraphs of a StyleTextPropAtom, or the format that a style gives the
// paragraphs of a level.
type pfRun struct {
	count     int
	level     uint16
	at        int // where its TextPFException is in the atom
	mask      uint32
	bullet    uint16  // bulletFlags
	char      uint16  // the bullet, a UTF-16 code unit
	font      uint16  // of the bullet
	size      int16   // of the bullet: a percentage of that of the text, or minus points
	color     [4]byte // of the bullet, a ColorIndexStruct
	align     uint16
	lineSpace int16 // lineSpacing, spaceBefore and spaceAfter: a percentage, or minus master units
	before    int16
	after     int16
	margin    int16 // leftMargin: where the text starts, in master units
	indent    int16 // where the first line and its bullet start
	dir       uint16
}

// cfRun is a run of characters of a StyleTextPropAtom, or the format that a style gives
// those of a level.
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

// readSI reads the TextSIException at off of b into r, and returns where it ends: false for
// one with a field whose size kells does not know, or cut short.
func readSI(b []byte, off int, r *siRun) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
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
	return off, off <= len(b) && m&^0x267 == 0
}

// readSIs reads the runs of a TextSpecialInfoAtom, at most limit, up to one that it cannot.
func readSIs(b []byte, limit int) []siRun {
	var out []siRun
	for off, ok := 0, true; ok && off+8 <= len(b) && len(out) < limit; {
		r := siRun{count: int(min(binx.U32(b, off), uint32(limit)))}
		if off, ok = readSI(b, off+4, &r); off <= len(b) {
			out = append(out, r)
		}
	}
	return out
}

// readPF reads what the TextPFException at off of b sets into r, and returns where it ends.
func readPF(b []byte, off int, r *pfRun) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
	r.mask |= m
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
	if flags := uint16(m & pfBulletFlags); flags != 0 {
		r.bullet = r.bullet&^flags | binx.U16(b, off)&flags
		off += 2
	}
	read(pfBulletChar, &r.char)
	read(pfBulletFont, &r.font)
	signed(pfBulletSize, &r.size)
	off = readColor(b, off, m&pfBulletColor != 0, &r.color)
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

// readColor reads the ColorIndexStruct at off of b into c when set, and returns where it ends.
func readColor(b []byte, off int, set bool, c *[4]byte) int {
	if !set {
		return off
	}
	if off <= len(b)-4 {
		copy(c[:], b[off:off+4])
	}
	return off + 4
}

// readCF reads what the TextCFException at off of b sets into r, and returns where it ends.
func readCF(b []byte, off int, r *cfRun) (int, bool) {
	if off > len(b)-4 {
		return off, false
	}
	m := binx.U32(b, off)
	off += 4
	r.mask |= m
	read := func(mask uint32, dst *uint16) {
		if m&mask != 0 {
			*dst = binx.U16(b, off)
			off += 2
		}
	}
	if style := uint16(m & cfStyle); style != 0 {
		r.style = r.style&^style | binx.U16(b, off)&style
		off += 2
	}
	read(cfTypeface, &r.font)
	read(cfOldEA, &r.ea)
	read(cfANSI, new(uint16))
	read(cfSymbol, new(uint16))
	if m&cfSize != 0 {
		r.size = binx.I16(b, off)
		off += 2
	}
	off = readColor(b, off, m&cfColor != 0, &r.color)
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
		r := pfRun{count: int(binx.U32(b, off)), level: binx.U16(b, off+4), at: off + 6}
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
	levels         *[maxLevels]levelStyle // those of the style of its type
	styles, prop9  []byte                 // its StyleTextPropAtom, and its StyleTextProp9Atom
	prop9At        []int                  // see prop9Of
	pfs            []pfRun
	cfs            []cfRun
	sis            []siRun
	pfEnds, cfEnds []int
	siEnds         []int
	links          []span
	fields         map[int]uint16 // the type of the record of each field, by its character
	ruler          ruler
}

// textWriter returns what turns the text group g into paragraphs.
func (sc *scope) textWriter(g *textGroup) *textWriter {
	w := &textWriter{sc: sc, text: g.chars(), levels: &sc.styles[styleType(g.typ)], prop9: g.prop9, fields: map[int]uint16{}, ruler: rulerOf(g)}
	link := ""
	for _, r := range g.recs {
		switch r.Type {
		case rtStyleTextPropAtom:
			w.styles = r.Data
			w.pfs, w.cfs = parseStyles(r.Data, len(w.text))
		case rtTextSpecialInfoAtom:
			w.sis = readSIs(r.Data, len(w.text)+1)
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
	w.prop9At = prop9Of(w.prop9, w.cfs)
	w.pfEnds = counts(len(w.pfs), func(i int) int { return w.pfs[i].count })
	w.cfEnds = counts(len(w.cfs), func(i int) int { return w.cfs[i].count })
	w.siEnds = counts(len(w.sis), func(i int) int { return w.sis[i].count })
	return w
}

// lead returns the formats that the first paragraph of the text group g states.
func (sc *scope) lead(g *textGroup) model.TextLevel {
	w := sc.textWriter(g)
	l := model.TextLevel{Paragraph: w.paragraph(0, 0).Format, Run: w.runFormat(0)}
	l.Run.Language = ""
	return l
}

// paragraphs returns the paragraphs of the text group g, nil for one
// empty paragraph: with the formats that they state, and their whole labels,
// which settle settles.
func (sc *scope) paragraphs(g *textGroup) []*model.Paragraph {
	w := sc.textWriter(g)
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
// format, its level and its label, then its runs, adjacent runs of the same
// format and link merged. The indents of its level on the ruler of the text go
// before its own, as LibreOffice reads them.
func (w *textWriter) paragraph(start, end int) *model.Paragraph {
	p := &model.Paragraph{}
	k, set := runAt(w.pfEnds, start), uint32(0)
	if k >= 0 {
		p.ListLevel, set = min(int(w.pfs[k].level), model.ListLevels-1), w.pfs[k].mask
	}
	s := w.levels[min(p.ListLevel, maxLevels-1)]
	if k >= 0 {
		readPF(w.styles, w.pfs[k].at, &s.pf)
	}
	readPF9(w.prop9, w.prop9At[max(runAt(w.cfEnds, start), 0)], &s.pf9)
	if i := p.ListLevel; i < maxLevels {
		if w.ruler.hasMargin[i] {
			s.pf.margin, set = w.ruler.margin[i], set|pfLeftMargin
		}
		if w.ruler.hasIndent[i] {
			s.pf.indent, set = w.ruler.indent[i], set|pfIndent
		}
	}
	text := w.sc.runFormat(&s.cf)
	p.Format = paragraphFormat(&s.pf, set, text.Size.Value)
	label := w.sc.label(&s, p.ListLevel, text.Overlay(w.runFormat(start)))
	p.Label = &label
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
		if w.sc.number == 0 {
			return "‹#›" // on a master, as PowerPoint shows it
		}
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

// paragraphFormat returns what set, a mask of a TextPFException, says of the format r of
// paragraphs whose text is of size.
func paragraphFormat(r *pfRun, set uint32, size int64) model.ParagraphFormat {
	var f model.ParagraphFormat
	if set&pfAlign != 0 && int(r.align) < len(aligns) {
		f.Align = model.Some(aligns[r.align])
	}
	if set&pfLineSpacing != 0 {
		if r.lineSpace >= 0 {
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: float64(r.lineSpace) / 100})
		} else {
			f.LineSpacing = model.Some(model.LineSpacing{Rule: model.LineExact, Height: masterToEMU(-int64(r.lineSpace))})
		}
	}
	space := func(v int16) model.Opt[int64] {
		if v < 0 {
			return model.Some(masterToEMU(-int64(v)))
		}
		return model.Some(dml.Spacing(float64(v)/100, size))
	}
	if set&pfSpaceBefore != 0 {
		f.SpaceBefore = space(r.before)
	}
	if set&pfSpaceAfter != 0 {
		f.SpaceAfter = space(r.after)
	}
	if set&(pfLeftMargin|pfIndent) != 0 {
		margin := masterToEMU(int64(r.margin))
		f.IndentLeft, f.FirstLine = model.Some(margin), model.Some(masterToEMU(int64(r.indent))-margin)
	}
	if set&pfTextDir != 0 {
		f.RightToLeft = model.Some(r.dir == 1)
	}
	return f
}

// runFormat returns the format of character i: what its run of
// characters states, the rest left to the master, as in PowerPoint, and
// its language.
func (w *textWriter) runFormat(i int) model.RunFormat {
	var f model.RunFormat
	if k := runAt(w.cfEnds, i); k >= 0 {
		f = w.sc.runFormat(&w.cfs[k])
	}
	if k := runAt(w.siEnds, i); k >= 0 && w.sis[k].lang != 0 {
		f.Language = lcid.Tag(w.sis[k].lang)
	}
	return f
}

// runFormat returns the format r of characters.
func (lk *look) runFormat(r *cfRun) model.RunFormat {
	var f model.RunFormat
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
	if r.mask&cfTypeface != 0 {
		f.Font = lk.rd.font(r.font)
	}
	if r.mask&(cfOldEA|cfNewEA) != 0 {
		f.EastAsianFont = lk.rd.font(r.ea)
	}
	if r.mask&cfCS != 0 {
		f.ComplexFont = lk.rd.font(r.cs)
	}
	if r.mask&cfSize != 0 && r.size > 0 {
		f.Size = model.Some(int64(r.size) * model.Point)
	}
	if r.mask&cfColor != 0 {
		if c, ok := lk.color(r.color); ok {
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
// index in the color scheme of the page.
func (lk *look) color(c [4]byte) (model.Color, bool) {
	switch idx := int(c[3]); {
	case idx == 0xFE:
		return model.Color(c[0])<<16 | model.Color(c[1])<<8 | model.Color(c[2]), true
	case idx < len(lk.scheme):
		return lk.scheme[idx], true
	}
	return 0, false
}
