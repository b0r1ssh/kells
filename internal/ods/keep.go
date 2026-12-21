package ods

import (
	"encoding/xml"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names ods in the parts a workbook keeps of its file.
const formatName = "ods"

// sheetView is what a sheet of an ods file keeps of it: the settings of its
// view, such as its zoom and its grid.
type sheetView string

// OriginalFormat names ods, the format of the file the view was kept from.
func (sheetView) OriginalFormat() string { return formatName }

// keep gives the workbook the files of the package its writer copies, but
// settings.xml, which it writes again: it names the sheets.
func (r *reader) keep() {
	o := odf.Keep(r.zr, formatName)
	if o == nil {
		return
	}
	parts := o.Parts[:0]
	for _, p := range o.Parts {
		if p.Name != "settings.xml" {
			parts = append(parts, p)
		}
	}
	if o.Parts = parts; len(parts) > 0 {
		r.wb.Original = o
	}
}

// view returns the settings of the view of sh kept, "" for none.
func view(sh *model.Sheet) string {
	v, _ := sh.Original.(sheetView)
	return string(v)
}

// readNames reads a table:named-expressions: the names of sh, or of the
// workbook when it is nil. Their relative references, seen from a cell the
// file gives, are moved to be seen from A1; a name they would leave the
// sheet for is left out.
func (r *reader) readNames(x *xmlx.Reader, sh *model.Sheet) error {
	return x.Children(func(se xml.StartElement) error {
		n := model.Name{Name: attr(se, odf.NSTable, "name"), Sheet: sh}
		sheet, base, _ := strings.Cut(formula.ODFAddress(attr(se, odf.NSTable, "base-cell-address")), "!")
		row, col, ok := formula.Cell(base)
		if !ok {
			row, col = 0, 0
		}
		var f string
		switch se.Name {
		case name(odf.NSTable, "named-range"):
			f = formula.ODFAddress(attr(se, odf.NSTable, "cell-range-address"))
			if ok && !strings.Contains(f, "!") {
				f = sheet + "!" + f
			}
			n.Hidden = attr(se, odf.NSTable, "range-usable-as") == "hidden"
		case name(odf.NSTable, "named-expression"):
			if f = attr(se, odf.NSTable, "expression"); len(f) > maxFormula {
				return nil
			}
			f = formula.FromODF(f)
		default:
			return nil
		}
		if f, err := formula.Check(f); err == nil && n.Name != "" && !strings.Contains(f, "$"+formula.RefError) {
			n.Formula = formula.Shift(f, -row, -col)
			if strings.Count(n.Formula, formula.RefError) == strings.Count(f, formula.RefError) {
				r.wb.Names = append(r.wb.Names, n)
			}
		}
		return nil
	})
}

// states reports whether an ods file may state the name n: not those Excel
// gives a meaning of its own, such as the range printed, nor those of what
// OpenFormula cannot refer to.
func states(n *model.Name) bool {
	l := formula.LinksOf(n.Formula)
	return !strings.HasPrefix(n.Name, "_xlnm.") && !l.Files && !l.Books && !l.Tables && !l.Self && !l.Scoped
}

// writeNames writes the names of sh, or those of the workbook when it is
// nil, their relative references seen from cell A1 of the sheet base.
func writeNames(x *xmlx.Writer, names []model.Name, sh *model.Sheet, base string) {
	open := false
	for i := range names {
		n := &names[i]
		if n.Sheet != sh || !states(n) {
			continue
		}
		if !open {
			x.Start("table:named-expressions")
			open = true
		}
		address, isRange := formula.ToODFAddress(n.Formula)
		isRange = isRange && len(strings.Split(n.Formula, ",")) == 1
		if isRange {
			x.Start("table:named-range")
		} else {
			x.Start("table:named-expression")
		}
		x.Attr("table:name", n.Name)
		x.Attr("table:base-cell-address", formula.ODFSheet(base)+".$A$1")
		if isRange {
			x.Attr("table:cell-range-address", address)
			if n.Hidden {
				x.Attr("table:range-usable-as", "hidden")
			}
		} else {
			x.Attr("table:expression", formula.ToODF(n.Formula))
		}
		x.End()
	}
	if open {
		x.End()
	}
}
