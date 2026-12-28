package doc

import (
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// readFonts returns the names of the fonts of the SttbfFfn b: a count,
// then each FFN after its size less one, its name from its byte 40, in
// UTF-16 ([MS-DOC] 2.9.84).
func readFonts(b []byte) []string {
	n := int(binx.U16(b, 0))
	var names []string
	for i, off := 0, 4; i < n && off < len(b); i++ {
		ffn := binx.Bytes(b, off, int(b[off])+1)
		name := ""
		if len(ffn) > 40 {
			u := ffn[40:]
			end := 0
			for end+1 < len(u) && (u[end] != 0 || u[end+1] != 0) {
				end += 2
			}
			name = binx.UTF16(binx.Bytes(u, 0, end))
		}
		names = append(names, name)
		off += int(b[off]) + 1
	}
	return names
}

// fontName returns the name of the font i, "" for none.
func (rd *reader) fontName(i int) string {
	if i < 0 || i >= len(rd.fonts) {
		return ""
	}
	return rd.fonts[i]
}

// The styles of reserved istd.
const (
	istdNormal             = 0
	istdDefaultParagraphFt = 10 // Default Paragraph Font, which sets nothing
	istdTableNormal        = 11 // the table style that sets the margins of cells
	istdNone               = 0xFFF
	maxStyles              = 0xFFE // past the last istd
)

// The sti of the built-in styles kells names as its own.
const (
	stiNormal   = 0
	stiTitle    = 62
	stiSubtitle = 74
	// stiDefaultFont is Default Paragraph Font, the character style that
	// sets nothing, which kells leaves out.
	stiDefaultFont = 65
	stiTableGrid   = 154
)

// style is a style of the stylesheet, as its file holds it, then as read.
type style struct {
	ok         bool
	sti        int
	kind       model.StyleKind // 0 for the styles of tables, and of lists, which kells has not
	table      bool
	base, next int // istd, istdNone for none
	name       string
	// papx, chpx and tapx are the sprms of its paragraph, character and
	// table formats.
	papx, chpx, tapx []byte
	// The style read: its formats, its heading level and its list, and
	// chain, the character format it gives with the styles it is based on.
	resolved bool
	para     model.ParagraphFormat
	run      model.RunFormat
	state    paraState
	chain    model.RunFormat
}

// readStyles reads the STSH b: the Stshi, then each STD after its size
// ([MS-DOC] 2.9.271). It returns the default fonts of its Stshi: those of
// Latin, East Asian, other and complex scripts, -1 for none.
func readStyles(b []byte) ([]style, [4]int) {
	cbStshi := int(binx.U16(b, 0))
	stshi := binx.Bytes(b, 2, cbStshi)
	cstd, cbBase := min(int(binx.U16(stshi, 0)), maxStyles), int(binx.U16(stshi, 2))
	if cbBase == 0 {
		cbBase = 10
	}
	fonts := [4]int{int(binx.U16(stshi, 12)), int(binx.U16(stshi, 14)), int(binx.U16(stshi, 16)), -1}
	if cbStshi >= 20 {
		fonts[3] = int(binx.U16(stshi, 18))
	}
	var styles []style
	for i, off := 0, 2+cbStshi; i < cstd && off+2 <= len(b); i++ {
		cb := int(binx.U16(b, off))
		var s style
		if std := binx.Bytes(b, off+2, cb); len(std) >= 10 {
			s = readSTD(std, cbBase)
		}
		styles = append(styles, s)
		off += 2 + cb
	}
	return styles, fonts
}

// readSTD reads an STD, whose StdfBase, and StdfPost2000 when there is
// one, take cbBase bytes.
func readSTD(std []byte, cbBase int) style {
	s := style{ok: true, sti: int(binx.U16(std, 0) & 0xFFF), base: int(binx.U16(std, 2) >> 4), next: int(binx.U16(std, 4) >> 4)}
	stk, cupx := binx.U16(std, 2)&0xF, int(binx.U16(std, 4)&0xF)
	off := cbBase
	n := int(binx.U16(std, off))
	s.name = binx.UTF16(binx.Bytes(std, off+2, 2*n))
	off += 2 + 2*n + 2
	// The UPXs, each after its size, padded to an even size.
	var upx [][]byte
	for i := 0; i < cupx && off+2 <= len(std); i++ {
		cb := int(binx.U16(std, off))
		upx = append(upx, binx.Bytes(std, off+2, cb))
		off += 2 + cb
		off += off & 1
	}
	get := func(i int) []byte {
		if i < len(upx) {
			return upx[i]
		}
		return nil
	}
	papx := func(i int) []byte { // after its istd
		b := get(i)
		return b[min(2, len(b)):]
	}
	switch stk {
	case 1:
		s.kind, s.papx, s.chpx = model.ParagraphStyle, papx(0), get(1)
	case 2:
		s.kind, s.chpx = model.CharacterStyle, get(0)
	case 3:
		s.table, s.tapx, s.papx, s.chpx = true, get(0), papx(1), get(2)
	}
	return s
}

// style returns the style istd, nil for none.
func (rd *reader) style(istd int) *style {
	if istd < 0 || istd >= len(rd.styles) || !rd.styles[istd].ok {
		return nil
	}
	return &rd.styles[istd]
}

// buildStyles names the styles, reads what they set and adds the styles of
// paragraphs, characters and tables to the document, but Default Paragraph
// Font and Table Normal.
func (rd *reader) buildStyles() {
	for i := range rd.styles {
		s := &rd.styles[i]
		if !s.ok {
			continue
		}
		name, _, _ := strings.Cut(s.name, ",") // its aliases after commas
		s.name = strings.TrimSpace(name)
		switch {
		case s.sti == stiNormal && s.kind == model.ParagraphStyle:
			s.name = model.NormalStyle
		case s.sti >= 1 && s.sti <= 9:
			s.name = model.HeadingStyle(s.sti)
		case s.sti == stiTitle:
			s.name = model.TitleStyle
		case s.sti == stiSubtitle:
			s.name = model.SubtitleStyle
		case s.sti == stiTableGrid && s.table:
			s.name = model.TableGridStyle
		case s.name == "":
			s.name = "Style " + strconv.Itoa(i)
		}
	}
	for i := range rd.styles {
		rd.resolveStyle(i, 0)
	}
	for i := range rd.styles {
		s := &rd.styles[i]
		if !s.ok || s.kind == 0 || rd.defaultFont(i) {
			continue
		}
		ms := &model.Style{Name: s.name, Kind: s.kind, Run: s.run}
		if s.kind == model.ParagraphStyle {
			ms.Paragraph, ms.Outline = s.para, s.state.outline
			if ms.Outline == 0 && s.sti >= 1 && s.sti <= 9 {
				ms.Outline = s.sti // the built-in headings, of their level without saying so
			}
		}
		if b := rd.style(s.base); b != nil && s.base != i && b.kind == s.kind && !rd.defaultFont(s.base) {
			ms.BasedOn = b.name
		}
		if n := rd.style(s.next); n != nil && s.next != i && s.kind == model.ParagraphStyle && n.kind == model.ParagraphStyle {
			ms.Next = n.name
		}
		rd.d.Styles = append(rd.d.Styles, ms)
	}
	var tables []*model.WordTableStyle
	for i := range rd.styles {
		if s := rd.tableStyle(i); s != nil {
			tables = append(tables, rd.readTableStyle(s))
		}
	}
	rd.d.TableStyles = model.TableStylesOf(tables)
}

// defaultFont reports whether the style istd is Default Paragraph Font,
// the character style that sets nothing, which kells leaves out: Word
// keeps it at istd 10, LibreOffice among the styles of the user.
func (rd *reader) defaultFont(istd int) bool {
	s := rd.style(istd)
	return s != nil && (istd == istdDefaultParagraphFt || s.sti == stiDefaultFont ||
		s.kind == model.CharacterStyle && strings.EqualFold(s.name, "Default Paragraph Font"))
}

// resolveStyle reads the formats of the style i, after those of the style
// it is based on, which its toggles reverse.
func (rd *reader) resolveStyle(i, depth int) {
	s := rd.style(i)
	if s == nil || s.resolved || depth > 32 {
		return
	}
	s.resolved = true
	baseChain := model.RunFormat{}
	if b := rd.style(s.base); b != nil && s.base != i {
		rd.resolveStyle(s.base, depth+1)
		baseChain = b.chain
		// The list of the style it is based on, at its level.
		s.state.ilfo, s.state.hasIlfo = b.state.ilfo, b.state.hasIlfo
		s.state.ilvl, s.state.hasIlvl = b.state.ilvl, b.state.hasIlvl
	}
	eachSprm(s.papx, func(op uint16, arg []byte) { applyPara(&s.para, &s.state, op, arg) })
	x := newCharState()
	styled := rd.d.DefaultRun.Overlay(baseChain)
	eachSprm(s.chpx, func(op uint16, arg []byte) { rd.applyChar(&s.run, &x, op, arg, &styled) })
	if !s.run.Highlight.Set && x.shading.Set {
		s.run.Highlight = x.shading
	}
	s.chain = baseChain.Overlay(s.run)
}
