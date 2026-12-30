package formula

import (
	"strings"

	"github.com/b0r1ssh/kells/internal/model"
)

// Place is where a formula is: a cell of Sheet at Row, of the table Table, nil
// for a cell of none. Sheet is nil for the formula of a name.
type Place struct {
	Sheet *model.Sheet
	Row   int
	Table *model.SheetTable
}

// Edit replaces each formula of wb, of its cells, of the columns of its tables
// and of its names, by what fn returns for it. Those of the cells that change
// lose their results, unless same is set, for a formula of the same value.
func Edit(wb *model.Workbook, same bool, fn func(f string, at Place) string) {
	for _, sh := range wb.Sheets {
		tableAt := sh.TablesAcross()
		for i := range sh.Rows {
			at := Place{Sheet: sh, Row: sh.Rows[i].Index}
			for j := range sh.Rows[i].Cells {
				c := &sh.Rows[i].Cells[j]
				if c.Type != model.FormulaCell {
					continue
				}
				if at.Table = nil; strings.Contains(c.Text, "[") {
					at.Table = tableAt(at.Row, c.Col)
				}
				if f := fn(c.Text, at); f != c.Text {
					if c.Text = f; !same {
						c.SetResult(model.Cell{})
					}
				}
			}
		}
		for _, t := range sh.Tables {
			for i := range t.Columns {
				if c := &t.Columns[i]; c.Formula != "" {
					c.Formula = fn(c.Formula, Place{Sheet: sh, Row: t.Data().Top, Table: t})
				}
			}
		}
	}
	for i := range wb.Names {
		wb.Names[i].Formula = fn(wb.Names[i].Formula, Place{})
	}
}
