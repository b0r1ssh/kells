package xlsx

import (
	"bytes"
	"io"
	"maps"
	"testing"
	"time"

	"github.com/b0r1ssh/kells/internal/codec"
	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/zipx"
)

// seedWorkbook returns a workbook of what the reader reads: text, numbers,
// booleans, dates, links, formulas and array formulas, of formats, a table of
// a style, over sheets, one hidden, the last active, with sizes, merged cells
// and panes.
func seedWorkbook() *model.Workbook {
	theme := model.DefaultTheme
	theme.Colors[model.Accent1] = 0x156082
	wb := &model.Workbook{File: model.File{Theme: &theme}, Active: 2}
	thin, themed := model.Border{Style: model.BorderThin, Color: 0xFF0000}, model.Border{Style: model.BorderThin, Color: model.Tint(theme.At(model.Accent1), 0.4)}
	bold := wb.FormatID(model.CellFormat{Font: "Arial", Size: model.Some[int64](14 * 12700), Bold: model.Some(true),
		Color: model.Some[model.Color](0x336699), Fill: model.Some[model.Color](0xFFFF00), Top: thin, Bottom: themed,
		Align: model.Some(model.AlignCenter), VAlign: model.Some(model.VAlignMiddle), Wrap: model.Some(true)})
	percent := wb.FormatID(model.CellFormat{NumFmt: "0.0%;[Red]-0.0%", Font: model.HeadingFont.Name(), Fill: model.Some(theme.At(model.Accent2))})
	date := wb.FormatID(model.CellFormat{NumFmt: "dd/mm/yyyy hh:mm"})
	data := &model.Sheet{Name: "Data"}
	data.SetCell(0, model.Cell{Col: 0, Type: model.TextCell, Text: "text\nlines", Link: "https://example.com", Format: bold})
	data.SetCell(0, model.Cell{Col: 2, Type: model.NumberCell, Number: -3.25, Format: percent})
	data.SetCell(0, model.Cell{Col: 3, Format: bold})
	data.SetCell(1, model.Cell{Col: 0, Type: model.BoolCell, Bool: true})
	data.SetCell(1, model.Cell{Col: 1, Type: model.DateCell, Time: time.Date(2026, 12, 18, 13, 45, 0, 0, time.UTC), Format: date})
	data.SetCell(99, model.Cell{Col: 26, Type: model.TextCell, Text: "far"})
	data.SetCell(2, model.Cell{Col: 0, Type: model.FormulaCell, Text: `IF(SUM(A1:$B$2)>1,"a",Hidden!C3)`, Format: date})
	data.SetCell(3, model.Cell{Col: 0, Type: model.FormulaCell, Text: "A1:B1*{1,2}"})
	data.Arrays = []model.CellRange{{Top: 3, Left: 0, Bottom: 3, Right: 1}}
	data.Merges = []model.CellRange{{Top: 5, Left: 1, Bottom: 7, Right: 2}, {Top: 6, Left: 4, Bottom: 6, Right: 5}}
	data.Columns = []model.Column{{Index: 0, Width: 1440000}, {Index: 3, Hidden: true}, {Index: 4, Format: bold}}
	data.TouchRow(1).Height = 381000
	data.TouchRow(8).Hidden = true
	data.TouchRow(9).Format = percent
	data.FrozenRows, data.FrozenCols = 1, 2
	data.TabColor = model.Some[model.Color](0xC00000)
	style := &model.TableStyle{Name: "Mine"}
	style.Parts[model.WholeTable] = model.PartFormat{Fill: model.FillOf(model.Some[model.Color](0xFFFF00)), Run: model.RunFormat{Bold: model.Some(true)}}
	style.Parts[model.OddRows] = model.PartFormat{Band: 2, Lines: [model.PartLines]model.Opt[model.Border]{model.TopLine: model.Some(thin)}}
	wb.TableStyles = model.TableStyles{style}
	data.Tables = []*model.SheetTable{{Name: "Sales", Range: model.CellRange{Top: 20, Left: 1, Bottom: 24, Right: 2}, Style: "Mine", Filter: true,
		Look: model.TableLook{HeaderRow: true, TotalRow: true, BandedRows: true}, Columns: []model.SheetColumn{{}, {Formula: "[@Item]*2"}}}}
	data.SetCell(20, model.Cell{Col: 1, Type: model.TextCell, Text: "Item"})
	data.SetCell(24, model.Cell{Col: 2, Type: model.FormulaCell, Text: "SUBTOTAL(109,Sales[Column1])"})
	hidden := &model.Sheet{Name: "Hidden", Hidden: true}
	hidden.SetCell(2, model.Cell{Col: 2, Type: model.NumberCell, Number: 7})
	wb.Sheets = []*model.Sheet{data, hidden, {Name: "Last"}}
	return wb
}

// FuzzRead fuzzes the workbook, its first sheet, the shared strings, the
// styles and the table of an xlsx file, in a package otherwise sound: reading
// them, then writing what is read, may not panic or hang.
func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	if err := (Codec{}).Write(&b, seedWorkbook(), codec.Options{}); err != nil {
		f.Fatal(err)
	}
	seed, err := zipx.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()), zipx.Limits{})
	if err != nil {
		f.Fatal(err)
	}
	names := []string{"xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/sharedStrings.xml", "xl/styles.xml", "xl/tables/table1.xml"}
	seeds := make([][]byte, 0, len(names))
	for _, n := range names {
		data, err := seed.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		seeds = append(seeds, data)
	}
	f.Add(seeds[0], seeds[1], seeds[2], seeds[3], seeds[4])
	// The parts of the seed, read once: the runs only change some.
	type part struct {
		name string
		data []byte
	}
	files := make([]part, 0, len(seed.Files()))
	for _, file := range seed.Files() {
		data, err := seed.ReadFile(file.Name)
		if err != nil {
			f.Fatal(err)
		}
		files = append(files, part{file.Name, data})
	}
	f.Fuzz(func(t *testing.T, book, sheet, shared, styles, table []byte) {
		fuzzed := map[string][]byte{}
		for i, data := range [][]byte{book, sheet, shared, styles, table} {
			fuzzed[names[i]] = data
		}
		var pkg bytes.Buffer
		w := zipx.NewWriter(&pkg)
		for _, file := range files {
			data, ok := fuzzed[file.name]
			if !ok {
				data = file.data
			}
			// Stored: deflate is slow under the instrumentation of fuzzing.
			if err := w.Stored(file.name, data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zipx.NewReader(bytes.NewReader(pkg.Bytes()), int64(pkg.Len()), zipx.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		wb, err := Codec{}.Read(&codec.Source{Zip: zr})
		if err != nil {
			return // errors are expected: only panics and hangs fail
		}
		_ = Codec{}.Write(io.Discard, wb, codec.Options{})
	})
}

// TestNumFmtsFragment checks that the custom number formats of a workbook
// come back from the fragment that keeps them.
func TestNumFmtsFragment(t *testing.T) {
	t.Parallel()

	codes := map[int]string{164: `0.00" €"`, 165: `[Red]"<&>"0`, 200: "yyyy-mm-dd\thh:mm\r\n", 7: "€ #,##0;-€ #,##0"}
	if got := numFmtsOf(numFmtsFragment(codes)); !maps.Equal(got, codes) {
		t.Errorf("%q, want %q", got, codes)
	}
	if numFmtsOf(nil) != nil || numFmtsOf([]byte("<numFmts")) != nil {
		t.Error("formats from no fragment")
	}
}
