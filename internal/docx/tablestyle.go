package docx

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// normalTable is Normal Table, the default table style, which Word wants
// the others to be based on: the margins of cells, 0.075 inch on either
// side.
const (
	normalTableID = "TableNormal"
	normalTable   = `<w:style w:type="table" w:default="1" w:styleId="` + normalTableID + `"><w:name w:val="Normal Table"/>` +
		`<w:uiPriority w:val="99"/><w:semiHidden/><w:unhideWhenUsed/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/>` +
		`<w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar>` +
		`</w:tblPr></w:style>`
)

// tableParts are the w:type of the parts a table style formats, but for
// the whole table, which the style formats itself.
var tableParts = [model.TableParts]string{
	model.OddRows: "band1Horz", model.EvenRows: "band2Horz", model.OddColumns: "band1Vert", model.EvenColumns: "band2Vert",
	model.FirstColumn: "firstCol", model.LastColumn: "lastCol", model.HeaderRow: "firstRow", model.TotalRow: "lastRow",
	model.TopLeftCell: "nwCell", model.TopRightCell: "neCell", model.BottomLeftCell: "swCell", model.BottomRightCell: "seCell",
}

// bandSizes are the elements that hold how many rows, and how many columns,
// the bands of a table style have.
var bandSizes = [2]string{"tblStyleRowBandSize", "tblStyleColBandSize"}

// lineNames are the elements of the lines of a part of a table.
var lineNames = [model.PartLines]string{
	model.TopLine: "top", model.LeftLine: "left", model.BottomLine: "bottom", model.RightLine: "right",
	model.RowLine: "insideH", model.ColumnLine: "insideV",
}

// writeTableStyle writes s, a table style of IDs ids.
func writeTableStyle(x *xmlx.Writer, s *model.TableStyle, ids styleIDs) {
	x.Start("w:style")
	x.Attr("w:type", "table")
	x.Attr("w:styleId", ids.tables[strings.ToLower(s.Name)])
	val(x, "w:name", s.Name)
	base := ids.tables[strings.ToLower(s.BasedOn)]
	val(x, "w:basedOn", cmp.Or(base, normalTableID))
	whole := &s.Parts[model.WholeTable]
	writeParagraphFormat(x, paragraphFormat{format: whole.Paragraph})
	writeRunFormat(x, "", whole.Run)
	x.Start("w:tblPr")
	for i, odd := range [...]model.TablePart{model.OddRows, model.OddColumns} {
		size := max(s.Parts[odd].Band, s.Parts[odd+1].Band)
		if base == "" {
			size = max(size, 1) // for this style and those based on it: without a size, Word shows no bands
		}
		if size > 0 {
			val(x, "w:"+bandSizes[i], strconv.Itoa(size))
		}
	}
	writeLines(x, "w:tblBorders", whole.Lines[:])
	x.End()
	if whole.Fill.Set {
		x.Start("w:tcPr")
		writeShade(x, whole.Fill)
		x.End()
	}
	for part, name := range tableParts {
		f := s.Parts[part]
		f.Band = 0
		if name == "" || f == (model.PartFormat{}) {
			continue
		}
		x.Start("w:tblStylePr")
		x.Attr("w:type", name)
		writeParagraphFormat(x, paragraphFormat{format: f.Paragraph})
		writeRunFormat(x, "", f.Run)
		x.Raw(`<w:tblPr/>`)
		x.Start("w:tcPr")
		writeLines(x, "w:tcBorders", f.Lines[:])
		writeShade(x, f.Fill)
		x.End()
		x.End()
	}
	x.End()
}

// writeLines writes the lines of a table, of a part of one or of a cell, in
// the element name, those set; w:val="nil" removes a line.
func writeLines(x *xmlx.Writer, name string, lines []model.Opt[model.Border]) {
	if !slices.ContainsFunc(lines, func(l model.Opt[model.Border]) bool { return l.Set }) {
		return
	}
	x.Start(name)
	for i, l := range lines {
		if !l.Set {
			continue
		}
		x.Start("w:" + lineNames[i])
		if b := l.Value; b.Style == model.NoBorder {
			x.Attr("w:val", "nil")
		} else {
			line := borderLines[b.Style]
			x.Attr("w:val", line.val)
			x.AttrInt("w:sz", int64(line.sz))
			x.Attr("w:space", "0")
			writeColor(x, "w:color", linkOfColor, b.Color)
		}
		x.End()
	}
	x.End()
}

// writeShade writes the fill of a cell, of a part of a table or behind text,
// when it has one, or the one it takes off.
func writeShade(x *xmlx.Writer, fill model.Opt[model.CellFill]) {
	if !fill.Set {
		return
	}
	x.Start("w:shd")
	x.Attr("w:val", "clear")
	x.Attr("w:color", "auto")
	if fill.Value.Filled {
		writeColor(x, "w:fill", linkOfFill, fill.Value.Color)
	} else {
		x.Attr("w:fill", "auto")
	}
	x.End()
}

// lookBits are the attributes of w:tblLook with their bits in its w:val.
var lookBits = [...]struct {
	name string
	bit  int64
}{{"firstRow", 0x20}, {"lastRow", 0x40}, {"firstColumn", 0x80}, {"lastColumn", 0x100}, {"noHBand", 0x200}, {"noVBand", 0x400}}

// defaultLook is the w:val of the look Word gives a table without
// w:tblLook.
const defaultLook = 0x4A0

// writeLook writes w:tblLook.
func writeLook(x *xmlx.Writer, l model.TableLook) {
	bits := l.Bits()
	x.Start("w:tblLook")
	x.Attr("w:val", fmt.Sprintf("%04X", bits))
	for _, b := range lookBits {
		v := "0"
		if bits&b.bit != 0 {
			v = "1"
		}
		x.Attr("w:"+b.name, v)
	}
	x.End()
}

// readLook reads w:tblLook, se: its attributes, or its w:val when it has
// none of them.
func readLook(se xml.StartElement) model.TableLook {
	bits, stated := int64(0), false
	for _, b := range lookBits {
		if v, ok := xmlx.Attr(se, nsW, b.name); ok {
			stated = true
			if v != "0" && v != "false" && v != "off" {
				bits |= b.bit
			}
		}
	}
	if !stated {
		bits, _ = strconv.ParseInt(strings.TrimSpace(attr(se, "val")), 16, 32)
	}
	return model.TableLookOf(bits)
}

// readLines reads the lines of a table, of a part of one or of a cell into
// lines: those it sets.
func (r *reader) readLines(x *xmlx.Reader, lines *[model.PartLines]model.Opt[model.Border]) error {
	return x.Children(func(se xml.StartElement) error {
		name := se.Name.Local
		switch name { // of ISO/IEC 29500, for left and right
		case "start":
			name = "left"
		case "end":
			name = "right"
		}
		if i := slices.Index(lineNames[:], name); i >= 0 && se.Name.Space == nsW {
			lines[i] = model.Some(r.readBorder(se))
		}
		return nil
	})
}

// patternCover is the part of a cell the front color of each pattern of
// shading covers, but of those named by it, as pct25.
var patternCover = map[string]float64{
	"solid": 1, "horzStripe": 0.5, "vertStripe": 0.5, "diagStripe": 0.5, "reverseDiagStripe": 0.5, "horzCross": 0.75, "diagCross": 0.75,
	"thinHorzStripe": 0.25, "thinVertStripe": 0.25, "thinDiagStripe": 0.25, "thinReverseDiagStripe": 0.25, "thinHorzCross": 0.4375, "thinDiagCross": 0.375,
}

// readShade reads w:shd, se: the fill of a cell, of a part of a table or
// behind text. A pattern is the color it looks from afar: its front color
// over the one behind.
func (r *reader) readShade(se xml.StartElement) model.Opt[model.CellFill] {
	back, filled := r.color(se, "fill", linkOfFill)
	kind := attr(se, "val")
	cover := patternCover[kind]
	if pct, err := strconv.Atoi(strings.TrimPrefix(kind, "pct")); err == nil {
		cover = float64(min(max(pct, 0), 100)) / 100
	}
	if cover > 0 {
		front, _ := r.color(se, "color", linkOfColor) // black when automatic
		if !filled {
			back = 0xFFFFFF
		}
		if filled = true; cover < 1 {
			front = model.Mix(front, back, cover)
		}
		back = front
	}
	if !filled {
		return model.Opt[model.CellFill]{Set: kind != "nil"}
	}
	return model.FillOf(model.Some(back))
}

const (
	// maxTableStyles is the most table styles read: as many styles as Word
	// takes in a document.
	maxTableStyles = 4079
	// maxBand is the most rows or columns a band read has.
	maxBand = 1000
)

// tableStyle is a table style read, with its ID and that of the style it is
// based on.
type tableStyle struct {
	model.WordTableStyle
	id, basedOn string
}

// readTableStyle reads w:style, se, a table style: the format of the whole
// table, then of its parts.
func (r *reader) readTableStyle(x *xmlx.Reader, se xml.StartElement) (*tableStyle, error) {
	ts := &tableStyle{id: attr(se, "styleId")}
	return ts, x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case w("name"):
			ts.Name = attr(se, "val")
		case w("basedOn"):
			ts.basedOn = attr(se, "val")
		case w("tblPr"):
			return x.Children(func(se xml.StartElement) error {
				for i, name := range bandSizes {
					if v, ok := number(se, "val"); ok && se.Name == w(name) {
						ts.Bands[i] = int(min(max(v, 0), maxBand))
					}
				}
				if se.Name == w("tblBorders") {
					return r.readLines(x, &ts.Parts[model.WholeTable].Lines)
				}
				return nil
			})
		case w("tblStylePr"):
			part := slices.Index(tableParts[:], attr(se, "type"))
			if part <= 0 {
				return nil // wholeTable, which Word leaves out
			}
			return x.Children(func(se xml.StartElement) error { return r.readTablePart(x, se, ts, model.TablePart(part)) })
		}
		return r.readTablePart(x, se, ts, model.WholeTable)
	})
}

// readTablePart reads se, a child of the element of a part of ts: its
// formats, its fill and its lines.
func (r *reader) readTablePart(x *xmlx.Reader, se xml.StartElement, ts *tableStyle, part model.TablePart) error {
	f := &ts.Parts[part]
	switch se.Name {
	case w("pPr"):
		p, err := r.readParagraphFormat(x)
		f.Paragraph = p.format
		return err
	case w("rPr"):
		var err error
		f.Run, _, err = r.readRunFormat(x)
		ts.Auto[part] = r.autoColor
		return err
	case w("tcPr"):
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case w("tcBorders"):
				return r.readLines(x, &f.Lines)
			case w("shd"):
				f.Fill = r.readShade(se)
			}
			return nil
		})
	}
	return nil
}

// nameTableStyles gives the document the table styles read, which name each
// other by their IDs, but for those of the name of another.
func (r *reader) nameTableStyles(read []*tableStyle) {
	names := map[string]string{} // by themselves in lower case
	styles := make([]*model.WordTableStyle, 0, len(read))
	for _, ts := range read {
		ts.Name = cmp.Or(ts.Name, ts.id)
		name := strings.ToLower(ts.Name)
		if name == "" || r.tableNames[ts.id] != "" {
			continue
		}
		if names[name] == "" {
			names[name] = ts.Name
			styles = append(styles, &ts.WordTableStyle)
		}
		r.tableNames[ts.id] = names[name]
	}
	for _, ts := range read {
		if base := r.tableNames[ts.basedOn]; base != ts.Name {
			ts.BasedOn = base
		}
	}
	r.d.TableStyles = model.TableStylesOf(styles)
}
