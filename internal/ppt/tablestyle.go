package ppt

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"io"

	"github.com/b0r1ssh/kells/internal/dml"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/opc"
	"github.com/b0r1ssh/kells/internal/xmlx"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// PowerPoint 2007 and later keep in a file, for themselves, parts of their
// own format that .ppt has no records for, each in a package. Of these kells
// reads the ones of the table styles.
const (
	themePart       = "theme/theme/theme1.xml" // of a master
	tableStylesPart = "tableStyles.xml"
	tablePart       = "drs/e2oDoc.xml" // of the group of a table
)

// propPackage is the property of a shape that holds its package.
const propPackage = 0x03A9

// maxPackaged is how many bytes the packages of a file may give, unpacked.
const maxPackaged = 256 << 20

// readPackaged reads the XML part called name of the package b: fn gets the
// reader newReader makes, inside its root element, and that element. A damaged
// package gives what fn read of it, as what a file damages is left out.
func (rd *reader) readPackaged(b []byte, name string, newReader func(io.Reader) *xmlx.Reader, fn func(x *xmlx.Reader, root xml.StartElement) error) {
	zr, err := zipx.NewReader(bytes.NewReader(b), int64(len(b)), zipx.Limits{})
	if err != nil {
		return
	}
	rc, err := zr.Open(name)
	if err != nil {
		return
	}
	defer func() { _ = rc.Close() }() // a reader has nothing to report on close
	part := &io.LimitedReader{R: rc, N: maxPackaged - rd.unpacked}
	x := newReader(part)
	if root, err := x.Root(); err == nil {
		_ = fn(x, root)
	}
	rd.unpacked = maxPackaged - part.N
}

// styleTable gives t, the table of the group self, whose cells have all that
// they show, the style PowerPoint keeps for it, and leaves to that style what
// it gives them alike, the formats their runs state among it.
func (sc *scope) styleTable(t *model.Table, self *sp) *model.Table {
	theme := cmp.Or(sc.from, sc.into).kept
	if theme == nil {
		return t
	}
	var props dml.TableProperties
	sc.rd.readPackaged(self.props[propPackage].Complex, tablePart, xmlx.NewReader, func(x *xmlx.Reader, _ xml.StartElement) error {
		for {
			tok, err := x.Next()
			if err != nil {
				return err
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name == (xml.Name{Space: opc.NSDrawing, Local: "tblPr"}) {
				props, err = theme.ReadTableProperties(x, se)
				return err
			}
		}
	})
	d := sc.rd.tables.Find(props.Style)
	if d == nil {
		return t
	}
	t.Style, t.Look = d.Name, props.Look
	drawn := t.Cells
	t.Cells = make([][]model.TableCell, len(drawn))
	for r, row := range drawn {
		t.Cells[r] = make([]model.TableCell, len(row))
		for c := range row {
			t.Cells[r][c].Paragraphs = row[c].Paragraphs
		}
	}
	styled := d.Index(d.First(theme)).Looks(t)
	// The colors stated are linked to none of the theme but those of the scheme:
	// linked returns to, that of the style, where c shows the same.
	linked := func(c, to model.Color) model.Color {
		if c.Near(to) {
			return to
		}
		return c
	}
	for r, row := range t.Cells {
		for c := range row {
			color := styled.Cell(r, c).Run.Color
			for _, p := range row[c].Paragraphs {
				for i := range p.Runs {
					if f := &p.Runs[i].Format; f.Color.Set && color.Set {
						f.Color.Value = linked(f.Color.Value, color.Value)
					}
				}
			}
		}
	}
	return model.FitSlideTable(t, sc.theme, func(row, col int) model.CellLook {
		shown, style := drawn[row][col].Show(model.CellLook{}), styled.Cell(row, col) // the formats of its text are those stated
		shown.Fill.Color = linked(shown.Fill.Color, style.Fill.Color)
		for i := range shown.Sides {
			shown.Sides[i].Color = linked(shown.Sides[i].Color, style.Sides[i].Color)
		}
		return shown
	}, styled.Cell)
}
