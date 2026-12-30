package doc

import (
	"cmp"
	"unicode/utf16"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/wordfield"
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

// story reads the paragraphs of a story, the characters start to end.
type story struct {
	rd     *reader
	fields wordfield.Stack
	breaks []model.RunBreak // those of the paragraph read
	// watermarked tells the paragraph read holds the watermark.
	watermarked bool
}

// rawPara is a paragraph read, with what places it in tables: the
// character that ends it, its sprms, which give those of its row to the
// mark of the end of a row, the breaks of its runs, and what the text after
// it starts on, that of the next section.
type rawPara struct {
	p      *model.Paragraph
	x      paraState
	mark   uint16 // 0 for none
	sprms  []byte
	breaks []model.RunBreak
	next   model.Break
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
		next, ends := model.NoBreak, c == paragraphMark || c == cellMark
		if c == sectionMark {
			next, ends = rd.secEnds[cp+1]
		}
		if ends {
			if !rd.hidden(from) || !rd.hidden(cp) { // not the paragraph of the picture bullets
				rp := s.paragraph(from, cp, c)
				rp.next = next
				paras = append(paras, rp)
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
	if c != 0 {
		end, _ := s.format(mark, rd.d.DefaultRun.Overlay(chain))
		rp.p.HiddenMark = end.Format.Hidden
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
	styled = rd.d.DefaultRun.Overlay(styled)
	for cp := from; cp < end; {
		// A stretch of one piece and one CHPX.
		pi, ci := rd.text.piece(cp), findRange(rd.chpx, rd.text.fc(cp))
		next := cp + 1
		for next < end && rd.text.piece(next) == pi && findRange(rd.chpx, rd.text.fc(next)) == ci {
			next++
		}
		run, x := s.format(cp, styled)
		s.chars(p, cp, next, run, &x)
		cp = next
	}
}

// format returns what the character at cp is of: a run without text, of its
// style and its format, and the state its sprms leave; styled is the format
// its paragraph gives it.
func (s *story) format(cp int, styled model.RunFormat) (model.Run, charState) {
	rd := s.rd
	var chpx []byte
	if ci := findRange(rd.chpx, rd.text.fc(cp)); ci >= 0 {
		chpx = rd.chpx[ci].props
	}
	grpprls := [][]byte{chpx, rd.text.prm(cp)}
	x := newCharState()
	for _, g := range grpprls {
		eachSprm(g, func(op uint16, arg []byte) {
			if op == sprmCIstd {
				x.istd = int(binx.U16(arg, 0))
			}
		})
	}
	run := model.Run{}
	if cs := rd.style(x.istd); cs != nil && cs.kind == model.CharacterStyle && !rd.defaultFont(x.istd) {
		run.Style = cs.name
		styled = styled.Overlay(cs.chain)
	}
	for _, g := range grpprls {
		eachSprm(g, func(op uint16, arg []byte) { rd.applyChar(&run.Format, &x, op, arg, &styled) })
	}
	if !run.Format.Highlight.Set && x.shading.Set {
		run.Format.Highlight = x.shading
	}
	return run, x
}

// chars reads the characters from to end, of the format of run, into p.
func (s *story) chars(p *model.Paragraph, from, end int, run model.Run, x *charState) {
	rd := s.rd
	var buf []uint16
	flush := func() {
		if len(buf) > 0 {
			r := run
			r.Text, r.Link = string(utf16.Decode(buf)), s.fields.Link()
			p.Runs = append(p.Runs, &r)
			buf = buf[:0]
		}
	}
	fieldRun := func(kind model.Field) {
		if kind != model.NoField {
			r := run
			r.Field, r.Link = kind, s.fields.Link()
			p.Runs = append(p.Runs, &r)
		}
	}
	for cp := from; cp < end; cp++ {
		if rd.hidden(cp) {
			continue
		}
		c := rd.text.chars[cp]
		switch c {
		case fieldBegin:
			flush()
			s.fields.Begin()
			continue
		case fieldSeparator:
			flush()
			fieldRun(s.fields.Separate())
			continue
		case fieldEnd:
			flush()
			fieldRun(s.fields.End())
			continue
		}
		if s.fields.InCode() {
			if c >= 0x20 || c == 0x09 {
				s.fields.AddCode(string(rune(c)))
			}
			continue
		}
		if !s.fields.Visible() || x.deleted {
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
			if !rd.index.Hides(p, &run) {
				s.breaks = append(s.breaks, model.RunBreak{At: len(p.Runs), Kind: kind})
			}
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
				sh = rd.inlinePicture(x, s.fields.Picture())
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
				sh.LinkTo(s.fields.Link())
				sh.Hidden = sh.Hidden || rd.index.Hides(p, &run)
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
