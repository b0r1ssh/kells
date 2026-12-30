package ods

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"

	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// formatName names ods in the parts a workbook keeps of its file.
const formatName = "ods"

// viewKey is the key of the settings of the view of a sheet kept: its zoom
// and its grid.
const viewKey = "view"

// The keys of what is kept of how formulas are computed: calculationAttrs,
// and the date the file counts dates from.
const (
	calculationKey = "calculation-settings@"
	nullDateKey    = "null-date"
)

// calculationAttrs are the attributes of table:calculation-settings kept:
// those Excel has no choice of.
var calculationAttrs = []string{
	"case-sensitive", "search-criteria-must-apply-to-whole-cell", "automatic-find-labels", "use-regular-expressions", "use-wildcards", "null-year",
}

// keep gives the workbook the files of the package its writer copies, but
// settings.xml, which it writes again: it names the sheets.
func (r *reader) keep() {
	o := &model.Original{Format: formatName, Fragments: r.kept}
	if files := odf.Keep(r.zr, formatName); files != nil {
		for _, p := range files.Parts {
			if p.Name != "settings.xml" {
				o.Parts = append(o.Parts, p)
			}
		}
	}
	r.wb.Original = o
}

// readCalculation reads se, a table:calculation-settings: how formulas are
// computed, and the date the workbook counts dates from.
func (r *reader) readCalculation(x *xmlx.Reader, se xml.StartElement) error {
	var attrs []byte
	for _, n := range calculationAttrs {
		if v, ok := xmlx.Attr(se, odf.NSTable, n); ok {
			attrs = append(attrs, " table:"+n+`="`+xmlx.Escape(v)+`"`...)
		}
	}
	r.kept[calculationKey] = attrs
	c := &r.wb.Calculation
	c.AsDisplayed = attr(se, odf.NSTable, "precision-as-shown") == "true"
	return x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name(odf.NSTable, "null-date"):
			v := attr(se, odf.NSTable, "date-value")
			r.wb.Date1904 = v == nullDate1904
			r.kept[nullDateKey] = []byte(v)
		case name(odf.NSTable, "iteration"):
			c.Iterate = attr(se, odf.NSTable, "status") == "enable"
			if n, err := strconv.Atoi(attr(se, odf.NSTable, "steps")); err == nil && n > 0 {
				c.MaxIterations = model.Some(n)
			}
			if v, err := strconv.ParseFloat(attr(se, odf.NSTable, "maximum-difference"), 64); err == nil && v >= 0 && !math.IsInf(v, 1) {
				c.MaxChange = model.Some(v)
			}
		}
		return nil
	})
}

// nullDate1904 is the date a workbook of Date1904 counts dates from.
const nullDate1904 = "1904-01-01"

// asExcel are the settings of formulas computed as Excel does: the case of
// text does not matter, criteria take wildcards and no regular expressions,
// and the text of cells names no ranges. OpenDocument computes them the
// other way in a file that does not say so.
const asExcel = ` table:case-sensitive="false" table:automatic-find-labels="false" table:use-regular-expressions="false" table:use-wildcards="true"`

// writeCalculation writes how the formulas of wb are computed: as the ods
// file it was read from says, and as Excel does for any other workbook.
func writeCalculation(x *xmlx.Writer, wb *model.Workbook) {
	attrs, nullDate := asExcel, ""
	if o := wb.Original.Of(formatName); o != nil {
		attrs, nullDate = string(o.Fragments[calculationKey]), string(o.Fragments[nullDateKey])
	}
	switch {
	case wb.Date1904:
		nullDate = nullDate1904
	case nullDate == nullDate1904:
		nullDate = ""
	}
	c := wb.Calculation
	if attrs == "" && nullDate == "" && c == (model.Calculation{}) {
		return
	}
	x.Start("table:calculation-settings")
	x.RawAttrs(attrs)
	if c.AsDisplayed {
		x.Attr("table:precision-as-shown", "true")
	}
	if nullDate != "" {
		x.Start("table:null-date")
		x.Attr("table:date-value", nullDate)
		x.End()
	}
	if c.Iterate || c.MaxIterations.Set || c.MaxChange.Set {
		x.Start("table:iteration")
		if c.Iterate {
			x.Attr("table:status", "enable")
		}
		if c.MaxIterations.Set {
			x.AttrInt("table:steps", int64(c.MaxIterations.Value))
		}
		if c.MaxChange.Set {
			x.Attr("table:maximum-difference", strconv.FormatFloat(c.MaxChange.Value, 'g', -1, 64))
		}
		x.End()
	}
	x.End()
}

// view returns the settings of the view of sh kept, "" for none.
func view(sh *model.Sheet) string {
	if o := sh.Original.Of(formatName); o != nil {
		return string(o.Fragments[viewKey])
	}
	return ""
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
	return !strings.HasPrefix(n.Name, "_xlnm.") && !l.Files && !l.Books && len(l.Tables) == 0 && !l.Self && !l.Scoped
}

// writeNames writes the names among names, those the file states, of sh, or of
// the workbook when it is nil, their relative references seen from cell A1 of
// the sheet base.
func writeNames(x *xmlx.Writer, names []model.Name, sh *model.Sheet, base string) {
	open := false
	for i := range names {
		n := &names[i]
		if n.Sheet != sh {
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
