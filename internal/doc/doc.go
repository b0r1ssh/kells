// Package doc reads Word 97 to 2003 documents, .doc files ([MS-DOC]),
// into the document model. kells does not write them.
//
// Every offset and size read is checked, since the files are untrusted:
// what a file damages is left out, never a panic.
package doc

import (
	"fmt"

	"github.com/b0r1ssh/cfb"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/crypt/offcrypto"
	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/msbin"
)

// reader holds the streams of a .doc file, and what is read of them.
type reader struct {
	doc, tbl []byte // the WordDocument and table streams
	data     []byte // the Data stream
	fib      *fib
	text     *text
	fonts    []string
	styles   []style
	// index finds the styles of the document, those of the text of shapes.
	index model.StyleIndex
	// tableStyles gives the tables of the document the looks of their styles.
	tableStyles model.TableIndex
	// papx and chpx are the formats of the paragraphs and of the
	// characters, by where the WordDocument stream stores them.
	papx, chpx []fkpRange
	// lfos are the list format overrides, from 1; started tells those
	// whose first item was read.
	lfos    []lfo
	started map[int]bool
	// secEnds are where the sections end, each with what the next starts on.
	secEnds map[int]model.Break
	// bstore are the pictures of the drawing group, shapes those of the
	// drawings of the main text and of the headers, by id, and anchors the
	// FSPAs that anchor them, by the characters of their anchors.
	bstore  []msbin.Record
	shapes  [2]map[uint32]msbin.Record
	anchors map[int]anchor
	// dgs are those drawings, and spids the shapes read of each, by id,
	// which the rules of their connectors join them by.
	dgs   [2]msbin.Record
	spids [2]map[uint32]*model.Shape
	// boxes are the characters of the text boxes of the main text and of
	// the headers, in order, and the identifiers of their shapes.
	boxes [2][]textBox
	// bullets are the pictures of the picture bullets, which the hidden
	// characters from bulletFrom to bulletTo of the main text hold.
	bullets              []*model.Picture
	bulletFrom, bulletTo int
	breaker              model.Breaker
	d                    *model.Document
}

// Read reads the document of the compound file of src, a .doc file,
// decrypted with src.Password when it is protected, which it reports in
// src.Protected. A password that does not open it gives an error matching
// errs.ErrPassword.
func (Codec) Read(src *codec.Source) (*model.Document, error) {
	d, err := read(src.CFB, src.Password)
	if err != nil {
		return nil, err
	}
	src.Protected = d.fib.encrypted
	return d.d, nil
}

// Codec reads doc files, which kells does not write: see [codec.Reader].
type Codec struct{}

func read(c *cfb.Reader, password string) (*reader, error) {
	rd := &reader{d: &model.Document{}, started: map[int]bool{}, secEnds: map[int]model.Break{}}
	var err error
	if rd.doc, err = stream(c, "WordDocument"); err != nil {
		return nil, err
	}
	if rd.doc == nil {
		return nil, fmt.Errorf("no WordDocument stream: %w", errs.ErrCorrupt)
	}
	if rd.fib, err = readFIB(rd.doc); err != nil {
		return nil, err
	}
	table := "0Table"
	if rd.fib.table1 {
		table = "1Table"
	}
	if rd.tbl, err = stream(c, table); err != nil {
		return nil, err
	}
	if rd.data, err = stream(c, "Data"); err != nil {
		return nil, err
	}
	var key *offcrypto.BinaryKey
	if rd.fib.encrypted {
		if key, err = rd.decrypt(password); err != nil {
			return nil, err
		}
	}
	rd.d.Meta = key.Meta(c)
	return rd, rd.read()
}

// stream returns the bytes of the stream name of c, nil when it has none.
func stream(c *cfb.Reader, name string) ([]byte, error) {
	e := c.Root.Find(name)
	if e == nil || e.Kind != cfb.KindStream {
		return nil, nil
	}
	b, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("stream %s: %w: %w", name, errs.ErrCorrupt, err)
	}
	return b, nil
}

// read reads the document from its streams: its fonts, styles and lists,
// its pictures, its page setup, the paragraphs and tables of its main
// text, then its headers and footers. The format holds no theme: the document
// gets the colors of the default one, and the fonts of its text and headings.
func (rd *reader) read() error {
	f := rd.fib
	rd.fonts = readFonts(f.get(rd.tbl, fcSttbfFfn))
	var fonts [4]int
	rd.styles, fonts = readStyles(f.get(rd.tbl, fcStshf))
	rd.d.DefaultRun, rd.d.DefaultParagraph = rd.defaults(fonts)
	rd.buildStyles()
	rd.index, rd.tableStyles = rd.d.IndexStyles(), rd.d.TableStyles.Index()
	rd.text = readText(f.get(rd.tbl, fcClx), rd.doc)
	if !rd.text.holds(f.ccpText) {
		return fmt.Errorf("%w: text is missing", errs.ErrCorrupt)
	}
	rd.papx = readFKPs(rd.doc, f.get(rd.tbl, fcPlcfBtePapx), true)
	rd.chpx = readFKPs(rd.doc, f.get(rd.tbl, fcPlcfBteChpx), false)
	rd.readArt()
	rd.readBullets()
	rd.readLists()
	sections := rd.readSections()
	for i, sec := range sections {
		rd.secEnds[sec.end] = model.NoBreak
		if i+1 < len(sections) {
			rd.secEnds[sec.end] = sections[i+1].start
		}
	}
	rd.d.Page = sections[len(sections)-1].page
	s := &story{rd: rd}
	rd.d.Body = s.blocks(0, f.ccpText)
	rd.readHeaders(sections, f.ccpText+f.ccpFtn)
	for i, dg := range rd.dgs {
		msbin.Connect(dg, rd.spids[i])
	}
	th := model.DefaultTheme
	rd.d.LinkFonts(&th)
	rd.d.SetTheme(th)
	return nil
}

// defaults returns the formats paragraphs and runs start from, as Word
// sets them in a .doc file: text of 10 points in the default fonts of the
// stylesheet, fonts, paragraphs of single lines without space around.
func (rd *reader) defaults(fonts [4]int) (model.RunFormat, model.ParagraphFormat) {
	run := model.RunFormat{
		Font:          rd.fontName(fonts[0]),
		EastAsianFont: rd.fontName(fonts[1]),
		ComplexFont:   rd.fontName(fonts[3]),
		Size:          model.Some(int64(10 * model.Point)),
	}
	para := model.ParagraphFormat{
		SpaceBefore: model.Some(int64(0)),
		SpaceAfter:  model.Some(int64(0)),
		LineSpacing: model.Some(model.LineSpacing{Rule: model.LineMultiple, Multiple: 1}),
	}
	return run, para
}
