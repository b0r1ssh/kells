package doc

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The characters that end paragraphs.
const (
	paragraphMark = 0x0D
	cellMark      = 0x07 // of a cell, or of a row
	sectionMark   = 0x0C // where a section ends; elsewhere a page break
)

// The characters of fields: a field is its instruction, then its result
// after its separator, if it has one ([MS-DOC] 2.8.25).
const (
	fieldBegin     = 0x13
	fieldSeparator = 0x14
	fieldEnd       = 0x15
)

// maxFields bounds the nesting of fields.
const maxFields = 64

// field is a field read: its instruction until its separator, then its
// result.
type field struct {
	instr   strings.Builder
	result  bool
	link    string      // the target of a HYPERLINK field
	picture string      // the picture an INCLUDEPICTURE field links to
	kind    model.Field // a field of kells, which stands for its result
}

// story reads the paragraphs of a story, the characters start to end.
type story struct {
	rd     *reader
	fields []*field
	breaks []model.RunBreak // those of the paragraph read
	// watermarked tells the paragraph read holds the watermark.
	watermarked bool
}

// rawPara is a paragraph read, with what places it in tables: the
// character that ends it, its sprms, which give those of its row to the
// mark of the end of a row, and the breaks of its runs.
type rawPara struct {
	p      *model.Paragraph
	x      paraState
	mark   uint16 // 0 for none
	sprms  []byte
	breaks []model.RunBreak
	skip   bool // a paragraph that is no text of the document
}

// blocks returns the blocks of the characters start to end.
func (s *story) blocks(start, end int) []model.Block {
	rd := s.rd
	start, end = max(start, 0), min(end, len(rd.text.chars))
	var paras []*rawPara
	from := start
	for cp := start; cp < end; cp++ {
		c := rd.text.chars[cp]
		if c == paragraphMark || c == cellMark || c == sectionMark && rd.secEnds[cp+1] {
			if !rd.hidden(from) || !rd.hidden(cp) { // not the paragraph of the picture bullets
				paras = append(paras, s.paragraph(from, cp, c))
			}
			from = cp + 1
		}
	}
	if from < end {
		paras = append(paras, s.paragraph(from, end, 0))
	}
	return rd.build(paras)
}

// paragraph reads the paragraph of the characters from to mark, the
// character c that ends it, 0 for none.
func (s *story) paragraph(from, mark int, c uint16) *rawPara {
	rd := s.rd
	at := mark
	if c == 0 {
		at = mark - 1
	}
	papx := props(rd.papx, rd.text.fc(at))
	istd := istdNormal
	if len(papx) >= 2 {
		istd, papx = int(binx.U16(papx, 0)), rd.hugePapx(papx[2:])
	}
	prm := rd.text.prm(at)
	// A sprmPIstd gives the paragraph its style anew: the sprms of its
	// PAPX before it no longer count.
	for i, g := range [][]byte{papx, prm} {
		for off := 0; off+2 <= len(g); {
			op := le.Uint16(g[off:])
			data, size := sprmSize(op, g, off+2)
			if data+size > len(g) {
				break
			}
			if op == sprmPIstd {
				istd = int(binx.U16(g, data))
				if i == 0 {
					papx = g[data+size:]
				}
			}
			off = data + size
		}
	}
	st := rd.style(istd)
	if st == nil || st.kind != model.ParagraphStyle {
		st = rd.style(istdNormal)
	}
	rp := &rawPara{p: &model.Paragraph{}, mark: c, sprms: append(append([]byte(nil), papx...), prm...)}
	var chain model.RunFormat
	if st != nil {
		rp.p.Style, chain = st.name, st.chain
		rp.x.ilfo, rp.x.hasIlfo, rp.x.ilvl, rp.x.hasIlvl = st.state.ilfo, st.state.hasIlfo, st.state.ilvl, st.state.hasIlvl
	}
	eachSprm(rp.sprms, func(op uint16, arg []byte) { applyPara(&rp.p.Format, &rp.x, op, arg) })
	if rp.x.ttp || rp.x.innerTtp {
		return rp // the mark of the end of a row, which holds no text
	}
	if rp.x.hasIlfo {
		rd.setList(rp.p, rp.x.ilfo, rp.x.ilvl)
	}
	s.breaks, s.watermarked = nil, false
	s.runs(rp.p, from, mark, chain)
	rp.breaks = s.breaks
	// A paragraph made to hold the watermark, which the writers add back.
	rp.skip = s.watermarked && len(rp.p.Runs) == 0
	return rp
}

// hugePapx returns the sprms that a sprmPHugePapx keeps in the Data
// stream, too many for a page of PAPXs, in place of grpprl, which holds
// it alone ([MS-DOC] 2.6.2); grpprl itself when it holds none.
func (rd *reader) hugePapx(grpprl []byte) []byte {
	if len(grpprl) < 6 || le.Uint16(grpprl) != sprmPHugePapx {
		return grpprl
	}
	return rd.prcData(int(binx.U32(grpprl, 2)))
}

// prcData returns the sprms of the PrcData at at of the Data stream, after
// their size.
func (rd *reader) prcData(at int) []byte {
	return binx.Bytes(rd.data, at+2, int(binx.U16(rd.data, at)))
}

// runs reads the runs of the characters from to end into p; styled is the
// character format of its paragraph style.
func (s *story) runs(p *model.Paragraph, from, end int, styled model.RunFormat) {
	rd := s.rd
	for cp := from; cp < end; {
		// A stretch of one piece and one CHPX.
		pi, ci := rd.text.piece(cp), findRange(rd.chpx, rd.text.fc(cp))
		next := cp + 1
		for next < end && rd.text.piece(next) == pi && findRange(rd.chpx, rd.text.fc(next)) == ci {
			next++
		}
		var chpx []byte
		if ci >= 0 {
			chpx = rd.chpx[ci].props
		}
		prm := rd.text.prm(cp)
		x := newCharState()
		for _, g := range [][]byte{chpx, prm} {
			eachSprm(g, func(op uint16, arg []byte) {
				if op == sprmCIstd {
					x.istd = int(binx.U16(arg, 0))
				}
			})
		}
		run := model.Run{}
		withStyle := rd.d.DefaultRun.Overlay(styled)
		if cs := rd.style(x.istd); cs != nil && cs.kind == model.CharacterStyle && !rd.defaultFont(x.istd) {
			run.Style = cs.name
			withStyle = withStyle.Overlay(cs.chain)
		}
		for _, g := range [][]byte{chpx, prm} {
			eachSprm(g, func(op uint16, arg []byte) { rd.applyChar(&run.Format, &x, op, arg, &withStyle) })
		}
		if !run.Format.Highlight.Set && x.shading.Set {
			run.Format.Highlight = x.shading
		}
		s.chars(p, cp, next, run, &x)
		cp = next
	}
}

// visible reports whether the characters read show: neither in the
// instruction of a field nor in the result of a field of kells.
func (s *story) visible() bool { return visible(s.fields) }

// visible reports whether the characters in fields show.
func visible(fields []*field) bool {
	for _, f := range fields {
		if !f.result || f.kind != model.NoField {
			return false
		}
	}
	return true
}

// picture returns the picture the innermost field around the characters
// read links to, an INCLUDEPICTURE field, "" for none.
func (s *story) picture() string {
	if n := len(s.fields); n > 0 {
		return s.fields[n-1].picture
	}
	return ""
}

// link returns the target of the innermost HYPERLINK field around the
// characters read, "" for none.
func (s *story) link() string {
	for _, f := range slices.Backward(s.fields) {
		if f.link != "" {
			return f.link
		}
	}
	return ""
}

// chars reads the characters from to end, of the format of run, into p.
func (s *story) chars(p *model.Paragraph, from, end int, run model.Run, x *charState) {
	rd := s.rd
	var buf []uint16
	flush := func() {
		if len(buf) > 0 {
			r := run
			r.Text, r.Link = string(utf16.Decode(buf)), s.link()
			p.Runs = append(p.Runs, &r)
			buf = buf[:0]
		}
	}
	fieldRun := func(kind model.Field) {
		r := run
		r.Field, r.Link = kind, s.link()
		p.Runs = append(p.Runs, &r)
	}
	for cp := from; cp < end; cp++ {
		if rd.hidden(cp) {
			continue
		}
		c := rd.text.chars[cp]
		switch c {
		case fieldBegin:
			flush()
			if len(s.fields) < maxFields {
				s.fields = append(s.fields, &field{})
			}
			continue
		case fieldSeparator:
			flush()
			if n := len(s.fields); n > 0 && !s.fields[n-1].result {
				f := s.fields[n-1]
				f.result = true
				f.link, f.kind = fieldLink(f.instr.String()), fieldKind(f.instr.String())
				f.picture = fieldPicture(f.instr.String())
				if f.kind != model.NoField && visible(s.fields[:n-1]) {
					fieldRun(f.kind)
				}
			}
			continue
		case fieldEnd:
			flush()
			if n := len(s.fields); n > 0 {
				f := s.fields[n-1]
				s.fields = s.fields[:n-1]
				if k := fieldKind(f.instr.String()); !f.result && k != model.NoField && s.visible() {
					fieldRun(k) // a field without a result
				}
			}
			continue
		}
		if n := len(s.fields); n > 0 && !s.fields[n-1].result {
			if c >= 0x20 || c == 0x09 {
				s.fields[n-1].instr.WriteRune(rune(c))
			}
			continue
		}
		if !s.visible() || x.deleted {
			continue
		}
		switch {
		case c == 0x09:
			buf = append(buf, '\t')
		case c == 0x0B:
			buf = append(buf, '\n')
		case c == sectionMark, c == 0x0E:
			flush()
			kind := model.PageBreak
			if c == 0x0E {
				kind = model.ColumnBreak
			}
			s.breaks = append(s.breaks, model.RunBreak{At: len(p.Runs), Kind: kind})
		case c == 0x1E:
			buf = append(buf, 0x2011) // a non-breaking hyphen
		case c == 0x1F:
			buf = append(buf, 0x00AD) // an optional hyphen
		case x.symFont >= 0 && c == 0x28:
			own := run.Format.Font
			font := cmp.Or(rd.fontName(x.symFont), own)
			if font != own { // a run apart
				flush()
				run.Format.Font = font
			}
			buf = utf16.AppendRune(buf, rune(x.symChar))
			if font != own {
				flush()
				run.Format.Font = own
			}
		case c == 0x01 && x.spec, c == 0x08 && x.spec:
			var sh *model.Shape
			if c == 0x01 {
				sh = rd.inlinePicture(x, s.picture())
			} else {
				var watermark string
				if sh, watermark = rd.floating(cp); watermark != "" {
					if rd.d.Watermark == "" {
						rd.d.Watermark = watermark
					}
					s.watermarked = true
				}
			}
			if sh != nil {
				flush()
				p.Runs = append(p.Runs, &model.Run{Shape: sh})
			}
		case c < 0x20:
			// The marks of notes, comments and drawings, and other
			// controls, which show no text.
		default:
			buf = append(buf, c)
		}
	}
	flush()
}

// fieldKind returns the field of kells of the instruction of a Word field,
// as " PAGE \* MERGEFORMAT ", NoField for the others, whose results are
// read as text.
func fieldKind(instr string) model.Field {
	f := strings.Fields(instr)
	if len(f) == 0 {
		return model.NoField
	}
	switch strings.ToUpper(f[0]) {
	case "PAGE":
		return model.PageNumber
	case "NUMPAGES":
		return model.PageCount
	}
	return model.NoField
}

// fieldLink returns the target of the instruction of a HYPERLINK field: its
// URL, after which "#" and the bookmark of its \l switch; "" for the other
// fields.
func fieldLink(instr string) string {
	args := fieldArgs(instr)
	if len(args) == 0 || !strings.EqualFold(args[0], "HYPERLINK") {
		return ""
	}
	var url, anchor string
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case strings.EqualFold(a, `\l`) && i+1 < len(args):
			anchor = args[i+1]
			i++
		case strings.HasPrefix(a, `\`):
			if (strings.EqualFold(a, `\o`) || strings.EqualFold(a, `\t`)) && i+1 < len(args) {
				i++ // a switch of an argument
			}
		case url == "":
			url = a
		}
	}
	if anchor != "" {
		return url + "#" + anchor
	}
	return url
}

// fieldPicture returns the picture the instruction of an INCLUDEPICTURE
// field links to, "" for the other fields.
func fieldPicture(instr string) string {
	args := fieldArgs(instr)
	if len(args) == 0 || !strings.EqualFold(args[0], "INCLUDEPICTURE") {
		return ""
	}
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case strings.EqualFold(a, `\c`) && i+1 < len(args):
			i++ // a converter
		case !strings.HasPrefix(a, `\`):
			return a
		}
	}
	return ""
}

// fieldArgs splits the instruction of a field into its words, those in
// quotes one each, where a backslash writes a quote or a backslash.
func fieldArgs(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, in := false, false
	push := func() {
		out = append(out, cur.String())
		cur.Reset()
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quoted && r == '\\' && i+1 < len(rs) && (rs[i+1] == '\\' || rs[i+1] == '"'):
			i++
			cur.WriteRune(rs[i])
		case r == '"':
			if in {
				push()
			}
			quoted, in = !quoted, !quoted
		case !quoted && (r == ' ' || r == '\t' || r == '\u00a0'):
			if in {
				push()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if in {
		push()
	}
	return out
}
