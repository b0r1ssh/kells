package ods

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The tables of a workbook are its database ranges, as in LibreOffice: cells of
// a name, with a header row, a total row and the buttons of a filter.

// hasTotals reports whether a table of sheets has a total row, which LibreOffice
// tells with an attribute of its own.
func hasTotals(sheets []*model.Sheet) bool {
	for _, sh := range sheets {
		for _, t := range sh.Tables {
			if t.Look.TotalRow {
				return true
			}
		}
	}
	return false
}

// writeTables writes the tables of sheets.
func writeTables(x *xmlx.Writer, sheets []*model.Sheet) {
	open := false
	for _, sh := range sheets {
		for _, t := range sh.Tables {
			if !open {
				x.Start("table:database-ranges")
				open = true
			}
			x.Start("table:database-range")
			x.Attr("table:name", t.Name)
			sheet := formula.QuoteSheet(sh.Name) + "."
			x.Attr("table:target-range-address", sheet+cellName(t.Range.Top, t.Range.Left)+":"+sheet+cellName(t.Range.Bottom, t.Range.Right))
			if !t.Look.HeaderRow {
				x.Attr("table:contains-header", "false")
			}
			if t.Filter {
				x.Attr("table:display-filter-buttons", "true")
			}
			if t.Look.TotalRow {
				x.Attr("calcext:contains-footer", "true")
			}
			x.End()
		}
	}
	if open {
		x.End()
	}
}

// readTables reads a table:database-ranges: the tables of the sheets, without a
// style. Those of the filter of a sheet, to which LibreOffice gives no name, are
// left out, as are those of fields that are rows.
func (r *reader) readTables(x *xmlx.Reader) error {
	sheets := make(map[string]*model.Sheet, len(r.wb.Sheets))
	for _, sh := range r.wb.Sheets {
		sheets[formula.QuoteSheet(sh.Name)] = sh
	}
	return x.Children(func(se xml.StartElement) error {
		flag := func(space, local string) string { return attr(se, space, local) }
		t := &model.SheetTable{Name: flag(odf.NSTable, "name"), Filter: flag(odf.NSTable, "display-filter-buttons") == "true"}
		if se.Name != name(odf.NSTable, "database-range") || strings.HasPrefix(t.Name, "__Anonymous_") || flag(odf.NSTable, "orientation") == "column" {
			return nil
		}
		t.Look.HeaderRow = flag(odf.NSTable, "contains-header") != "false"
		t.Look.TotalRow = flag(nsCalcExt, "contains-footer") == "true"
		address := formula.ODFAddress(flag(odf.NSTable, "target-range-address"))
		at := strings.LastIndexByte(address, '!')
		if at < 0 {
			return nil
		}
		first, last, _ := strings.Cut(address[at+1:], ":")
		top, left, ok := formula.Cell(first)
		bottom, right, ok2 := formula.Cell(last)
		if sh := sheets[address[:at]]; sh != nil && ok && ok2 {
			t.Range = model.CellRange{Top: top, Left: left, Bottom: bottom, Right: right}
			sh.Tables = append(sh.Tables, t)
		}
		return nil
	})
}
