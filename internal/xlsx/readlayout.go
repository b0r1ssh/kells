package xlsx

import (
	"encoding/xml"
	"math"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The greatest width of a column, in characters, and height of a row, in
// points, and the EMU of a character: 7 pixels, as the writer counts them.
const (
	maxWidth  = 255
	maxHeight = 409
	charSize  = 7 * 9525
)

// sheetReader reads a worksheet into sh.
type sheetReader struct {
	*reader
	sh *model.Sheet
	// width is the width of the columns that state none, and height that of
	// the rows, 0 for those of Excel.
	width, height int64
	// masters are the formulas cells share, by their index.
	masters map[string]master
	kept    *fragments
	cells   []model.Cell // those of the row being read
}

// master is a formula that cells share: that of the cell at row and col,
// from which those of the others move.
type master struct {
	row, col int
	text     string
}

// width returns the width v, in characters, in EMU; 0 for none. It rounds
// up, so that the writer, which rounds down to the 256th of a character,
// gives v back.
func width(v string) int64 {
	w, ok := parseFloat(v)
	if !ok || !(w > 0) {
		return 0
	}
	return int64(math.Ceil(min(w, maxWidth) * charSize))
}

// height returns the height v, in points, in EMU; 0 for none.
func height(v string) int64 {
	h, ok := parseFloat(v)
	if !ok || !(h > 0) {
		return 0
	}
	return int64(math.Round(min(h, maxHeight) * 12700))
}

// readProperties reads a sheetPr: the color of the tab, the rest kept.
func (r *sheetReader) readProperties(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("tabColor") {
			return r.kept.raw(x, sheetPrKey)
		}
		if c, ok := r.colors.color(se); ok {
			r.sh.TabColor = model.Some(c)
		}
		return nil
	})
}

// readView reads a sheetViews: the frozen panes of the first view, and how
// it looks, kept.
func (r *sheetReader) readView(x *xmlx.Reader) error {
	first := true
	return x.Children(func(se xml.StartElement) error {
		if se.Name != name("sheetView") || !first {
			return nil
		}
		first = false
		r.kept.attrs(se, sheetViewKey, viewAttrs)
		return x.Children(func(se xml.StartElement) error {
			if state := attr(se, "state"); se.Name != name("pane") || state != "frozen" && state != "frozenSplit" {
				return nil
			}
			count := func(local string, limit int) int {
				v, ok := parseFloat(attr(se, local))
				if !ok || !(v >= 1) || v >= float64(limit) {
					return 0
				}
				return int(v)
			}
			r.sh.FrozenCols, r.sh.FrozenRows = count("xSplit", maxColumns), count("ySplit", maxRows)
			return nil
		})
	})
}

// readDefaults reads a sheetFormatPr: the sizes of the columns and rows
// that state none. The width of 64 pixels Excel gives them, more or less 2
// for other fonts, is its default, and the height of rows follows their
// content unless it is custom.
func (r *sheetReader) readDefaults(se xml.StartElement) {
	if w := width(attr(se, "defaultColWidth")); w < 62*9525 || w > 66*9525 {
		r.width = w
	}
	if on(attr(se, "customHeight")) {
		r.height = height(attr(se, "defaultRowHeight"))
	}
}

// readColumns reads a cols: the widths and the formats of the columns, and
// which are hidden. The width of a column that was never changed is that of
// Excel.
func (r *sheetReader) readColumns(x *xmlx.Reader) error {
	next := 0 // the columns are in order, none twice
	return x.Children(func(se xml.StartElement) error {
		first, ok1 := parseInt(attr(se, "min"))
		last, ok2 := parseInt(attr(se, "max"))
		if se.Name != name("col") || !ok1 || !ok2 {
			return nil
		}
		style, _ := parseInt(attr(se, "style"))
		c := model.Column{Width: width(attr(se, "width")), Format: r.format(style, &model.Cell{}), Hidden: on(attr(se, "hidden"))}
		if !on(attr(se, "customWidth")) && c.Width >= 62*9525 && c.Width <= 66*9525 {
			c.Width = 0
		}
		for i := max(first-1, next); i < min(last, maxColumns); i++ {
			if (c.Width > 0 || c.Hidden || c.Format != 0) && r.columns > 0 {
				r.columns--
				c.Index = i
				r.sh.Columns = append(r.sh.Columns, c)
			}
			next = i + 1
		}
		return nil
	})
}

// readRowLayout reads the attributes of a row, e: its height, when it is
// its own rather than that of its content, its format, and whether it is
// hidden.
func (r *sheetReader) readRowLayout(e *xmlx.Element, row int) {
	h := r.height
	if on(string(e.Attr("customHeight"))) {
		h = height(string(e.Attr("ht")))
	}
	hidden := on(string(e.Attr("hidden")))
	format := uint32(0)
	if on(string(e.Attr("customFormat"))) {
		style, _ := parseInt(e.Attr("s"))
		format = r.format(style, &model.Cell{})
	}
	if h > 0 || hidden || format != 0 {
		r := r.sh.TouchRow(row)
		r.Height, r.Hidden, r.Format = h, hidden, format
	}
}

// readMerges reads a mergeCells.
func (r *sheetReader) readMerges(x *xmlx.Reader) error {
	return x.Children(func(se xml.StartElement) error {
		if m, ok := parseRange(attr(se, "ref")); ok && se.Name == name("mergeCell") && (m.Top != m.Bottom || m.Left != m.Right) {
			r.sh.Merges = append(r.sh.Merges, m)
		}
		return nil
	})
}

// parseRange returns the range of a reference such as B2:C4, or B2, and
// whether it is one.
func parseRange(ref string) (model.CellRange, bool) {
	a, b, two := strings.Cut(ref, ":")
	top, left, ok := parseRef(a)
	if !ok {
		return model.CellRange{}, false
	}
	bottom, right := top, left
	if two {
		if bottom, right, ok = parseRef(b); !ok {
			return model.CellRange{}, false
		}
	}
	return model.CellRange{Top: min(top, bottom), Left: min(left, right), Bottom: max(top, bottom), Right: max(left, right)}, true
}

// settle ends the reading of the sheet: the ranges in order, and the
// default width of the file given to the columns that hold cells.
func (r *sheetReader) settle() {
	r.sh.Settle()
	if r.width == 0 {
		return
	}
	used := 0
	for _, row := range r.sh.Rows {
		if n := len(row.Cells); n > 0 {
			used = max(used, row.Cells[n-1].Col+1)
		}
	}
	for _, m := range r.sh.Merges {
		used = max(used, m.Right+1)
	}
	stated := r.sh.Columns
	columns := make([]model.Column, 0, max(used, len(stated)))
	for i := 0; i < used || len(stated) > 0; i++ {
		c := model.Column{Index: i}
		switch {
		case len(stated) > 0 && stated[0].Index == i:
			c, stated = stated[0], stated[1:]
		case i >= used:
			continue
		}
		if c.Width == 0 {
			c.Width = r.width
		}
		columns = append(columns, c)
	}
	r.sh.Columns = columns
}

// cellFormula is the f of a cell: its text, its type, and the cells it is
// for.
type cellFormula struct {
	text, typ, index, ref string
}

// formula returns the formula f of the cell at row and col, in the syntax
// Excel shows, "" for one the model does not hold: that of a table of
// data, one Excel cannot read, or the share of one too large.
func (r *sheetReader) formula(f cellFormula, row, col int) string {
	if f.typ == "shared" && strings.TrimSpace(f.text) == "" {
		m, ok := r.masters[f.index]
		if !ok || len(m.text) > r.shared {
			return ""
		}
		r.shared -= len(m.text)
		return formula.Shift(m.text, row-m.row, col-m.col)
	}
	if f.typ == "dataTable" {
		return ""
	}
	text, err := formula.Check(formula.Unprefix(f.text))
	if err != nil {
		return ""
	}
	if _, ok := r.masters[f.index]; f.typ == "shared" && !ok {
		if r.masters == nil {
			r.masters = map[string]master{}
		}
		r.masters[f.index] = master{row, col, text}
	}
	return text
}
