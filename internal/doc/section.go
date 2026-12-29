package doc

import (
	"github.com/b0r1ssh/kells/internal/binx"
	"github.com/b0r1ssh/kells/internal/model"
)

// The sprms of sections read.
const (
	sprmSBkc          = 0x3009
	sprmSFTitlePage   = 0x300A
	sprmSCcolumns     = 0x500B
	sprmSDxaColumns   = 0x900C
	sprmSDyaHdrTop    = 0xB017
	sprmSDyaHdrBottom = 0xB018
	sprmSXaPage       = 0xB01F
	sprmSYaPage       = 0xB020
	sprmSDxaLeft      = 0xB021
	sprmSDxaRight     = 0xB022
	sprmSDyaTop       = 0x9023
	sprmSDyaBottom    = 0x9024
)

// section is a section of the main text: what it starts on and where its
// characters end, its page setup, and whether its first page has its own
// header and footer.
type section struct {
	start     model.Break
	end       int
	page      model.PageSetup
	titlePage bool
}

// sectionBreaks are what a section starts on of the values of bkc: a new
// page, even or odd, for the others.
var sectionBreaks = map[byte]model.Break{0: model.NoBreak, 1: model.ColumnBreak}

// readSections reads the sections of the main text, the PlcfSed, each of
// the sprms of its SEPX in the WordDocument stream ([MS-DOC] 2.8.26); a
// section of the whole text for a file that has none.
func (rd *reader) readSections() []section {
	p := newPLC(rd.fib.get(rd.tbl, fcPlcfSed), 12)
	out := make([]section, 0, p.n)
	for i := range p.n {
		var sepx []byte
		if fc := binx.U32(p.data(i), 2); fc != 0xFFFFFFFF {
			sepx = binx.Bytes(rd.doc, int(min(fc, 1<<31-3))+2, int(binx.U16(rd.doc, int(min(fc, 1<<31-1)))))
		}
		s := readSection(sepx)
		s.end = p.cp(i + 1)
		out = append(out, s)
	}
	if len(out) == 0 {
		out = []section{readSection(nil)}
		out[0].end = rd.fib.ccpText
	}
	return out
}

// readSection reads the page setup of a section of the sprms of its SEPX,
// from the defaults of [MS-DOC]: a Letter page, margins of 1 inch at the
// top and the bottom, 1.25 inches on the sides, the header and the footer
// at half an inch from the edges, one column, on a new page.
func readSection(sepx []byte) section {
	width, height := 12240, 15840
	top, bottom, left, right := 1440, 1440, 1800, 1800
	header, footer, columns, gap := 720, 720, 1, 720
	s := section{start: model.PageBreak}
	eachSprm(sepx, func(op uint16, arg []byte) {
		v := int(binx.U16(arg, 0))
		switch op {
		case sprmSXaPage:
			width = v
		case sprmSYaPage:
			height = v
		case sprmSDxaLeft:
			left = v
		case sprmSDxaRight:
			right = v
		case sprmSDyaTop:
			top = max(int(binx.I16(arg, 0)), 0) // a negative one keeps the text from moving: none
		case sprmSDyaBottom:
			bottom = max(int(binx.I16(arg, 0)), 0)
		case sprmSDyaHdrTop:
			header = v
		case sprmSDyaHdrBottom:
			footer = v
		case sprmSCcolumns:
			columns = min(v+1, 45)
		case sprmSDxaColumns:
			gap = v
		case sprmSFTitlePage:
			s.titlePage = binx.U8(arg, 0) != 0
		case sprmSBkc:
			if b, ok := sectionBreaks[binx.U8(arg, 0)]; ok {
				s.start = b
			}
		}
	})
	tw := func(v int) int64 { return int64(v) * model.Twip }
	s.page = model.PageSetup{
		Width: tw(width), Height: tw(height),
		Margins:        model.Some(model.Margins{Top: tw(top), Right: tw(right), Bottom: tw(bottom), Left: tw(left)}),
		HeaderDistance: model.Some(tw(header)),
		FooterDistance: model.Some(tw(footer)),
		Columns:        columns,
		ColumnGap:      model.Some(tw(gap)),
	}
	return s
}

// The six stories of the headers and footers of a section, in their order
// in the text of the headers.
var storyKinds = [6]struct {
	kind   model.HeaderKind
	footer bool
}{
	{model.EvenPages, false}, {model.AllPages, false}, {model.EvenPages, true},
	{model.AllPages, true}, {model.FirstPage, false}, {model.FirstPage, true},
}

// readHeaders reads the headers and footers of the last section, kells
// keeping one page setup, as the docx reader does: in the text of the
// headers from base, after six stories of the separators of notes, six
// stories for each section, of which those of no characters are those of
// the section before ([MS-DOC] 2.8.11). The first page has its own when
// the section says so, the even pages when the document has facing pages,
// empty when no section has any.
func (rd *reader) readHeaders(sections []section, base int) {
	p := newPLC(rd.fib.get(rd.tbl, fcPlcfHdd), 0)
	var stories [6][2]int // the characters of the stories of the section, from base
	has := [6]bool{}
	for si := range sections {
		for j := range 6 {
			i := 6 + 6*si + j
			if i+1 > p.n {
				continue
			}
			if start, end := p.cp(i), p.cp(i+1); start >= 0 && end > start {
				stories[j], has[j] = [2]int{start, end}, true
			}
		}
	}
	last := sections[len(sections)-1]
	dop := rd.fib.get(rd.tbl, fcDop)
	facing := binx.U8(dop, 0)&1 != 0 // fFacingPages
	for j, sk := range storyKinds {
		if !has[j] || sk.kind == model.FirstPage && !last.titlePage || sk.kind == model.EvenPages && !facing {
			continue
		}
		start, end := base+stories[j][0], base+stories[j][1]
		// Word ends each story with a paragraph mark of its own, after
		// that of its last paragraph.
		if end-start >= 2 && rd.text.at(end-1) == paragraphMark && rd.text.at(end-2) == paragraphMark {
			end--
		}
		s := &story{rd: rd}
		hf := &model.HeaderFooter{Body: trimHeaderFooter(s.blocks(start, end))}
		if sk.footer {
			rd.d.Footers[sk.kind] = hf
		} else {
			rd.d.Headers[sk.kind] = hf
		}
	}
	if last.titlePage {
		rd.d.OwnHeaders(model.FirstPage)
	}
	if facing {
		rd.d.OwnHeaders(model.EvenPages)
	}
}

// trimHeaderFooter returns the blocks of a header or footer without the
// empty paragraph Word puts in one that holds nothing.
func trimHeaderFooter(blocks []model.Block) []model.Block {
	if len(blocks) == 1 {
		if p, ok := blocks[0].(*model.Paragraph); ok && len(p.Runs) == 0 {
			return nil
		}
	}
	return blocks
}
