package ods

import (
	"strings"
	"testing"

	"github.com/b0r1ssh/kells/internal/model"
	"github.com/b0r1ssh/kells/internal/odf"
)

// styledBook returns the workbook of a file of the styles common in styles.xml
// and of one sheet, table, with the automatic styles auto.
func styledBook(t *testing.T, common, auto, table string) *model.Workbook {
	t.Helper()

	namespaces := `xmlns:office="` + odf.NSOffice + `" xmlns:style="` + odf.NSStyle + `" xmlns:number="` + nsNumber + `" xmlns:loext="` + odf.NSLoext +
		`" xmlns:table="` + odf.NSTable + `" xmlns:text="` + odf.NSText + `" xmlns:fo="` + odf.NSFO + `"`
	parts := partsOf(t, &model.Workbook{Sheets: []*model.Sheet{{Name: "A"}}})
	parts["content.xml"] = `<office:document-content ` + namespaces + `><office:automatic-styles>` + auto + `</office:automatic-styles><office:body><office:spreadsheet>` +
		`<table:table table:name="A">` + table + `</table:table></office:spreadsheet></office:body></office:document-content>`
	parts["styles.xml"] = `<office:document-styles ` + namespaces + `>` + common + `</office:document-styles>`
	return bookOf(t, parts)
}

// TestReadDataStyles checks the number formats of the data styles
// LibreOffice writes, in content.xml, or in styles.xml alone, among the
// automatic styles of the headers.
func TestReadDataStyles(t *testing.T) {
	t.Parallel()

	english := ` number:language="en" number:country="US"`
	for _, tt := range []struct{ name, kind, attrs, body, want string }{
		{"decimals", "number", "", `<number:number number:decimal-places="2" number:min-decimal-places="2" number:min-integer-digits="1"/>`, "0.00"},
		{"the zero of an account", "number", "", `<number:text>-</number:text><number:number number:decimal-places="0" number:min-integer-digits="2" loext:max-blank-integer-digits="2"/>`, "-??"},
		{"digits some of which are blanks", "number", "", `<number:number number:decimal-places="2" number:min-decimal-places="1" number:decimal-replacement=" " number:min-integer-digits="2" loext:max-blank-integer-digits="1"/>`, "?0.0?"},
		{"decimals of another replacement", "number", "", `<number:number number:decimal-places="2" number:min-decimal-places="0" number:decimal-replacement="--" number:min-integer-digits="1"/>`, "0.##"},
		{"a date in English", "date", english, `<number:month number:style="long" number:textual="true"/><number:text> </number:text><number:day/>`, "[$-409]mmmm d"},
		{"a time in English", "time", english, `<number:hours/><number:text>:</number:text><number:minutes number:style="long"/><number:text> </number:text><number:am-pm/>`, "[$-409]h:mm AM/PM"},
		{"a price in English", "currency", english, `<number:currency-symbol` + english + `>$</number:currency-symbol><number:number number:decimal-places="0" number:min-integer-digits="1"/>`, "[$$-409]0"},
		{"a color of the palette", "number", "", `<style:text-properties fo:color="#008000"/><number:number number:decimal-places="0" number:min-integer-digits="1"/>`, "[Color10]0"},
		{"a color that has no name", "number", "", `<style:text-properties fo:color="#dddddd"/><number:number number:decimal-places="0" number:min-integer-digits="1"/>`, "0"},
	} {
		data := `<number:` + tt.kind + `-style style:name="N2"` + tt.attrs + `>` + tt.body + `</number:` + tt.kind + `-style>`
		cell := `<style:style style:name="ce1" style:family="table-cell" style:data-style-name="N2"/>`
		for name, in := range map[string][2]string{"content.xml": {data + cell, ""}, "styles.xml": {cell, data}} {
			headers := strings.Replace(cell, "N2", "N3", 1) // a ce1 of the headers, of no cell
			wb := styledBook(t, `<office:automatic-styles>`+in[1]+headers+`</office:automatic-styles>`, in[0],
				`<table:table-row><table:table-cell table:style-name="ce1" office:value-type="float" office:value="1"/></table:table-row>`)
			if got := wb.Format(wb.Sheets[0].Cell(0, 0).Format).NumFmt; got != tt.want {
				t.Errorf("%s of %s: %q, want %q", tt.name, name, got, tt.want)
			}
		}
	}
}
