package xlsx

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"

	"github.com/b0r1ssh/kells/internal/errs"
	"github.com/b0r1ssh/kells/internal/formula"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
)

// The keys of what a table and its columns keep of their part, beside its
// elements.
const (
	idKey        = "id"
	refKey       = "ref"
	nameKey      = "name"         // that of its query, when it has another one than for formulas
	tableAttrs   = "table@"       // its attributes kells does not write
	insertAttrs  = "insertRow@"   // those of a table without data yet
	shownAttr    = "totalsShown@" // whether it has had a total row
	columnAttrs  = "column@"
	totalAttrs   = "total@" // what a column shows in a total row
	formulaAttrs = "calculatedColumnFormula@"
	// totalFormula is the formula of a total that is none of the functions
	// Excel offers.
	totalFormula = "totalsRowFormula"
)

// names returns a set of names.
func names(list ...string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, n := range list {
		set[n] = true
	}
	return set
}

// The attributes these keys keep. Left out are the named cell styles a table
// gives its new cells, which kells does not write.
var (
	keptOfTable = names("comment", "tableType", "published", "connectionId", "headerRowDxfId", "dataDxfId", "totalsRowDxfId",
		"headerRowBorderDxfId", "tableBorderDxfId", "totalsRowBorderDxfId")
	keptOfInsert = names("insertRow", "insertRowShift")
	keptOfShown  = names("totalsRowShown")
	keptOfColumn = names("uniqueName", "queryTableFieldId", "headerRowDxfId", "dataDxfId", "totalsRowDxfId")
	keptOfTotal  = names("totalsRowLabel", "totalsRowFunction")
	keptOfArray  = names("array")
)

// readTables reads the tables of sh, whose part is part: those ids lists, the
// IDs of their relationships among rels. Excel opens a file without those that
// are damaged.
func (r *reader) readTables(sh *model.Sheet, part string, rels []opc.Rel, ids []string) error {
	parts := make(map[string]string, len(ids))
	for _, rel := range rels {
		if rel.Type == relTable && !rel.External {
			parts[rel.ID] = opc.Resolve(part, rel.Target)
		}
	}
	for _, id := range ids {
		if r.zr.File(parts[id]) == nil {
			continue
		}
		t, err := r.readTable(parts[id])
		switch {
		case err == nil:
			sh.Tables = append(sh.Tables, t)
		case !errors.Is(err, errs.ErrCorrupt):
			return err
		}
	}
	return nil
}

// readTable reads the table part called part.
func (r *reader) readTable(part string) (*model.SheetTable, error) {
	rels, err := opc.ReadRels(r.zr, part)
	if err != nil {
		return nil, err
	}
	t := &model.SheetTable{}
	var kept *opc.Fragments
	err = opc.ReadRaw(r.zr, part, func(x *xmlx.Reader, root xml.StartElement) error {
		at, ok := parseRange(attr(root, "ref"))
		if !ok {
			at.Bottom = -1 // of no table
		}
		t.Range = at
		t.Look.HeaderRow = attr(root, "headerRowCount") != "0"
		if n, ok := parseInt(attr(root, "totalsRowCount")); ok {
			t.Look.TotalRow = n > 0
		}
		t.Name = unescape(attr(root, "displayName"))
		kept = opc.NewFragments(root, map[string]string{"": nsMain})
		kept.Attrs(root, tableAttrs, keptOfTable)
		kept.Attrs(root, insertAttrs, keptOfInsert)
		kept.Attrs(root, shownAttr, keptOfShown)
		kept.M[idKey], kept.M[refKey] = []byte(attr(root, "id")), []byte(attr(root, "ref"))
		if n := unescape(attr(root, "name")); t.Name == "" {
			t.Name = n
		} else if n != t.Name {
			kept.M[nameKey] = []byte(n)
		}
		return x.Children(func(se xml.StartElement) error {
			switch se.Name {
			case name("autoFilter"):
				filter, _, err := x.Raw()
				t.Filter = filter == nil || showsButtons(string(filter), at.Right-at.Left+1)
				if kept.OK && filter != nil {
					kept.M[se.Name.Local] = bytes.Clone(filter)
				}
				return err
			case name("sortState"), name("extLst"):
				return kept.Raw(x, se.Name.Local)
			case name("tableColumns"):
				return x.Children(func(se xml.StartElement) error {
					if se.Name != name("tableColumn") || len(t.Columns) == maxColumns {
						return nil
					}
					c, err := readTableColumn(x, se, kept.OK)
					t.Columns = append(t.Columns, c)
					return err
				})
			case name("tableStyleInfo"):
				n, _ := xmlx.Attr(se, "", "name")
				t.Style = unescape(n)
				t.Look.FirstColumn, t.Look.LastColumn = on(attr(se, "showFirstColumn")), on(attr(se, "showLastColumn"))
				t.Look.BandedRows, t.Look.BandedColumns = on(attr(se, "showRowStripes")), on(attr(se, "showColumnStripes"))
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if r.keeper != nil && kept.OK {
		links := r.keeper.Add(part, rels, func(string) bool { return true })
		kept.Settle(links, nil)
		t.Original = &model.Original{Format: formatName, Main: part, Links: links, Fragments: kept.M}
	}
	return t, nil
}

// readTableColumn reads the tableColumn se, x being in it, and what it keeps,
// when keeps is set.
func readTableColumn(x *xmlx.Reader, se xml.StartElement, keeps bool) (model.SheetColumn, error) {
	n, _ := xmlx.Attr(se, "", "name")
	c := model.SheetColumn{Name: unescape(n)}
	kept := &opc.Fragments{M: map[string][]byte{idKey: []byte(attr(se, "id"))}, OK: keeps}
	kept.Attrs(se, columnAttrs, keptOfColumn)
	kept.Attrs(se, totalAttrs, keptOfTotal)
	err := x.Children(func(se xml.StartElement) error {
		switch se.Name {
		case name("calculatedColumnFormula"):
			kept.Attrs(se, formulaAttrs, keptOfArray)
			t, err := x.Text()
			c.Formula, _ = formula.Check(formula.Unprefix(strings.TrimSpace(t)))
			return err
		case name("totalsRowFormula"):
			t, err := x.Text()
			kept.M[totalFormula] = []byte(formula.Unprefix(strings.TrimSpace(t)))
			return err
		case name("xmlColumnPr"), name("extLst"):
			return kept.Raw(x, se.Name.Local)
		}
		return nil
	})
	if keeps {
		c.Original = &model.Original{Format: formatName, Fragments: kept.M}
	}
	return c, err
}

// showsButtons reports whether filter, the autoFilter of a table of columns
// columns, shows its buttons: Excel hides them one by one.
func showsButtons(filter string, columns int) bool {
	return strings.Count(filter, `hiddenButton="1"`)+strings.Count(filter, `hiddenButton="true"`) < columns
}
