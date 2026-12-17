// Package xlsx writes the workbooks of Excel: xlsx.
package xlsx

import (
	"io"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

const (
	nsMain = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

	relWorksheet     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"
	relStyles        = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	relSharedStrings = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings"

	// ContentType is the content type of the main part of an xlsx file.
	ContentType       = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	typeWorksheet     = "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"
	typeStyles        = "application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"
	typeSharedStrings = "application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"

	workbookName      = "xl/workbook.xml"
	stylesName        = "xl/styles.xml"
	sharedStringsName = "xl/sharedStrings.xml"
)

// defaultSheet is the name of the sheet a workbook without sheets gets:
// Excel opens no workbook without one.
const defaultSheet = "Sheet1"

// stylesXML holds the styles every workbook needs: the default font, the
// two fills Excel reserves, no border, and the Normal cell style.
const stylesXML = xmlx.Declaration + `<styleSheet xmlns="` + nsMain + `">` +
	`<fonts count="1"><font><sz val="11"/><name val="Calibri"/><family val="2"/></font></fonts>` +
	`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/></cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

// Write writes wb to w as an xlsx file.
func Write(w io.Writer, wb *model.Workbook) error {
	props, rels := opc.Properties(&wb.Meta)
	sheets := wb.Sheets
	if len(sheets) == 0 {
		sheets = []*model.Sheet{{Name: defaultSheet}}
	}
	// The relationships of the workbook: the sheets first, whose IDs
	// workbook.xml gives, then the styles and the shared strings.
	var bookRels []opc.Rel
	for i := range sheets {
		bookRels = append(bookRels, opc.Rel{Type: relWorksheet, Target: sheetName(i)[len("xl/"):]})
	}
	bookRels = append(bookRels, opc.Rel{Type: relStyles, Target: "styles.xml"})
	text := hasText(sheets)
	if text {
		bookRels = append(bookRels, opc.Rel{Type: relSharedStrings, Target: "sharedStrings.xml"})
	}

	parts := []opc.Part{
		opc.RelsPart("", append([]opc.Rel{{Type: opc.RelOfficeDocument, Target: workbookName}}, rels...)),
		{Name: workbookName, ContentType: ContentType, Write: opc.XML(func(x *xmlx.Writer) { writeWorkbook(x, sheets) })},
		opc.RelsPart(workbookName, bookRels),
	}
	// The sheets put their texts in the shared strings, written after them.
	sst := &sharedStrings{index: map[string]int{}}
	for i, sh := range sheets {
		parts = append(parts, opc.Part{Name: sheetName(i), ContentType: typeWorksheet, Write: opc.XML(func(x *xmlx.Writer) { writeSheet(x, sh, sst) })})
	}
	parts = append(parts, opc.Part{Name: stylesName, ContentType: typeStyles, Write: opc.Static(stylesXML)})
	if text {
		parts = append(parts, opc.Part{Name: sharedStringsName, ContentType: typeSharedStrings, Write: opc.XML(sst.write)})
	}
	return opc.Write(w, append(parts, props...))
}

// sheetName returns the name of the part of sheet i, from 0.
func sheetName(i int) string { return "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml" }

// hasText reports whether a cell of sheets holds text.
func hasText(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, r := range sh.Rows {
			for _, c := range r.Cells {
				if c.Type == model.TextCell {
					return true
				}
			}
		}
	}
	return false
}

func writeWorkbook(x *xmlx.Writer, sheets []*model.Sheet) {
	x.Start("workbook")
	x.Attr("xmlns", nsMain)
	x.Attr("xmlns:r", opc.NSRelationship)
	x.Start("bookViews")
	x.Start("workbookView")
	x.End()
	x.End()
	x.Start("sheets")
	for i, sh := range sheets {
		x.Start("sheet")
		x.Attr("name", sh.Name)
		x.AttrInt("sheetId", int64(i+1))
		x.Attr("r:id", "rId"+strconv.Itoa(i+1))
		x.End()
	}
	x.End()
	x.End()
}

// writeSheet writes the cells of sh, row by row, their texts as indexes
// into sst.
func writeSheet(x *xmlx.Writer, sh *model.Sheet, sst *sharedStrings) {
	x.Start("worksheet")
	x.Attr("xmlns", nsMain)
	x.Start("sheetData")
	var ref []byte
	for _, r := range sh.Rows {
		row := strconv.Itoa(r.Index + 1)
		x.Start("row")
		x.Attr("r", row)
		for _, c := range r.Cells {
			ref = append(appendColumn(ref[:0], c.Col), row...)
			x.Start("c")
			x.Attr("r", string(ref))
			switch c.Type {
			case model.TextCell:
				x.Attr("t", "s")
				x.Leaf("v", strconv.Itoa(sst.add(c.Text)))
			case model.NumberCell:
				x.Leaf("v", strconv.FormatFloat(c.Number, 'g', -1, 64))
			}
			x.End()
		}
		x.End()
	}
	x.End()
	x.End()
}

// appendColumn appends the letters of column col, from 0, to b: A for 0,
// Z for 25, AA for 26.
func appendColumn(b []byte, col int) []byte {
	var letters [3]byte
	i := len(letters)
	for col++; col > 0; col = (col - 1) / 26 {
		i--
		letters[i] = byte('A' + (col-1)%26)
	}
	return append(b, letters[i:]...)
}

// sharedStrings is the table of the texts of the cells, each once.
type sharedStrings struct {
	index map[string]int
	texts []string
	count int // cells that refer to the table
}

// add returns the index of text in the table, adding it when new.
func (s *sharedStrings) add(text string) int {
	s.count++
	if i, ok := s.index[text]; ok {
		return i
	}
	i := len(s.texts)
	s.index[text] = i
	s.texts = append(s.texts, text)
	return i
}

func (s *sharedStrings) write(x *xmlx.Writer) {
	x.Start("sst")
	x.Attr("xmlns", nsMain)
	x.AttrInt("count", int64(s.count))
	x.AttrInt("uniqueCount", int64(len(s.texts)))
	for _, t := range s.texts {
		x.Start("si")
		x.Start("t")
		if t != strings.TrimSpace(t) {
			x.Attr("xml:space", "preserve")
		}
		x.Text(t)
		x.End()
		x.End()
	}
	x.End()
}
